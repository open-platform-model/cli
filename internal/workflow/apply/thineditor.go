package apply

import (
	"context"
	"fmt"

	"github.com/open-platform-model/cli/internal/cmdutil"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
	workflowrender "github.com/open-platform-model/cli/internal/workflow/render"
)

// executeThinEditor is the apply path for a controller-owned instance
// (enhancement 0006). The CLI acts as a spec editor and
// nothing more: it writes spec.module and spec.values, then watches the
// controller reconcile them.
//
// Deliberately skipped here, because the controller does them: applying
// resources, pruning stale ones, writing status, and the status-RBAC
// pre-flight (enhancement 0006 — the CLI writes no status in this mode, so proving it may
// would be theater). Still enforced by the caller before this point: the CRD
// gates and the version-skew ceiling (enhancement 0006), which refuses a CLI whose
// MAJOR.MINOR is below the controller's, since an old CLI writing spec for a
// newer controller line is the unsafe skew direction.
func executeThinEditor(ctx context.Context, req Request, rec *inventory.Record) error {
	result := req.Result
	name := result.Instance.Name
	namespace := result.Instance.Namespace

	req.Log.Info("instance is controller-managed — editing its spec and waiting for the controller",
		"owner", inventory.DisplayOwner(rec.Owner))

	if req.Options.DeleteData {
		req.Log.Warn(DeleteDataControllerManagedNote)
	}

	modulePath, moduleVersion, err := resolveThinEditRef(req, name, namespace)
	if err != nil {
		return err
	}

	// The edit carries the instance's CURRENT owner, not an empty one. Under
	// server-side apply this manager's document is its complete declared
	// intent, so omitting spec.owner would release the field and let the API
	// server prune the controller's ownership marker — the precise outcome the
	// thin editor exists to avoid. Restating the value it already holds is a
	// no-op.
	generation, err := inventory.ApplySpec(ctx, req.K8sClient, inventory.SpecInput{
		Name:          name,
		Namespace:     namespace,
		Owner:         rec.Owner,
		ModulePath:    modulePath,
		ModuleVersion: moduleVersion,
		Values:        result.Values,
		// A local render was refused above, so the provenance annotation must
		// not be stamped; any stale one is correctly cleared with it.
		SourceLocal: false,
	})
	if err != nil {
		return &opmexit.ExitError{Code: cmdutil.ExitCodeFromK8sError(err), Err: err}
	}
	output.Debug("thin-editor spec written", "generation", generation)

	switch inventory.FindController(ctx, req.K8sClient) {
	case inventory.ControllerAbsent:
		return &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: fmt.Errorf(
			"the spec of %s/%s is written, but %s", namespace, name, kubernetes.NoController)}
	case inventory.ControllerNotFound:
		req.Log.Warn(kubernetes.NoControllerDeployment)
	case inventory.ControllerAssumed:
	}

	req.Log.Info("waiting for the controller to reconcile", "generation", generation)
	outcome, err := inventory.WaitForReconcile(ctx, req.K8sClient, name, namespace, generation, req.Options.Timeout)
	if err != nil {
		return &opmexit.ExitError{Code: cmdutil.ExitCodeFromK8sError(err), Err: err}
	}

	if !outcome.Reconciled() {
		return &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: fmt.Errorf(
			"the controller did not reconcile the updated spec: %s\nThe spec change is written — the controller will retry. Investigate with:\n  kubectl describe moduleinstance %s -n %s",
			outcome.Describe(), name, namespace)}
	}

	output.Println(output.FormatCheckmark("Instance updated — controller reconciled " + outcome.Ready.Describe()))
	return nil
}

// previewThinEditor is the dry-run counterpart of executeThinEditor. Without
// it a dry-run against a controller-owned instance would resolve to
// CLI-executor mode and preview a render-and-apply the CLI will never perform
// It runs the same refusals, so a dry-run surfaces the local-bytes
// rejection rather than deferring it to the real apply.
func previewThinEditor(ctx context.Context, req Request, rec *inventory.Record) error {
	name := req.Result.Instance.Name
	namespace := req.Result.Instance.Namespace

	req.Log.Info("instance is controller-managed — previewing the spec edit",
		"owner", inventory.DisplayOwner(rec.Owner))

	if req.Options.DeleteData {
		req.Log.Warn(DeleteDataControllerManagedNote)
	}

	modulePath, moduleVersion, err := resolveThinEditRef(req, name, namespace)
	if err != nil {
		return err
	}

	output.Println(output.FormatCheckmark(fmt.Sprintf(
		"Dry run: would set spec.module to %s@%s and update spec.values, then wait for the controller to reconcile.\n"+
			"          The CLI applies and prunes nothing itself in this mode.",
		modulePath, moduleVersion)))
	switch inventory.FindController(ctx, req.K8sClient) {
	case inventory.ControllerAbsent:
		req.Log.Warn(kubernetes.NoController)
	case inventory.ControllerNotFound:
		req.Log.Warn(kubernetes.NoControllerDeployment)
	case inventory.ControllerAssumed:
	}
	return nil
}

// resolveThinEditRef runs the checks that must hold before the CLI writes a
// spec the controller will have to resolve, and returns the reference to write.
//
// The controller fetches modules from the registry, so a render whose bytes came
// from a local checkout or a local replacement describes something it cannot
// obtain — writing that spec would strand the instance on a reference the
// controller fails to resolve. Refused before any write. So is
// --skip-unprovided: the controller renders the instance and never skips a
// provider-fulfilled contract, so the flag could not take effect.
func resolveThinEditRef(req Request, name, namespace string) (path, version string, err error) {
	if req.Options.SkipUnprovided {
		return "", "", &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: fmt.Errorf(
			"--skip-unprovided has no effect on instance %q: the opm-controller renders it and does not skip provider-fulfilled contracts. Install a provider for the contract instead",
			name)}
	}
	if req.Result.SourceLocal {
		return "", "", &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: fmt.Errorf(
			"instance %q in namespace %q is controller-managed, but this apply resolves its module from local bytes — the controller can only fetch published modules; publish the module and re-apply",
			name, namespace)}
	}

	modulePath, moduleVersion := workflowrender.CanonicalModuleRef(req.Result.Module)
	if modulePath == "" || moduleVersion == "" {
		return "", "", &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: fmt.Errorf(
			"instance %q has no complete module reference to write (path %q, version %q)",
			name, modulePath, moduleVersion)}
	}
	return modulePath, moduleVersion, nil
}
