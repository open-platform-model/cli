package instance

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	opmexit "github.com/open-platform-model/cli/internal/exit"

	"github.com/charmbracelet/log"
	"github.com/open-platform-model/library/opm/k8s/disks"
	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"
	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/k8s/ownership"
	"github.com/spf13/cobra"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/cli/internal/cmdutil"
	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/controller"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
	workflowapply "github.com/open-platform-model/cli/internal/workflow/apply"
	"github.com/open-platform-model/cli/internal/workflow/query"
)

// NewInstanceDeleteCmd creates the instance delete command.
func NewInstanceDeleteCmd(cfg *config.GlobalConfig) *cobra.Command {
	var kf cmdutil.K8sFlags
	var namespace string

	var (
		yesFlag     bool
		forceFlag   bool
		dryRunFlag  bool
		deleteData  bool
		forceProv   bool
		waitFlag    bool
		timeoutFlag time.Duration
	)

	c := &cobra.Command{
		Use:   "delete <file|name|uuid>",
		Short: "Delete instance resources from cluster",
		Long: `Delete the resources belonging to an OPM instance from a Kubernetes cluster
(CRDs and Namespaces are left behind, tracked PersistentVolumeClaims are kept).

Deleting a provider that other instances use is refused, also on a dry run,
and the refusal names those instances. Pass --force-provider to delete it
anyway: they then have no provider. For a controller-managed instance the flag
sets the annotation opmodel.dev/force-provider-delete on the ModuleInstance;
for one the CLI applies, it also removes the TransformerRegistration if you may.

PersistentVolumeClaims are kept by default, because deleting one deletes the
data on its volume. Each kept claim is listed with the status "kept", the
command still exits 0, and the closing output prints the 'kubectl delete pvc'
command for each one. The ModuleInstance is deleted, so OPM no longer tracks a
kept claim and no later opm command deletes it; applying the instance again
takes it back. Pass --delete-data to delete the claims and their data with the
instance; the confirmation prompt then names each claim. Claims a StatefulSet
created from volumeClaimTemplates are not tracked by OPM and are never deleted
here, with or without the flag: Kubernetes keeps them by default.

An object with the annotation opmodel.dev/keep=true is kept, a
PersistentVolumeClaim also with --delete-data. Set it in the module or with
'kubectl annotate'. Each such object is listed as "kept", the exit code stays
0, and the closing output prints the command that deletes it. Only "true" and
"false" are allowed: another value keeps the object too and is reported.

A PersistentVolumeClaim can still go: Kubernetes deletes it when the object it
belongs to is deleted, such as the database an operator runs. The annotation on
the claim itself does not help there: mark the object it belongs to. The
confirmation prompt names each claim that belongs directly to an object this
command deletes, and the command that marks that object to stay. It names no
claim that belongs to the object in another way, and none in another namespace
when the object has no namespace. When the claims cannot be read, the prompt
says so. With --yes and --dry-run the same lines are printed as warnings.

For a controller-managed instance the claims depend on the controller: it
deletes what the instance tracks when spec.prune is set, and leaves all of it
running otherwise. The annotation opmodel.dev/prune on the namespace and the
default of the controller can decide it too: "false" on the namespace wins over
spec.prune, and "true" and the default count when spec.prune is not set. The
controller reports the result in status.prune, and opm goes by that; without it,
opm goes by spec.prune. A controller that has spec.dataPolicy keeps
PersistentVolumeClaims unless that field of the instance is Delete; a
controller without the field deletes them. The confirmation prompt says which
holds: it reads both answers from the instance, and from the
ModuleInstance CRD whether the controller has the field. --delete-data does not
change what the controller does. A controller older than ` + inventory.KeepMarkSince + ` does not know
opmodel.dev/keep and deletes marked objects too; the prompt then says so.

When the resources were to stay and that changes before the delete, for example
while the prompt is open, the command deletes nothing and exits 2.

An instance that the CLI applies is deleted whatever the annotations of its
namespace say. When opmodel.dev/suspend suspends the namespace, or
opmodel.dev/prune protects its objects, delete says so before it asks, and as a
warning with --yes and --dry-run.

CustomResourceDefinitions and Namespaces are never deleted, since deleting one
takes every custom resource of its kind, or everything inside it, with it.
Each tracked resource is also read again just before its delete, and a
resource that is no longer managed by OPM, now belongs to another instance, or
carries an opmodel.dev/adopt annotation naming another instance is left
behind. Every resource left behind is listed with its reason; remove
it with 'kubectl delete' once nothing else needs it.

The command returns when the API server has accepted every delete. A deleted
resource can still exist then, terminating, until its dependents and its
finalizers are gone. Pass --wait to return only when every resource this run
deleted is gone: its read returns NotFound, or a new object holds its name.
--timeout (default 5m0s) bounds the wait and starts with it. Kept claims,
resources left behind and resources that were already gone are not waited
for. When the wait times out, the command lists each resource that is still
terminating, with its finalizers, keeps the ModuleInstance and exits 1; run
the same command again to wait again, or without --wait to delete the
ModuleInstance and stop tracking those resources. --wait does nothing on
--dry-run, and nothing when a resource failed to delete. For a
controller-managed instance the command always waits, bounded by --timeout,
until the ModuleInstance is gone, with or without --wait; it does not check
the resources the controller prunes.

For a controller-managed instance whose resources the controller deletes, or may
delete because it has not looked at the last change yet, the controller must have
taken the instance over (finalizer opmodel.dev/cleanup). When it has not, delete
waits for it up to --timeout, and then refuses with exit code 2 and deletes
nothing. After the cleanup, only resources that are gone are counted as pruned;
each other one is listed.

After spec.owner was set to cli, an apply that the controller began before the
change may still be adding objects. Delete therefore waits, when the
controller's Deployment runs, until the controller has acknowledged the change,
and only then reads the list of objects. Without that Deployment it does not
wait. For an instance the controller had taken over it waits up to --timeout and
then deletes nothing; for any other it waits 10 seconds at most. When you may
not read the Deployment, it waits 15 seconds at most, then warns and deletes by
the recorded list. When only the Deployment of the earlier install may not be
read, it does not wait and warns. --timeout shortens each of these waits.

Deleting an instance that deploys the controller (the instance opm-controller in
opm-system, any instance of the controller module, or one whose
inventory holds the controller's CRDs) is refused in two cases, dry runs
included. While it is controller-owned: the controller never reconciles or prunes
the instance that deploys it, so set spec.owner to cli first. And while any
instance still carries the controller's opmodel.dev/cleanup finalizer: removing
the controller would leave them unable to finish deletion. Run
'opm controller uninstall --remove-finalizers' to remove that finalizer first,
which orphans those instances' workloads. --yes does not bypass either.

Arguments:
  file         Path to an instance.cue file or directory containing one.
               The instance name and namespace are read from the file's metadata.
               --namespace overrides the namespace found in the file.
  name         Instance name (use -n / --namespace to scope by namespace).
  uuid         Instance UUID.

Examples:
  # Delete by instance.cue file in the current directory
  opm instance delete .

  # Delete by instance.cue file path
  opm instance delete ./instances/jellyfin/instance.cue -n media

  # Delete by name
  opm instance delete jellyfin -n media

  # Preview what would be deleted
  opm instance delete jellyfin -n media --dry-run

  # Skip the confirmation prompt
  opm instance delete jellyfin -n media --yes

  # Also delete the PersistentVolumeClaims and the data on them
  opm instance delete jellyfin -n media --delete-data

  # Return only when the deleted resources are gone, or after two minutes
  opm instance delete jellyfin -n media --yes --wait --timeout 2m`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return runDelete(c.Context(), args[0], cfg, &kf, namespace, deleteFlags{
				SkipConfirm:   yesFlag || forceFlag,
				ForceProvider: forceProv,
				DryRun:        dryRunFlag,
				DeleteData:    deleteData,
				Wait:          waitFlag,
				Timeout:       timeoutFlag,
			})
		},
	}

	kf.AddTo(c)
	c.Flags().StringVarP(&namespace, "namespace", "n", "", "Target namespace")
	c.Flags().BoolVarP(&yesFlag, "yes", "y", false, "Skip the confirmation prompt")
	// --force was the first spelling of --yes. On every other command --force
	// overrides a refusal, so here it stays only as a deprecated alias.
	c.Flags().BoolVar(&forceFlag, "force", false, "Skip the confirmation prompt")
	cmdutil.DeprecateFlag(c, "force", "yes")
	c.Flags().BoolVar(&forceProv, "force-provider", false, "Delete a provider that other instances still use")
	c.Flags().BoolVar(&dryRunFlag, "dry-run", false, "Preview without deleting")
	c.Flags().BoolVar(&deleteData, "delete-data", false, deleteDataFlagHelp)
	c.Flags().BoolVar(&waitFlag, "wait", false,
		"Wait until every resource this run deleted is gone before returning (skipped on --dry-run; controller-managed instances always wait for the controller)")
	c.Flags().DurationVar(&timeoutFlag, "timeout", inventory.DefaultReconcileTimeout,
		"Bound on the --wait wait, on the wait after a change of owner, and on each of the two waits of a controller-managed instance: for the controller to take it over, and for its cleanup")

	return c
}

