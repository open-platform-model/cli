package instance

import (
	"context"
	"fmt"
	"time"

	opmexit "github.com/open-platform-model/cli/internal/exit"

	"github.com/spf13/cobra"

	"github.com/open-platform-model/library/opm/k8s/revisions"

	"github.com/open-platform-model/cli/internal/cmdutil"
	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/output"
	"github.com/open-platform-model/cli/internal/platform"
	workflowapply "github.com/open-platform-model/cli/internal/workflow/apply"
	"github.com/open-platform-model/cli/internal/workflow/render"
)

// NewInstanceApplyCmd creates the instance apply command.
func NewInstanceApplyCmd(cfg *config.GlobalConfig) *cobra.Command {
	var rff cmdutil.InstanceFileFlags
	var kf cmdutil.K8sFlags
	var namespace string

	var (
		dryRunFlag     bool
		createNSFlag   bool
		noPruneFlag    bool
		deleteDataFlag bool
		forceFlag      bool
		rolledBackFlag bool
		waitFlag       bool
		timeoutFlag    time.Duration
	)

	c := &cobra.Command{
		Use:   "apply <instance.cue>",
		Short: "Deploy instance to cluster",
		Long: `Deploy an OPM instance file to a Kubernetes cluster using server-side apply.

Apply records what it deployed in a ModuleInstance custom resource, so the
ModuleInstance CRD must be installed first (run 'opm controller install
--crds-only'). Apply fails fast with a hint if it is missing or out of date.

Apply does not register providers. A TransformerRegistration in the render is
left out, with a warning: the software is installed, but instances cannot use
it as a provider until the controller installs the instance. When a
registration of the instance serves the platform already, apply refuses with
exit code 2 and writes nothing. No flag lifts the refusal.

Before the first write, apply sends every object to the cluster as a
server-side dry run. When the cluster refuses one, apply stops with exit code 1
and writes nothing. When all that is in the way is a list entry that kubectl or
the controller changed, such as a port, apply takes it back, names it and goes
on. A finished one-time task (Job) of the instance that changed is deleted and
created again, so it runs again; a task that still runs is never touched, and
the apply stops.

Pruning keeps PersistentVolumeClaims: a claim the module no longer renders
stays in the cluster and in the inventory, is listed with the status "kept",
and does not fail the apply. Pass --delete-data to prune such claims and the
data on them; a claim kept by an earlier apply is pruned then too. On a
controller-managed instance the controller decides what is pruned: a controller
that has spec.dataPolicy keeps PersistentVolumeClaims unless that field of the
instance is Delete, an older controller prunes them, and --delete-data does not
change either.

Pruning also keeps an object with the annotation opmodel.dev/keep=true, a
PersistentVolumeClaim also with --delete-data. It is listed with the status
"kept" and leaves the inventory, unless --no-prune is set.

The annotations of the namespace change nothing for an instance that the CLI
applies. Apply warns when opmodel.dev/suspend suspends the namespace, and before
it removes resources that opmodel.dev/prune protects. For a controller-managed
instance in a suspended namespace apply writes the change and warns: the
controller applies nothing until the annotation is gone, so the wait for it ends
with exit code 1. A user who may not read the namespace gets no warning.

The controller applies the module and its values. Apply warns of each field
that only the files of a controller-managed instance set beside the values,
such as a memory limit, because the controller will not apply it. It applies
nothing and exits 2, also with --force and on a dry run, when such a field is the
annotation opmodel.dev/keep=true of an object that nobody marked by hand: a
delete would remove that object. Set the mark in the module or with
'kubectl annotate'.

On a controller-managed instance whose controller prunes (status.prune, or
spec.prune when the controller does not report it), apply also refuses --no-prune
(exit code 2), and values that render nothing need --force. The same holds while
it is not known yet whether the controller prunes, as right after its upgrade.
The dry run lists what the controller would remove. --platform changes only the local render
there, and apply warns about it.

When the version changes, apply builds the instance a second time from its module
and its values alone, as 'opm instance rollback' would later. It says when that
does not give the same objects, for example because the files also set a memory
limit: that version can come back only from its files.

Apply stops with exit code 2, before anything is written, when the files still
hold a version that somebody went back from with 'opm instance rollback'. It
does so each time, also in a dry run, until they change. Pass
--allow-rolled-back to apply that version again.

Apply is also refused with exit code 2, before anything is written, when a
StatefulSet of the new version would mount another disk than the one that holds
its data, so that the app would start empty. The message names both claims and
what to do. No flag lifts it, and --dry-run shows the same.

When somebody moves the instance to the controller while apply runs, the move
stands: apply records and prunes nothing from then on, names the objects it
created that no record lists, and exits with code 1. Run it again to give this
version to the controller.

Apply is refused with exit code 2 when a ModulePackage in the namespace installs
the same instance already.

Arguments:
  instance.cue    Path to the instance .cue file (required)

Examples:
  # Apply an instance file
  opm instance apply ./jellyfin_instance.cue

  # Apply and block until every resource is healthy (or --timeout runs out)
  opm instance apply ./jellyfin_instance.cue --wait --timeout 10m

  # Dry run (skips the cluster gates; no CRD required)
  opm instance apply ./jellyfin_instance.cue --dry-run`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return runInstanceApply(args[0], cfg, &rff, &kf, namespace, applyFlags{
				DryRun:     dryRunFlag,
				CreateNS:   createNSFlag,
				NoPrune:    noPruneFlag,
				DeleteData: deleteDataFlag,
				Force:      forceFlag,
				RolledBack: rolledBackFlag,
				Wait:       waitFlag,
				Timeout:    timeoutFlag,
			})
		},
	}

	rff.AddTo(c)
	kf.AddTo(c)
	c.Flags().StringVarP(&namespace, "namespace", "n", "", renderNamespaceFlagHelp)
	c.Flags().BoolVar(&dryRunFlag, "dry-run", false, "Server-side dry run (no changes made); skips objects whose CustomResourceDefinition or namespace the apply creates, which the server cannot validate yet")
	c.Flags().BoolVar(&createNSFlag, "create-namespace", false, "Create target namespace if it does not exist")
	c.Flags().BoolVar(&noPruneFlag, "no-prune", false, "Skip stale resource pruning")
	c.Flags().BoolVar(&deleteDataFlag, "delete-data", false, cmdutil.DeleteDataPruneFlagHelp)
	c.MarkFlagsMutuallyExclusive("no-prune", "delete-data")
	c.Flags().BoolVar(&forceFlag, "force", false, "Allow empty render to prune all previously tracked resources")
	c.Flags().BoolVar(&rolledBackFlag, "allow-rolled-back", false, "Apply a version again that somebody went back from")
	c.Flags().BoolVar(&waitFlag, "wait", false,
		"Wait until every applied resource is healthy before returning (skipped on --dry-run; controller-managed instances always wait for the controller)")
	c.Flags().DurationVar(&timeoutFlag, "timeout", inventory.DefaultReconcileTimeout,
		"Bound on the CustomResourceDefinition establish wait (counted from the start of the apply), on the --wait readiness wait, and on the controller-reconcile wait (controller-managed instances)")

	return c
}

