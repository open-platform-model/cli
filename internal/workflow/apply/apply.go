package apply

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/charmbracelet/log"
	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"
	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/k8s/ownership"
	"github.com/open-platform-model/library/opm/k8s/revisions"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/util/retry"

	"github.com/open-platform-model/cli/internal/cmdutil"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
	"github.com/open-platform-model/cli/internal/version"
	workflowrender "github.com/open-platform-model/cli/internal/workflow/render"
)

// now is the clock Execute reads the start of the apply from; tests move it
// back to stand for an apply that already spent part of its budget.
var now = time.Now

type Options struct {
	DryRun   bool
	CreateNS bool
	NoPrune  bool
	Force    bool
	// DeleteData is the command's --delete-data: prune stale
	// PersistentVolumeClaims like any other stale resource. When false, a
	// stale claim is kept in the cluster and in the written inventory. It has
	// no effect on a controller-managed instance, which only gets a warning.
	DeleteData bool
	// Platform is the command's --platform, which the render used. A
	// controller-managed instance only gets a warning.
	Platform               string
	SuccessUpToDateMessage string
	SuccessAppliedMessage  string

	// Wait, in CLI-executor mode, blocks after a successful apply and
	// inventory write until every applied resource is healthy (see
	// kubernetes.HealthyPredicate) or Timeout runs out. Ignored on dry-run. A
	// controller-managed instance always waits for the controller, so the flag
	// changes nothing there.
	Wait bool

	// Timeout bounds the controller-reconcile wait in thin-editor mode. In
	// CLI-executor mode it bounds the CustomResourceDefinition establish wait,
	// counted from the start of the apply, and, separately and in full, the
	// readiness wait (Wait). Zero uses inventory.DefaultReconcileTimeout.
	Timeout time.Duration

	// SkipControllerCeiling skips the controller-version ceiling gate. Only
	// `opm controller install` sets it, for the controller's own instance:
	// install replaces the controller the Platform reports rather than driving
	// it, and applies the same MAJOR.MINOR rule to the controller it installs
	// (enhancement 0021). The CRD presence and field-floor gates still
	// run.
	SkipControllerCeiling bool

	// SkipUnprovided is the command's --skip-unprovided. A controller-managed
	// instance refuses it: the controller renders that instance and never
	// skips.
	SkipUnprovided bool

	// WarnUnrecorded makes a first install (no ModuleInstance record) warn
	// when rendered resources already exist in the cluster under OPM
	// management, on a real run and on a dry run. `opm instance apply` and
	// `opm module apply` set it. `opm controller install` does not: it applies
	// the render's CRDs itself before this workflow runs, so a fresh install
	// always finds them.
	WarnUnrecorded bool

	// AfterCallerWrites says that the caller wrote to the cluster in the same
	// command before this workflow runs, so a refusal here cannot say that
	// nothing was changed. Only `opm controller install` sets it: it applies
	// the render's CRDs first.
	AfterCallerWrites bool

	// RefuseLetGo makes the ownership guard refuse the apply for a rendered
	// object another instance is adopting or has adopted, where any other
	// apply leaves that object out and goes on. Only `opm controller install`
	// sets it: it needs every object it renders.
	RefuseLetGo bool

	// AllowRolledBack is the command's --allow-rolled-back: apply a version
	// that somebody went back from.
	AllowRolledBack bool
}

type Request struct {
	Result    *workflowrender.Result
	K8sClient *kubernetes.Client
	Log       *log.Logger
	Options   Options

	// WithoutFiles builds the instance as the controller does, without what
	// its files set beside the values. Nil when the instance has no files.
	WithoutFiles func(ctx context.Context) (*workflowrender.Result, error)

	// FromRevision builds the instance from what a revision holds alone. Nil:
	// nobody checks whether that gives the same objects.
	FromRevision func(ctx context.Context, version revisions.Revision) (*workflowrender.Result, error)

	// Restore says that the apply brings an earlier version back. Nil for an
	// apply of files.
	Restore *Restore

	// omitRequiredContracts is set when the installed ModuleInstance CRD has
	// no status.requiredContracts.
	omitRequiredContracts bool
	// omitPreviousIdentity is set when the installed ModuleInstance CRD has
	// no status.previousInstanceUUID.
	omitPreviousIdentity bool
	// omitTasks is set when the installed ModuleInstance CRD has no
	// status.tasks, or could not be read.
	omitTasks bool
	// omitRevisions is set when the installed ModuleInstance CRD has no
	// status.revisions.
	omitRevisions bool
	// seenHealthy is the number of the version that ran before, when all of
	// its objects were healthy at seenHealthyAt; 0 otherwise.
	seenHealthy   int64
	seenHealthyAt time.Time
	// before is the version that ran before when the list does not have it, and
	// newest the number of the newest revision then.
	before *revisions.Revision
	newest int64
	// checked is the result of check; nil when nothing was checked.
	checked *checked
	// applied are the objects this apply created or updated without error,
	// with the tasks it left alone as unchanged: what the record of applied
	// tasks takes its digests from.
	applied []*unstructured.Unstructured
}