// runDelete is what the delete command runs. It is a variable so a test can
// read what the flags resolved to without a cluster.
var runDelete = runInstanceDelete

// deleteDataFlagHelp is the help of --delete-data on instance delete.
const deleteDataFlagHelp = "Also delete PersistentVolumeClaims and the data on them (kept by default)"

// deleteFlags carries the delete command's behavior flags.
type deleteFlags struct {
	// SkipConfirm is --yes (or its deprecated alias): do not prompt.
	SkipConfirm bool
	DryRun      bool
	// DeleteData is --delete-data: delete tracked PersistentVolumeClaims too.
	DeleteData bool
	// ForceProvider is --force-provider: delete a provider that other
	// instances use.
	ForceProvider bool
	// Wait is --wait: return only when the deleted resources are gone, or
	// Timeout passed. A controller-managed delete waits without it.
	Wait bool
	// Timeout is --timeout: it bounds the wait of Wait, and the wait for
	// the controller's cleanup of a controller-managed instance.
	Timeout time.Duration
}

func runInstanceDelete(ctx context.Context, identifier string, cfg *config.GlobalConfig, kf *cmdutil.K8sFlags, namespaceFlag string, flags deleteFlags) error {
	target, err := cmdutil.ResolveInstanceTarget(ctx, identifier, cfg, kf, namespaceFlag)
	if err != nil {
		return err
	}
	cmdutil.LogResolvedKubernetesConfig(target.Namespace, target.K8sConfig.Kubeconfig.Value, target.K8sConfig.Context.Value)

	rsf := target.Selector
	namespace := target.Namespace
	instanceLog := output.InstanceLogger(target.LogName)

	k8sClient, err := cmdutil.NewK8sClient(target.K8sConfig, cfg.Log.Kubernetes.APIWarnings)
	if err != nil {
		return err
	}

	return confirmAndDelete(ctx, k8sClient, rsf, namespace, flags, os.Stdin, instanceLog)
}

// confirmAndDelete reads the instance record, asks for confirmation on in
// unless the flags skip it, and deletes. The record is read before the
// prompt, so that the prompt can name the claims --delete-data deletes and a
// missing instance is reported without a question. The read changes nothing.
//
// The question is asked by deleteResolvedInstance, after every check that can
// refuse the delete: nobody is asked about their data for a delete that the
// command then refuses.
func confirmAndDelete(ctx context.Context, k8sClient *kubernetes.Client, rsf *cmdutil.InstanceSelectorFlags, namespace string, flags deleteFlags, in io.Reader, instanceLog *log.Logger) error {
	// The list of objects is read only when no apply of the controller can
	// still add to it. A dry run deletes nothing and does not wait.
	if !flags.DryRun {
		if err := awaitHandover(ctx, k8sClient, rsf, namespace, flags.Timeout, instanceLog); err != nil {
			return err
		}
	}

	inv, liveResources, _, unreadable, err := query.ResolveInventory(ctx, k8sClient, rsf, namespace, instanceLog)
	if err != nil {
		return err
	}
	instanceLog = output.InstanceLogger(rsf.LogName())

	controllerManaged := inventory.ResolveOwnership(inv) == inventory.ModeControllerOwned
	if controllerManaged {
		warnControllerManaged(inv, flags, instanceLog)
	}
	if flags.DryRun {
		instanceLog.Info("dry run - no changes will be made")
	}

	confirm := func(opClaims *controllerClaims) bool {
		asked := !flags.DryRun && !flags.SkipConfirm
		deleteData := flags.DeleteData
		// The controller follows the annotations of the namespace by itself;
		// opm only names them.
		var notices []string
		if controllerManaged {
			deleteData = opClaims.fate() == claimsDeleted
		} else {
			notices = namespaceNotices(ctx, k8sClient, inv.Namespace)
		}
		notes := deleteView{inv: inv, live: liveResources, unreadable: unreadable, deleteData: deleteData, asked: asked}.notes(ctx, k8sClient)
		opClaims.exceptMarked = notes.exceptMarked
		if !asked {
			for _, line := range append(notices, notes.lines...) {
				instanceLog.Warn(line)
			}
			return true
		}
		prompt := deletePrompt(rsf.InstanceName, rsf.InstanceID, namespace, claimsToDelete(inv, liveResources, flags.DeleteData), notes.trackedGoes)
		if controllerManaged {
			prompt = controllerManagedDeletePrompt(rsf.InstanceName, rsf.InstanceID, namespace, inv, *opClaims)
		}
		if len(notes.lines) > 0 {
			prompt = strings.Join(notes.lines, "\n") + "\n" + prompt
		}
		for _, notice := range notices {
			output.Prompt("Warning: " + notice + ".\n")
		}
		output.Prompt(prompt)
		return readConfirmation(in)
	}

	return deleteResolvedInstance(ctx, k8sClient, rsf, namespace, inv, liveResources, unreadable, confirm, flags, instanceLog)
}

