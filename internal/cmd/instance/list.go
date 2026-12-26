package instance

import (
	"context"
	"fmt"
	"strings"

	opmexit "github.com/open-platform-model/cli/internal/exit"

	"github.com/spf13/cobra"

	"github.com/open-platform-model/cli/internal/cmdutil"
	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
	"github.com/open-platform-model/cli/internal/workflow/query"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
)

const instanceListConcurrency = 5

// NewInstanceListCmd creates the instance list command.
func NewInstanceListCmd(cfg *config.GlobalConfig) *cobra.Command {
	var kf cmdutil.K8sFlags
	var namespace string
	var allNamespaces bool
	var outputFlag string

	c := &cobra.Command{
		Use:   "list",
		Args:  cmdutil.NoArgs,
		Short: "List deployed instances",
		Long: `List all deployed OPM instances in a namespace.

Examples:
  # List instances in the default namespace
  opm instance list

  # List instances in a specific namespace
  opm instance list -n production

  # List across all namespaces
  opm instance list -A`,
		RunE: func(c *cobra.Command, args []string) error {
			return runInstanceList(cfg, &kf, namespace, allNamespaces, outputFlag)
		},
	}

	kf.AddTo(c)
	c.Flags().StringVarP(&namespace, "namespace", "n", "", "Kubernetes namespace (default from config)")
	c.Flags().BoolVarP(&allNamespaces, "all-namespaces", "A", false, "List instances across all namespaces")
	c.Flags().StringVarP(&outputFlag, "output", "o", "table", "Output format (table, wide, yaml, json)")

	return c
}

func runInstanceList(cfg *config.GlobalConfig, kf *cmdutil.K8sFlags, namespaceFlag string, allNamespaces bool, outputFmt string) error {
	ctx := context.Background()

	outputFormat, valid := output.ParseFormat(outputFmt)
	if !valid || outputFormat == output.FormatDir {
		return &opmexit.ExitError{
			Code: opmexit.ExitGeneralError,
			Err:  fmt.Errorf("invalid output format %q (valid: table, wide, yaml, json)", outputFmt),
		}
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

	targetNamespace := k8sConfig.Namespace.Value
	if allNamespaces {
		targetNamespace = ""
	} else {
		if err := cmdutil.RequireNamespace(k8sConfig); err != nil {
			return err
		}
	}

	k8sClient, err := cmdutil.NewK8sClient(k8sConfig, cfg.Log.Kubernetes.APIWarnings)
	if err != nil {
		return err
	}

	inventories, err := inventory.ListRecords(ctx, k8sClient, targetNamespace)
	if err != nil {
		if allNamespaces && apierrors.IsForbidden(err) {
			return &opmexit.ExitError{
				Code:    opmexit.ExitPermissionDenied,
				Err:     fmt.Errorf("listing instances across all namespaces requires cluster-wide 'list' permission on moduleinstances.opmodel.dev: %w", err),
				Printed: true,
			}
		}
		return &opmexit.ExitError{Code: cmdutil.ExitCodeFromK8sError(err), Err: fmt.Errorf("listing instances: %w", err)}
	}

	return showInstanceList(ctx, k8sClient, inventories, outputFormat, k8sConfig.Namespace.Value, allNamespaces)
}

// notePackages says which apps a ModulePackage installs: they have no
// ModuleInstance, so the list does not hold them.
func notePackages(ctx context.Context, client *kubernetes.Client, namespace string, allNamespaces bool) {
	if allNamespaces {
		namespace = ""
	}
	if packages := inventory.PackageNames(ctx, client, namespace); len(packages) > 0 {
		output.Info(fmt.Sprintf("not listed: apps that a ModulePackage installs from a Flux source (%s); see: kubectl get modulepackage -A",
			strings.Join(packages, ", ")))
	}
}

// showInstanceList prints the listed instances. An empty result is a sentence
// in a table, and an empty list in json and yaml, which a script reads.
func showInstanceList(ctx context.Context, client *kubernetes.Client, inventories []*inventory.Record, format output.Format,
	namespace string, allNamespaces bool,
) error {
	if format == output.FormatTable || format == output.FormatWide {
		defer notePackages(ctx, client, namespace, allNamespaces)
	}
	if len(inventories) == 0 {
		switch {
		case format == output.FormatJSON || format == output.FormatYAML:
			return query.RenderInstanceListOutput([]query.InstanceSummary{}, format, allNamespaces)
		case allNamespaces:
			output.Println("No instances found")
		default:
			output.Println(fmt.Sprintf("No instances found in namespace %q", namespace))
		}
		return nil
	}

	summaries := query.EvaluateInstanceHealth(ctx, client, inventories, instanceListConcurrency, false)
	return query.RenderInstanceListOutput(summaries, format, allNamespaces)
}