func Execute(ctx context.Context, req Request) error { //nolint:gocyclo // orchestration for apply flow spans gates, apply, prune, and CR spec+status writes
	result := req.Result
	instanceLog := req.Log
	namespace := result.Instance.Namespace
	name := result.Instance.Name
	instanceID := result.Instance.UUID
	dryRun := req.Options.DryRun

	// A value that cannot be kept exactly would be recorded as another one.
	if result.ValuesError != nil {
		return &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: fmt.Errorf(
			"%w\nthe values cannot be recorded; nothing was changed", result.ValuesError)}
	}

	// --create-namespace only reads here. The namespace is created after the
	// last check that can refuse the apply, so that a refusal has changed
	// nothing. A missing namespace holds no record and no resource, so the
	// checks below send no read into it: the API would answer such a read
	// with Forbidden, not NotFound, for a caller whose rights come from a
	// RoleBinding the namespace does not have yet.
	createNamespace, err := namespaceToCreate(ctx, req.K8sClient, namespace, req.Options.CreateNS, dryRun, instanceLog)
	if err != nil {
		return err
	}
	var newNamespaces []string
	if dryRun {
		newNamespaces = newNamespacesOf(createNamespace, namespace)
	}

	// The library's shared render digest, computed by the render workflow
	// over the render's single export; it leaves the managed-by value out so
	// the CLI and the controller digest one render equally (enhancement 0012).
	manifestDigest := result.RenderDigest
	output.Debug("render digest computed", "digest", manifestDigest)

	// Pre-apply gates 1-3 (cluster probes). Skipped entirely on dry-run — they
	// exist to protect writes, and a dry-run writes nothing (enhancement 0006).
	if !dryRun {
		fields, err := runClusterGates(ctx, req.K8sClient, req.Options.SkipControllerCeiling)
		if err != nil {
			// Not Printed: the gates return bare errors without logging, so
			// claiming otherwise makes a missing CRD exit silently.
			code := clusterCode(err, opmexit.ExitValidationError)
			return &opmexit.ExitError{Code: code, Err: err}
		}
		req.omitRequiredContracts = !fields.RequiredContracts
		req.omitPreviousIdentity = !fields.PreviousInstanceUUID
		req.omitTasks = !fields.Tasks
		req.omitRevisions = !fields.Revisions
	}

	// Ownership has to be resolved on dry-run too: with no record the resolver
	// below would see an absent CR and preview the CLI-executor path, promising
	// resource applies that a controller-owned instance would never receive.
	// --dry-run is server-side, so the client is connected and this read is safe.
	nothingChanged := !req.Options.AfterCallerWrites

	// A ModulePackage with the same identity already installs this instance.
	// A missing namespace holds no package.
	if !createNamespace {
		if err := refuseSecondOwner(ctx, req, nothingChanged); err != nil {
			return err
		}
	}

	if dryRun && instanceID != "" && !createNamespace {
		rec, err := inventory.GetRecord(ctx, req.K8sClient, name, namespace)
		if err != nil {
			return unreadableRecordError(name, namespace, err, nothingChanged)
		}
		if err := refuseRestore(&req, rec); err != nil {
			return err
		}
		if err := refuseLeftBehind(ctx, &req, rec); err != nil {
			return err
		}
		if inventory.ResolveOwnership(rec) == inventory.ModeControllerOwned {
			return previewThinEditor(ctx, req, rec)
		}
	}

	// Load the previous inventory from the CR. The read is read-only, so a
	// dry-run loads it too and can report what a real apply would prune.
	var prevRecord *inventory.Record
	if !createNamespace {
		prevRecord, err = LoadPreviousInventory(ctx, req.K8sClient, name, namespace, instanceID)
		if err != nil {
			return unreadableRecordError(name, namespace, err, nothingChanged)
		}
	}
	if err := refuseRestore(&req, prevRecord); err != nil {
		return err
	}
	if err := refuseLeftBehind(ctx, &req, prevRecord); err != nil {
		return err
	}

	warnMissingServiceAccounts(ctx, req.K8sClient, result.Resources, instanceLog)

	// Gate 4: ownership — the single branch point (enhancement 0006). A controller-owned
	// instance takes the thin-editor path and returns; everything below this
	// point is CLI-executor mode. A dry-run never takes this path: a
	// controller-owned instance was already previewed above.
	if !dryRun && inventory.ResolveOwnership(prevRecord) == inventory.ModeControllerOwned {
		return executeThinEditor(ctx, req, prevRecord)
	}

	if prevRecord != nil && prevRecord.Terminating {
		stopped := stoppedLine(nothingChanged)
		return &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: fmt.Errorf(
			"%s\n%s. Run the command again when the ModuleInstance is gone", beingDeleted(name, namespace), stopped)}
	}

	// Gate 5: status-RBAC pre-flight (CLI-executor mode, non-dry-run). Ensures
	// resources are never deployed without a recordable inventory.
	if !dryRun && instanceID != "" {
		if err := inventory.GateStatusRBAC(ctx, req.K8sClient, namespace); err != nil {
			// Not Printed — see RunClusterGates above.
			return &opmexit.ExitError{Code: clusterCode(err, opmexit.ExitPermissionDenied), Err: err}
		}
	}

	// The CLI does not register providers, so from here on the apply is of the
	// render without its registrations: what is sent, recorded, guarded and
	// waited for is one set, and a recorded registration is stale.
	resources, leftOut := withoutRegistrations(result.Resources)

	prevEntries := previousEntries(prevRecord)
	currentEntries := CurrentInventoryEntries(resources)
	staleSet := ComputeStaleInventorySet(prevEntries, currentEntries)

	if err := GuardEmptyRender(len(result.Resources), prevEntries, req.Options.Force, req.Options.NoPrune, instanceLog); err != nil {
		return err
	}
	if len(result.Resources) == 0 && len(prevEntries) == 0 {
		// Nothing to apply and nothing left that can refuse: the namespace
		// the flag asks for is still created.
		return ensureNamespace(ctx, req.K8sClient, namespace, createNamespace && !dryRun, instanceLog)
	}

	// Gate 6: the ownership guard over every rendered object, on a first
	// install and on every later apply (enhancement 0012). Objects in a namespace
	// this apply creates cannot exist yet. A dry run asks the same guard with
	// the same input, so it previews the refusal of the real run and exits
	// with its code; it only words the result differently.
	checkEntries := currentEntries
	if createNamespace {
		checkEntries = entriesOutside(currentEntries, namespace)
	}
	guardInput := inventory.GuardInput{
		Entries:      checkEntries,
		Previous:     prevEntries,
		InstanceUUID: instanceID,
		RefuseLetGo:  req.Options.RefuseLetGo,
	}
	var guard inventory.GuardResult
	if dryRun {
		guard, err = previewOwnershipGuard(ctx, req.K8sClient, guardInput, prevRecord == nil, instanceLog)
	} else {
		guard, err = RunOwnershipGuard(ctx, req.K8sClient, guardInput, prevRecord == nil, nothingChanged)
	}
	if err != nil {
		return err
	}
	if req.Options.WarnUnrecorded && prevRecord == nil && len(guard.Managed) == 0 && len(guard.Marked) > 0 {
		instanceLog.Info(takingBackLine(len(guard.Marked), dryRun))
	}
	if req.Options.WarnUnrecorded && prevRecord == nil && len(guard.Managed) > 0 {
		instanceLog.Warn(unrecordedResourcesWarning(len(guard.Managed), len(currentEntries), name, instanceID, dryRun))
	}

	// An object another instance adopted is not this instance's any more: it
	// is not applied and not recorded, and nothing deletes it (enhancement 0012).
	// The stale set above is computed from the full render, so the prune
	// never sees it either.
	applyResources := resources
	recordedRender := currentEntries
	if len(guard.LetGo) > 0 {
		for _, lg := range guard.LetGo {
			if dryRun {
				instanceLog.Warn(output.FormatResourceLine(lg.Entry.Kind, lg.Entry.Namespace, lg.Entry.Name, output.StatusWouldSkip), "reason", lg.Message)
				continue
			}
			instanceLog.Warn(lg.Message)
		}
		applyResources, recordedRender = withoutLetGo(resources, guard.LetGo)
	}
	// Nothing is left to apply: a closing line says so, since no summary
	// and no success line follows an apply of nothing.
	allLetGo := len(guard.LetGo) > 0 && len(applyResources) == 0

	// Gate 7: a registration of this instance that serves the platform. The
	// notice follows it, so that a refused apply never says that software is
	// installed.
	if err := checkServingRegistration(ctx, req, leftOut, prevEntries, instanceLog); err != nil {
		return err
	}
	if leftOut {
		instanceLog.Warn(providerNotRegisteredNotice)
	}

	// An app must not start on an empty disk while its data is on another.
	// This stands before every other question to the API server about the
	// objects, so that the refusal the user sees is the one that says how to
	// keep the data.
	if err := guardDisks(ctx, req, prevRecord, applyResources, newNamespacesOf(createNamespace, namespace), false, nothingChanged); err != nil {
		return err
	}

	// A finished one-time task that the cluster has cleaned up is not run
	// again while what would be applied is what the record shows as applied.
	applyResources, cleaned := WithoutFinishedTasks(ctx, req.K8sClient, applyResources, prevRecord, manifestDigest, instanceLog)

	// Ask the API server about every object before the first write, so that
	// a refusal does not leave the instance half applied.
	identities := identitiesOf(instanceID, recordedIdentity(prevRecord), previousIdentity(prevRecord))
	var replace, unchanged []*unstructured.Unstructured
	if !dryRun {
		if replace, unchanged, err = preflight(ctx, req, applyResources, newNamespacesOf(createNamespace, namespace), identities, prevRecord, nothingChanged); err != nil {
			return err
		}
		applyResources = withoutObjects(applyResources, unchanged)
		warnWrongMarks(kubernetes.WrongMarks(unchanged), cliKeeps, instanceLog)
		warnNotRemembered(&req, instanceLog)
		if req.needsCheck(prevRecord) {
			if err := req.check(ctx); err != nil {
				return err
			}
		}
		req.lookBefore(ctx, prevRecord)
	}

	marks := namespaceMarksOf(ctx, req, createNamespace)
	warnSuspended(marks, instanceLog)

	// From the first write on, SIGINT and SIGTERM stop the apply instead of
	// killing the process, so that what was applied is still recorded. A second
	// signal kills it.
	if !dryRun {
		sigCtx, stopSignals := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
		defer stopSignals()
		context.AfterFunc(sigCtx, stopSignals)
		ctx = sigCtx
	}

	// The first write of the apply: every check that can refuse has passed.
	if err := ensureNamespace(ctx, req.K8sClient, namespace, createNamespace && !dryRun, instanceLog); err != nil {
		return err
	}

	if dryRun {
		instanceLog.Info("dry run - no changes will be made")
	}
	if len(applyResources) > 0 {
		instanceLog.Info(fmt.Sprintf("applying %d resources", len(applyResources)))
	}

	// The CustomResourceDefinition establish wait inside the apply is charged
	// to a --timeout budget that starts with the apply; the --wait readiness
	// wait after it gets a fresh --timeout of its own.
	timeout := inventory.ResolveTimeout(req.Options.Timeout)
	budgetStart := now()

	// Tasks left alone count as applied for the record of applied tasks.
	req.applied = append(append([]*unstructured.Unstructured{}, unchanged...), cleaned...)

	var applyResult *kubernetes.ApplyResult
	if len(applyResources) > 0 {
		var err error
		applyResult, err = kubernetes.Apply(ctx, req.K8sClient, applyResources, name, kubernetes.ApplyOptions{
			DryRun:            dryRun,
			EstablishDeadline: budgetStart.Add(timeout),
			BudgetStart:       budgetStart,
			NewNamespaces:     newNamespaces,
			Before:            replaceBefore(req.K8sClient, replace, timeout, instanceLog),
		})
		if applyResult != nil {
			warnWrongMarks(applyResult.WrongMarks, cliKeeps, instanceLog)
			req.applied = append(req.applied, applyResult.Objects...)
		}
		// An apply that did not finish prunes nothing and records what it
		// applied, on top of what the record held.
		partial := partialApply{
			req: req, prevRecord: prevRecord, prevEntries: entriesWithout(prevEntries, guard.LetGo),
			result: applyResult, digest: manifestDigest, log: instanceLog,
		}
		switch {
		case !dryRun && ctx.Err() != nil:
			return partial.interrupted(ctx, len(applyResources), err)
		case err != nil:
			if applyResult != nil {
				logApplyErrors(applyResult, namespace, instanceLog)
				explainSelectors(ctx, req.K8sClient, applyResult, instanceLog)
			}
			instanceLog.Error("apply failed"+req.finish(), "error", err)
			if !dryRun && instanceID != "" {
				partial.record(ctx)
			}
			return &opmexit.ExitError{Code: cmdutil.ExitCodeFromK8sError(err), Err: err, Printed: true}
		}

		if dryRun {
			countUnchanged(applyResult, takeUnchangedTasks(applyResult, prevRecord, manifestDigest), instanceLog.Info)
			would, err := takeReplacements(ctx, req.K8sClient, applyResult, identities, instanceLog)
			if err != nil {
				return &opmexit.ExitError{Code: cmdutil.ExitCodeFromK8sError(err), Err: err}
			}
			logWouldReplace(would, instanceLog)
			warnWrongMarks(kubernetes.WrongMarks(would), cliKeeps, instanceLog)
			applyResult.Applied += len(would)
			applyResult.Replaced = len(would)
			previewTakeOver(ctx, req.K8sClient, applyResult, cliKeeps, instanceLog)
		}
		logApplyErrors(applyResult, namespace, instanceLog)
		explainSelectors(ctx, req.K8sClient, applyResult, instanceLog)
		countUnchanged(applyResult, unchanged, instanceLog.Info)

		if len(applyResult.Errors) > 0 && !dryRun {
			return partial.refused(ctx, len(applyResources))
		}
		if !dryRun {
			instanceLog.Info(FormatApplySummary(applyResult))
		}
	}
	if len(applyResources) == 0 && len(unchanged) > 0 {
		applyResult = &kubernetes.ApplyResult{}
		countUnchanged(applyResult, unchanged, instanceLog.Info)
	}
	if allLetGo && dryRun {
		instanceLog.Info("dry run complete: " + nothingAppliedLine(len(guard.LetGo), true))
	}

	// CRDs and Namespaces are never pruned (kubernetes.IsProtectedKind); they
	// are listed as left behind instead, in the preview and the real run. A
	// stale PersistentVolumeClaim is pruned only with --delete-data: kept, it
	// stays in the record, so a later apply with the flag finds it stale.
	removal := inventory.PlanRemoval(ctx, req.K8sClient, staleSet, req.Options.NoPrune, req.Options.DeleteData)
	prunable, protected, keptClaims := removal.Prunable, removal.Protected, removal.KeptClaims
	// Said on a dry run and a real run alike; the record below holds none.
	for _, e := range removal.Released {
		instanceLog.Info(fmt.Sprintf("%s %s/%s no longer has the label %s, so it is not this instance's; left in place",
			e.Kind, e.Namespace, e.Name, opmlabels.ModuleInstanceName))
	}
	// An interrupt after the last object stops here, before any delete: a plan
	// read with a canceled context is no plan.
	if !dryRun && canceled(ctx) {
		partial := partialApply{
			req: req, prevRecord: prevRecord, prevEntries: entriesWithout(prevEntries, guard.LetGo),
			result: applyResult, digest: manifestDigest, log: instanceLog,
		}
		return partial.interrupted(ctx, len(applyResources), nil)
	}

	// The preview asks the verdict of the real prune, with the identity the
	// record holds. A stale object it cannot read fails the dry run after
	// the rest of the preview, as it fails the real apply after the prune.
	var previewErr error
	wouldPrune := 0
	if instanceID != "" && !req.Options.NoPrune {
		warnProtected(ctx, req.K8sClient, marks, prunable, instanceLog, recordedIdentity(prevRecord), previousIdentity(prevRecord), instanceID)
	}
	if dryRun && instanceID != "" && !req.Options.NoPrune {
		wouldPrune, previewErr = previewPrune(ctx, req.K8sClient, namespace, prunable, protected, recordedIdentity(prevRecord), instanceLog, previousIdentity(prevRecord), instanceID)
		logMarked(ctx, req.K8sClient, removal.Marked, true, instanceLog)
		logKeptClaims(keptClaims, true, req.Restore == nil, instanceLog)
	}

	pruned := 0
	if !dryRun && instanceID != "" {
		// Entries prune failed to delete are still in the cluster: they stay
		// in the record, so the next apply finds them stale and retries.
		recordEntries := recordedRender
		var notPruned []k8sinventory.Entry
		pruneExit := opmexit.ExitGeneralError
		if !req.Options.NoPrune {
			if len(prunable) > 0 {
				// The controller may need what this render does not have.
				if err := inventory.CheckOwner(ctx, req.K8sClient, name, namespace, inventory.OwnerCLI); err != nil && !canceled(ctx) {
					partial := partialApply{
						req: req, prevRecord: prevRecord, prevEntries: entriesWithout(prevEntries, guard.LetGo),
						result: applyResult, digest: manifestDigest, log: instanceLog,
					}
					return partial.notPruned(ctx, err)
				}
				instanceLog.Info(fmt.Sprintf("pruning %d stale resource(s)", len(prunable)))
				var err error
				// Judged with the identity the record holds, the one that
				// applied the stale objects; the write below is what moves
				// the record to the render's identity.
				notPruned, pruned, pruneExit, err = pruneStale(ctx, req.K8sClient, namespace, prunable, recordedIdentity(prevRecord), instanceLog, previousIdentity(prevRecord), instanceID)
				if err != nil {
					partial := partialApply{
						req: req, prevRecord: prevRecord, prevEntries: entriesWithout(prevEntries, guard.LetGo),
						result: applyResult, digest: manifestDigest, log: instanceLog,
					}
					partial.record(ctx)
					return err
				}
				recordEntries = append(append([]k8sinventory.Entry{}, recordedRender...), notPruned...)
			}
			if len(protected) > 0 {
				instanceLog.Warn(fmt.Sprintf("leaving %d resource(s) behind", len(protected)))
				logLeftBehind(protected, instanceLog)
			}
			logMarked(ctx, req.K8sClient, removal.Marked, false, instanceLog)
			if len(keptClaims) > 0 {
				logKeptClaims(keptClaims, false, req.Restore == nil, instanceLog)
				recordEntries = append(append([]k8sinventory.Entry{}, recordEntries...), keptClaims...)
			}
		} else if skipped := inventory.OwnedStale(ctx, req.K8sClient, staleSet, recordedIdentity(prevRecord), previousIdentity(prevRecord), instanceID); len(skipped) > 0 {
			// What --no-prune skips and is still the instance's stays in the
			// record, so that a later apply prunes it and a delete removes it.
			logSkippedByNoPrune(skipped, instanceLog)
			recordEntries = append(append([]k8sinventory.Entry{}, recordedRender...), skipped...)
		}

		writeCtx, cancel := recordContext(ctx)
		defer cancel()
		overlap, err := writeRecord(writeCtx, req, prevRecord, recordEntries, manifestDigest, false, instanceLog)
		var moved *inventory.OwnerChangedError
		if errors.As(err, &moved) {
			err := leftBehind(moved, prevRecord, applyResult, pruned)
			instanceLog.Error(err.Error())
			return movedExit(err)
		}
		if err != nil {
			instanceLog.Error(req.notRecorded())
			return err
		}
		if overlap != overlapNone {
			err := overlapError(&req, overlap, name, namespace)
			instanceLog.Error(err.Error())
			return &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: err, Printed: true}
		}

		if len(notPruned) > 0 && canceled(ctx) {
			return interrupted(instanceLog, fmt.Sprintf(
				"everything was applied, %d stale resource(s) were not pruned and stay in the inventory; %s to finish", len(notPruned), req.again()))
		}
		if len(notPruned) > 0 {
			err := fmt.Errorf("%d stale resource(s) could not be pruned and stay in the inventory; fix the cause and %s to retry", len(notPruned), req.again())
			instanceLog.Error(err.Error())
			return &opmexit.ExitError{Code: pruneExit, Err: err, Printed: true}
		}
	}

	if allLetGo && !dryRun {
		instanceLog.Warn(nothingAppliedLine(len(guard.LetGo), false))
	}

	if applyResult != nil && len(applyResult.Errors) > 0 {
		// Only a dry run gets here: a real apply returned above.
		failure := fmt.Errorf("dry run failed: %d of %d resource(s) would be refused", len(applyResult.Errors), len(applyResources))
		instanceLog.Error(failure.Error())
		return &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: failure, Printed: true}
	}

	if previewErr != nil {
		return previewErr
	}

	// An interrupt that came after the last write is not lost: the command
	// says so and does not exit 0, so that nothing after it goes on.
	if !dryRun && canceled(ctx) {
		return interrupted(instanceLog, "everything was applied and recorded before it stopped"+req.finish())
	}

	switch {
	case dryRun && !allLetGo:
		instanceLog.Info(dryRunClosingLine(applyResult, wouldPrune))
	case !dryRun && req.Restore != nil:
		req.Restore.Done(outcomeOf(applyResult, pruned))
	case !dryRun && !allLetGo:
		output.Println(output.FormatCheckmark(closingLine(req, applyResult, pruned)))
	}

	if req.Options.Wait && !dryRun {
		if err := waitForHealthy(ctx, req, applyResources, timeout, instanceLog); err != nil {
			return err
		}
		if !allLetGo {
			rememberHealthy(ctx, &req, instanceLog)
		}
	}

	return nil
}

