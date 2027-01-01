package instance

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
	"github.com/spf13/cobra"

	"github.com/open-platform-model/cli/internal/cmdutil"
	"github.com/open-platform-model/cli/internal/config"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
	"github.com/open-platform-model/cli/internal/platform"
	"github.com/open-platform-model/cli/internal/workflow/handoff"
	"github.com/open-platform-model/cli/internal/workflow/query"
	"github.com/open-platform-model/cli/internal/workflow/render"
)

// handoffFlags carries the flags of the handoff command.
type handoffFlags struct {
	to, serviceAccount string
	timeout            time.Duration
	force, dryRun      bool
}

// NewInstanceHandoffCmd creates the instance handoff command.
func NewInstanceHandoffCmd(cfg *config.GlobalConfig) *cobra.Command {
	var (
		kf        cmdutil.K8sFlags
		namespace string
		flags     handoffFlags
	)

	c := &cobra.Command{
		Use:   "handoff <name> --to controller|cli",
		Short: "Move an instance between the CLI and the controller",
		Long: `Move an instance between the CLI and the controller.

An instance has one owner, recorded as spec.owner of its ModuleInstance. The
CLI applies an instance when you run a command. The controller runs in the
cluster and applies a change of the ModuleInstance by itself. The command
changes only the owner and no object of the instance.

The move is checked before anything is changed, and each check is printed.
--to controller builds the app from its ModuleInstance alone, as the controller
will, and compares it with the running objects. What somebody changed by hand
stops the move: each field is shown with its value before and after, and
--force accepts them, so that the controller sets them back. Nothing else can be
accepted. The move is refused when no controller runs, when the module is not in
the registry, when the instance is suspended or its last apply did not finish,
when its namespace has the annotation opmodel.dev/suspend, which holds only the
way to the controller,
when the app would start on another disk than the one with its data, and when
the files of the instance set something beside the settings of the module, such
as a memory limit: the ModuleInstance does not hold it, so the controller would
drop it. A mark opmodel.dev/keep that was set with kubectl stays, and an object
with one stays also when the module no longer has it. --to cli is refused while Flux or Argo CD writes the ModuleInstance,
and for an instance that registers a provider. --dry-run runs the checks and
changes nothing. The value of a Secret is never printed.

--to controller gives the instance to the controller and returns when the
controller has applied it. The controller works as the ServiceAccount that
--service-account names. Without the flag the account of the ModuleInstance
stays, and without one there the controller uses its default account or its own
rights; an account of its own is safer for each app.

The command asks the cluster whether that account exists and may get, list,
watch, create, patch and delete each kind of object of the app, and whether it
holds the rights that the roles of the app grant, which Kubernetes demands. A
missing right stops the move. YAML that gives what is missing goes to standard
output, and nothing else does: it binds the ClusterRole edit and adds what that
role lacks for the app. Whoever may grant rights applies it with kubectl; the
command never does. A right that the controller does not use for the app yet
only warns. When you may not ask what the account may do, the command warns and
goes on, and a move that then fails is taken back.

When neither the instance says something about spec.prune nor its namespace with
the annotation opmodel.dev/prune, spec.prune is set to true, so that a later
delete still removes the objects as it does while the CLI is the owner; a false
stays. At its end the command says what a delete will do and what decides it. From then on 'opm instance apply'
changes the ModuleInstance, and the controller applies it.

--to cli takes the instance back. The command waits until the controller has let
go, removes the controller's finalizer and touches no object. It also works
when no controller runs. spec.serviceAccountName and spec.prune stay, and have
no effect while the CLI is the owner.

The move counts as done when the controller reports that it has applied the
instance and no object names the CLI as its manager any more. When the
controller cannot apply it, when --timeout is over or when the command is
interrupted, the command takes the instance back: the owner, the ServiceAccount
and spec.prune get what they said before. A second interrupt ends the command
at once and leaves the instance where it is. What the controller did to objects
before it failed stays, and is counted in the output.

--to cli takes nothing back. When it is interrupted or the controller does not
answer within --timeout, the CLI is the owner already. Run the same command
again to go on from there.

Exit codes: 0 when the instance is where it should be, also when it was there
already, or when --dry-run found nothing in the way; 1 when the move did not end well; 2 when it was refused and nothing
changed; 3, 4 and 5 as listed in 'opm --help'.

Examples:
  # See whether the move can go ahead
  opm instance handoff shop -n shop --to controller --dry-run

  # Write the rights that the account lacks into a file
  opm instance handoff shop -n shop --to controller --service-account shop-applier --dry-run > rights.yaml

  # Give an instance to the controller
  opm instance handoff shop -n shop --to controller --service-account shop-applier

  # Take it back
  opm instance handoff shop -n shop --to cli`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if err := flags.check(); err != nil {
				return &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: err}
			}
			return runInstanceHandoff(c.Context(), args[0], cfg, &kf, namespace, flags)
		},
	}

	kf.AddTo(c)
	c.Flags().StringVarP(&namespace, "namespace", "n", "", "Target namespace")
	c.Flags().StringVar(&flags.to, "to", "", "Who looks after the instance afterwards: controller or cli (required)")
	c.Flags().StringVar(&flags.serviceAccount, "service-account", "",
		"ServiceAccount that the controller uses for this instance (only with --to controller)")
	c.Flags().DurationVar(&flags.timeout, "timeout", inventory.DefaultReconcileTimeout, "How long to wait for the controller")
	c.Flags().BoolVar(&flags.force, "force", false, "Accept what was changed by hand in the running app")
	c.Flags().BoolVar(&flags.dryRun, "dry-run", false, "Run the checks and change nothing")

	return c
}

