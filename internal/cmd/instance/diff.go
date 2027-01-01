package instance

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	opmexit "github.com/open-platform-model/cli/internal/exit"

	"github.com/charmbracelet/log"
	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"
	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/spf13/cobra"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/cli/internal/cmdutil"
	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
	"github.com/open-platform-model/cli/internal/platform"
	workflowapply "github.com/open-platform-model/cli/internal/workflow/apply"
	"github.com/open-platform-model/cli/internal/workflow/query"
	"github.com/open-platform-model/cli/internal/workflow/render"
)

// NewInstanceDiffCmd creates the instance diff command.
func NewInstanceDiffCmd(cfg *config.GlobalConfig) *cobra.Command {
	var rff cmdutil.InstanceFileFlags
	var kf cmdutil.K8sFlags
	var namespace string
	var flags removalFlags

	c := &cobra.Command{
		Use:   "diff <instance.cue>",
		Short: "Show differences between instance file and cluster",
		Long: `Show differences between an instance file and live cluster state.

On a controller-owned instance the diff shows what the controller will apply:
the module and its values. Fields that only the files set beside the values are
listed below the differences, because the controller will not apply them.

When apply would be refused because an app would start on another disk than the
one that holds its data, diff prints the differences, then the same refusal, and
exits with code 2.

A resource that exists is compared with what a server-side dry run of the apply
would store, so added and removed fields show and server defaults do not. The
values of a Secret are never printed. Without the right to patch a resource the
diff warns and compares only the fields the render holds.

A resource the instance tracks and the render no longer holds is listed as
orphaned, with what the next apply does with it: remove it, keep it (an
object with the annotation opmodel.dev/keep=true, a PersistentVolumeClaim
without --delete-data, or anything with --no-prune) or leave it behind.

Arguments:
  instance.cue    Path to the instance .cue file (required)

Examples:
  # Diff an instance file against the cluster
  opm instance diff ./jellyfin_instance.cue`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return runInstanceDiff(args[0], cfg, &rff, &kf, namespace, flags)
		},
	}

	rff.AddTo(c)
	kf.AddTo(c)
	c.Flags().StringVarP(&namespace, "namespace", "n", "", renderNamespaceFlagHelp)
	c.Flags().BoolVar(&flags.NoPrune, "no-prune", false, "Show what an apply with --no-prune removes: nothing")
	c.Flags().BoolVar(&flags.DeleteData, "delete-data", false, "Show what an apply with --delete-data removes: stale PersistentVolumeClaims and their data, kept by default")
	c.MarkFlagsMutuallyExclusive("no-prune", "delete-data")

	return c
}

// removalFlags are the apply flags that change what an apply removes.
type removalFlags struct {
	NoPrune    bool
	DeleteData bool
	// RenderDigest is the digest of the whole render, not a flag.
	RenderDigest string
	// Dropped names what the controller will not apply, not a flag.
	Dropped string
}