// previousIdentity is the identity the instance had before the recorded one,
// while objects may still carry it; empty otherwise.
func previousIdentity(rec *inventory.Record) string {
	if rec == nil {
		return ""
	}
	return rec.PreviousInstanceUUID
}

// unsettledIdentity is the earlier identity that objects of the record may
// still carry when it takes the identity current: the recorded one when it
// differs, else the one the record already holds as previous.
func unsettledIdentity(rec *inventory.Record, current string) string {
	for _, id := range []string{recordedIdentity(rec), previousIdentity(rec)} {
		if id != "" && id != current {
			return id
		}
	}
	return ""
}

// recordedIdentity is the instance identity the record holds; empty when
// there is no record or it stores none, which disables the UUID comparison of
// the delete verdict.
func recordedIdentity(rec *inventory.Record) string {
	if rec == nil {
		return ""
	}
	return rec.InstanceUUID
}

// pruneStale deletes the prunable stale resources the delete verdict allows
// for instanceUUID, the identity the instance's record holds, and reports
// each one it deleted and each one the verdict leaves behind on its own line.
// It returns the number it deleted and the entries it could not delete, each already reported on its own line with the delete
// error; the caller keeps them in the record and fails the command after the
// write with exitCode: 1, or, when a failed API discovery request stopped the
// prune, the code of that failure (4 denied, 3 unavailable). The error result
// is for a failure that names no entries, where the caller must stop before
// the write so that no entry is dropped unseen.
func pruneStale(ctx context.Context, client *kubernetes.Client, namespace string, prunable []k8sinventory.Entry, instanceUUID string, instanceLog *log.Logger, also ...string) (notPruned []k8sinventory.Entry, pruned, exitCode int, err error) {
	exitCode = opmexit.ExitGeneralError
	deleted, leftBehind, err := inventory.PruneStale(ctx, client, prunable, instanceUUID, also...)
	for _, e := range deleted {
		instanceLog.Info(output.FormatResourceLine(e.Kind, e.Namespace, e.Name, output.StatusPruned))
	}
	pruned = len(deleted)
	// Not the instance's any more: reported, left in the cluster, and out
	// of the record, since the caller records only what it returns here.
	namer := inventory.NewOwnerNamer(client, namespace)
	for i := range leftBehind {
		lb := &leftBehind[i]
		if lb.Skip == ownership.SkipMarkedKeep {
			logMarked(ctx, client, []k8sinventory.Entry{lb.Entry}, false, instanceLog)
			continue
		}
		instanceLog.Warn(output.FormatResourceLine(lb.Entry.Kind, lb.Entry.Namespace, lb.Entry.Name, output.StatusLeftBehind), "reason", namer.Name(ctx, lb.Reason))
	}
	if err == nil {
		return nil, pruned, exitCode, nil
	}
	var pruneErr *inventory.PruneError
	if !errors.As(err, &pruneErr) {
		instanceLog.Error("pruning stale resources failed", "error", err)
		return nil, pruned, exitCode, &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: err, Printed: true}
	}
	// After an interrupt each delete fails for that one reason, which the
	// caller says once.
	if canceled(ctx) {
		return pruneErr.Failed, pruned, exitCode, nil
	}
	for i, e := range pruneErr.Failed {
		instanceLog.Error(output.FormatResourceLine(e.Kind, e.Namespace, e.Name, statusPruneFailed), "error", pruneErr.Errs[i])
		if kubernetes.IsDiscoveryFailure(pruneErr.Errs[i]) {
			exitCode = cmdutil.ExitCodeFromK8sError(pruneErr.Errs[i])
		}
	}
	return pruneErr.Failed, pruned, exitCode, nil
}

