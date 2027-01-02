package modulecmd

import (
	"context"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/open-platform-model/library/opm/k8s/revisions"

	"github.com/open-platform-model/cli/internal/cmdutil"
	"github.com/open-platform-model/cli/internal/config"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/output"
	"github.com/open-platform-model/cli/internal/platform"
	workflowapply "github.com/open-platform-model/cli/internal/workflow/apply"
	"github.com/open-platform-model/cli/internal/workflow/render"
)

// NewModuleApplyCmd creates the module apply command.
//
// `opm module apply` deploys a module package directly to a Kubernetes cluster
// via the synthetic `#ModuleInstance` flow. It is the deploy counterpart to
// `opm module build`. After the render stage, behavior is identical to
// `opm instance apply` — inventory, prune, dry-run, and ownership semantics
// all apply to the synthesized instance.
func NewModuleApplyCmd(cfg *config.GlobalConfig) *cobra.Command {
	var rf cmdutil.RenderFlags
	var kf cmdutil.K8sFlags
	var versionFlag string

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
		Use:   "apply [path | module-path]",
		Short: "Deploy a module to a cluster via synthetic instance",
		Long: `Deploy an OPM module to a Kubernetes cluster by synthesizing a
#ModuleInstance around it and applying the result. The module is a package
directory on disk or a published module named by its module path. Values come
from the module's debugValues (default) or from -f/--values files. debugValues
are the module author's test values: apply warns when it deploys them, and
'opm instance init' writes an editable instance package instead.

A published module is fetched from the registry at the version --version
selects (v1: newest in major 1; 1.1.0: that release; none: newest release of
the highest major built on this CLI's core), resolved before the cluster is
contacted.

The synthetic instance defaults to "<module>-debug". --name and --namespace
participate in instance identity (different values produce different instances,
each with its own ModuleInstance CR). The ModuleInstance CRD must be installed
first (run 'opm controller install --crds-only').

The namespace is that of --namespace, else OPM_NAMESPACE, else
kubernetes.namespace of the config file, else "default". When it comes from
the config file, the instance is not there and one of the same name is in
"default", apply refuses with exit code 2 and writes nothing: -n default
updates the one that runs, -n <namespace> installs a new one. For persistent deploys, author
an instance.cue file and use 'opm instance apply' instead.

When switching from 'opm module apply' to 'opm instance apply' (or vice versa)
with a different instance name, delete the previous instance first to avoid
orphan inventory:

  opm instance delete <module>-debug

Apply does not register providers. A TransformerRegistration in the render is
left out, with a warning: the software is installed, but instances cannot use
it as a provider until the controller installs the instance. When a
registration of the instance serves the platform already, apply refuses with
exit code 2 and writes nothing. No flag lifts the refusal.

Apply stops with exit code 2, before anything is written, when the module and
its values are a version that somebody went back from with 'opm instance
rollback'. It does so each time, also in a dry run, until they change. Pass
--allow-rolled-back to apply that version again.

Apply is refused with exit code 2, before anything is written, when a
StatefulSet of the new version would mount another disk than the one that holds
its data, so that the app would start empty. The message names both claims and
what to do. No flag lifts it, and --dry-run shows the same.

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

On a controller-managed instance whose controller prunes (status.prune, or
spec.prune when the controller does not report it), apply also refuses --no-prune
(exit code 2), and values that render nothing need --force. The same holds while
it is not known yet whether the controller prunes, as right after its upgrade.
The dry run lists what the controller would remove. --platform changes only the local render
there, and apply warns about it.

Apply is refused with exit code 2 when a ModulePackage in the namespace installs
the same instance already.

Arguments:
  path          Module package directory (default: current directory).
                "." or a ./, ../ or absolute path is always a directory.
  module-path   Published module path without a major, e.g.
                opmodel.dev/modules/web_app

Examples:
  # Apply the current module using debugValues
  opm module apply

  # Apply with a custom synthetic instance name
  opm module apply ./my-module --name my-debug

  # Apply and block until every resource is healthy (or --timeout runs out)
  opm module apply ./my-module --wait --timeout 10m

  # Dry run against a specific namespace
  opm module apply ./my-module -n staging --dry-run

  # Apply the newest v1 release of a published module
  opm module apply opmodel.dev/modules/web_app --version v1 --name hello -n demo`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			return runModuleApply(args, cfg, &rf, &kf, applyOpts{
				version: versionFlag,
				dryRun:  dryRunFlag, createNS: createNSFlag, noPrune: noPruneFlag, force: forceFlag,
				deleteData: deleteDataFlag, rolledBack: rolledBackFlag,
				wait: waitFlag, timeout: timeoutFlag,
			})
		},
	}

	rf.AddTo(c)
	addInstanceNameFlag(c, &rf)
	kf.AddTo(c)
	c.Flags().StringVar(&versionFlag, "version", "", versionFlagHelp)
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