// applyFlags carries the apply command's behavior flags.
type applyFlags struct {
	DryRun   bool
	CreateNS bool
	NoPrune  bool
	// DeleteData is --delete-data: prune stale PersistentVolumeClaims too.
	DeleteData bool
	Force      bool
	// RolledBack is --allow-rolled-back.
	RolledBack bool
	Wait       bool
	Timeout    time.Duration
}

// runInstanceApply executes the instance apply command.
func runInstanceApply(instanceFile string, cfg *config.GlobalConfig, rff *cmdutil.InstanceFileFlags, kf *cmdutil.K8sFlags, namespaceFlag string,
	flags applyFlags) error {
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

	// Cluster client before render: apply resolves its platform from the
	// cluster Platform CR by default (enhancement 0006).
	k8sClient, err := cmdutil.NewK8sClient(k8sConfig, cfg.Log.Kubernetes.APIWarnings)
	if err != nil {
		return err
	}

	result, err := render.FromInstanceFile(ctx, render.InstanceFileOpts{
		InstanceFilePath: instanceFile,
		ModuleCommand:    "opm module apply",
		ValuesFiles:      rff.Values,
		PlatformFlag:     rff.Platform,
		ClusterPlatform:  platform.ClusterPlatformGetterFor(k8sClient.Dynamic),
		SkipUnprovided:   rff.SkipUnprovided,
		K8sConfig:        k8sConfig,
		Config:           cfg,
	})
	if err != nil {
		return err
	}

	render.ShowOutput(result, render.ShowOutputOpts{Verbose: cfg.Flags.Verbose})

	instanceLog := output.InstanceLogger(result.Instance.Name)

	return workflowapply.Execute(ctx, workflowapply.Request{
		Result:    result,
		K8sClient: k8sClient,
		Log:       instanceLog,
		WithoutFiles: func(ctx context.Context) (*render.Result, error) {
			return render.WithoutFiles(ctx, result, render.RecordOpts{K8sConfig: k8sConfig, Config: cfg})
		},
		FromRevision: func(ctx context.Context, version revisions.Revision) (*render.Result, error) {
			return render.FromRevision(ctx, result, version, render.RecordOpts{K8sConfig: k8sConfig, Config: cfg, SkipUnprovided: rff.SkipUnprovided})
		},
		Options: workflowapply.Options{
			DryRun:                 flags.DryRun,
			CreateNS:               flags.CreateNS,
			NoPrune:                flags.NoPrune,
			DeleteData:             flags.DeleteData,
			Force:                  flags.Force,
			AllowRolledBack:        flags.RolledBack,
			Wait:                   flags.Wait,
			Timeout:                flags.Timeout,
			SkipUnprovided:         rff.SkipUnprovided,
			Platform:               rff.Platform,
			WarnUnrecorded:         true,
			SuccessUpToDateMessage: "Instance up to date",
			SuccessAppliedMessage:  "Instance applied",
		},
	})
}