// statusPruneFailed is the status of a stale resource whose delete failed.
const statusPruneFailed = "prune failed"

// previewPrune reports what a real apply would do with the stale set, without
// deleting anything. It reads each prunable entry and asks the delete verdict
// of the real prune for instanceUUID (inventory.PreviewPruneStaleResources):
// what the prune would delete is listed under "would prune", what the verdict
// leaves in place as "would keep" (not OPM's, or another instance's) or
// "would let go" (another instance is adopting it) with the library's reason,
// which names the owner, and as "kept" what is marked to stay; an entry that is already gone is not listed. Then
// the protected half (inventory.SplitProtected) as left behind.
//
// An entry the preview could not read is listed as "cannot check" with the
// error. The real prune fails on it, so the returned error carries the code
// the real apply would exit with (see pruneStale); it is already printed.
func previewPrune(ctx context.Context, client *kubernetes.Client, namespace string, prunable, protected []k8sinventory.Entry, instanceUUID string, instanceLog *log.Logger, also ...string) (int, error) {
	wouldPrune, leftBehind, err := inventory.PreviewPruneStaleResources(ctx, client, prunable, instanceUUID, also...)
	if len(wouldPrune) > 0 {
		instanceLog.Info(fmt.Sprintf("would prune %d stale resource(s)", len(wouldPrune)))
		for _, e := range wouldPrune {
			instanceLog.Info(output.FormatResourceLine(e.Kind, e.Namespace, e.Name, output.StatusWouldPrune))
		}
	}
	namer := inventory.NewOwnerNamer(client, namespace)
	for i := range leftBehind {
		lb := &leftBehind[i]
		if lb.Skip == ownership.SkipMarkedKeep {
			logMarked(ctx, client, []k8sinventory.Entry{lb.Entry}, true, instanceLog)
			continue
		}
		status := output.StatusWouldKeep
		if lb.Skip == ownership.SkipAdoptedElsewhere {
			status = output.StatusWouldLetGo
		}
		instanceLog.Warn(output.FormatResourceLine(lb.Entry.Kind, lb.Entry.Namespace, lb.Entry.Name, status), "reason", namer.Name(ctx, lb.Reason))
	}
	if len(protected) > 0 {
		instanceLog.Info(fmt.Sprintf("would leave %d resource(s) behind", len(protected)))
		logLeftBehind(protected, instanceLog)
	}
	if err == nil {
		return len(wouldPrune), nil
	}

	var pruneErr *inventory.PruneError
	if !errors.As(err, &pruneErr) {
		instanceLog.Error("checking stale resources failed", "error", err)
		return 0, &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: err, Printed: true}
	}
	exitCode := opmexit.ExitGeneralError
	for i, e := range pruneErr.Failed {
		instanceLog.Error(output.FormatResourceLine(e.Kind, e.Namespace, e.Name, output.StatusCannotCheck), "error", pruneErr.Errs[i])
		if kubernetes.IsDiscoveryFailure(pruneErr.Errs[i]) {
			exitCode = cmdutil.ExitCodeFromK8sError(pruneErr.Errs[i])
		}
	}
	failure := fmt.Errorf("dry run: %d stale resource(s) could not be checked, so a real apply could not prune them; fix the cause and run the dry run again", len(pruneErr.Failed))
	instanceLog.Error(failure.Error())
	return 0, &opmexit.ExitError{Code: exitCode, Err: failure, Printed: true}
}