// warnControllerManaged says, before the question, what the user must know
// when they answer: --delete-data does not change what the controller does,
// and an annotation of the namespace has a value that is not allowed.
func warnControllerManaged(inv *inventory.Record, flags deleteFlags, instanceLog *log.Logger) {
	if flags.DeleteData {
		instanceLog.Warn(workflowapply.DeleteDataControllerManagedNote)
	}
	if message := inv.PruneMessage(); message != "" {
		instanceLog.Warn(message)
	}
}

// namespaceNotices names each annotation of the namespace that speaks against
// the delete of an instance the CLI owns. opm does not refuse for them.
func namespaceNotices(ctx context.Context, k8sClient *kubernetes.Client, namespace string) []string {
	const goesOn = ". It does not stop this command, because opm manages the instance and not the controller"
	marks := inventory.ReadNamespaceMarks(ctx, k8sClient, namespace)
	var notices []string
	if marks.Suspends() {
		notices = append(notices, marks.SuspendNotice()+goesOn)
	}
	if marks.Protects() {
		notices = append(notices, marks.ProtectNotice()+goesOn)
	}
	return notices
}

// awaitHandover waits, for an instance the CLI owns, until the controller has
// seen that it is not its to apply.
func awaitHandover(ctx context.Context, k8sClient *kubernetes.Client, rsf *cmdutil.InstanceSelectorFlags, namespace string,
	timeout time.Duration, instanceLog *log.Logger,
) error {
	read := func(ctx context.Context) (*inventory.Record, error) {
		if rsf.InstanceID != "" {
			return inventory.FindRecordByInstanceUUID(ctx, k8sClient, namespace, rsf.InstanceID)
		}
		return inventory.GetRecord(ctx, k8sClient, rsf.InstanceName, namespace)
	}
	// An interrupt ends the wait in words; after it, it ends the process as
	// before.
	waitCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	warning, err := inventory.AwaitHandover(waitCtx, k8sClient, read, timeout, func() {
		instanceLog.Info("waiting for the controller to see that it no longer applies this instance")
	})
	if errors.Is(waitCtx.Err(), context.Canceled) {
		err := errors.New("delete interrupted: nothing was deleted")
		instanceLog.Error(err.Error())
		return &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: err, Printed: true}
	}
	if err != nil {
		// A failed read exits by its cause, as it does without a wait.
		return &opmexit.ExitError{Code: cmdutil.ExitCodeFromK8sError(err), Err: err}
	}
	if warning != "" {
		instanceLog.Warn(warning)
	}
	return nil
}

// confirmFunc asks whether the delete goes ahead. It is called once, after
// the checks that can refuse the delete, with what the controller does with the
// instance's PersistentVolumeClaims (the zero value for a CLI-owned instance).
// It sets what the controller does with the marked objects. A run that skips
// the question answers yes.
type confirmFunc func(opClaims *controllerClaims) bool

// claimsToDelete lists, as "<namespace>/<name>", the PersistentVolumeClaims a
// delete with these flags removes: the live tracked claims of a CLI-owned
// instance when deleteData is set, and none otherwise. A controller-managed
// instance lists none, since the controller decides what it removes.
func claimsToDelete(inv *inventory.Record, live []*unstructured.Unstructured, deleteData bool) []string {
	if !deleteData || inventory.ResolveOwnership(inv) == inventory.ModeControllerOwned {
		return nil
	}
	var claims []string
	for _, obj := range live {
		// A claim the user took the instance label off is not removed, and
		// neither is one that is marked to stay.
		if kubernetes.IsDataClaim(obj.GroupVersionKind().Group, obj.GetKind()) && !disks.Released(obj.GetLabels()) &&
			kubernetes.JudgeLive(obj, inv.InstanceUUID, inv.PreviousInstanceUUID).Skip != ownership.SkipMarkedKeep {
			claims = append(claims, obj.GetNamespace()+"/"+obj.GetName())
		}
	}
	return claims
}

// deleteResolvedInstance deletes an instance whose record has been read. It
// first guards an instance that deploys the controller, on both branches and on
// a dry run alike. Ownership is then the single branch point (enhancement 0006): a
// controller-owned instance is deleted by deleting its CR and letting the
// controller's finalizer prune the workloads.
//
// confirm is asked after the guard and, for a controller-owned instance, after
// the controller-readiness gate: both can refuse, and a refusal comes before the
// question. A "no" deletes nothing and is not an error.
//
// unreadable lists the tracked resources discovery could not read. The
// CLI-owned branch treats each as a per-resource failure and keeps the
// ModuleInstance; the controller-owned branch ignores them, since it deletes only
// the ModuleInstance and the controller prunes with its own credentials.
func deleteResolvedInstance(ctx context.Context, k8sClient *kubernetes.Client, rsf *cmdutil.InstanceSelectorFlags, namespace string,
	inv *inventory.Record, liveResources []*unstructured.Unstructured, unreadable []inventory.UnreadableEntry, confirm confirmFunc,
	flags deleteFlags, instanceLog *log.Logger) error {
	if err := guardControllerInstanceDelete(ctx, k8sClient, inv); err != nil {
		return err
	}

	controllerOwned := inventory.ResolveOwnership(inv) == inventory.ModeControllerOwned
	use, err := guardProviderDelete(ctx, k8sClient, inv, flags, instanceLog)
	if err != nil {
		return err
	}
	if controllerOwned {
		return deleteControllerOwned(ctx, k8sClient, inv, confirm, flags.Timeout, flags.DryRun, instanceLog,
			forcedProvider{Force: flags.ForceProvider, Claims: use.Claims})
	}

	if err := guardPackageDelete(ctx, k8sClient, inv); err != nil {
		return err
	}
	if !confirm(&controllerClaims{}) {
		instanceLog.Info("deletion canceled")
		return nil
	}
	return deleteCLIOwned(ctx, k8sClient, rsf, namespace, inv, use, liveResources, unreadable, flags, instanceLog)
}

