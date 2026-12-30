package controllercmd

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/open-platform-model/cli/internal/cmdutil"
	"github.com/open-platform-model/cli/internal/config"
	ctrllib "github.com/open-platform-model/cli/internal/controller"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/output"
)

// NewControllerUninstallCmd creates the controller uninstall command.
func NewControllerUninstallCmd(cfg *config.GlobalConfig) *cobra.Command {
	var kf cmdutil.K8sFlags
	var removeFinalizersFlag bool
	var timeoutFlag time.Duration

	c := &cobra.Command{
		Use:   "uninstall",
		Short: "Remove the opm-controller from a cluster",
		Long: `Delete every object the controller's instance record (ModuleInstance
opm-controller in opm-system) lists, then the record, except the CRDs
and the controller's Namespace — those remain for a deliberate, separate
'kubectl delete crd' once you're sure no ModuleInstance data is still needed.
An object that no longer carries the instance's identity, or whose
opmodel.dev/adopt annotation names another instance, is left behind.
An object with the annotation opmodel.dev/keep=true is kept and counted
apart. When that is the controller's own Deployment, --remove-finalizers
stops before it changes any ModuleInstance.

With no record, uninstall deletes nothing: run 'opm controller install' first,
so the running controller is recorded.

Refuses to proceed while any ModuleInstance still carries the controller's
cleanup finalizer: deleting the controller out from under it would orphan its
workload without the controller ever running cleanup. --remove-finalizers
overrides this: it deletes the controller's Deployment first, waits
until the Deployment and its pods are gone, then strips just that
finalizer (leaving any other finalizers intact) and deletes the rest.
The instance's resources become unmanaged. A running controller would
put the finalizer back, hence the order. If the controller is still
there after --timeout, no ModuleInstance is changed and the command can
be run again.

Examples:
  # Remove the controller (refuses if any ModuleInstance is still active)
  opm controller uninstall

  # Remove the controller, orphaning any still-active ModuleInstances
  opm controller uninstall --remove-finalizers`,
		Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			return runControllerUninstall(cfg, &kf, ctrllib.UninstallOptions{
				RemoveFinalizers: removeFinalizersFlag,
				Timeout:          timeoutFlag,
			})
		},
	}

	kf.AddTo(c)
	c.Flags().BoolVar(&removeFinalizersFlag, "remove-finalizers", false,
		"Strip the controller's cleanup finalizer from active ModuleInstances and proceed")
	c.Flags().DurationVar(&timeoutFlag, "timeout", inventory.DefaultReconcileTimeout,
		"Bound on the --remove-finalizers wait for the controller to stop")

	return c
}

func runControllerUninstall(cfg *config.GlobalConfig, kf *cmdutil.K8sFlags, opts ctrllib.UninstallOptions) error {
	ctx := context.Background()

	k8sConfig, err := config.ResolveKubernetes(config.ResolveKubernetesOptions{
		Config:         cfg,
		KubeconfigFlag: kf.Kubeconfig,
		ContextFlag:    kf.Context,
	})
	if err != nil {
		return &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: fmt.Errorf("resolving kubernetes config: %w", err)}
	}
	cmdutil.LogResolvedKubernetesConfig("", k8sConfig.Kubeconfig.Value, k8sConfig.Context.Value)

	k8sClient, err := cmdutil.NewK8sClient(k8sConfig, cfg.Log.Kubernetes.APIWarnings)
	if err != nil {
		return err
	}

	output.Info("uninstalling opm-controller")

	result, err := ctrllib.Uninstall(ctx, k8sClient, opts)
	if err != nil {
		var guardErr *ctrllib.FinalizerGuardError
		var noRecord *ctrllib.NoRecordError
		var notDeleted *ctrllib.NotDeletedError
		if errors.As(err, &guardErr) || errors.As(err, &noRecord) || errors.As(err, &notDeleted) {
			return &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: err}
		}
		return &opmexit.ExitError{Code: cmdutil.ExitCodeFromK8sError(err), Err: err}
	}

	if len(result.Errors) > 0 {
		output.Warn(fmt.Sprintf("%d resource(s) had errors", len(result.Errors)))
		for _, e := range result.Errors {
			output.Error(e.Error())
		}
		return &opmexit.ExitError{
			Code:    opmexit.ExitGeneralError,
			Err:     fmt.Errorf("%d resource(s) failed to delete", len(result.Errors)),
			Printed: true,
		}
	}

	reportUninstalled(result.Deleted, result.LeftBehind, result.Kept)
	return nil
}

// reportUninstalled closes a successful uninstall.
func reportUninstalled(deleted, leftBehind, kept int) {
	counts := fmt.Sprintf("%d resource(s) deleted, %d left behind", deleted, leftBehind)
	if kept > 0 {
		counts += fmt.Sprintf(", %d kept", kept)
	}
	output.Println(output.FormatCheckmark("opm-controller uninstalled (" + counts + ")"))
	output.Details(uninstallLeaves)
}

// uninstallLeaves says what an uninstall does not remove, so that nobody reads
// the Platform's last status as a running controller.
const uninstallLeaves = "The CustomResourceDefinitions, your Platform and your instances stay. With no controller, their status\n" +
	"no longer changes. See them with:  kubectl get platform,moduleinstance -A"