// check refuses flags that name no move.
func (f handoffFlags) check() error {
	switch {
	case f.to == "":
		return fmt.Errorf("--to is required: %s or %s", inventory.OwnerController, inventory.OwnerCLI)
	case f.to != inventory.OwnerController && f.to != inventory.OwnerCLI:
		return fmt.Errorf("invalid value %q for --to (valid: %s, %s)", f.to, inventory.OwnerController, inventory.OwnerCLI)
	case f.to == inventory.OwnerCLI && f.serviceAccount != "":
		return fmt.Errorf("--service-account goes only with --to %s", inventory.OwnerController)
	}
	return nil
}

func runInstanceHandoff(ctx context.Context, identifier string, cfg *config.GlobalConfig, kf *cmdutil.K8sFlags, namespaceFlag string, flags handoffFlags) error {
	target, err := cmdutil.ResolveInstanceTarget(ctx, identifier, cfg, kf, namespaceFlag)
	if err != nil {
		return err
	}
	cmdutil.LogResolvedKubernetesConfig(target.Namespace, target.K8sConfig.Kubeconfig.Value, target.K8sConfig.Context.Value)
	k8sClient, err := cmdutil.NewK8sClient(target.K8sConfig, cfg.Log.Kubernetes.APIWarnings)
	if err != nil {
		return err
	}
	rec, live, _, unreadable, err := query.ResolveInventory(ctx, k8sClient, target.Selector, target.Namespace, output.InstanceLogger(target.LogName))
	if err != nil {
		return err
	}
	instanceLog := output.InstanceLogger(rec.Name)

	// The first interrupt ends the move, which may take the instance back, and
	// a second one the process.
	moveCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	context.AfterFunc(moveCtx, stop)
	req := handoff.Request{
		Client: k8sClient, Record: rec, Before: handoff.NewObjects(rec, live, unreadable),
		ServiceAccount: flags.serviceAccount, Timeout: flags.timeout,
		Force: flags.force, DryRun: flags.dryRun,
		Say:     func(msg string) { instanceLog.Info(msg) },
		Checked: printCheck, Rights: output.Print,
		Build: func(ctx context.Context) (*render.Result, error) {
			return handoff.BuildRecord(ctx, render.RecordOpts{
				Record: rec, ClusterPlatform: platform.ClusterPlatformGetterFor(k8sClient.Dynamic), K8sConfig: target.K8sConfig, Config: cfg,
			})
		},
	}
	if flags.to == inventory.OwnerCLI {
		done, err := handoff.ToCLI(moveCtx, req)
		if err != nil {
			return err
		}
		if done.DryRun {
			reportDryRun(done, flags.to)
			return nil
		}
		reportToCLI(done, instanceLog)
		return nil
	}
	done, err := handoff.ToController(moveCtx, req)
	if err != nil {
		return withChanges(err, done, instanceLog)
	}
	if done.DryRun {
		reportDryRun(done, flags.to)
		return nil
	}
	reportToController(ctx, k8sClient, done, instanceLog)
	return nil
}