// logKeptClaims reports the stale PersistentVolumeClaims prune keeps because
// --delete-data is not set: a count line that names the flag, then one line
// per claim with the status "kept". The claims are kept on purpose, so every
// line is informational and none is a warning. preview words the count line
// for a dry run, and hasFlag says that the command has the flag to name.
func logKeptClaims(claims []k8sinventory.Entry, preview, hasFlag bool, instanceLog *log.Logger) {
	if len(claims) == 0 {
		return
	}
	verb := "keeping"
	if preview {
		verb = "would keep"
	}
	line := fmt.Sprintf("%s %d stale PersistentVolumeClaim(s) and the data on them", verb, len(claims))
	if hasFlag {
		line += "; pass --delete-data to prune them"
	}
	instanceLog.Info(line)
	for _, e := range claims {
		instanceLog.Info(output.FormatResourceLine(e.Kind, e.Namespace, e.Name, output.StatusKept))
	}
}

// logMarked prints one line per stale entry that the keep annotation holds,
// with the status "kept". The user asked for it, so it is no warning. The entry
// leaves the record, which nothing else on screen says. A value of the
// annotation that is not allowed is reported with it.
func logMarked(ctx context.Context, client *kubernetes.Client, marked []k8sinventory.Entry, preview bool, instanceLog *log.Logger) {
	reason := kubernetes.MarkedReason + "; no longer tracked"
	if preview {
		reason = kubernetes.MarkedReason + "; would no longer be tracked"
	}
	for _, e := range marked {
		instanceLog.Info(output.FormatResourceLine(e.Kind, e.Namespace, e.Name, output.StatusKept), "reason", reason)
	}
	warnWrongMarks(inventory.WrongMarksOf(ctx, client, marked), cliKeeps, instanceLog)
}

// cliKeeps is what the CLI does with a marked object that it applies itself.
var cliKeeps = inventory.KeepSupport{Known: true, Knows: true}

// warnWrongMarks prints one warning per keep annotation whose value is not
// allowed; support says who deletes the objects.
func warnWrongMarks(wrong []kubernetes.WrongMark, support inventory.KeepSupport, instanceLog *log.Logger) {
	for _, m := range wrong {
		instanceLog.Warn(support.DescribeWrongMark(m))
	}
}

// logLeftBehind prints one left-behind line per protected stale entry.
func logLeftBehind(protected []k8sinventory.Entry, instanceLog *log.Logger) {
	for _, e := range protected {
		instanceLog.Warn(output.FormatResourceLine(e.Kind, e.Namespace, e.Name, output.StatusLeftBehind),
			"reason", kubernetes.ProtectedKindReason)
	}
}

// RunClusterGates runs the read-only pre-apply cluster gates in order: CRD
// presence, CRD field floor, controller-version ceiling. skipCeiling skips the
// last, for the controller's own install only (Options.SkipControllerCeiling).
func RunClusterGates(ctx context.Context, client *kubernetes.Client, skipCeiling bool) error {
	_, err := runClusterGates(ctx, client, skipCeiling)
	return err
}

// runClusterGates is RunClusterGates that also reports the
// fields of the ModuleInstance CRD, from the field floor's read.
func runClusterGates(ctx context.Context, client *kubernetes.Client, skipCeiling bool) (fields inventory.CRDFields, err error) {
	if err := inventory.GateCRDPresent(ctx, client); err != nil {
		return inventory.CRDFields{}, err
	}
	fields, err = inventory.ReadCRDFields(ctx, client)
	if err != nil {
		return inventory.CRDFields{}, err
	}
	if skipCeiling {
		output.Debug("controller-version ceiling skipped: the controller's own install checks its target instead")
		return fields, nil
	}
	return fields, inventory.GateControllerVersionCeiling(ctx, client, version.Version)
}

// namespaceToCreate reports whether --create-namespace has a namespace to
// create: createNS is set and the instance namespace is missing. It only
// reads. A dry run says here that the namespace would be created: the objects
// in it cannot be validated by the server.
func namespaceToCreate(ctx context.Context, k8sClient *kubernetes.Client, namespace string, createNS, dryRun bool, instanceLog *log.Logger) (bool, error) {
	if !createNS || namespace == "" {
		return false, nil
	}

	// The dry-run form of EnsureNamespace is the read: it creates nothing.
	missing, err := k8sClient.EnsureNamespace(ctx, namespace, true)
	if err != nil {
		instanceLog.Error("ensuring namespace", "error", err)
		return false, &opmexit.ExitError{Code: cmdutil.ExitCodeFromK8sError(err), Err: err, Printed: true}
	}
	if missing && dryRun {
		instanceLog.Info(fmt.Sprintf("namespace %q would be created", namespace))
	}
	return missing, nil
}

// ensureNamespace creates the instance namespace when create is set, which
// the caller derives from namespaceToCreate on a real run. The checks before
// it looked at nothing inside the namespace because it was missing, so a
// namespace that appeared since that read stops the apply: it may hold a
// record or resources that nothing checked.
func ensureNamespace(ctx context.Context, k8sClient *kubernetes.Client, namespace string, create bool, instanceLog *log.Logger) error {
	if !create {
		return nil
	}
	created, err := k8sClient.EnsureNamespace(ctx, namespace, false)
	if err != nil {
		instanceLog.Error("ensuring namespace", "error", err)
		return &opmexit.ExitError{Code: cmdutil.ExitCodeFromK8sError(err), Err: err, Printed: true}
	}
	if !created {
		return &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: fmt.Errorf(
			"namespace %q was created by someone else while apply was checking the cluster, and apply has not looked inside it\n"+
				"apply stopped before any change. Run the command again", namespace)}
	}
	instanceLog.Info(fmt.Sprintf("namespace %q created", namespace))
	return nil
}

