package apply

import (
	"context"
	"fmt"
	"time"

	"github.com/charmbracelet/log"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
	"github.com/open-platform-model/library/opm/k8s/lifecycle"
)

// DeleteDataControllerManagedNote is the warning every command prints when
// --delete-data is set for a controller-managed instance. The flag steers only
// what opm itself deletes; there the controller deletes. A controller that has
// spec.dataPolicy obeys that field, and one released before it prunes claims.
const DeleteDataControllerManagedNote = "--delete-data does not change what the controller does with a controller-managed instance: " +
	"a controller that has spec.dataPolicy keeps PersistentVolumeClaims unless that field of the ModuleInstance is Delete, " +
	"and an older controller deletes them"

// DeleteRequest is a CLI-owned instance delete: the instance's recorded
// inventory, already read from the cluster, and its record.
type DeleteRequest struct {
	Client *kubernetes.Client
	// InstanceName or InstanceID selects the instance; Namespace is where.
	InstanceName string
	InstanceID   string
	Namespace    string
	// Record is the instance's ModuleInstance record; nil when none exists.
	Record *inventory.Record
	// Live are the live objects the record's inventory lists.
	Live []*unstructured.Unstructured
	// Unreadable are the recorded objects discovery could not read (an
	// error other than NotFound). Each is a per-object error, so the record
	// is kept and the caller reports failure; a protected kind is left
	// behind as it would be if read.
	Unreadable []kubernetes.UnreadableResource
	DryRun     bool
	// DeleteData deletes tracked PersistentVolumeClaims too. When false each
	// is kept and listed in the result's Kept.
	DeleteData bool
	// Wait waits, after the deletes, until every deleted object is gone or
	// Timeout passed (zero uses inventory.DefaultReconcileTimeout). Objects
	// that are still there then are listed in the result's Terminating, and
	// the record is kept. Without it no object is read after its delete.
	Wait    bool
	Timeout time.Duration
	Log     *log.Logger
}

// RecordDeleteError reports that every tracked object of an instance was
// deleted and the delete of its ModuleInstance record then failed. The record
// is still in the cluster and lists objects that are gone; a re-run finds them
// absent and tries the record again.
type RecordDeleteError struct {
	Namespace string
	Name      string
	Err       error
}

func (e *RecordDeleteError) Error() string {
	return fmt.Sprintf("the tracked resources of ModuleInstance %s/%s were deleted, but the record remains: %v; fix the cause and re-run, re-running is safe",
		e.Namespace, e.Name, e.Err)
}

func (e *RecordDeleteError) Unwrap() error { return e.Err }

// logDeleteResult prints one line for each object a delete left behind, kept
// or failed on.
func logDeleteResult(ctx context.Context, deleteResult *kubernetes.DeleteResult, namer *inventory.OwnerNamer, dryRun bool, instanceLog *log.Logger) {
	for _, lb := range deleteResult.LeftBehind {
		instanceLog.Warn(output.FormatResourceLine(lb.Kind, lb.Namespace, lb.Name, output.StatusLeftBehind), "reason", namer.Name(ctx, lb.Reason))
	}

	// Kept on purpose, so an informational line and never a warning.
	for _, k := range deleteResult.Kept {
		instanceLog.Info(output.FormatResourceLine(k.Kind, k.Namespace, k.Name, output.StatusKept))
	}

	for i := range deleteResult.Marked {
		m := &deleteResult.Marked[i]
		instanceLog.Info(output.FormatResourceLine(m.Kind, m.Namespace, m.Name, output.StatusKept))
	}

	for i := range deleteResult.WithOwner {
		c := &deleteResult.WithOwner[i]
		status := output.StatusDeleted
		if dryRun {
			status = output.StatusWouldDelete
		}
		instanceLog.Info(output.FormatResourceLine(c.Kind, c.Namespace, c.Name, status), "reason", c.Reason)
	}

	if len(deleteResult.Errors) > 0 {
		instanceLog.Warn(fmt.Sprintf("%d resource(s) had errors", len(deleteResult.Errors)))
		for _, e := range deleteResult.Errors {
			instanceLog.Error(e.Error())
		}
	}
}