// checkMarks are the marks of the checks, in ASCII.
var checkMarks = map[handoff.CheckState]string{
	handoff.CheckPassed: "[x]", handoff.CheckAccepted: "[x]", handoff.CheckWarned: "[!]", handoff.CheckRefused: "[ ]",
}

func printCheck(check handoff.Check) {
	output.DetailLine(checkMarks[check.State] + " " + check.Text)
	for _, line := range check.Lines {
		output.DetailLine("      " + strings.ReplaceAll(line, "\n", "\n      "))
	}
}

// reportDryRun says what the move would do.
func reportDryRun(done *handoff.Outcome, to string) {
	name := done.Record.Name
	who := map[string]string{inventory.OwnerController: "The controller", inventory.OwnerCLI: "The CLI"}[to]
	switch {
	case !done.Already:
		output.Details(fmt.Sprintf("The move of %s can go ahead. Nothing was changed.", name))
	case to == inventory.OwnerCLI && done.Record.ControllerHolds():
		output.Details(fmt.Sprintf("The CLI looks after %s already. The command would remove the controller's finalizer. Nothing was changed.", name))
	default:
		output.Details(fmt.Sprintf("%s looks after %s already. Nothing was changed.", who, name))
	}
}

func reportToCLI(done *handoff.Outcome, instanceLog *log.Logger) {
	if done.Warning != "" {
		instanceLog.Warn(done.Warning)
	}
	if done.Already {
		output.Details(fmt.Sprintf("The CLI looks after %s already.", done.Record.Name))
		return
	}
	output.Details(fmt.Sprintf("The CLI looks after %s again. This command changed no object of it.", done.Record.Name))
}

// withChanges adds to the error of a failed move what the controller did to the
// objects before. done is nil when that is not known.
func withChanges(err error, done *handoff.Outcome, instanceLog *log.Logger) error {
	if done == nil {
		return err
	}
	if done.Warning != "" {
		instanceLog.Warn(done.Warning)
	}
	warnUnreadable(done.Changes, instanceLog)
	var exit *opmexit.ExitError
	if done.Changes.Any() && errors.As(err, &exit) {
		exit.Err = fmt.Errorf("%w\nObjects changed during the move: %s\n"+
			"The next 'opm instance apply' writes the objects of your version again", exit.Err, describeChanges(done.Changes))
	}
	return err
}

func warnUnreadable(changes handoff.Changes, instanceLog *log.Logger) {
	for _, u := range changes.Unreadable {
		instanceLog.Warn(output.FormatResourceLine(u.Entry.Kind, u.Entry.Namespace, u.Entry.Name, output.StatusCannotCheck), "error", u.Err)
	}
}

