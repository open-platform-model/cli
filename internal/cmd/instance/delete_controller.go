package instance

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/charmbracelet/log"
	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"
	"github.com/open-platform-model/library/opm/k8s/ownership"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/cli/internal/cmdutil"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
)

// takeoverPollInterval is how often waitForTakeover reads the record.
var takeoverPollInterval = 2 * time.Second

// waitForTakeover returns the record once the controller's cleanup finalizer
// holds it. A controller that was handed the instance a moment ago has not
// seen it yet, and a delete then removes the record alone and leaves every
// object running. When the finalizer does not come within timeout the delete
// is refused and nothing is changed.
func waitForTakeover(ctx context.Context, k8sClient *kubernetes.Client, inv *inventory.Record, timeout time.Duration, instanceLog *log.Logger) (*inventory.Record, error) {
	timeout = inventory.ResolveTimeout(timeout)
	instanceLog.Info(fmt.Sprintf("the controller has not taken over this instance yet (no %s finalizer): waiting up to %s for it",
		inventory.CleanupFinalizer, timeout))

	waitCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	ticker := time.NewTicker(takeoverPollInterval)
	defer ticker.Stop()

	var lastErr error
	for {
		rec, err := inventory.GetRecord(waitCtx, k8sClient, inv.Name, inv.Namespace)
		switch {
		case err != nil:
			lastErr = err
		case rec == nil:
			return nil, &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: fmt.Errorf(
				"ModuleInstance %s/%s was removed while this command waited for the controller to take it over: nothing has pruned its resources", inv.Namespace, inv.Name)}
		case rec.ControllerHolds():
			return rec, nil
		default:
			lastErr = nil
		}
		select {
		case <-waitCtx.Done():
			if lastErr != nil {
				return nil, &opmexit.ExitError{Code: cmdutil.ExitCodeFromK8sError(lastErr), Err: fmt.Errorf(
					"waiting for the controller to take over ModuleInstance %s/%s: %w\nnothing was deleted", inv.Namespace, inv.Name, lastErr)}
			}
			return nil, &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: fmt.Errorf(
				"the controller did not take over ModuleInstance %s/%s within %s: a delete now would remove the record and leave every resource running\n"+
					"Nothing was deleted. Check that the opm-controller runs and reconciles the instance, then run the command again",
				inv.Namespace, inv.Name, timeout)}
		case <-ticker.C:
		}
	}
}

// stillKept reads the record again right before a delete that is to leave the
// resources running, because the question can stay open for a long time. When
// the controller may delete them now, the delete is refused: the user has
// agreed to something else. A record that is gone is left to the delete.
func stillKept(ctx context.Context, k8sClient *kubernetes.Client, inv *inventory.Record) (*inventory.Record, error) {
	if inv.MayPrune() {
		return inv, nil
	}
	now, err := inventory.GetRecord(ctx, k8sClient, inv.Name, inv.Namespace)
	if err != nil {
		return nil, &opmexit.ExitError{Code: cmdutil.ExitCodeFromK8sError(err), Err: fmt.Errorf("%w\nnothing was deleted", err)}
	}
	if now == nil {
		return inv, nil
	}
	now.PruneReportDue = inv.PruneReportDue
	now.ComparePrune(inventory.ReadNamespaceMarks(ctx, k8sClient, inv.Namespace))
	if now.MayPrune() {
		return nil, &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: fmt.Errorf(
			"the resources of ModuleInstance %s/%s were to stay, but its spec, its namespace or the default of the controller changed meanwhile, and the controller may delete them now\n"+
				"Nothing was deleted. Run the command again to see what the controller does now", inv.Namespace, inv.Name)}
	}
	return now, nil
}

// leftAfterPrune is what a read finds of the tracked resources after the
// controller's cleanup.
type leftAfterPrune struct {
	gone       int
	running    []k8sinventory.Entry
	ending     []k8sinventory.Entry
	unreadable []inventory.UnreadableEntry
	protected  []k8sinventory.Entry
	// marked are kept by their keep annotation.
	marked []kubernetes.LeftBehindResource
}

// readLeftAfterPrune reads every tracked resource: only one the read does not
// find counts as gone. Claims the controller keeps are reported by the caller.
func readLeftAfterPrune(ctx context.Context, k8sClient *kubernetes.Client, inv *inventory.Record, claims controllerClaims) leftAfterPrune {
	var left leftAfterPrune
	live, missing, unreadable, err := inventory.DiscoverResourcesFromInventory(ctx, k8sClient, inv)
	if err != nil {
		for _, e := range inv.Inventory.Entries {
			left.unreadable = append(left.unreadable, inventory.UnreadableEntry{Entry: e, Err: err})
		}
		return left
	}
	left.gone = len(missing)
	left.unreadable = unreadable
	keptClaims := claims.fate() == claimsKept || claims.fate() == claimsUndecided
	for _, obj := range live {
		if kubernetes.JudgeLive(obj, inv.InstanceUUID, inv.PreviousInstanceUUID).Skip == ownership.SkipMarkedKeep {
			left.marked = append(left.marked, kubernetes.Marked(ctx, k8sClient, obj))
			continue
		}
		left.add(obj, keptClaims)
	}
	return left
}

// keepsForMark reports whether e is still there because it is marked.
func (l *leftAfterPrune) keepsForMark(e k8sinventory.Entry) bool {
	return slices.ContainsFunc(l.marked, func(m kubernetes.LeftBehindResource) bool {
		return m.Kind == e.Kind && m.Namespace == e.Namespace && m.Name == e.Name
	})
}

func (l *leftAfterPrune) add(obj *unstructured.Unstructured, keptClaims bool) {
	entry := k8sinventory.NewEntry(obj)
	switch {
	case kubernetes.IsProtectedKind(entry.Group, entry.Kind):
		l.protected = append(l.protected, entry)
	case keptClaims && kubernetes.IsDataClaim(entry.Group, entry.Kind):
	case obj.GetDeletionTimestamp() != nil:
		l.ending = append(l.ending, entry)
	default:
		l.running = append(l.running, entry)
	}
}

// log prints one line per resource that is not proven gone.
func (l *leftAfterPrune) log(instanceLog *log.Logger) {
	for _, e := range l.protected {
		instanceLog.Warn(output.FormatResourceLine(e.Kind, e.Namespace, e.Name, output.StatusLeftBehind), "reason", kubernetes.ProtectedKindReason)
	}
	for i := range l.marked {
		m := &l.marked[i]
		instanceLog.Info(output.FormatResourceLine(m.Kind, m.Namespace, m.Name, output.StatusKept))
	}
	for _, e := range l.ending {
		instanceLog.Warn(output.FormatResourceLine(e.Kind, e.Namespace, e.Name, output.StatusTerminating))
	}
	for _, e := range l.running {
		instanceLog.Warn(output.FormatResourceLine(e.Kind, e.Namespace, e.Name, output.StatusLeftBehind), "reason", "still in the cluster; opm no longer tracks it")
	}
	for _, u := range l.unreadable {
		instanceLog.Warn(output.FormatResourceLine(u.Entry.Kind, u.Entry.Namespace, u.Entry.Name, output.StatusCannotCheck), "error", u.Err)
	}
}