// entriesOutside is the entries that are not in namespace, in order.
func entriesOutside(entries []k8sinventory.Entry, namespace string) []k8sinventory.Entry {
	out := make([]k8sinventory.Entry, 0, len(entries))
	for _, e := range entries {
		if e.Namespace != namespace {
			out = append(out, e)
		}
	}
	return out
}

// LoadPreviousInventory reads the ModuleInstance CR for an instance. It
// returns no record on a missing instance ID or when no CR exists, which is a
// first apply. The CR is the only inventory: an inventory Secret that an opm
// release before v1.0.0-alpha.2 wrote is never read.
//
// A CR read that fails with anything but NotFound is returned as the error:
// only a NotFound answer proves there is no record, and a caller that went on
// without one would run a first install over an existing instance.
func LoadPreviousInventory(ctx context.Context, k8sClient *kubernetes.Client, name, namespace, instanceID string) (*inventory.Record, error) {
	if instanceID == "" {
		return nil, nil
	}
	return inventory.GetRecord(ctx, k8sClient, name, namespace)
}

// unreadableRecordError is the refusal for a ModuleInstance read that failed
// with anything but NotFound. The exit code follows the cause: permission
// denied, connectivity, or general. nothingChanged adds that the apply
// stopped before any change: every call site is ahead of the apply's first
// write, the namespace create included, so it is false only when the caller
// wrote before the apply (Options.AfterCallerWrites).
func unreadableRecordError(name, namespace string, cause error, nothingChanged bool) error {
	stopped := stoppedLine(nothingChanged)
	return &opmexit.ExitError{
		Code: cmdutil.ExitCodeFromK8sError(cause),
		Err: fmt.Errorf("cannot read the ModuleInstance record %q in namespace %q: %w\n"+
			"%s: without the record it cannot tell a first install from an existing instance.\n"+
			"Check that you can read moduleinstances.%s in that namespace, then run the command again",
			name, namespace, cause, stopped, inventory.GroupOpmodel),
	}
}

// stoppedLine says that the apply stopped, and whether it had written.
func stoppedLine(nothingChanged bool) string {
	if nothingChanged {
		return "apply stopped before any change"
	}
	return "apply stopped"
}

// recordBackoff spaces the attempts to write a record that another command
// writes at the same moment.
var recordBackoff = wait.Backoff{Steps: 14, Duration: 10 * time.Millisecond, Factor: 1.5, Jitter: 1}

// overlap is what another opm command did to the record while an apply ran,
// as far as it makes the apply fail.
type overlap int

const (
	overlapNone overlap = iota
	// overlapMixed: another command recorded another render, an unfinished
	// apply, or deleted the record.
	overlapMixed
	// overlapDeleted: the record is being deleted.
	overlapDeleted
)

// notRecorded is the closing advice for a record write that failed.
func (req *Request) notRecorded() string {
	return "the applied resources are not recorded, so status and delete do not see them; fix the cause and " + req.again()
}

// beingDeleted says that a finalizer holds the deleted record.
func beingDeleted(name, namespace string) string {
	return fmt.Sprintf("instance %q in namespace %q is being deleted: its ModuleInstance waits for a finalizer", name, namespace)
}

// overlapError is the failure of an apply that applied everything and then
// found the overlap.
func overlapError(req *Request, o overlap, name, namespace string) error {
	if req.Restore != nil && o == overlapDeleted {
		return fmt.Errorf("%s\nThe applied resources lose their record with it. Apply the instance from its files when the ModuleInstance is gone", beingDeleted(name, namespace))
	}
	if req.Restore != nil {
		return fmt.Errorf("another opm command changed instance %q in namespace %q while this one ran, so the cluster can hold a mix of both\n"+
			"The resources of both are recorded. To go on with this version, %s", name, namespace, req.again())
	}
	if o == overlapDeleted {
		return fmt.Errorf("%s\nThe applied resources lose their record with it. Run apply again when the ModuleInstance is gone", beingDeleted(name, namespace))
	}
	return fmt.Errorf("another opm command changed instance %q in namespace %q while this apply ran, so the cluster can hold a mix of both\n"+
		"The resources of both are recorded. Run the apply you want to keep again, on its own", name, namespace)
}

// errStatusRaced marks a status write that failed because the record was
// written or deleted after this apply wrote the spec.
var errStatusRaced = errors.New("the record changed during the write")

// writeRecord writes the ModuleInstance CR spec, then its status subset on the
// status subresource. partial marks the record of an apply
// that did not finish: it claims no digest of a full apply, keeps the time of
// the last one and keeps the contracts of both renders. A record of an
// unfinished apply, or one that lists objects beyond the render, also keeps
// the earlier identity of the instance, so that prune and delete accept the
// objects that still carry it.
//
// The status write carries the resourceVersion the spec write returned, so it
// never replaces an inventory this apply has not seen. When another command
// wrote the inventory since prevRecord was read, the record becomes the union
// of both, so that no object is left out. If the other command recorded another
// render, the record is also one of an unfinished apply; the overlap says so.
//
// When the instance has another owner by now, nothing is written and the error
// is an *inventory.OwnerChangedError, which is not printed yet.
func writeRecord(ctx context.Context, req Request, prevRecord *inventory.Record, currentEntries []k8sinventory.Entry, manifestDigest string, partial bool, instanceLog *log.Logger) (overlap, error) {
	result := req.Result
	modulePath, moduleVersion := workflowrender.CanonicalModuleRef(result.Module)
	if req.omitRequiredContracts && len(result.RequiredContracts) > 0 {
		instanceLog.Warn("the ModuleInstance CRD has no status.requiredContracts, so the contracts this instance requires are not recorded " +
			"and it is not counted when a provider is upgraded or removed; run 'opm controller install --crds-only'")
	}

	var found overlap
	var written inventory.StatusInput
	err := retry.OnError(recordBackoff, func(err error) bool {
		return errors.Is(err, errStatusRaced) && ctx.Err() == nil
	}, func() error {
		current, err := inventory.ApplySpecRecord(ctx, req.K8sClient, inventory.SpecInput{
			Name:             result.Instance.Name,
			Namespace:        result.Instance.Namespace,
			Owner:            inventory.OwnerCLI,
			ModulePath:       modulePath,
			ModuleVersion:    moduleVersion,
			Values:           result.Values,
			SourceLocal:      result.SourceLocal,
			SkippedContracts: SkippedContracts(result),
			ExpiringJobs:     expiringJobs(result),
		})
		if errors.Is(err, inventory.ErrOwnerChanged) {
			return err
		}
		if err != nil {
			instanceLog.Warn("failed to write ModuleInstance spec", "error", err)
			return err
		}

		var in inventory.StatusInput
		in, found = statusOver(req, prevRecord, current, currentEntries, manifestDigest, partial)

		written = in
		err = inventory.ApplyStatus(ctx, req.K8sClient, in)
		switch {
		case err == nil:
			output.Debug("inventory written to ModuleInstance CR", "revision", in.Inventory.Revision)
			return nil
		case apierrors.IsConflict(err) || apierrors.IsNotFound(err):
			output.Debug("the ModuleInstance changed during the write, trying again", "error", err)
			return fmt.Errorf("%w: %w", errStatusRaced, err)
		}
		instanceLog.Warn("failed to write ModuleInstance status", "error", err)
		return err
	})
	if errors.Is(err, inventory.ErrOwnerChanged) {
		return overlapNone, err
	}
	if err != nil {
		if errors.Is(err, errStatusRaced) {
			instanceLog.Warn("failed to write ModuleInstance status", "error", err)
		}
		return overlapNone, &opmexit.ExitError{Code: cmdutil.ExitCodeFromK8sError(err), Err: err, Printed: true}
	}
	remember(ctx, &req, instanceLog)
	// Only now, when the record names both identities, may a kept object
	// change the one it carries.
	nameStuckIdentity(ctx, req, written, relabelAfterRecord(ctx, req, prevRecord, written.Inventory.Entries, instanceLog), instanceLog)
	return found, nil
}

