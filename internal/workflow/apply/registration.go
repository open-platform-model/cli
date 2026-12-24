package apply

import (
	"context"
	"fmt"
	"slices"

	"github.com/charmbracelet/log"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"

	"github.com/open-platform-model/cli/internal/cmdutil"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
)

// providerNotRegisteredNotice is the warning of an apply that leaves a
// registration out. It is worded for a dry run too.
const providerNotRegisteredNotice = "this module is a provider: apply installs its software but does not register it as a provider, " +
	"so instances cannot use it as one. To register it, install it through the controller (spec.owner: controller)"

// withoutRegistrations is the rendered resources an apply of the CLI sends:
// every one but a TransformerRegistration, in render order. left reports that
// the render held one.
func withoutRegistrations(resources []*unstructured.Unstructured) (kept []*unstructured.Unstructured, left bool) {
	kept = slices.DeleteFunc(slices.Clone(resources), func(r *unstructured.Unstructured) bool {
		gvk := r.GroupVersionKind()
		return inventory.IsRegistration(gvk.Group, gvk.Kind)
	})
	return kept, len(kept) != len(resources)
}

// checkServingRegistration refuses the apply when the registration of the
// instance serves the platform: the CLI would put new software beside the
// catalog of the old one. It reads one object, and only when the render or the
// record holds a registration. A cluster without the CRD answers NotFound.
//
// RBAC that forbids the read only warns. The registration is cluster-scoped,
// so a user with rights in one namespace could otherwise not install the
// software of a provider at all.
func checkServingRegistration(ctx context.Context, req Request, rendered bool, recorded []k8sinventory.Entry, instanceLog *log.Logger) error {
	if !rendered && !slices.ContainsFunc(recorded, func(e k8sinventory.Entry) bool {
		return inventory.IsRegistration(e.Group, e.Kind)
	}) {
		return nil
	}
	name := req.Result.Instance.Namespace + "." + req.Result.Instance.Name
	ending := "nothing was applied"
	if req.Options.DryRun {
		ending = dryRunChangedNothing
	}

	obj, err := req.K8sClient.ResourceClient(inventory.TransformerRegistrationGVR, "").Get(ctx, name, metav1.GetOptions{})
	switch {
	case apierrors.IsNotFound(err):
		return nil
	case apierrors.IsForbidden(err):
		instanceLog.Warn(fmt.Sprintf("could not check whether TransformerRegistration %q serves the platform: reading it was denied by RBAC "+
			"(it needs %q on %s.%s). Apply goes on; if it does serve, upgrade this provider through the controller instead",
			name, "get", inventory.ResourceTransformerRegistrations, inventory.GroupOpmodel))
		return nil
	case err != nil:
		return &opmexit.ExitError{Code: cmdutil.ExitCodeFromK8sError(err), Err: fmt.Errorf(
			"cannot check whether TransformerRegistration %q serves the platform: %w\n%s. Run the command again when the cause is fixed",
			name, err, ending)}
	case !inventory.RegistrationServes(obj):
		return nil
	}

	refused := "apply refused"
	if req.Options.DryRun {
		refused = "dry run: a real apply would be refused"
	}
	return &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: fmt.Errorf(
		"%s: TransformerRegistration %q serves the platform, and the CLI does not register providers, "+
			"so its upgrade would put new software beside the old catalog\n"+
			"Upgrade this instance through the controller (spec.owner: controller)\n%s",
		refused, name, ending)}
}