// guardPackageDelete refuses the delete of a CLI-owned instance that a
// ModulePackage in its namespace installs too: the objects the record lists are
// the package's as well, and deleting them removes the app of the package.
func guardPackageDelete(ctx context.Context, k8sClient *kubernetes.Client, inv *inventory.Record) error {
	var packages []string
	for _, id := range []string{inv.InstanceUUID, inv.PreviousInstanceUUID} {
		names, err := inventory.PackagesOfInstance(ctx, k8sClient, inv.Namespace, id)
		if err != nil {
			return &opmexit.ExitError{Code: cmdutil.ExitCodeFromK8sError(err), Err: err}
		}
		packages = append(packages, names...)
	}
	if len(packages) == 0 {
		return nil
	}
	name := packages[0]
	return &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: fmt.Errorf(
		"instance %q in namespace %q is installed by ModulePackage %q too: deleting its resources would remove the app of the package\n"+
			"Nothing was deleted. To remove only the record of the CLI and leave the resources to the package:\n"+
			"  kubectl delete moduleinstance %s -n %s\n"+
			"To remove the app as well, first set spec.prune to false on the ModulePackage and delete it, then delete the instance",
		inv.Name, inv.Namespace, name, inv.Name, inv.Namespace)}
}

// guardControllerInstanceDelete refuses to delete an instance that deploys the
// controller (controller.DeploysController) in two cases; every other instance
// passes untouched.
//
// A controller-owned record is refused before any read: the controller applies
// and prunes nothing for the instance that deploys it, and on delete at most
// removes its own cleanup finalizer without pruning, so the controller-owned
// branch would remove the instance without the cleanup the user expects. The
// remedy is to set spec.owner to cli; the CLI does not write it.
//
// Otherwise the delete is refused while any ModuleInstance carries the
// controller's cleanup finalizer: removing the controller then leaves each one
// unable to finish deletion until a controller runs again. Orphaning them is
// the explicit choice 'opm controller uninstall --remove-finalizers' already
// owns, so the refusal points there and this command offers no such flag. A
// failed list fails closed.
func guardControllerInstanceDelete(ctx context.Context, k8sClient *kubernetes.Client, inv *inventory.Record) error {
	deploys, ok := controller.DeploysController(inv)
	if !ok {
		return nil
	}

	if inventory.ResolveOwnership(inv) == inventory.ModeControllerOwned {
		return &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: &controller.OwnInstanceOwnerError{
			Namespace: inv.Namespace, Name: inv.Name, Signal: deploys,
		}}
	}

	armed, err := controller.CheckFinalizerGuard(ctx, k8sClient)
	if err != nil {
		return &opmexit.ExitError{Code: cmdutil.ExitCodeFromK8sError(err), Err: err}
	}
	if len(armed) == 0 {
		return nil
	}
	return &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: &controller.FinalizerGuardError{
		Armed:  armed,
		Action: fmt.Sprintf("delete %s/%s, which deploys the controller", inv.Namespace, inv.Name),
		Target: controller.ArmedInstance{Namespace: inv.Namespace, Name: inv.Name},
		Remedy: "run 'opm controller uninstall --remove-finalizers' to remove that finalizer, orphaning their workloads, then retry",
	}}
}

// deleteControllerOwned deletes a controller-managed instance by removing its
// ModuleInstance CR and waiting for the controller's cleanup finalizer to prune
// the workloads.
//
// The readiness guard is the point of this function. A ModuleInstance carries
// the controller's cleanup finalizer, so deleting the CR with no controller
// running does not delete anything — it wedges the CR in Terminating forever,
// with its workloads orphaned and unreachable through the CLI. That is the same
// footgun `opm controller uninstall` guards from the other side, and it has no
// --force bypass here: forcing it produces the wedge, it does not avoid it.
//
// The guard runs before confirm is asked, so its refusal comes before the
// question. The ModuleInstance CRD it reads also says whether the controller has
// spec.dataPolicy, which the question needs; no second read is made for that.
func deleteControllerOwned(ctx context.Context, k8sClient *kubernetes.Client, inv *inventory.Record, confirm confirmFunc, timeout time.Duration, dryRun bool, instanceLog *log.Logger, provider ...forcedProvider) error {
	var p forcedProvider
	if len(provider) > 0 {
		p = provider[0]
	}
	crd, err := readyForControllerDelete(ctx, k8sClient, inv)
	if err != nil {
		return err
	}

	inv.PruneReportDue = controller.StatusFieldSupport(crd, pruneReportField) == controller.FieldPresent
	inv.ComparePrune(inventory.ReadNamespaceMarks(ctx, k8sClient, inv.Namespace))

	claims := controllerClaimsOf(inv, crd)
	if !confirm(&claims) {
		instanceLog.Info("deletion canceled")
		return nil
	}

	// Whether removing the CR removes the workloads is the controller's
	// decision (inventory.Record.PruneReason), and without spec.prune, an
	// annotation or a launch parameter it orphans them on purpose: say so
	// rather than reporting a cleanup that will not happen. While it has not
	// looked at the last change, the delete is handled as one that removes them.
	//
	// spec.dataPolicy decides then whether the controller's prune
	// takes the PersistentVolumeClaims too, for a controller that has the
	// field; claims carries what opm could read about that.
	entries := len(inv.Inventory.Entries)
	// Without the controller's finalizer the CR goes at once and nothing is
	// pruned, so there is no one to delegate to yet.
	takeover := inv.MayPrune() && entries > 0 && !inv.ControllerHolds()
	if dryRun {
		previewControllerDelete(inv, claims, takeover, instanceLog)
		return nil
	}

	if takeover {
		reportDue := inv.PruneReportDue
		if inv, err = waitForTakeover(ctx, k8sClient, inv, timeout, instanceLog); err != nil {
			return err
		}
		inv.PruneReportDue = reportDue
	}

	if inv, err = stillKept(ctx, k8sClient, inv); err != nil {
		return err
	}

	announceControllerDelete(inv, claims, instanceLog)

	// Before the delete: the controller reads it when the deletion starts.
	if p.Force {
		if err := setForceProviderDelete(ctx, k8sClient, inv); err != nil {
			return &opmexit.ExitError{Code: cmdutil.ExitCodeFromK8sError(err), Err: err}
		}
	}

	if err := inventory.DeleteCR(ctx, k8sClient, inv.Name, inv.Namespace, ""); err != nil {
		return &opmexit.ExitError{Code: cmdutil.ExitCodeFromK8sError(err), Err: err}
	}

	instanceLog.Info("waiting for the controller to finish cleanup")
	if err := waitForCleanup(ctx, k8sClient, inv, p.Claims, timeout); err != nil {
		return err
	}

	// The CR's disappearance proves the finalizer completed; it does not prove
	// anything was pruned. Report only what was actually established.
	if inv.MayPrune() {
		reportControllerPrune(ctx, k8sClient, inv, claims, instanceLog)
		return nil
	}

	reportOrphaned(ctx, k8sClient, inv, instanceLog)
	return nil
}

