package instance

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/log"
	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/cli/internal/cmdutil"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
	workflowapply "github.com/open-platform-model/cli/internal/workflow/apply"
)

// forcedProvider is what a controller-managed delete knows about a provider:
// whether --force-provider was set, and its claims.
type forcedProvider struct {
	Force  bool
	Claims []*unstructured.Unstructured
}

// guardProviderDelete refuses, before anything is written, to delete a
// provider that other instances use, unless --force-provider asks for it. A
// controller-managed instance without spec.prune keeps its software, so
// nothing is taken from anyone.
func guardProviderDelete(ctx context.Context, client *kubernetes.Client, inv *inventory.Record, controllerOwned bool,
	flags deleteFlags, instanceLog *log.Logger) (workflowapply.ProviderUse, error) {
	if controllerOwned && !inv.Prune {
		return workflowapply.ProviderUse{}, nil
	}
	use, err := workflowapply.CheckProviderUse(ctx, client, inv)
	if err != nil {
		return use, &opmexit.ExitError{Code: cmdutil.ExitCodeFromK8sError(err), Err: fmt.Errorf("%w\nnothing was deleted", err)}
	}
	if use.Unchecked != "" {
		instanceLog.Warn("could not check completely whether other instances use this one as a provider: " + use.Unchecked)
	}
	if len(use.Users) == 0 {
		return use, nil
	}

	users := strings.Join(use.Users, ", ")
	if flags.ForceProvider {
		instanceLog.Warn(fmt.Sprintf("--force-provider: %d instance(s) use this provider and will have none: %s", len(use.Users), users))
		return use, nil
	}
	refused, ending := "delete refused", "nothing was deleted"
	if flags.DryRun {
		refused, ending = "dry run: a real delete would be refused", "the dry run changed nothing"
	}
	return use, &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: fmt.Errorf(
		"%s: instance %s/%s is a provider that %d instance(s) use: %s\n"+
			"Delete them first, or pass --force-provider to delete it anyway\n%s",
		refused, inv.Namespace, inv.Name, len(use.Users), users, ending)}
}

// setForceProviderDelete annotates the ModuleInstance for the controller.
func setForceProviderDelete(ctx context.Context, client *kubernetes.Client, inv *inventory.Record) error {
	if err := inventory.AnnotateForceProviderDelete(ctx, client, inv.Name, inv.Namespace); err != nil {
		return fmt.Errorf("annotating ModuleInstance %s/%s for --force-provider: %w\nnothing was deleted", inv.Namespace, inv.Name, err)
	}
	return nil
}

// deleteCLIOwned deletes an instance the CLI applies, and the registration of
// a provider with it, which an apply of the CLI neither sends nor records.
func deleteCLIOwned(ctx context.Context, client *kubernetes.Client, rsf *cmdutil.InstanceSelectorFlags, namespace string,
	inv *inventory.Record, use workflowapply.ProviderUse, live []*unstructured.Unstructured, unreadable []inventory.UnreadableEntry,
	flags deleteFlags, instanceLog *log.Logger) error {
	var left []workflowapply.LeftClaim
	if len(use.Claims) > 0 {
		names := make([]string, 0, len(use.Claims))
		for _, c := range use.Claims {
			names = append(names, c.GetName())
		}
		if flags.DryRun {
			for _, name := range names {
				instanceLog.Info(fmt.Sprintf("would delete TransformerRegistration %q", name))
			}
		} else {
			// The finalizer is removed only when the user asked for it, or
			// when every instance was checked and none uses the provider.
			release := flags.ForceProvider || (use.Unchecked == "" && len(use.Users) == 0)
			var removed []string
			removed, left = workflowapply.ReleaseClaims(ctx, client, use.Claims, release)
			for _, name := range removed {
				instanceLog.Info(output.FormatResourceLine(inventory.KindTransformerRegistration, "", name, output.StatusDeleted))
			}
		}
		// The claims are handled here, so the recorded ones are not deleted a
		// second time.
		live = slices.DeleteFunc(slices.Clone(live), func(obj *unstructured.Unstructured) bool {
			gvk := obj.GroupVersionKind()
			return inventory.IsRegistration(gvk.Group, gvk.Kind) && slices.Contains(names, obj.GetName())
		})
		unreadable = slices.DeleteFunc(slices.Clone(unreadable), func(u inventory.UnreadableEntry) bool {
			return isHandledClaim(u.Entry, names)
		})
	}

	err := executeInstanceDelete(ctx, client, rsf, namespace, inv, live, unreadable, flags, instanceLog)
	reportLeftClaims(left, instanceLog)
	return err
}

func isHandledClaim(e k8sinventory.Entry, names []string) bool {
	return inventory.IsRegistration(e.Group, e.Kind) && slices.Contains(names, e.Name)
}

// reportLeftClaims says which registrations stay and how to remove them.
func reportLeftClaims(left []workflowapply.LeftClaim, instanceLog *log.Logger) {
	for _, l := range left {
		if l.Err != nil {
			instanceLog.Warn("TransformerRegistration stays", "name", l.Name, "error", l.Err)
		} else {
			instanceLog.Warn("TransformerRegistration stays until the controller releases it", "name", l.Name)
		}
		output.Details(fmt.Sprintf(
			"It still names this provider. To remove it, with the right to do so:\n"+
				"  kubectl delete transformerregistration %s --wait=false\n"+
				"  kubectl patch transformerregistration %s --type=merge -p '{\"metadata\":{\"finalizers\":null}}'",
			l.Name, l.Name))
	}
}
