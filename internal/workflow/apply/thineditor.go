package apply

import (
	"context"
	"fmt"

	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"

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

	marks := namespaceMarksOf(ctx, req, false)
	rec.JudgePrune(ctx, req.K8sClient, marks)
	warnThinEditorFlags(req, name)

	modulePath, moduleVersion, err := resolveThinEditRef(req, name, namespace)
	if err != nil {
		return err
	}
	if req.Result, err = withoutFiles(ctx, req, rec); err != nil {
		return err
	}
	warnModuleMarks(ctx, req, rec)
	if err := guardThinEdit(req, rec); err != nil {
		return err
	}
	// The controller applies these objects, so a right to read them is not
	// asked of this caller.
	if err := guardDisks(ctx, req, rec, req.Result.Resources, nil, true, !req.Options.AfterCallerWrites); err != nil {
		return err
	}

	warnControllerSuspended(req, rec, marks)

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
		return editError(err)
	}
	output.Debug("thin-editor spec written", "generation", generation)

	presence, warning := inventory.FindController(ctx, req.K8sClient)
	if presence == inventory.ControllerAbsent {
		return &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: fmt.Errorf(
			"the spec of %s/%s is written, but %s", namespace, name, kubernetes.NoController)}
	}
	if warning != "" {
		req.Log.Warn(warning)
	}

	req.Log.Info("waiting for the controller to reconcile", "generation", generation)
	outcome, err := inventory.WaitForReconcile(ctx, req.K8sClient, name, namespace, generation, req.Options.Timeout)
	if err != nil {
		return &opmexit.ExitError{Code: cmdutil.ExitCodeFromK8sError(err), Err: err}
	}

	if !outcome.Reconciled() && outcome.Record != nil && inventory.ResolveOwnership(outcome.Record) == inventory.ModeCLIExecutor {
		moved := &inventory.OwnerChangedError{Now: outcome.Record}
		return &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: fmt.Errorf(
			"%w: %s, after it wrote the spec and before the controller applied it\n%s", moved, whileItRan, again(moved.Now))}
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

	marks := namespaceMarksOf(ctx, req, false)
	rec.JudgePrune(ctx, req.K8sClient, marks)
	warnThinEditorFlags(req, name)

	modulePath, moduleVersion, err := resolveThinEditRef(req, name, namespace)
	if err != nil {
		return err
	}
	if req.Result, err = withoutFiles(ctx, req, rec); err != nil {
		return err
	}
	warnModuleMarks(ctx, req, rec)
	if err := guardThinEdit(req, rec); err != nil {
		return err
	}
	// The controller applies these objects, so a right to read them is not
	// asked of this caller.
	if err := guardDisks(ctx, req, rec, req.Result.Resources, nil, true, !req.Options.AfterCallerWrites); err != nil {
		return err
	}

	warnControllerSuspended(req, rec, marks)

	output.Println(output.FormatCheckmark(fmt.Sprintf(
		"Dry run: would set spec.module to %s@%s and update spec.values, then wait for the controller to reconcile.\n"+
			"          The CLI applies and prunes nothing itself in this mode.",
		modulePath, moduleVersion)))
	previewControllerRemoval(ctx, req, rec)
	presence, warning := inventory.FindController(ctx, req.K8sClient)
	if presence == inventory.ControllerAbsent {
		warning = kubernetes.NoController
	}
	if warning != "" {
		req.Log.Warn(warning)
	}
	return nil
}