// applyOpts are the module apply flags beyond the shared render and
// Kubernetes flag sets.
type applyOpts struct {
	version                          string
	dryRun, createNS, noPrune, force bool
	// deleteData is --delete-data: prune stale PersistentVolumeClaims too.
	deleteData bool
	// rolledBack is --allow-rolled-back.
	rolledBack bool
	wait       bool
	timeout    time.Duration
}

// debugValuesWarning is printed whenever module apply deploys the module's
// debugValues, from a local directory and a published module alike.
const debugValuesWarning = "applying the module's debugValues, the author's test values; review them before a real deployment, or write an editable instance package with 'opm instance init'"

// renderModule renders a module; a test stands in for it, since the real one
// needs a registry.
var renderModule = render.FromModule

// runModuleApply executes the module apply command.
func runModuleApply(args []string, cfg *config.GlobalConfig, rf *cmdutil.RenderFlags, kf *cmdutil.K8sFlags, opts applyOpts) error {
	ctx := context.Background()

	// Resolution precedes every cluster contact: a module that cannot be
	// resolved never reaches kubeconfig or the apiserver.
	moduleArg, err := cmdutil.ResolveModuleArg(ctx, cfg, args, opts.version, "apply")
	if err != nil {
		return err
	}
	if len(rf.Values) == 0 {
		output.Warn(debugValuesWarning)
	}

	k8sConfig, err := config.ResolveKubernetes(config.ResolveKubernetesOptions{
		Config:         cfg,
		KubeconfigFlag: kf.Kubeconfig,
		ContextFlag:    kf.Context,
		NamespaceFlag:  rf.Namespace,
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

	result, err := renderModule(ctx, render.ModuleOpts{
		ModulePath:      moduleArg.Dir,
		Published:       moduleArg.Published,
		ValuesFiles:     rf.Values,
		Name:            rf.InstanceName,
		Namespace:       configNamespace(k8sConfig),
		PlatformFlag:    rf.Platform,
		ClusterPlatform: platform.ClusterPlatformGetterFor(k8sClient.Dynamic),
		SkipUnprovided:  rf.SkipUnprovided,
		K8sConfig:       k8sConfig,
		Config:          cfg,
	})
	if err != nil {
		return err
	}

	if err := refuseSecondCopy(ctx, k8sClient, k8sConfig, result.Instance.Name); err != nil {
		return err
	}

	render.ShowOutput(result, render.ShowOutputOpts{Verbose: cfg.Flags.Verbose})

	instanceLog := output.InstanceLogger(result.Instance.Name)

	return workflowapply.Execute(ctx, workflowapply.Request{
		Result:    result,
		K8sClient: k8sClient,
		Log:       instanceLog,
		FromRevision: func(ctx context.Context, version revisions.Revision) (*render.Result, error) {
			return render.FromRevision(ctx, result, version, render.RecordOpts{K8sConfig: k8sConfig, Config: cfg, SkipUnprovided: rf.SkipUnprovided})
		},
		Options: workflowapply.Options{
			DryRun:                 opts.dryRun,
			CreateNS:               opts.createNS,
			NoPrune:                opts.noPrune,
			DeleteData:             opts.deleteData,
			Force:                  opts.force,
			AllowRolledBack:        opts.rolledBack,
			Wait:                   opts.wait,
			Timeout:                opts.timeout,
			SkipUnprovided:         rf.SkipUnprovided,
			Platform:               rf.Platform,
			WarnUnrecorded:         true,
			SuccessUpToDateMessage: "Instance up to date",
			SuccessAppliedMessage:  "Instance applied",
		},
	})
}