// runInstanceDiff executes the instance diff command.
func runInstanceDiff(instanceFile string, cfg *config.GlobalConfig, rff *cmdutil.InstanceFileFlags, kf *cmdutil.K8sFlags, namespaceFlag string, flags removalFlags) error {
	ctx := context.Background()

	// The input is checked before the cluster is asked for anything.
	if err := cmdutil.RequirePath("instance path", instanceFile); err != nil {
		return err
	}

	k8sConfig, err := config.ResolveKubernetes(config.ResolveKubernetesOptions{
		Config:         cfg,
		KubeconfigFlag: kf.Kubeconfig,
		ContextFlag:    kf.Context,
		NamespaceFlag:  namespaceFlag,
	})
	if err != nil {
		return &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: fmt.Errorf("resolving kubernetes config: %w", err)}
	}

	// Cluster client before render: diff follows apply's platform-source
	// precedence so the diff reflects what apply would do (enhancement 0006).
	k8sClient, err := cmdutil.NewK8sClient(k8sConfig, cfg.Log.Kubernetes.APIWarnings)
	if err != nil {
		return err
	}

	result, err := render.FromInstanceFile(ctx, render.InstanceFileOpts{
		InstanceFilePath: instanceFile,
		ValuesFiles:      rff.Values,
		PlatformFlag:     rff.Platform,
		ClusterPlatform:  platform.ClusterPlatformGetterFor(k8sClient.Dynamic),
		SkipUnprovided:   rff.SkipUnprovided,
		K8sConfig:        k8sConfig,
		Config:           cfg,
		RuntimeName:      diffRuntimeName(k8sClient),
	})
	if err != nil {
		return err
	}

	instanceLog := output.InstanceLogger(result.Instance.Name)

	if result.HasWarnings() {
		for _, w := range result.Warnings {
			instanceLog.Warn(w)
		}
	}

	// The controller applies what module and values give. What else the files
	// set is listed apart.
	var dropped string
	if !result.SourceLocal && controllerOwned(ctx, k8sClient, result.Instance.Name, result.Instance.Namespace) {
		withoutFiles := func(ctx context.Context) (*render.Result, error) {
			return render.WithoutFiles(ctx, result, render.RecordOpts{K8sConfig: k8sConfig, Config: cfg})
		}
		var drops workflowapply.Dropped
		if result, drops, err = workflowapply.ControllerBuild(ctx, result, withoutFiles); err != nil {
			return err
		}
		if warning := drops.Warning("the diff shows the files, and the controller may not apply all of it"); warning != "" {
			instanceLog.Warn(warning)
		}
		dropped = drops.Text
	}

	// A finished task the cluster cleaned up is not created again.
	resources := result.Resources
	if rec, err := inventory.GetRecord(ctx, k8sClient, result.Instance.Name, result.Instance.Namespace); err == nil {
		resources, _ = workflowapply.WithoutFinishedTasks(ctx, k8sClient, resources, rec, result.RenderDigest, instanceLog)
	}

	flags.RenderDigest, flags.Dropped = result.RenderDigest, dropped
	return executeInstanceDiff(ctx, k8sClient, resources, result.Instance.Name, result.Instance.Namespace, result.Instance.UUID, instanceLog, flags)
}

// diffRuntimeName returns the runtime-name chooser of the diff's render: it
// reads the instance's ModuleInstance and picks the runtime name of its owner.
func diffRuntimeName(k8sClient *kubernetes.Client) func(ctx context.Context, name, namespace string) (string, error) {
	return func(ctx context.Context, name, namespace string) (string, error) {
		rec, err := inventory.GetRecord(ctx, k8sClient, name, namespace)
		if err != nil && cmdutil.ExitCodeFromK8sError(err) == opmexit.ExitConnectivityError {
			return "", &opmexit.ExitError{Code: opmexit.ExitConnectivityError, Err: fmt.Errorf("reading the instance from the cluster: %w", err)}
		}
		if err != nil {
			output.Warn("could not read the owner of the instance; the managed-by label in the diff may be wrong (to fix it, allow get on moduleinstances in the namespace)",
				"moduleInstance", "ModuleInstance/"+name, "namespace", namespace, "error", err)
			return opmlabels.ManagedByCLI, nil
		}
		if inventory.ResolveOwnership(rec) == inventory.ModeControllerOwned {
			return opmlabels.ManagedByController, nil
		}
		return opmlabels.ManagedByCLI, nil
	}
}