// statusOver is the status document to write over current, the record as the
// cluster holds it, for an apply that read prevRecord at its start. It holds
// what current lists too when another command wrote the inventory in between.
func statusOver(req Request, prevRecord, current *inventory.Record, entries []k8sinventory.Entry, manifestDigest string, partial bool) (in inventory.StatusInput, found overlap) {
	if current.Terminating {
		found = overlapDeleted
	}
	if !current.ChangedSince(prevRecord) {
		in = recordStatus(req, prevRecord, entries, manifestDigest, partial)
		in.ResourceVersion = current.ResourceVersion
		return in, found
	}
	mixed := manifestDigest == "" || current.LastAppliedRenderDigest != manifestDigest
	if mixed && found == overlapNone {
		found = overlapMixed
	}
	union, _ := mergeEntries(current.Inventory.Entries, entries)
	in = recordStatus(req, current, union, manifestDigest, partial || mixed)
	if in.PreviousInstanceUUID == "" && !req.omitPreviousIdentity {
		// The other command's record may not name the identity that the
		// objects this apply kept still carry.
		in.PreviousInstanceUUID = unsettledIdentity(prevRecord, in.InstanceUUID)
	}
	in.ResourceVersion = current.ResourceVersion
	return in, found
}

// recordStatus is the status document of a record that follows prevRecord and
// lists entries; writeRecord says what partial changes.
func recordStatus(req Request, prevRecord *inventory.Record, entries []k8sinventory.Entry, manifestDigest string, partial bool) inventory.StatusInput {
	result := req.Result
	modulePath, moduleVersion := workflowrender.CanonicalModuleRef(result.Module)
	sent, _ := withoutRegistrations(result.Resources)

	in := inventory.StatusInput{
		Name:      result.Instance.Name,
		Namespace: result.Instance.Namespace,
		Inventory: inventory.Inventory{
			Revision: nextRevision(prevRecord),
			Digest:   k8sinventory.Digest(entries),
			Count:    len(entries),
			Entries:  entries,
		},
		InstanceUUID:            inventory.ExtractInstanceUUID(sent),
		LastAppliedRenderDigest: manifestDigest,
		LastAppliedSourceDigest: inventory.SourceDigest(modulePath, moduleVersion),
		LastAppliedConfigDigest: inventory.ValuesDigest(result.Values),
		LastAppliedAt:           time.Now().UTC().Format(time.RFC3339),
	}
	if in.InstanceUUID == "" {
		in.InstanceUUID = result.Instance.UUID
	}
	if !req.omitRequiredContracts {
		in.RequiredContracts = append([]string{}, result.RequiredContracts...)
	}

	if partial {
		in.LastAppliedRenderDigest = ""
		in.LastAppliedSourceDigest = ""
		in.LastAppliedConfigDigest = ""
		in.ClearDigests = true
		in.LastAppliedAt = ""
		if prevRecord != nil {
			in.LastAppliedAt = prevRecord.LastAppliedAt
			if in.RequiredContracts != nil {
				in.RequiredContracts = unionStrings(prevRecord.RequiredContracts, in.RequiredContracts)
			}
		}
	}

	if !req.omitTasks {
		in.Tasks = appliedTasks(prevRecord, req.applied, entries)
	}

	if partial || beyondRender(entries, sent) {
		switch other := unsettledIdentity(prevRecord, in.InstanceUUID); {
		case other == "":
		case req.omitPreviousIdentity:
			// The CRD has no status.previousInstanceUUID: the record keeps
			// the earlier identity alone.
			in.InstanceUUID = other
		default:
			in.PreviousInstanceUUID = other
		}
	}
	return in
}

// beyondRender reports whether entries lists an object the render does not.
func beyondRender(entries []k8sinventory.Entry, rendered []*unstructured.Unstructured) bool {
	return len(k8sinventory.StaleSet(entries, CurrentInventoryEntries(rendered))) > 0
}

// SkippedContracts is the render's skipped demands as the
// "<component>=<fqn>" pairs the skipped-contracts annotation records, in
// build order; nil when the render skipped nothing.
func SkippedContracts(result *workflowrender.Result) []string {
	if len(result.Skipped) == 0 {
		return nil
	}
	pairs := make([]string, 0, len(result.Skipped))
	for _, s := range result.Skipped {
		pairs = append(pairs, s.Component+"="+s.FQN)
	}
	return pairs
}

func nextRevision(prevRecord *inventory.Record) int {
	prev := 0
	if prevRecord != nil {
		prev = prevRecord.Inventory.Revision
	}
	if prev < 0 {
		prev = 0
	}
	return prev + 1
}

func previousEntries(prevRecord *inventory.Record) []k8sinventory.Entry {
	if prevRecord == nil {
		return nil
	}
	return prevRecord.Inventory.Entries
}

func CurrentInventoryEntries(resources []*unstructured.Unstructured) []k8sinventory.Entry {
	entries := make([]k8sinventory.Entry, 0, len(resources))
	for _, r := range resources {
		entries = append(entries, k8sinventory.NewEntry(r))
	}
	return entries
}

// ComputeStaleInventorySet is the library's component-blind stale set: every
// previous entry that no current entry is the same object as. A component
// rename or an API version change leaves nothing stale (enhancement 0012).
func ComputeStaleInventorySet(prevEntries, currentEntries []k8sinventory.Entry) []k8sinventory.Entry {
	return k8sinventory.StaleSet(prevEntries, currentEntries)
}

func GuardEmptyRender(resourceCount int, prevEntries []k8sinventory.Entry, force, noPrune bool, instanceLog *log.Logger) error {
	if resourceCount != 0 {
		return nil
	}
	if len(prevEntries) > 0 && !force {
		way := "use --force to prune them all"
		if noPrune {
			way = "use --force with --no-prune to proceed and keep them in the cluster"
		}
		return fmt.Errorf("render produced 0 resources but previous inventory has %d entries: %s", len(prevEntries), way)
	}
	if len(prevEntries) == 0 {
		instanceLog.Info("no resources to apply")
	}
	return nil
}

// RunOwnershipGuard runs the ownership guard of a real apply
// (inventory.Guard) and words its refusal. A refused object exits 1 and the
// error names every refused object with the library's message. An object the
// guard could not read carries the API error, so the exit code follows it.
// firstApply adds, when an object carries another instance's identity, what
// to do if the objects are the instance's own under an earlier identity: the
// library cannot know that. nothingChanged makes a refusal say that the apply
// stopped before any change.
func RunOwnershipGuard(ctx context.Context, k8sClient *kubernetes.Client, in inventory.GuardInput, firstApply, nothingChanged bool) (inventory.GuardResult, error) {
	guard, err := inventory.Guard(ctx, k8sClient, in)
	nameOwners(ctx, k8sClient, in, &guard, err)
	if err == nil {
		return guard, nil
	}
	stopped := ""
	if nothingChanged {
		stopped = "\napply stopped before any change"
	}
	var refusal *inventory.GuardRefusalError
	if !errors.As(err, &refusal) {
		return inventory.GuardResult{}, &opmexit.ExitError{
			Code: cmdutil.ExitCodeFromK8sError(err),
			Err:  fmt.Errorf("pre-apply existence check failed: %w%s", err, stopped),
		}
	}
	hint := ""
	if firstApply && refusal.Has(ownership.RefuseOtherInstance) {
		hint = "\n" + earlierIdentityHint
	}
	return inventory.GuardResult{}, &opmexit.ExitError{
		Code: opmexit.ExitGeneralError,
		Err:  fmt.Errorf("apply refused: %w%s%s", refusal, hint, stopped),
	}
}

// earlierIdentityHint is the line a first apply adds to a refusal of objects
// that carry another instance's identity.
const earlierIdentityHint = "If these are this instance's own objects under an earlier identity (its module path, name or namespace changed, " +
	"its ModuleInstance record was deleted, or opm v1.0.0-alpha.1 or older recorded it in a Secret), " +
	"annotate each object as shown above; nothing has to be removed first"