// announceControllerDelete says, before the delete, what the controller does
// with the resources.
func announceControllerDelete(inv *inventory.Record, claims controllerClaims, instanceLog *log.Logger) {
	switch {
	case inv.PruneUnsettled():
		instanceLog.Warn("deleting the ModuleInstance: "+unsettledPrune+claims.exceptMarked+claims.outcome(), "instance", inv.Name)
	case inv.Prune:
		instanceLog.Info(fmt.Sprintf("deleting the ModuleInstance: %s, so the controller prunes its resources%s%s", inv.PruneReason(), claims.exceptMarked, claims.outcome()), "instance", inv.Name)
	default:
		instanceLog.Warn(inv.PruneReason()+" — the controller will remove the ModuleInstance but leave its resources running",
			"instance", inv.Name, "resources", len(inv.Inventory.Entries))
	}
}

// reportOrphaned closes a delete whose resources the controller was to leave
// running. It looks first: the default of the controller can have changed a
// moment ago, and a controller older than the report does not follow it.
func reportOrphaned(ctx context.Context, k8sClient *kubernetes.Client, inv *inventory.Record, instanceLog *log.Logger) {
	entries := len(inv.Inventory.Entries)
	left := readLeftAfterPrune(ctx, k8sClient, inv, controllerClaims{})
	if lost := left.gone + len(left.ending); lost > 0 {
		output.Println(output.FormatCheckmark(fmt.Sprintf(
			"ModuleInstance deleted: %d of %d tracked resource(s) are gone or going", lost, entries)))
		left.log(instanceLog)
		instanceLog.Warn(fmt.Sprintf("the controller was to leave them, because %s. Either they were gone before, "+
			"or that had changed, or the controller is older than its last report", inv.PruneReason()))
		return
	}
	if len(left.unreadable) > 0 {
		output.Println(output.FormatCheckmark("ModuleInstance deleted: the controller was to leave its resources running, and opm could not check each of them"))
		left.log(instanceLog)
		return
	}
	output.Println(output.FormatCheckmark(fmt.Sprintf(
		"ModuleInstance deleted — %d resource(s) left running", entries)))
	const otherwise = "Otherwise remove them yourself with 'kubectl delete'."
	reason := inv.PruneReason()
	patch := fmt.Sprintf("  kubectl patch moduleinstance %s -n %s --type=merge -p '{\"spec\":{\"prune\":true}}'\n", inv.Name, inv.Namespace)
	if inv.PruneDecidedBy() != inventory.PruneFromNamespace {
		output.Details(fmt.Sprintf(
			"The controller orphaned them because %s.\n"+
				"To have the controller remove workloads on delete, set spec.prune to true before deleting:\n", reason) + patch + otherwise)
		return
	}
	// The annotation wins over spec.prune, and it holds for every app there.
	remedy := fmt.Sprintf(
		"The controller orphaned them because %s.\n"+
			"It protects every app in the namespace. To have the controller remove workloads on delete, take it off before deleting:\n"+
			"  kubectl annotate namespace %s %s-\n", reason, inv.Namespace, opmlabels.AnnotationPrune)
	if inv.SpecPrune == nil {
		remedy += "and set spec.prune, which this instance does not:\n" + patch
	}
	output.Details(remedy + otherwise)
}

// unsettledPrune is said of an instance whose last change the controller has
// not looked at.
const unsettledPrune = "the controller has not looked at the last change of the instance or its namespace yet, so it may delete the tracked resources"

// previewControllerDelete is the dry run of a controller-managed delete.
func previewControllerDelete(inv *inventory.Record, claims controllerClaims, takeover bool, instanceLog *log.Logger) {
	if takeover {
		instanceLog.Info(fmt.Sprintf("the controller has not taken over this instance yet (no %s finalizer): the delete would wait for it", inventory.CleanupFinalizer))
	}
	entries := len(inv.Inventory.Entries)
	if inv.PruneUnsettled() {
		instanceLog.Info(fmt.Sprintf(
			"dry run complete: ModuleInstance %q would be deleted; it has %d tracked resource(s), and %s%s%s",
			inv.Name, entries, unsettledPrune, claims.exceptMarked, claims.outcome()))
		return
	}
	if inv.Prune {
		instanceLog.Info(fmt.Sprintf(
			"dry run complete: ModuleInstance %q would be deleted, and because %s, the controller would prune its %d tracked resource(s)%s%s",
			inv.Name, inv.PruneReason(), entries, claims.exceptMarked, claims.outcome()))
		return
	}
	instanceLog.Info(fmt.Sprintf(
		"dry run complete: ModuleInstance %q would be deleted; its %d tracked resource(s) would be left running (%s)",
		inv.Name, entries, inv.PruneReason()))
}

// readyForControllerDelete returns the ModuleInstance CRD of a controller
// that is ready to clean up after a delete, and else the refusal.
func readyForControllerDelete(ctx context.Context, k8sClient *kubernetes.Client, inv *inventory.Record) (*unstructured.Unstructured, error) {
	crd, err := controller.ReadyModuleInstanceCRD(ctx, k8sClient)
	if err != nil {
		var notReady *controller.NotReadyError
		if errors.As(err, &notReady) {
			notReady.Hint = fmt.Sprintf(
				"instance %q is controller-managed, and deleting its ModuleInstance now would wedge it in Terminating on the %s finalizer with its workloads orphaned",
				inv.Name, inventory.CleanupFinalizer)
		}
		return nil, &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: err}
	}
	return crd, nil
}

// waitForCleanup waits until the ModuleInstance is gone, and says what holds
// it when it does not go in time.
func waitForCleanup(ctx context.Context, k8sClient *kubernetes.Client, inv *inventory.Record, claims []*unstructured.Unstructured, timeout time.Duration) error {
	err := inventory.WaitForAbsence(ctx, k8sClient, inv.Name, inv.Namespace, timeout)
	if err == nil {
		return nil
	}
	if held := workflowapply.HeldMessage(ctx, k8sClient, inv, claims); held != "" {
		err = fmt.Errorf("%w\nThe controller holds the deletion: %s", err, held)
	}
	return &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: err}
}

