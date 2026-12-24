package instance

import (
	"context"

	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"

	"github.com/spf13/cobra"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/cli/internal/cmdutil"
	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
	"github.com/open-platform-model/cli/internal/workflow/query"
)

// NewInstanceStatusCmd creates the instance status command.
func NewInstanceStatusCmd(cfg *config.GlobalConfig) *cobra.Command {
	var kf cmdutil.K8sFlags
	var namespace string

	var (
		outputFlag  string
		detailsFlag bool
	)

	c := &cobra.Command{
		Use:   "status <file|name|uuid>",
		Short: "Show resource status for an instance",
		Long: `Show status of resources deployed by an OPM instance.

For a controller-managed instance the Ready condition of its ModuleInstance
decides the status: a failed or not yet reconciled change reads as NotReady,
with the reason, whatever still runs from an earlier apply.

The exit code carries the verdict, so a pipeline can act on it without
reading the output:

  0  every tracked resource is healthy
  1  usage error, or the instance record could not be read for another reason
  2  a resource is not ready, or a tracked resource could not be read; also
     when the controller does not report a controller-managed instance ready
  3  the cluster could not be reached (or, for a file argument, the registry)
  4  permission denied
  5  the instance or its resources were not found, or the file argument

Arguments:
  file         Path to an instance.cue file or directory containing one.
               The instance name and namespace are read from the file's metadata.
               --namespace overrides the namespace found in the file.
  name         Instance name (use -n / --namespace to scope by namespace).
  uuid         Instance UUID.

Examples:
  # Identify by instance.cue file in the current directory
  opm instance status .

  # Identify by instance.cue file path
  opm instance status ./instances/jellyfin/instance.cue

  # Identify by name
  opm instance status jellyfin -n media

  # Wide output
  opm instance status jellyfin -n media -o wide`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return runInstanceStatus(c.Context(), args[0], cfg, &kf, namespace, outputFlag, detailsFlag)
		},
	}

	kf.AddTo(c)
	c.Flags().StringVarP(&namespace, "namespace", "n", "", "Target namespace (default: from config)")
	c.Flags().StringVarP(&outputFlag, "output", "o", "table", "Output format (table, wide, yaml, json)")
	c.Flags().BoolVar(&detailsFlag, "details", false, "Show pod-level diagnostics for unhealthy workloads")

	return c
}

func runInstanceStatus(ctx context.Context, identifier string, cfg *config.GlobalConfig, kf *cmdutil.K8sFlags, namespaceFlag, outputFmt string, verbose bool) error {
	target, err := cmdutil.ResolveInstanceTarget(ctx, identifier, cfg, kf, namespaceFlag)
	if err != nil {
		return err
	}

	cmdutil.LogResolvedKubernetesConfig(target.Namespace, target.K8sConfig.Kubeconfig.Value, target.K8sConfig.Context.Value)

	logName := target.LogName
	instanceLog := output.InstanceLogger(logName)

	outputFormat, err := query.ParseStatusOutputFormat(outputFmt)
	if err != nil {
		return err
	}

	k8sClient, err := cmdutil.NewK8sClient(target.K8sConfig, cfg.Log.Kubernetes.APIWarnings)
	if err != nil {
		instanceLog.Error("connecting to cluster", "error", err)
		return err
	}

	inv, liveResources, missingEntries, unreadable, err := query.ResolveInventory(ctx, k8sClient, target.Selector, target.Namespace, instanceLog)
	if err != nil {
		return err
	}
	logName = target.Selector.LogName()

	return showInstanceStatus(ctx, k8sClient, target.Namespace, target.Selector, outputFormat, verbose,
		inv, liveResources, missingEntries, unreadable, logName)
}

// showInstanceStatus warns about each tracked resource discovery could not
// read, then prints the status table. The unreadable resources become Unknown
// rows, so the instance is not ready and the command exits 2.
func showInstanceStatus(ctx context.Context, k8sClient *kubernetes.Client, namespace string, rsf *cmdutil.InstanceSelectorFlags,
	outputFormat output.Format, verbose bool, inv *inventory.Record, liveResources []*unstructured.Unstructured,
	missingEntries []k8sinventory.Entry, unreadable []inventory.UnreadableEntry, logName string) error {
	query.WarnUnreadable(output.InstanceLogger(logName), unreadable)
	statusOpts := query.BuildStatusOptions(namespace, rsf, outputFormat, verbose, inv, liveResources, missingEntries, unreadable)
	return query.PrintInstanceStatus(ctx, k8sClient, statusOpts, logName)
}
