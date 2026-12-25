package cmdutil

import (
	"errors"
	"fmt"
	"os"
	"strings"

	opmexit "github.com/open-platform-model/cli/internal/exit"

	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
	"github.com/spf13/cobra"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// ParseManifestOutputFormat validates output formats supported by manifest writers.
func ParseManifestOutputFormat(outputFmt string) (output.Format, error) {
	outputFormat, valid := output.ParseFormat(outputFmt)
	if !valid || !output.IsManifestFormat(outputFormat) {
		return "", &opmexit.ExitError{
			Code: opmexit.ExitGeneralError,
			Err:  fmt.Errorf("invalid output format %q (valid: yaml, json)", outputFmt),
		}
	}
	return outputFormat, nil
}

// WriteManifestOutput writes manifests either to stdout or split files.
func WriteManifestOutput(resources []*unstructured.Unstructured, outputFormat output.Format, split bool, outDir, instanceName string) error {
	instanceLog := output.InstanceLogger(instanceName)
	if split {
		splitOpts := output.SplitOptions{OutDir: outDir, Format: outputFormat}
		if err := output.WriteSplitManifests(resources, splitOpts); err != nil {
			code := opmexit.ExitGeneralError
			var foreign *output.ForeignFilesError
			if errors.As(err, &foreign) {
				code = opmexit.ExitValidationError
			}
			return &opmexit.ExitError{Code: code, Err: fmt.Errorf("writing split manifests: %w", err)}
		}
		instanceLog.Info(fmt.Sprintf("wrote %d resources to %s", len(resources), outDir))
		if other := output.OtherManifests(resources, splitOpts); len(other) > 0 {
			instanceLog.Warn(fmt.Sprintf("%s also holds %d file(s) that this build did not write, and 'kubectl apply -f' would apply them too: %s",
				outDir, len(other), strings.Join(other, ", ")))
		}
		return nil
	}

	if len(resources) == 0 {
		instanceLog.Warn("the module renders no resources, so there is nothing to print")
	}
	manifestOpts := output.ManifestOptions{Format: outputFormat, Writer: os.Stdout}
	if err := output.WriteManifests(resources, manifestOpts); err != nil {
		return &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: fmt.Errorf("writing manifests: %w", err)}
	}
	return nil
}

// FormatApplySummary builds a human-readable summary of apply results.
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

// WarnOutDirIgnored says that --out-dir does nothing without --split, for a
// command that has both flags.
func WarnOutDirIgnored(c *cobra.Command, split bool) {
	if !split && c.Flags().Changed("out-dir") {
		output.Warn("--out-dir has no effect without --split; the manifests go to standard output")
	}
}