// executeInstanceDelete deletes the instance's tracked workloads, then the
// ModuleInstance CR last (after all workloads are gone; skipped on dry-run).
// A tracked resource discovery could not read (unreadable) is a per-resource
// failure, so the ModuleInstance is kept and still tracks it. A ModuleInstance
// delete that fails after the workloads are gone fails the command with the
// exit code of its cause. A PersistentVolumeClaim is kept unless deleteData;
// a kept claim does not block the ModuleInstance delete, so it is left
// untracked, where no later opm command can delete it. With flags.Wait the
// ModuleInstance is deleted only when every deleted resource is gone; the
// ones still terminating when flags.Timeout passed fail the command.
func executeInstanceDelete(ctx context.Context, k8sClient *kubernetes.Client, rsf *cmdutil.InstanceSelectorFlags, namespace string, inv *inventory.Record, liveResources []*unstructured.Unstructured, unreadable []inventory.UnreadableEntry, flags deleteFlags, instanceLog *log.Logger) error {
	deleteResult, err := workflowapply.DeleteRecorded(ctx, workflowapply.DeleteRequest{
		Client:       k8sClient,
		InstanceName: rsf.InstanceName,
		InstanceID:   rsf.InstanceID,
		Namespace:    namespace,
		Record:       inv,
		Live:         liveResources,
		Unreadable:   inventory.UnreadableResources(unreadable),
		DryRun:       flags.DryRun,
		DeleteData:   flags.DeleteData,
		Wait:         flags.Wait,
		Timeout:      flags.Timeout,
		Log:          instanceLog,
	})
	if err != nil {
		var recordErr *workflowapply.RecordDeleteError
		if errors.As(err, &recordErr) {
			instanceLog.Error(fmt.Sprintf("the tracked resources of ModuleInstance %s/%s were deleted, but the record remains",
				recordErr.Namespace, recordErr.Name), "error", recordErr.Err)
			if errors.Is(err, inventory.ErrRecordChanged) {
				output.Details("The record can list resources that this delete did not see.\n" +
					"Run the delete again when no other opm command runs on the instance, or apply again to keep the instance.")
			} else {
				output.Details("The ModuleInstance still lists resources that are gone.\n" +
					"Fix the cause (for example missing RBAC) and re-run; re-running is safe.")
			}
		}
		return &opmexit.ExitError{Code: cmdutil.ExitCodeFromK8sError(err), Err: err, Printed: true}
	}
	return reportInstanceDelete(deleteResult, flags, instanceLog)
}

// reportInstanceDelete prints the closing summary of a CLI-owned delete and
// turns per-resource errors into the command's exit error. Errors claim no
// completion: a real run kept the ModuleInstance for a re-run, and says so,
// and a dry run, which attempts no delete, could not check every resource.
func reportInstanceDelete(deleteResult *kubernetes.DeleteResult, flags deleteFlags, instanceLog *log.Logger) error {
	dryRun := flags.DryRun
	if n := len(deleteResult.Errors); n > 0 {
		format := "%d resource(s) failed to delete"
		if dryRun {
			format = "%d resource(s) could not be checked"
		} else {
			output.Details("The ModuleInstance was kept, so it still tracks these resources.\n" +
				"Fix the cause (for example missing RBAC) and re-run; re-running is safe.")
		}
		hintUnservedKinds(deleteResult)
		return &opmexit.ExitError{Code: deleteFailureExitCode(deleteResult), Err: fmt.Errorf(format, n), Printed: true}
	}

	if len(deleteResult.Terminating) > 0 {
		return reportTerminating(deleteResult, instanceLog)
	}

	leftBehind := len(deleteResult.LeftBehind)
	switch {
	case dryRun && leftBehind > 0:
		instanceLog.Info(fmt.Sprintf("dry run complete: %d resources would be deleted, %d left behind", deleteResult.Deleted, leftBehind))
	case dryRun:
		instanceLog.Info(fmt.Sprintf("dry run complete: %d resources would be deleted", deleteResult.Deleted))
	case leftBehind > 0:
		output.Println(output.FormatCheckmark(fmt.Sprintf("Instance deleted — %d resource(s) left behind", leftBehind)))
		output.Details("Remove them with 'kubectl delete' once nothing else needs them.")
	default:
		switch {
		case len(deleteResult.Kept)+len(deleteResult.Marked) > 0:
		case flags.Wait:
			instanceLog.Info("all resources have been deleted")
		default:
			instanceLog.Info(deleteRequested)
		}
		output.Println(output.FormatCheckmark("Instance deleted"))
	}
	if !dryRun {
		reportMarked(deleteResult.Marked)
	}
	reportKeptClaims(deleteResult.Kept, dryRun, instanceLog)
	return nil
}

// deleteRequested closes a delete that did not wait: the cluster accepted
// every delete, and an object with a finalizer can still be there.
const deleteRequested = "the cluster accepted the delete of every resource; one with a finalizer stays until that finalizer is removed"

// reportTerminating closes a delete whose --wait ran out of time: one line
// per deleted resource that still exists, with the finalizers that hold it or
// the error of its last read, then what the user can do. It claims no
// completion, since the ModuleInstance was kept, and exits 1: the cluster
// answered every read, so this is not the connectivity class of exit 3.
func reportTerminating(deleteResult *kubernetes.DeleteResult, instanceLog *log.Logger) error {
	for i := range deleteResult.Terminating {
		t := &deleteResult.Terminating[i]
		line := output.FormatResourceLine(t.Entry.Kind, t.Entry.Namespace, t.Entry.Name, output.StatusTerminating)
		switch {
		case t.Err != nil:
			instanceLog.Warn(line, "error", t.Err)
		case len(t.Finalizers) > 0:
			instanceLog.Warn(line, "finalizers", strings.Join(t.Finalizers, ","))
		default:
			instanceLog.Warn(line)
		}
	}
	err := fmt.Errorf("timed out after %s: %d deleted resource(s) are still terminating", deleteResult.WaitElapsed, len(deleteResult.Terminating))
	instanceLog.Error(err.Error())
	output.Details("The ModuleInstance was kept, so it still tracks these resources.\n" +
		"A resource stays until its dependents are gone and every finalizer on it is removed.\n" +
		"Run the same command again to wait again; re-running is safe.\n" +
		"Without --wait the command deletes the ModuleInstance and does not wait for them.")
	return &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: err, Printed: true}
}

// reportMarked closes a delete that kept objects because of their keep
// annotation: how many, that OPM no longer tracks them, and the command that
// deletes each one.
func reportMarked(marked []kubernetes.LeftBehindResource) {
	if len(marked) == 0 {
		return
	}
	var b strings.Builder
	if len(marked) == 1 {
		b.WriteString("Kept 1 marked object. OPM no longer tracks it.\nApplying the instance again takes it back. To delete it:")
	} else {
		fmt.Fprintf(&b, "Kept %d marked objects. OPM no longer tracks them.\nApplying the instance again takes them back. To delete them:", len(marked))
	}
	for i := range marked {
		b.WriteString("\n  kubectl delete " + marked[i].KubectlArgs())
	}
	output.Details(b.String())
}