// executeInstanceDiff compares the rendered resources with the cluster, prints
// the differences and reports every rendered resource it could not read or
// compare. Any such failure makes the diff incomplete, so the command then
// never prints "No differences found" and exits non-zero. An empty instanceID
// skips orphan detection.
func executeInstanceDiff(ctx context.Context, k8sClient *kubernetes.Client, resources []*unstructured.Unstructured, name, namespace, instanceID string, instanceLog *log.Logger, flags ...removalFlags) error {
	var removal removalFlags
	if len(flags) > 0 {
		removal = flags[0]
	}
	rendersNothing := len(resources) == 0
	var rec *inventory.Record
	var diffOpts kubernetes.DiffOptions
	if instanceID != "" {
		rec, diffOpts.InventoryLive = discoverOrphanCandidates(ctx, k8sClient, name, namespace, instanceLog)
	}
	byController := controllerOwned(ctx, k8sClient, name, namespace)
	diffOpts.FieldManager = applyManager(byController)
	if byController && kubernetes.SetsKeep(resources) {
		support := inventory.ControllerKnowsKeep(ctx, k8sClient)
		diffOpts.TakesOffMarks = support.Known && !support.Knows
	}
	if !byController {
		resources, diffOpts.InventoryLive = withoutRegistrations(resources, diffOpts.InventoryLive)
	}
	// An orphan is what apply calls stale: the object, whatever its API
	// version, is not in the render.
	var stale []k8sinventory.Entry
	if rec != nil {
		stale = workflowapply.ComputeStaleInventorySet(rec.Inventory.Entries, workflowapply.CurrentInventoryEntries(resources))
		diffOpts.InventoryLive = onlyStale(diffOpts.InventoryLive, stale)
	}
	if rendersNothing && len(diffOpts.InventoryLive) == 0 {
		instanceLog.Info("no resources to diff")
		printDropped(removal.Dropped)
		return nil
	}

	diffResult, err := kubernetes.Diff(ctx, k8sClient, resources, name, kubernetes.NewComparer(), diffOpts)
	if err != nil {
		instanceLog.Error("diff failed", "error", err)
		return &opmexit.ExitError{Code: cmdutil.ExitCodeFromK8sError(err), Err: err, Printed: true}
	}

	var fates map[string]string
	switch {
	case diffResult.Orphaned == 0:
	case byController:
		rec.JudgePrune(ctx, k8sClient, inventory.ReadNamespaceMarks(ctx, k8sClient, rec.Namespace))
		fates = controllerFates(rec, stale, diffOpts.InventoryLive)
		nameMarks(ctx, k8sClient, rec, diffOpts.InventoryLive, fates)
	default:
		fates = applyFates(ctx, k8sClient, rec, stale, removal)
		if rendersNothing {
			instanceLog.Warn("the module renders no resources: apply refuses to run without --force")
		}
	}

	orphans := kubernetes.WrongMarks(markedOf(rec, diffOpts.InventoryLive))
	warnWrongMarks(ctx, k8sClient, rec, slices.Concat(diffResult.WrongMarks, orphans), instanceLog)

	dropUnchangedTasks(diffResult, rec, removal.RenderDigest)
	// The refusal of the apply for a disk is the refusal of the diff.
	diskErr := kubernetes.CheckDisks(ctx, k8sClient, resources, kubernetes.DiskCheck{
		Instance: name, SameRender: rec.LastApplied(removal.RenderDigest), AllowUnreadable: true,
	})
	notes := refusalNotes(ctx, k8sClient, diffResult, identitiesOfRecord(instanceID, rec), byController, diskErr != nil)
	warnPartial(diffResult, instanceLog)

	return reportDiff(diffResult, fates, notes, removal.Dropped, diskErr, instanceLog)
}

// reportDiff prints the differences, then every resource that could not be
// read or compared, and returns the command's error: an incomplete diff, else
// what the disk check said.
func reportDiff(diffResult *kubernetes.DiffResult, fates, notes map[string]string, dropped string, diskErr error, instanceLog *log.Logger) error {
	switch {
	case !diffResult.IsEmpty():
		printDifferences(diffResult, fates, notes)
	case len(diffResult.Errors) == 0 && diskErr == nil:
		if dropped == "" {
			output.Println("No differences found")
		} else {
			output.Println("No other differences found")
		}
	}
	printDropped(dropped)
	if len(diffResult.Errors) == 0 {
		return diskFailure(diskErr)
	}
	if diskErr != nil {
		instanceLog.Error(diskErr.Error())
	}

	failures := make([]error, 0, len(diffResult.Errors))
	for _, e := range diffResult.Errors {
		instanceLog.Error("could not diff resource", "kind", e.Kind, "namespace", e.Namespace, "name", e.Name, "error", e.Err)
		failures = append(failures, e)
	}
	incomplete := fmt.Errorf("diff is incomplete: %d resource(s) could not be read or compared", len(failures))
	instanceLog.Error(incomplete.Error())
	output.Details("Fix the cause (for example missing RBAC) and run the diff again.")
	return &opmexit.ExitError{Code: failureExitCode(failures), Err: incomplete, Printed: true}
}