// DeleteRecorded deletes a CLI-owned instance's tracked objects, in
// descending resource-weight order, leaving CRDs, Namespaces and any object
// that no longer carries the instance's identity behind, and keeping
// PersistentVolumeClaims unless req.DeleteData, then deletes the
// ModuleInstance record last: only on a real run whose deletion plan
// releases the hold (lifecycle.MayReleaseHold), which no per-object error
// allows, so a re-run can retry what failed. An object discovery could not read
// (req.Unreadable) is such an error. With req.Wait, a deleted object that
// still exists when the wait ends holds the record too, and is no error
// here: the caller reports the result's Terminating. Already absent objects count as
// deleted. A record delete that fails is returned as a *RecordDeleteError
// and is not logged here: the caller reports it and must not report success.
// `opm instance delete` and `opm controller uninstall` share it. The caller
// reports the result.
func DeleteRecorded(ctx context.Context, req DeleteRequest) (*kubernetes.DeleteResult, error) {
	instanceLog := req.Log
	instanceLog.Info(fmt.Sprintf("deleting resources in namespace %q", req.Namespace))

	uuid, previous := "", ""
	if req.Record != nil {
		uuid, previous = req.Record.InstanceUUID, req.Record.PreviousInstanceUUID
	}
	deleteResult, err := kubernetes.Delete(ctx, req.Client, kubernetes.DeleteOptions{
		InstanceName:          req.InstanceName,
		Namespace:             req.Namespace,
		InstanceID:            req.InstanceID,
		InstanceUUID:          uuid,
		PreviousInstanceUUID:  previous,
		DryRun:                req.DryRun,
		DeleteData:            req.DeleteData,
		InventoryLive:         req.Live,
		InventoryRecordExists: req.Record != nil,
		Unreadable:            req.Unreadable,
	})
	if err != nil {
		instanceLog.Error("delete failed", "error", err)
		return nil, err
	}

	logDeleteResult(ctx, deleteResult, inventory.NewOwnerNamer(req.Client, req.Namespace), req.DryRun, instanceLog)

	// The wait of --wait comes after every line above, so that it is the
	// last thing on screen while the command is silent. A dry run sent no
	// delete, and a run with a failed object fails already: neither waits.
	if req.Wait && !req.DryRun && len(deleteResult.Errors) == 0 {
		if err := deleteResult.WaitUntilGone(ctx, req.Client, inventory.ResolveTimeout(req.Timeout), instanceLog); err != nil {
			instanceLog.Error("delete interrupted", "error", err)
			return nil, err
		}
	}

	// Delete the ModuleInstance CR last (enhancement 0006), and only when the
	// deletion plan's hold verdict releases it: every planned object was
	// deleted or left in place. A failed object holds it, so a re-run can
	// retry. Skipped on a dry run. An error the delete reported holds it too,
	// whatever the plan says: an unreadable object whose error wraps a
	// NotFound reads to the plan as already gone, yet it may still exist. So
	// does a deleted object that outlived the wait of req.Wait: the record
	// goes on tracking what still exists, and a re-run waits again.
	release := lifecycle.MayReleaseHold(deleteResult.Run.Plan, deleteResult.Run.State, lifecycle.HoldInput{}).Release &&
		len(deleteResult.Errors) == 0 && len(deleteResult.Terminating) == 0
	if !req.DryRun && req.Record != nil && release {
		if err := inventory.DeleteUnchanged(ctx, req.Client, req.Record); err != nil {
			return nil, &RecordDeleteError{Namespace: req.Record.Namespace, Name: req.Record.Name, Err: err}
		}
	}
	return deleteResult, nil
}