func reportToController(ctx context.Context, k8sClient *kubernetes.Client, done *handoff.Outcome, instanceLog *log.Logger) {
	rec := withPruneAnswer(ctx, k8sClient, done.Record)
	warnUnreadable(done.Changes, instanceLog)
	if message := rec.PruneMessage(); message != "" {
		instanceLog.Warn(message)
	}
	lead := fmt.Sprintf("The controller looks after %s now.", rec.Name)
	if done.Already {
		lead = fmt.Sprintf("The controller looks after %s already and has applied it.", rec.Name)
	}
	output.Details(strings.Join([]string{
		lead,
		describeChanges(done.Changes),
		describeDelete(ctx, k8sClient, rec),
		fmt.Sprintf("Back: opm instance handoff %s -n %s --to %s", rec.Name, rec.Namespace, inventory.OwnerCLI),
	}, "\n"))
}

// PruneAnswerWait bounds the wait for what the controller says about a delete.
// It writes that in a request of its own, a moment after its success. Tests
// shorten it.
var PruneAnswerWait = 3 * time.Second

// withPruneAnswer is rec, or a later read of it, with the answer whether a
// delete removes the objects. The answer can still be open when the wait ends.
func withPruneAnswer(ctx context.Context, k8sClient *kubernetes.Client, rec *inventory.Record) *inventory.Record {
	deadline := time.Now().Add(PruneAnswerWait)
	for {
		rec.JudgePrune(ctx, k8sClient, inventory.ReadNamespaceMarks(ctx, k8sClient, rec.Namespace))
		if !rec.PruneUnsettled() || time.Now().After(deadline) {
			return rec
		}
		time.Sleep(PruneAnswerWait / 10)
		now, err := inventory.GetRecord(ctx, k8sClient, rec.Name, rec.Namespace)
		if err != nil || now == nil || now.UID != rec.UID || inventory.ResolveOwnership(now) != inventory.ModeControllerOwned {
			return rec
		}
		rec = now
	}
}

// describeChanges says what the move did to the objects.
func describeChanges(c handoff.Changes) string {
	count := func(n int) string {
		if n == 0 {
			return "none"
		}
		return fmt.Sprint(n)
	}
	objects := fmt.Sprintf("%d objects", c.Objects)
	if c.Objects == 1 {
		objects = "1 object"
	}
	text := fmt.Sprintf("%s, %s created, %s deleted, %s restarted", objects, count(c.Created), count(c.Deleted), count(c.Restarted))
	if c.Replaced > 0 {
		text += fmt.Sprintf(", %d replaced", c.Replaced)
	}
	if n := len(c.Unreadable); n > 0 {
		text += fmt.Sprintf(", %d not checked", n)
	}
	return text + "."
}

// describeDelete says what a delete of the instance does while the controller
// has it.
func describeDelete(ctx context.Context, k8sClient *kubernetes.Client, rec *inventory.Record) string {
	if !rec.MayPrune() {
		return "A delete of the instance leaves its objects running, because " + rec.PruneReason() + "."
	}
	marked := marksAtDelete(ctx, k8sClient, rec)
	claims := controllerClaimsOf(rec, inventory.ReadModuleInstanceCRD(ctx, k8sClient)).outcome() + "."
	if rec.PruneUnsettled() {
		return "A delete of the instance may remove its objects" + marked + ", because the controller has not looked at the last change of the instance or its namespace yet" + claims
	}
	return "A delete of the instance removes its objects" + marked + ", because " + rec.PruneReason() + claims
}

// marksAtDelete says how many objects a delete leaves for their keep
// annotation, as the question of a delete does.
func marksAtDelete(ctx context.Context, k8sClient *kubernetes.Client, rec *inventory.Record) string {
	live, _, _, err := inventory.DiscoverResourcesFromInventory(ctx, k8sClient, rec)
	if err != nil {
		return ""
	}
	marked := len(kubernetes.JudgeDelete(live, rec.InstanceUUID, rec.PreviousInstanceUUID, true).Marked)
	support := inventory.KeepSupportOf(ctx, k8sClient, rec)
	if support.Known && !support.Knows {
		return ""
	}
	return exceptMarked(marked, support)
}