// printDropped prints what the controller will not apply.
func printDropped(dropped string) {
	if dropped != "" {
		output.Println(strings.ToUpper(dropped[:1]) + dropped[1:])
	}
}

// diskFailure is the exit of a diff whose disk check refused or failed: the
// code of the refusal of apply, or that of the failed read.
func diskFailure(err error) error {
	var refusal *kubernetes.DiskRefusalError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &refusal):
		return &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: err}
	default:
		return &opmexit.ExitError{Code: cmdutil.ExitCodeFromK8sError(err), Err: err}
	}
}

// controllerOwned reports whether the controller applies the instance. No
// record and an unreadable one read as the CLI's, as they do for the runtime
// name of the render (diffRuntimeName, which warns about the failed read).
func controllerOwned(ctx context.Context, k8sClient *kubernetes.Client, name, namespace string) bool {
	rec, err := inventory.GetRecord(ctx, k8sClient, name, namespace)
	return err == nil && inventory.ResolveOwnership(rec) == inventory.ModeControllerOwned
}

// withoutRegistrations leaves out of the diff of a CLI-owned instance what its
// apply leaves out: every rendered TransformerRegistration, and a recorded one
// that serves, which the next apply refuses to touch. A recorded one that does
// not serve stays, because that apply prunes it.
func withoutRegistrations(rendered, live []*unstructured.Unstructured) (keptRendered, keptLive []*unstructured.Unstructured) {
	isRegistration := func(obj *unstructured.Unstructured) bool {
		gvk := obj.GroupVersionKind()
		return inventory.IsRegistration(gvk.Group, gvk.Kind)
	}
	keptRendered = slices.DeleteFunc(slices.Clone(rendered), isRegistration)
	keptLive = slices.DeleteFunc(slices.Clone(live), func(obj *unstructured.Unstructured) bool {
		return isRegistration(obj) && inventory.RegistrationServes(obj)
	})
	return keptRendered, keptLive
}

// failureExitCode is the exit code of an incomplete diff: the code the
// failures share (4 for a denied call, 3 for a server timeout or an unavailable
// server, 1 otherwise), or 1 when their codes differ.
func failureExitCode(failures []error) int {
	code := cmdutil.ExitCodeFromK8sError(failures[0])
	for _, f := range failures[1:] {
		if cmdutil.ExitCodeFromK8sError(f) != code {
			return opmexit.ExitGeneralError
		}
	}
	return code
}

// printDifferences prints the summary line and one block per changed resource.
func printDifferences(diffResult *kubernetes.DiffResult, fates, notes map[string]string) {
	output.Println(diffResult.SummaryLine())
	output.Println("")

	for i := range diffResult.Resources {
		rd := &diffResult.Resources[i]
		switch rd.State {
		case kubernetes.ResourceModified:
			if rd.Namespace != "" {
				output.Println(fmt.Sprintf("--- %s/%s (%s) [modified]", rd.Kind, rd.Name, rd.Namespace))
			} else {
				output.Println(fmt.Sprintf("--- %s/%s [modified]", rd.Kind, rd.Name))
			}
			for _, note := range rd.Notes {
				output.Println("the apply " + note)
			}
			if note := notes[fateKey(rd.Kind, rd.Namespace, rd.Name)]; note != "" {
				output.Println(note)
			}
			output.Println(rd.Diff)
		case kubernetes.ResourceAdded:
			if rd.Namespace != "" {
				output.Println(fmt.Sprintf("+++ %s/%s (%s) [new resource]", rd.Kind, rd.Name, rd.Namespace))
			} else {
				output.Println(fmt.Sprintf("+++ %s/%s [new resource]", rd.Kind, rd.Name))
			}
			if note := notes[fateKey(rd.Kind, rd.Namespace, rd.Name)]; note != "" {
				output.Println(note)
			}
		case kubernetes.ResourceOrphaned:
			fate, ok := fates[fateKey(rd.Kind, rd.Namespace, rd.Name)]
			if !ok {
				fate = fateRemoved
			}
			if rd.Namespace != "" {
				output.Println(fmt.Sprintf("~~~ %s/%s (%s) [orphaned - %s]", rd.Kind, rd.Name, rd.Namespace, fate))
			} else {
				output.Println(fmt.Sprintf("~~~ %s/%s [orphaned - %s]", rd.Kind, rd.Name, fate))
			}
		case kubernetes.ResourceUnchanged:
			// No output for unchanged resources in diff view
		}
	}
}