// withoutFiles is what the controller applies for the result of req. It warns of
// what else the files of the instance set, and refuses a mark that the
// controller would not see.
func withoutFiles(ctx context.Context, req Request, rec *inventory.Record) (*workflowrender.Result, error) {
	if req.WithoutFiles == nil {
		return req.Result, nil
	}
	result, dropped, err := ControllerBuild(ctx, req.Result, req.WithoutFiles)
	if err != nil {
		return nil, err
	}
	built := req
	built.Result = result
	if err := dropped.refuseMarks(ctx, built, rec); err != nil {
		return nil, err
	}
	for _, warning := range []string{dropped.Text, dropped.Warning("this command cannot say which fields of the files the controller will not apply")} {
		if warning != "" {
			req.Log.Warn(warning)
		}
	}
	return result, nil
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

// warnThinEditorFlags names each flag of this apply that does not change what
// the controller does.
func warnThinEditorFlags(req Request, name string) {
	if req.Options.DeleteData {
		req.Log.Warn(DeleteDataControllerManagedNote)
	}
	if req.Options.Platform != "" {
		req.Log.Warn(fmt.Sprintf(
			"--platform changes only what this command renders: the opm-controller renders instance %q with the Platform of the cluster", name))
	}
}

// warnModuleMarks reports the wrong keep annotations that the module sets. The
// controller reports the ones that were set by hand.
func warnModuleMarks(ctx context.Context, req Request, rec *inventory.Record) {
	if wrong := kubernetes.WrongMarks(req.Result.Resources); len(wrong) > 0 {
		warnWrongMarks(wrong, inventory.KeepSupportOf(ctx, req.K8sClient, rec), req.Log)
	}
}

// guardThinEdit refuses an edit of a controller-managed instance that would
// do what the flags forbid, or remove everything without --force. When the
// controller removes what the module no longer renders,
// --no-prune cannot be kept, and a render of nothing removes the instance's
// objects as an apply of the CLI would.
func guardThinEdit(req Request, rec *inventory.Record) error {
	if !rec.Prune {
		return nil
	}
	removes, prunes, otherwise := "removes", "would prune", "Leave the flag out"
	if rec.PruneDecidedBy() == "" {
		removes, prunes, otherwise = "may remove", "may prune", "Run it again when the controller has looked at the instance"
	}
	if req.Options.NoPrune {
		return &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: fmt.Errorf(
			"--no-prune has no effect on instance %q: the opm-controller manages it and %s what the module no longer renders, because %s\n"+
				"%s, or set spec.prune to false to keep those objects",
			req.Result.Instance.Name, removes, rec.PruneReason(), otherwise)}
	}
	if tracked := len(rec.Inventory.Entries); len(req.Result.Resources) == 0 && tracked > 0 && !req.Options.Force {
		return fmt.Errorf(
			"render produced 0 resources but previous inventory has %d entries: the controller %s all resources, because %s; use --force to proceed", tracked, prunes, rec.PruneReason())
	}
	return nil
}

// previewControllerRemoval lists what the controller would do with the objects
// the module no longer renders, by its answer about pruning
// and spec.dataPolicy.
func previewControllerRemoval(ctx context.Context, req Request, rec *inventory.Record) {
	sent := CurrentInventoryEntries(req.Result.Resources)
	stale := ComputeStaleInventorySet(rec.Inventory.Entries, sent)
	if len(stale) == 0 {
		return
	}
	if !rec.Prune {
		req.Log.Info(fmt.Sprintf("%s: the controller would keep %d resource(s) the module no longer renders", rec.PruneReason(), len(stale)))
		return
	}
	prunable, protected := inventory.SplitProtected(stale)
	var claims []k8sinventory.Entry
	if rec.DataPolicy != dataPolicyDelete {
		prunable, claims = inventory.SplitDataClaims(prunable)
	}
	prunable = previewControllerMarked(ctx, req, rec, prunable)
	if len(prunable) > 0 {
		verb := "would"
		if rec.PruneDecidedBy() == "" {
			verb = "may"
		}
		req.Log.Info(fmt.Sprintf("the controller %s remove %d resource(s), because %s", verb, len(prunable), rec.PruneReason()))
		for _, e := range prunable {
			req.Log.Info(output.FormatResourceLine(e.Kind, e.Namespace, e.Name, output.StatusWouldPrune))
		}
	}
	if len(claims) > 0 {
		req.Log.Info(fmt.Sprintf("spec.dataPolicy is not Delete: the controller would keep %d PersistentVolumeClaim(s); a controller without spec.dataPolicy removes them", len(claims)))
		for _, e := range claims {
			req.Log.Info(output.FormatResourceLine(e.Kind, e.Namespace, e.Name, output.StatusKept))
		}
	}
	if len(protected) > 0 {
		req.Log.Info(fmt.Sprintf("the controller would leave %d resource(s) behind", len(protected)))
		logLeftBehind(protected, req.Log)
	}
}

// previewControllerMarked prints the entries of prunable that their keep
// annotation holds and returns the others. A controller that does not know the
// annotation removes them all, which is said.
func previewControllerMarked(ctx context.Context, req Request, rec *inventory.Record, prunable []k8sinventory.Entry) []k8sinventory.Entry {
	marked, others := inventory.SplitMarked(ctx, req.K8sClient, prunable, rec.InstanceUUID, rec.PreviousInstanceUUID)
	if len(marked) == 0 {
		return prunable
	}
	support := inventory.ControllerKnowsKeep(ctx, req.K8sClient)
	if support.Known && !support.Knows {
		req.Log.Warn(support.UnknownMark() + " To keep one, upgrade the controller first, or set spec.prune to false.")
		return prunable
	}
	reason := kubernetes.MarkedReason
	if !support.Known {
		reason += fmt.Sprintf("; a controller older than %s removes it", inventory.KeepMarkSince)
	}
	for _, e := range marked {
		req.Log.Info(output.FormatResourceLine(e.Kind, e.Namespace, e.Name, output.StatusKept), "reason", reason)
	}
	return others
}

// dataPolicyDelete is the value of spec.dataPolicy that lets the controller
// remove PersistentVolumeClaims.
const dataPolicyDelete = "Delete"