// dryRunChangedNothing closes every error of a dry run that stops at the
// ownership guard.
const dryRunChangedNothing = "the dry run changed nothing"

// previewOwnershipGuard runs the ownership guard of a dry run. It is the
// guard of the real run (inventory.Guard) with the same input, so the two
// cannot judge differently; it writes nothing. Each object the real run
// would refuse is reported on its own line with the library's message, which
// names the owner and the annotation that lifts the refusal, and the dry run
// then fails with the code of the real refusal (1), so that a caller can gate
// on it. An object the guard could not read fails the dry run with the real
// run's error and code. firstApply adds the earlier-identity hint, as in
// RunOwnershipGuard.
func previewOwnershipGuard(ctx context.Context, k8sClient *kubernetes.Client, in inventory.GuardInput, firstApply bool, instanceLog *log.Logger) (inventory.GuardResult, error) {
	guard, err := inventory.Guard(ctx, k8sClient, in)
	nameOwners(ctx, k8sClient, in, &guard, err)
	if err == nil {
		return guard, nil
	}
	var refusal *inventory.GuardRefusalError
	if !errors.As(err, &refusal) {
		return inventory.GuardResult{}, &opmexit.ExitError{
			Code: cmdutil.ExitCodeFromK8sError(err),
			Err:  fmt.Errorf("dry run: pre-apply existence check failed: %w\n%s", err, dryRunChangedNothing),
		}
	}
	for i := range refusal.Refused {
		r := &refusal.Refused[i]
		instanceLog.Error(output.FormatResourceLine(r.Entry.Kind, r.Entry.Namespace, r.Entry.Name, output.StatusWouldRefuse), "reason", r.Message)
	}
	hint := ""
	if firstApply && refusal.Has(ownership.RefuseOtherInstance) {
		hint = "\n" + earlierIdentityHint
	}
	// The objects are listed above, so the error only counts them. The
	// refusal stays in the chain for a caller that asks for it.
	return inventory.GuardResult{}, &opmexit.ExitError{
		Code: opmexit.ExitGeneralError,
		Err:  &previewedRefusalError{refusal: refusal, hint: hint},
	}
}

// previewedRefusalError is a dry run's report of a refusal it previewed.
type previewedRefusalError struct {
	refusal *inventory.GuardRefusalError
	hint    string
}

func (e *previewedRefusalError) Error() string {
	return fmt.Sprintf("dry run: a real apply would be refused: %d object(s) cannot be applied by this instance (listed above)%s\n%s",
		len(e.refusal.Refused), e.hint, dryRunChangedNothing)
}

func (e *previewedRefusalError) Unwrap() error { return e.refusal }

// nothingAppliedLine is the closing line of an apply that let go of every
// rendered object, so that it applied nothing; preview words it for a dry
// run.
func nothingAppliedLine(letGo int, preview bool) string {
	verb := "nothing applied"
	if preview {
		verb = "nothing would be applied"
	}
	return fmt.Sprintf("%s: all %d rendered resource(s) are adopted by another instance", verb, letGo)
}

// withoutLetGo is the rendered resources and their inventory entries without
// the objects the guard let go, in render order.
func withoutLetGo(resources []*unstructured.Unstructured, letGo []inventory.LetGo) ([]*unstructured.Unstructured, []k8sinventory.Entry) {
	kept := make([]*unstructured.Unstructured, 0, len(resources))
	entries := make([]k8sinventory.Entry, 0, len(resources))
	for _, r := range resources {
		entry := k8sinventory.NewEntry(r)
		gone := false
		for _, lg := range letGo {
			if k8sinventory.SameObject(lg.Entry, entry) {
				gone = true
				break
			}
		}
		if !gone {
			kept = append(kept, r)
			entries = append(entries, entry)
		}
	}
	return kept, entries
}

// lastMigratingRelease is the last opm release that moved an inventory kept
// in a Secret into the ModuleInstance record.
const lastMigratingRelease = "v1.0.0-beta.10"

// takingBackLine is said by a first install that found no objects of OPM but
// marked ones: an earlier delete kept them on purpose.
func takingBackLine(marked int, dryRun bool) string {
	verb := "taking back"
	if dryRun {
		verb = "a real apply would take back"
	}
	return fmt.Sprintf("%s %d object(s) that %s kept", verb, marked, opmlabels.AnnotationKeep)
}

// unrecordedResourcesWarning is the warning of a first install that found
// existing of its rendered resources already in the cluster under OPM
// management. No record lists them, so the apply cannot know what else an
// earlier apply created.
//
// The two runs give different advice. A dry run has written nothing, so the
// instance can still be applied with the release that migrates. A real run
// writes the record next, and that release then deletes the Secret without
// reading it: the Secret is the only list of the old inventory, so the text
// says to keep it and names it.
func unrecordedResourcesWarning(existing, rendered int, instanceName, instanceID string, dryRun bool) string {
	head := fmt.Sprintf("%d of %d rendered resource(s) already exist and are managed by OPM, but the instance has no ModuleInstance record. ", existing, rendered)
	if dryRun {
		return head + fmt.Sprintf("A real apply would update them in place and record them; it would prune nothing, so a resource an earlier apply created and this render no longer produces would stay in the cluster untracked. "+
			"If opm v1.0.0-alpha.1 or older last applied this instance, its inventory is in a Secret this release does not read: apply the instance once with opm %s before you apply it with this release",
			lastMigratingRelease)
	}
	return head + fmt.Sprintf("This apply updates them in place and records them; it prunes nothing, so a resource an earlier apply created and this render no longer produces stays in the cluster untracked. "+
		"If opm v1.0.0-alpha.1 or older last applied this instance, the Secret %q in this namespace still lists what it owned: keep it, do not apply this instance with an older opm, and remove the leftovers as the opm docs page \"Legacy inventory Secret\" says",
		"opm."+instanceName+"."+instanceID)
}

// FormatDryRunSummary is the closing line of a dry run: how many resources
// would be applied and, when any were skipped, how many and why.
func FormatDryRunSummary(r *kubernetes.ApplyResult) string {
	summary := fmt.Sprintf("dry run complete: %d resources would be applied", r.Applied)
	if r.Replaced > 0 {
		summary += fmt.Sprintf(", %d of them as a replaced task", r.Replaced)
	}
	if r.Skipped > 0 {
		summary += fmt.Sprintf(", %d skipped (their CustomResourceDefinition or Namespace is created by this apply)", r.Skipped)
	}
	return summary
}

func FormatApplySummary(r *kubernetes.ApplyResult) string {
	var parts []string
	if r.Created > 0 {
		parts = append(parts, fmt.Sprintf("%d created", r.Created))
	}
	if r.Configured > 0 {
		parts = append(parts, fmt.Sprintf("%d configured", r.Configured))
	}
	if r.Unchanged > 0 {
		parts = append(parts, fmt.Sprintf("%d unchanged", r.Unchanged))
	}
	summary := fmt.Sprintf("applied %d resources successfully", r.Applied)
	if len(parts) > 0 {
		summary += fmt.Sprintf(" (%s)", strings.Join(parts, ", "))
	}
	return summary
}

// clusterCode is the exit code of a check that asks the cluster: 3 when it
// gave no answer, 4 when it refused the caller, else verdict, the code of the
// check's own "no".
func clusterCode(err error, verdict int) int {
	switch code := cmdutil.ExitCodeFromK8sError(err); code {
	case opmexit.ExitConnectivityError, opmexit.ExitPermissionDenied:
		return code
	}
	return verdict
}

// nameOwners names the instances that the guard's messages give by UUID.
func nameOwners(ctx context.Context, client *kubernetes.Client, in inventory.GuardInput, guard *inventory.GuardResult, err error) {
	namespace := ""
	for _, e := range in.Entries {
		if e.Namespace != "" {
			namespace = e.Namespace
			break
		}
	}
	inventory.NewOwnerNamer(client, namespace).Guard(ctx, guard, err)
}