// discoverOrphanCandidates returns the live resources the instance's
// ModuleInstance inventory tracks, for orphan detection. A missing or
// unreadable record yields none. Each tracked resource that could not be read
// is warned about, followed by one line saying orphan detection could not
// check it. The record is returned with them.
func discoverOrphanCandidates(ctx context.Context, k8sClient *kubernetes.Client, name, namespace string, instanceLog *log.Logger) (*inventory.Record, []*unstructured.Unstructured) {
	// Orphan detection reads status.inventory from the ModuleInstance CR.
	inv, invErr := inventory.GetRecord(ctx, k8sClient, name, namespace)
	if invErr != nil {
		instanceLog.Debug("could not read inventory for diff", "error", invErr)
		return nil, nil
	}
	if inv == nil {
		return nil, nil
	}
	live, _, unreadable, discoverErr := inventory.DiscoverResourcesFromInventory(ctx, k8sClient, inv)
	if discoverErr != nil {
		instanceLog.Debug("inventory discovery failed", "error", discoverErr)
		return inv, nil
	}
	if n := len(unreadable); n > 0 {
		query.WarnUnreadable(instanceLog, unreadable)
		instanceLog.Warn(fmt.Sprintf("orphan detection could not check %d tracked resource(s)", n))
	}
	return inv, live
}

// warnPartial says which comparisons cannot show every change, and why.
func warnPartial(diffResult *kubernetes.DiffResult, instanceLog *log.Logger) {
	if diffResult.NoDryRun {
		instanceLog.Warn("you may not patch some of these resources, so the cluster cannot say what an apply would store: " +
			"for them the diff compares only the fields the render holds and cannot show every change, such as a removed field")
	}
	for _, p := range diffResult.Partial {
		instanceLog.Warn("the cluster did not answer a dry run; this comparison cannot show every change",
			"kind", p.Kind, "namespace", p.Namespace, "name", p.Name, "error", p.Err)
	}
}

// refusalNotes is the lines of each resource whose apply the cluster would
// refuse, whose finished task it answers by a replacement, or for which it
// first takes back what kubectl changed. stops says that the apply stops before
// it takes anything back, whatever the cluster says of the resources.
func refusalNotes(ctx context.Context, k8sClient *kubernetes.Client, diffResult *kubernetes.DiffResult, identities []string, byController, stops bool) map[string]string {
	notes := map[string]string{}
	refused := &kubernetes.ApplyResult{}
	for i := range diffResult.Resources {
		rd := &diffResult.Resources[i]
		if rd.Refused == nil {
			continue
		}
		key := fateKey(rd.Kind, rd.Namespace, rd.Name)
		verdict, _, err := workflowapply.JobVerdict(ctx, k8sClient, rd.Object, rd.Refused, identities...)
		switch {
		case err == nil && verdict == kubernetes.ReplaceFinished:
			notes[key] = "would replace: " + workflowapply.ReplacedReason
		case err == nil && verdict == kubernetes.ReplaceRunning:
			notes[key] = "apply would stop: the task still runs, and a running task is never touched"
			stops = true
		default:
			notes[key] = "apply would be refused: " + rd.Refused.Error()
			refused.AddRefusal(rd.Object, rd.Refused)
		}
	}
	// The apply takes something back only when that answers every object, so
	// one without a verdict counts too, and so does one the caller may not write.
	for _, p := range diffResult.Partial {
		if kubernetes.StopsTakeOver(p.Err) {
			refused.AddRefusal(p.Object, p.Err)
		}
	}
	plan, ok := kubernetes.PlanTakeOver(ctx, k8sClient, refused, applyManager(byController))
	if ok && !stops && othersAccepted(ctx, k8sClient, diffResult, len(plan) > 0, byController, notes) {
		for i, t := range plan {
			e := &refused.Errors[i]
			notes[fateKey(e.Kind, e.Namespace, e.Name)] = strings.Join(t.DiffLines(byController), "\n")
		}
		// These were an answer after all.
		diffResult.Partial = slices.DeleteFunc(diffResult.Partial, func(p *kubernetes.DiffError) bool { return kubernetes.Unanswered(p.Err) })
		return notes
	}
	noteOtherPrograms(diffResult, refused, notes)
	return notes
}

