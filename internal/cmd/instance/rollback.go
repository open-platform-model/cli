package instance

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/open-platform-model/cli/internal/cmdutil"
	"github.com/open-platform-model/cli/internal/config"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/output"
	"github.com/open-platform-model/cli/internal/platform"
	"github.com/open-platform-model/cli/internal/workflow/query"
	"github.com/open-platform-model/cli/internal/workflow/render"
	"github.com/open-platform-model/cli/internal/workflow/rollback"
)

// rollbackFlags are the flags of the rollback command.
type rollbackFlags struct {
	platform       string
	skipUnprovided bool
	dryRun         bool
	timeout        time.Duration
}

// NewInstanceRollbackCmd creates the instance rollback command.
func NewInstanceRollbackCmd(cfg *config.GlobalConfig) *cobra.Command {
	var (
		kf        cmdutil.K8sFlags
		namespace string
		flags     rollbackFlags
	)

	c := &cobra.Command{
		Use:   "rollback <name> <revision>",
		Short: "Bring an earlier version of an instance back with its values",
		Long: `Bring an earlier version of an instance back: the module, its version and its
values. 'opm instance history' shows the revisions that there are.

The version is built again from the ModuleInstance and the registry; the files of
the instance are not needed and not changed. So the next 'opm instance apply' of
them brings their version back, unless you change them first.

It is applied as 'opm instance apply' does it, with the same checks: what the
newer version added is deleted, and a PersistentVolumeClaim stays. Then the
command waits until the app is healthy. The version is a new revision, so you can
go forward again in the same way.

The contents of disks do not go back. When the newer version changed a database,
for example, the earlier one may not be able to read it. OPM cannot know that.
A one-time task of the earlier version runs again when it changed, as with every
apply.

An instance that the controller looks after is refused.

Exit codes: 0 when the app runs in that version and is healthy; 1 for a usage
error, when the version was applied and is not healthy in time, or when the apply
failed; 2 when it was refused and nothing changed; 3, 4 and 5 as listed in
'opm --help', and 5 also when there is no such revision.

Examples:
  # See what would change
  opm instance rollback shop 2 -n shop --dry-run

  # Bring revision 2 back
  opm instance rollback shop 2 -n shop`,
		Args: cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			number, err := strconv.ParseInt(args[1], 10, 64)
			if err != nil || number < 1 {
				return &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: fmt.Errorf(
					"%q is no revision: give a number from 1, as 'opm instance history %s' shows it", args[1], args[0])}
			}
			return runInstanceRollback(c.Context(), args[0], number, cfg, &kf, namespace, flags)
		},
	}

	kf.AddTo(c)
	c.Flags().StringVarP(&namespace, "namespace", "n", "", "Target namespace")
	c.Flags().StringVar(&flags.platform, "platform", "", "Platform module directory (overrides the cluster Platform)")
	c.Flags().BoolVar(&flags.skipUnprovided, "skip-unprovided", false, "Skip what needs a provider that the platform does not have")
	c.Flags().BoolVar(&flags.dryRun, "dry-run", false, "Show what would change, and change nothing")
	c.Flags().DurationVar(&flags.timeout, "timeout", inventory.DefaultReconcileTimeout, "How long to wait until the app is healthy")

	return c
}

func runInstanceRollback(ctx context.Context, identifier string, number int64, cfg *config.GlobalConfig, kf *cmdutil.K8sFlags, namespaceFlag string,
	flags rollbackFlags,
) error {
	if flags.platform != "" {
		if err := cmdutil.RequirePath("platform directory", flags.platform); err != nil {
			return err
		}
	}
	target, err := cmdutil.ResolveInstanceTarget(ctx, identifier, cfg, kf, namespaceFlag)
	if err != nil {
		return err
	}
	cmdutil.LogResolvedKubernetesConfig(target.Namespace, target.K8sConfig.Kubeconfig.Value, target.K8sConfig.Context.Value)
	client, err := cmdutil.NewK8sClient(target.K8sConfig, cfg.Log.Kubernetes.APIWarnings)
	if err != nil {
		return err
	}
	rec, err := query.ResolveRecord(ctx, client, target.Selector, target.Namespace, output.InstanceLogger(target.LogName))
	if err != nil {
		return err
	}
	if err := rollback.RequireList(ctx, client, rec); err != nil {
		return err
	}
	way, err := rollback.Plan(rec, number)
	if err != nil {
		return err
	}
	output.DetailLine(whereTo(way))
	output.DetailLine("The contents of disks do not go back.")

	done, err := rollback.Execute(ctx, rollback.Request{
		Client: client, Record: rec, Target: way, Log: output.InstanceLogger(rec.Name), Timeout: flags.timeout, DryRun: flags.dryRun,
		Build: render.RecordOpts{
			ClusterPlatform: platform.ClusterPlatformGetterFor(client.Dynamic), PlatformFlag: flags.platform, SkipUnprovided: flags.skipUnprovided,
			K8sConfig: target.K8sConfig, Config: cfg,
		},
	})
	if done != nil {
		output.DetailLine(whatChanged(done))
	}
	if err != nil {
		if done != nil && done.Revision != 0 {
			output.DetailLine(fmt.Sprintf("%s is revision %d now.", rec.Name, done.Revision))
		}
		return err
	}
	if flags.dryRun {
		output.DetailLine("Nothing was changed.")
		return nil
	}
	output.DetailLine(whereNow(rec.Name, way, done))
	return nil
}

func whereTo(way *rollback.Target) string {
	to := &way.To
	healthy := "healthy"
	if to.HealthyAt.IsZero() {
		healthy = "never seen healthy"
	}
	head := fmt.Sprintf("Going back from revision %d to %d", way.From.Number, to.Number)
	if way.From.Number == to.Number {
		head = fmt.Sprintf("Applying revision %d again, the newest one", to.Number)
	}
	return fmt.Sprintf("%s: %s, applied %s, %s.", head, to.ModuleVersion, to.AppliedAt.Format("2006-01-02"), healthy)
}

func whatChanged(done *rollback.Outcome) string {
	count := func(n int) string {
		if n == 0 {
			return "none"
		}
		return strconv.Itoa(n)
	}
	changed := fmt.Sprintf("%d objects changed", done.Changed)
	switch done.Changed {
	case 0:
		changed = "No object changed"
	case 1:
		changed = "1 object changed"
	}
	return fmt.Sprintf("%s, %s created, %s deleted.", changed, count(done.Created), count(done.Deleted))
}

func whereNow(name string, way *rollback.Target, done *rollback.Outcome) string {
	healthy := name + " is healthy. "
	switch done.Revision {
	case 0:
		return healthy + fmt.Sprintf("It runs the version of revision %d, and the record does not say so.", way.To.Number)
	case way.To.Number:
		return healthy + fmt.Sprintf("It is revision %d.", done.Revision)
	default:
		return healthy + fmt.Sprintf("It is revision %d now, the same as %d.", done.Revision, way.To.Number)
	}
}