// reportKeptClaims closes a delete that kept PersistentVolumeClaims: how many,
// that OPM no longer tracks them, and the command that deletes each one. The
// claims are kept on purpose, so nothing here is a warning. A dry run says
// what a real run would keep.
func reportKeptClaims(all []kubernetes.LeftBehindResource, dryRun bool, instanceLog *log.Logger) {
	// A claim without the instance label is not the instance's: no flag
	// removes it and applying again is no promise to take it back.
	var kept []kubernetes.LeftBehindResource
	for _, k := range all {
		if k.Reason == kubernetes.KeptClaimReason {
			kept = append(kept, k)
			continue
		}
		instanceLog.Info(k.Reason)
	}
	if len(kept) == 0 {
		return
	}
	if dryRun {
		instanceLog.Info(fmt.Sprintf("dry run: %d PersistentVolumeClaim(s) would be kept with the data on them; pass --delete-data to delete them",
			len(kept)))
		return
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Kept %d PersistentVolumeClaim(s) and the data on them. OPM no longer tracks them.\n", len(kept))
	b.WriteString("Applying the instance again takes them back. To delete a claim and its data:\n")
	for _, k := range kept {
		fmt.Fprintf(&b, "  kubectl delete pvc %s -n %s\n", k.Name, k.Namespace)
	}
	b.WriteString("To delete claims together with an instance, pass --delete-data.")
	output.Details(b.String())
}

// deletePrompt is the confirmation question of instance delete. claims are
// the PersistentVolumeClaims this run deletes ("<namespace>/<name>"); when
// there are any, the prompt names each one before the question. trackedGoes is
// whether another tracked claim goes with its owner, so that not all are kept.
func deletePrompt(instanceName, instanceID, namespace string, claims []string, trackedGoes bool) string {
	var b strings.Builder
	if len(claims) > 0 {
		b.WriteString("--delete-data: these PersistentVolumeClaims and the data on them will be deleted:\n")
		for _, c := range claims {
			b.WriteString("  " + c + "\n")
		}
	}
	subject := fmt.Sprintf("instance %q", instanceName)
	if instanceName == "" {
		subject = fmt.Sprintf("instance-id %q", instanceID)
	}
	left := "CRDs and Namespaces are left behind, the PersistentVolumeClaims it tracks are kept"
	switch {
	case len(claims) > 0:
		left = "CRDs and Namespaces are left behind"
	case trackedGoes:
		left = "CRDs and Namespaces are left behind, the other PersistentVolumeClaims it tracks are kept"
	}
	fmt.Fprintf(&b, "Delete the resources for %s in namespace %q (%s)? [y/N]: ", subject, namespace, left)
	return b.String()
}

// reportControllerPrune closes a controller-owned delete whose resources the
// controller deletes, or may delete. The
// ModuleInstance being gone proves that the controller's finalizer completed,
// not which resources are left. So when the instance tracked
// PersistentVolumeClaims that the controller may have kept, the closing output
// does not say that everything was pruned, and does not say that the claims
// are still there either: it names them, says which controller keeps them, and
// prints the commands that show and delete them.
func reportControllerPrune(ctx context.Context, k8sClient *kubernetes.Client, inv *inventory.Record, claims controllerClaims, instanceLog *log.Logger) {
	left := readLeftAfterPrune(ctx, k8sClient, inv, claims)
	total := len(inv.Inventory.Entries)
	if fate := claims.fate(); fate == claimsNone || fate == claimsDeleted {
		instanceLog.Info(deleteRequested)
		if left.gone == total {
			output.Println(output.FormatCheckmark(fmt.Sprintf("Instance deleted — controller pruned %d resources", total)))
			return
		}
		output.Println(output.FormatCheckmark(fmt.Sprintf("Instance deleted: the controller finished its cleanup, and %d of %d tracked resource(s) are gone", left.gone, total)))
		left.log(instanceLog)
		reportMarked(left.marked)
		return
	}

	output.Println(output.FormatCheckmark("Instance deleted: the controller finished its cleanup"))
	left.log(instanceLog)
	unmarked := slices.DeleteFunc(slices.Clone(claims.tracked), left.keepsForMark)
	if len(unmarked) == 0 {
		reportMarked(left.marked)
		return
	}
	var b strings.Builder
	fmt.Fprintf(&b, "The instance tracked %d PersistentVolumeClaim(s). A controller that has spec.dataPolicy keeps them\n", len(unmarked))
	fmt.Fprintf(&b, "and the data on them (%s), and OPM no longer tracks them.\n", describeDataPolicy(claims.dataPolicy))
	if claims.fate() == claimsUndecided {
		b.WriteString("A controller without spec.dataPolicy, or older than its CRDs, deleted them, and opm could not read\n")
		b.WriteString("the schema of the ModuleInstance CRD to tell. To see what is left:\n")
	} else {
		b.WriteString("A controller older than its CRDs deleted them. To see what is left:\n")
	}
	fmt.Fprintf(&b, "  kubectl get pvc -n %s\n", inv.Namespace)
	b.WriteString("To delete a claim and its data:\n")
	for _, c := range unmarked {
		fmt.Fprintf(&b, "  kubectl delete pvc %s -n %s\n", c.Name, c.Namespace)
	}
	b.WriteString("To have the controller delete claims with an instance, set spec.dataPolicy to Delete before deleting it.")
	output.Details(b.String())
	reportMarked(left.marked)
}

// dataPolicyDelete is the one value of a ModuleInstance's spec.dataPolicy
// that lets the controller delete PersistentVolumeClaims; dataPolicyKeep is the
// other value the controller defines. The CLI reads the field as a string and
// does not import the controller's types.
const (
	dataPolicyField  = "dataPolicy"
	pruneReportField = "prune"
	dataPolicyDelete = "Delete"
	dataPolicyKeep   = "Keep"
)

// keptClaimsHedge follows every statement that the controller keeps claims. The
// CRD shows that the controller's API has spec.dataPolicy; it does not show
// that the controller is as new as its CRDs.
const keptClaimsHedge = "The ModuleInstance CRD has spec.dataPolicy, but a controller older than its CRDs deletes the claims whatever the field says."

// undecidedClaimsNote stands in for a statement about claims when the schema
// of the CRD could not be read. The readiness gate has read the CRD by then,
// so this is a CRD without a readable version or schema, not a failed read.
const undecidedClaimsNote = "A controller that has spec.dataPolicy keeps PersistentVolumeClaims and the data on them, an older controller deletes them, " +
	"and opm could not read the schema of the ModuleInstance CRD to tell which runs here."

// claimFate is what the controller does with the PersistentVolumeClaims of an
// instance whose objects it deletes, as far as opm can read it.
type claimFate int

const (
	// claimsNone: the inventory tracks no claim.
	claimsNone claimFate = iota
	// claimsDeleted: spec.dataPolicy is Delete, or the controller's CRD has no
	// such field, which is the controller that deletes claims under spec.prune.
	claimsDeleted
	// claimsKept: the CRD has the field and its value is not Delete.
	claimsKept
	// claimsUndecided: the value is not Delete and the CRD's schema could not
	// be read.
	claimsUndecided
)

// controllerClaims is what a controller-owned delete knows about the instance's
// PersistentVolumeClaims: the ones its recorded inventory tracks, the
// spec.dataPolicy as written, and whether the installed ModuleInstance CRD
// has that field. The zero value tracks no claim.
type controllerClaims struct {
	tracked    []k8sinventory.Entry
	dataPolicy string
	field      controller.FieldSupport
	// exceptMarked follows "its tracked resources" when some of them stay
	// because they are marked; empty when none does.
	exceptMarked string
}

// controllerClaimsOf builds the controllerClaims of a controller-managed instance
// from its record and the live ModuleInstance CRD the readiness gate read.
// When the controller leaves everything, the zero value is returned and no
// message speaks of claims.
func controllerClaimsOf(inv *inventory.Record, crd *unstructured.Unstructured) controllerClaims {
	if !inv.MayPrune() {
		return controllerClaims{}
	}
	return controllerClaims{
		tracked:    trackedClaims(inv),
		dataPolicy: inv.DataPolicy,
		field:      controller.SpecFieldSupport(crd, dataPolicyField),
	}
}

// fate decides what the controller does with the tracked claims. Only the
// exact value Delete is a request to delete: Keep, an absent value and any
// value opm does not know keep them, which is the controller's own rule. A
// controller whose CRD has no spec.dataPolicy keeps nothing.
func (c controllerClaims) fate() claimFate {
	switch {
	case len(c.tracked) == 0:
		return claimsNone
	case c.field == controller.FieldAbsent, c.dataPolicy == dataPolicyDelete:
		return claimsDeleted
	case c.field == controller.FieldPresent:
		return claimsKept
	default:
		return claimsUndecided
	}
}

// reason says why the claims have their fate: the controller has no
// spec.dataPolicy, or the value of the field as it is written.
func (c controllerClaims) reason() string {
	if c.field == controller.FieldAbsent {
		return "the controller in this cluster has no spec.dataPolicy"
	}
	return describeDataPolicy(c.dataPolicy)
}

// outcome is the clause a progress or dry-run line of an instance with
// spec.prune set appends about the claims; empty when it tracks none.
func (c controllerClaims) outcome() string {
	switch c.fate() {
	case claimsDeleted:
		return fmt.Sprintf(", PersistentVolumeClaims and the data on them included (%s)", c.reason())
	case claimsKept:
		return fmt.Sprintf(", PersistentVolumeClaims and the data on them kept (%s) unless the controller is older than its CRDs", c.reason())
	case claimsUndecided:
		return "; PersistentVolumeClaims are kept only by a controller that has spec.dataPolicy, and opm could not read the schema of the ModuleInstance CRD to tell"
	case claimsNone:
		return ""
	}
	return ""
}

// describeDataPolicy words a spec.dataPolicy value for a message, as it is
// written on the instance. A value opm does not know is quoted, which also
// makes any control character in it harmless, and is named as read as Keep.
func describeDataPolicy(dataPolicy string) string {
	switch dataPolicy {
	case "":
		return "spec.dataPolicy is not set"
	case dataPolicyKeep, dataPolicyDelete:
		return "spec.dataPolicy is " + dataPolicy
	default:
		return fmt.Sprintf("spec.dataPolicy is %q, not a value opm knows, read as %s", dataPolicy, dataPolicyKeep)
	}
}

// trackedClaims lists the PersistentVolumeClaims in the instance's recorded
// inventory.
func trackedClaims(inv *inventory.Record) []k8sinventory.Entry {
	var claims []k8sinventory.Entry
	for _, e := range inv.Inventory.Entries {
		if kubernetes.IsDataClaim(e.Group, e.Kind) {
			claims = append(claims, e)
		}
	}
	return claims
}

// controllerManagedDeletePrompt is the confirmation question for a
// controller-managed instance. opm deletes only the ModuleInstance there; the
// controller removes what the instance tracks or leaves all of it running, and
// the prompt names what decides that. When the instance tracks
// PersistentVolumeClaims the prompt says what the controller does with them,
// and it says that they are kept only when the installed CRD has
// spec.dataPolicy, with what a controller older than its CRDs does.
func controllerManagedDeletePrompt(instanceName, instanceID, namespace string, inv *inventory.Record, claims controllerClaims) string {
	subject := fmt.Sprintf("instance %q", instanceName)
	if instanceName == "" {
		subject = fmt.Sprintf("instance-id %q", instanceID)
	}
	question := fmt.Sprintf("Delete the ModuleInstance for %s in namespace %q? [y/N]: ", subject, namespace)
	if inv.PruneUnsettled() {
		return "This instance is controller-managed: " + unsettledPrune + claims.exceptMarked + claims.outcome() + ".\n" + question
	}
	lead := "This instance is controller-managed: " + inv.PruneReason()
	if !inv.Prune {
		return lead + ", so the controller leaves its tracked resources running.\n" + question
	}

	switch claims.fate() {
	case claimsDeleted:
		return fmt.Sprintf("%s and %s, so the controller deletes its tracked resources%s, PersistentVolumeClaims and the data on them included.\n",
			lead, claims.reason(), claims.exceptMarked) + question
	case claimsKept:
		return fmt.Sprintf("%s and %s, so the controller deletes its tracked resources%s and keeps PersistentVolumeClaims and the data on them.\n",
			lead, claims.reason(), claims.exceptMarked) + keptClaimsHedge + "\n" + question
	case claimsUndecided:
		return fmt.Sprintf("%s and %s, so the controller deletes its tracked resources%s.\n", lead, claims.reason(), claims.exceptMarked) +
			undecidedClaimsNote + "\n" + question
	case claimsNone:
	}
	return lead + ", so the controller deletes its tracked resources" + claims.exceptMarked + ".\n" + question
}

// readConfirmation reads one line and reports whether it says yes. Anything
// else, a closed input included, is a no.
func readConfirmation(in io.Reader) bool {
	scanner := bufio.NewScanner(in)
	if scanner.Scan() {
		answer := strings.TrimSpace(strings.ToLower(scanner.Text()))
		return answer == "y" || answer == "yes"
	}
	return false
}