// othersAccepted reports that no object outside the refused ones stops the
// apply. The new objects are asked about only when the apply takes something
// over; what the cluster refuses of them goes into notes.
func othersAccepted(ctx context.Context, k8sClient *kubernetes.Client, diffResult *kubernetes.DiffResult, takes, byController bool, notes map[string]string) bool {
	if len(diffResult.Errors) > 0 || (diffResult.NoDryRun && !byController) {
		return false
	}
	var added []*unstructured.Unstructured
	for i := range diffResult.Resources {
		if rd := &diffResult.Resources[i]; rd.State == kubernetes.ResourceAdded {
			added = append(added, rd.Object)
		}
	}
	if !takes || len(added) == 0 {
		return true
	}
	refused, _, err := kubernetes.Preflight(ctx, k8sClient, added, kubernetes.ApplyOptions{})
	if err != nil {
		return false
	}
	stay := slices.Concat(refused.Errors, refused.Unjudged)
	for i := range stay {
		if e := &stay[i]; !e.Unanswered {
			notes[fateKey(e.Kind, e.Namespace, e.Name)] = "apply would be refused: " + e.Err.Error()
		}
	}
	return len(stay) == 0 && (byController || len(refused.Denied) == 0)
}

// noteOtherPrograms names in notes the programs whose fields the apply does
// not take.
func noteOtherPrograms(diffResult *kubernetes.DiffResult, refused *kubernetes.ApplyResult, notes map[string]string) {
	for i := range refused.Errors {
		e := &refused.Errors[i]
		if len(e.HeldBy) == 0 {
			continue
		}
		note := "apply would be refused: " + e.Err.Error()
		for _, f := range e.HeldBy {
			note += "\n" + kubernetes.HeldByText(f)
		}
		notes[fateKey(e.Kind, e.Namespace, e.Name)] = note
		// This was an answer after all.
		diffResult.Partial = slices.DeleteFunc(diffResult.Partial, func(p *kubernetes.DiffError) bool { return p.Object == e.Object })
	}
}

// identitiesOfRecord is the identities the instance's objects may carry.
func identitiesOfRecord(instanceID string, rec *inventory.Record) []string {
	if rec == nil {
		return []string{instanceID}
	}
	return []string{instanceID, rec.InstanceUUID, rec.PreviousInstanceUUID}
}

// applyManager is the field manager of the apply of the instance.
func applyManager(byController bool) string {
	if byController {
		return opmlabels.ManagedByController
	}
	return opmlabels.ManagedByCLI
}

// dropUnchangedTasks counts as unchanged each task whose update the cluster
// refuses although it did not change: the apply leaves it as it is.
func dropUnchangedTasks(diffResult *kubernetes.DiffResult, rec *inventory.Record, renderDigest string) {
	for i := range diffResult.Resources {
		rd := &diffResult.Resources[i]
		if rd.Refused != nil && workflowapply.TaskUnchanged(rec, rd.Object, renderDigest) {
			rd.State, rd.Refused, rd.Diff = kubernetes.ResourceUnchanged, nil, ""
			diffResult.Modified--
			diffResult.Unchanged++
		}
	}
}
