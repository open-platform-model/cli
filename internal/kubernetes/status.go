package kubernetes

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/library/opm/k8s/health"

	"github.com/open-platform-model/cli/internal/output"
)

// MissingResource identifies a resource that is tracked in the inventory but
// no longer exists on the cluster. Passed from the command layer (which fetches
// the inventory) into GetModuleStatus so that "Missing" entries appear in the output.
type MissingResource struct {
	Kind      string
	Namespace string
	Name      string
	// Finished says that the object is a Job the cluster deleted after it
	// finished, as the record shows: it is complete, not missing.
	Finished bool
}

// StatusOptions configures a status operation.
type StatusOptions struct {
	// Namespace is the target namespace for resource lookup.
	Namespace string

	// InstanceName is the instance name.
	// Mutually exclusive with InstanceID.
	InstanceName string

	// InstanceID is the instance identity UUID for discovery.
	// Mutually exclusive with InstanceName.
	InstanceID string

	// Version is the module version, sourced from inv.Changes[latest].Source.Version.
	// Empty for local modules.
	Version string

	// Owner is the effective owner of the instance from inventory provenance.
	Owner string

	// ComponentMap maps "Kind/Namespace/Name" to component name, built from inventory entries.
	ComponentMap map[string]string

	// OutputFormat is the desired output format (table, yaml, json, wide).
	OutputFormat output.Format

	// InventoryLive is the list of live resources pre-fetched from the inventory
	// by the caller. When empty or nil, GetInstanceStatus returns
	// noResourcesFoundError (unless MissingResources or UnreadableResources is
	// non-empty).
	InventoryLive []*unstructured.Unstructured

	// MissingResources is the list of resources tracked in the inventory that
	// no longer exist on the cluster. These are shown with "Missing" status.
	MissingResources []MissingResource

	// UnreadableResources is the list of tracked resources whose read failed
	// with an error other than NotFound. They are shown with "Unknown" status,
	// which is not healthy, so the instance is not ready.
	UnreadableResources []UnreadableResource

	// Recorded says that a ModuleInstance record was read, so that tracking
	// no resource is a state of the instance and not "not found".
	Recorded bool

	// Controller is the controller's verdict on a controller-managed
	// instance; nil for one the CLI applies.
	Controller *ControllerStatus

	// Unfinished says that the last apply of the CLI did not finish, so that
	// what the record lists is not the whole instance.
	Unfinished bool

	// Wide enables extraction of workload-specific wide info (replicas, image).
	Wide bool

	// Verbose enables pod-level diagnostics for unhealthy workloads.
	Verbose bool
}

// resourceHealth contains health information for a single resource.
type resourceHealth struct {
	// Kind is the Kubernetes resource kind.
	Kind string `json:"kind" yaml:"kind"`
	// Name is the resource name.
	Name string `json:"name" yaml:"name"`
	// Namespace is the resource namespace.
	Namespace string `json:"namespace" yaml:"namespace"`
	// Component is the source component name (from inventory).
	Component string `json:"component,omitempty" yaml:"component,omitempty"`
	// Status is the evaluated health status.
	Status health.Status `json:"status" yaml:"status"`
	// Age is the human-readable age of the resource.
	Age string `json:"age" yaml:"age"`
	// Wide holds extra workload-specific info (replicas, image), populated when Wide mode is on.
	Wide *wideInfo `json:"wide,omitempty" yaml:"wide,omitempty"`
	// Verbose holds pod-level diagnostics, populated when Verbose mode is on.
	Verbose *verboseInfo `json:"verbose,omitempty" yaml:"verbose,omitempty"`
}

// wideInfo holds workload-specific wide-format info extracted from the unstructured resource.
type wideInfo struct {
	Replicas string `json:"replicas,omitempty" yaml:"replicas,omitempty"` // "3/3", "10Gi (Bound)"
	Image    string `json:"image,omitempty" yaml:"image,omitempty"`       // "nginx:1.25", "app.local"
}

// verboseInfo holds pod-level diagnostics for a workload resource.
type verboseInfo struct {
	Pods []podInfo `json:"pods,omitempty" yaml:"pods,omitempty"`
}

// podInfo holds status info for a single pod.
type podInfo struct {
	Name     string `json:"name" yaml:"name"`
	Phase    string `json:"phase" yaml:"phase"` // Running, Pending, Failed
	Ready    bool   `json:"ready" yaml:"ready"`
	Reason   string `json:"reason,omitempty" yaml:"reason,omitempty"` // OOMKilled, ImagePullBackOff
	Restarts int    `json:"restarts" yaml:"restarts"`
}

// statusSummary contains aggregate resource counts.
type statusSummary struct {
	Total    int `json:"total" yaml:"total"`
	Ready    int `json:"ready" yaml:"ready"`
	NotReady int `json:"notReady" yaml:"notReady"`
}

// StatusResult contains the full status output.
type StatusResult struct {
	// InstanceName is the human-readable instance name.
	InstanceName string `json:"instanceName" yaml:"instanceName"`
	// Version is the module version (empty for local modules).
	Version string `json:"version,omitempty" yaml:"version,omitempty"`
	// Owner is the effective owner of the instance.
	Owner string `json:"owner" yaml:"owner"`
	// Namespace is the Kubernetes namespace.
	Namespace string `json:"namespace" yaml:"namespace"`
	// Resources is the list of resource health statuses.
	Resources []resourceHealth `json:"resources" yaml:"resources"`
	// AggregateStatus is the overall module health.
	AggregateStatus health.Status `json:"aggregateStatus" yaml:"aggregateStatus"`
	// Summary contains aggregate resource counts.
	Summary statusSummary `json:"summary" yaml:"summary"`
	// Controller is what the controller reports about a controller-managed
	// instance.
	Controller *ControllerStatus `json:"controller,omitempty" yaml:"controller,omitempty"`
	// LastApplyUnfinished says that the last apply of the CLI did not finish.
	LastApplyUnfinished bool `json:"lastApplyUnfinished,omitempty" yaml:"lastApplyUnfinished,omitempty"`
}

// GetInstanceStatus evaluates health for all resources tracked in opts.InventoryLive.
// Returns noResourcesFoundError when no resources are present and no missing or
// unreadable entries exist.
//
// opts.InventoryLive contains the live resources fetched from the inventory by the
// caller. opts.MissingResources contains entries tracked in inventory that no longer exist
// on the cluster; these are appended with "Missing" status. opts.UnreadableResources
// contains entries whose read failed; these are appended with "Unknown" status.
func GetInstanceStatus(ctx context.Context, client *Client, opts StatusOptions) (*StatusResult, error) {
	resources := opts.InventoryLive

	output.Debug("evaluating instance status from inventory",
		"instance", opts.InstanceName,
		"liveCount", len(resources),
		"missingCount", len(opts.MissingResources),
		"unreadableCount", len(opts.UnreadableResources),
	)

	// Return error when no resources found (and no missing or unreadable resources to show)
	if !opts.Recorded && len(resources) == 0 && len(opts.MissingResources) == 0 && len(opts.UnreadableResources) == 0 {
		return nil, &noResourcesFoundError{
			InstanceName: opts.InstanceName,
			InstanceID:   opts.InstanceID,
			Namespace:    opts.Namespace,
		}
	}

	result := &StatusResult{
		InstanceName: opts.InstanceName,
		Version:      opts.Version,
		Owner:        opts.Owner,
		Namespace:    opts.Namespace,
	}
	for _, res := range resources {
		result.Resources = append(result.Resources, buildResourceHealth(ctx, client, res, opts))
	}

	// Append missing resources (tracked in inventory but not on cluster)
	for _, m := range opts.MissingResources {
		result.Resources = append(result.Resources, resourceHealth{
			Kind:      m.Kind,
			Name:      m.Name,
			Namespace: m.Namespace,
			Component: opts.ComponentMap[m.Kind+"/"+m.Namespace+"/"+m.Name],
			Status:    missingStatus(m),
			Age:       "<unknown>",
		})
	}

	// Append unreadable resources (tracked in inventory, read failed): their
	// health could not be determined, which is not healthy.
	for _, u := range opts.UnreadableResources {
		result.Resources = append(result.Resources, resourceHealth{
			Kind:      u.Kind,
			Name:      u.Name,
			Namespace: u.Namespace,
			Component: opts.ComponentMap[u.Kind+"/"+u.Namespace+"/"+u.Name],
			Status:    health.Unknown,
			Age:       "<unknown>",
		})
	}

	// Every row carries a status (missing rows Missing, unreadable rows
	// Unknown, both unhealthy), so the fold needs no separate unhealthy count.
	statuses := make([]health.Status, len(result.Resources))
	for i, r := range result.Resources {
		statuses[i] = r.Status
	}
	aggregate, ready, total := health.Aggregate(statuses, 0)
	if total == 0 && opts.Recorded {
		// An instance with nothing to run lacks nothing.
		aggregate = health.Ready
	}
	// The controller's verdict on the instance outranks the health of what it
	// applied earlier.
	if opts.Controller != nil && !opts.Controller.OK() {
		aggregate = health.NotReady
	}
	if opts.Unfinished {
		aggregate = health.NotReady
		result.LastApplyUnfinished = true
	}
	result.Controller = opts.Controller
	result.AggregateStatus = aggregate
	result.Summary = statusSummary{Total: total, Ready: ready, NotReady: total - ready}

	return result, nil
}

// buildResourceHealth constructs a resourceHealth for a single live resource.
func buildResourceHealth(ctx context.Context, client *Client, res *unstructured.Unstructured, opts StatusOptions) resourceHealth {
	verdict := health.Evaluate(res)
	age := computeAge(res)

	key := res.GetKind() + "/" + res.GetNamespace() + "/" + res.GetName()

	rh := resourceHealth{
		Kind:      res.GetKind(),
		Name:      res.GetName(),
		Namespace: res.GetNamespace(),
		Component: opts.ComponentMap[key],
		Status:    verdict,
		Age:       age,
	}

	if opts.Wide {
		rh.Wide = extractWideInfo(res)
	}

	// listWorkloadPods is only called for live, unhealthy workloads.
	// Missing resources are never passed through buildResourceHealth — they are
	// appended directly in GetInstanceStatus, so verdict == health.Missing
	// cannot occur here.
	if opts.Verbose && verdict == health.NotReady {
		if pods, err := listWorkloadPods(ctx, client, res); err == nil && len(pods) > 0 {
			rh.Verbose = &verboseInfo{Pods: pods}
		}
	}

	return rh
}

// FormatStatusTable renders the status result as a formatted table (default format).
func FormatStatusTable(result *StatusResult) string {
	var sb strings.Builder

	// Render metadata header
	sb.WriteString(formatStatusHeader(result))
	sb.WriteString("\n")

	if len(result.Resources) == 0 {
		return sb.String()
	}

	tbl := output.NewTable("KIND", "NAME", "COMPONENT", "STATUS", "AGE")
	for _, r := range result.Resources {
		tbl.Row(r.Kind, r.Name, output.FormatComponent(r.Component), output.FormatHealthStatus(string(r.Status)), r.Age)
	}
	sb.WriteString(tbl.String())

	// Render verbose pod details below the table
	sb.WriteString(formatVerboseBlocks(result))

	return sb.String()
}

// formatStatusWide renders the status result as a wide table with replicas and image columns.
func formatStatusWide(result *StatusResult) string {
	var sb strings.Builder

	sb.WriteString(formatStatusHeader(result))
	sb.WriteString("\n")

	if len(result.Resources) == 0 {
		return sb.String()
	}

	tbl := output.NewTable("KIND", "NAME", "COMPONENT", "STATUS", "REPLICAS", "IMAGE", "AGE")
	for _, r := range result.Resources {
		replicas := "-"
		image := "-"
		if r.Wide != nil {
			if r.Wide.Replicas != "" {
				replicas = r.Wide.Replicas
			}
			if r.Wide.Image != "" {
				image = r.Wide.Image
			}
		}
		tbl.Row(r.Kind, r.Name, output.FormatComponent(r.Component), output.FormatHealthStatus(string(r.Status)), replicas, image, r.Age)
	}
	sb.WriteString(tbl.String())

	sb.WriteString(formatVerboseBlocks(result))

	return sb.String()
}

// formatStatusHeader renders the instance metadata header block.
func formatStatusHeader(result *StatusResult) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Instance:    %s\n", output.StyleNoun(result.InstanceName))
	if version := headerVersion(result); version != "" {
		fmt.Fprintf(&sb, "Version:    %s\n", version)
	}
	if result.Owner != "" {
		fmt.Fprintf(&sb, "Owner:      %s\n", result.Owner)
	}
	fmt.Fprintf(&sb, "Namespace:  %s\n", output.StyleNoun(result.Namespace))
	fmt.Fprintf(&sb, "Status:     %s\n", output.FormatHealthStatus(string(result.AggregateStatus)))
	fmt.Fprintf(&sb, "Resources:  %d total (%d ready", result.Summary.Total, result.Summary.Ready)
	if result.Summary.NotReady > 0 {
		fmt.Fprintf(&sb, ", %d not ready", result.Summary.NotReady)
	}
	sb.WriteString(")\n")
	writeControllerVerdict(&sb, result.Controller)
	if result.LastApplyUnfinished {
		fmt.Fprintf(&sb, "Reason:     %s\n", UnfinishedApply(result.Namespace, result.InstanceName))
	}
	switch {
	case result.Controller != nil && result.Controller.NotRunning:
		sb.WriteString("Note:      " + NoController + "\n")
	case result.Owner != "" && result.Owner != "cli":
		sb.WriteString("Note:      controller-managed instance; the controller reconciles it. " +
			"'opm instance apply' edits its spec and 'opm instance delete' removes it, both via the controller\n")
	}
	return sb.String()
}

// formatVerboseBlocks renders pod detail blocks for resources with verbose data.
// Column widths are computed dynamically per block from actual pod name and phase
// lengths, producing compact kubectl-style output with no excess whitespace.
func formatVerboseBlocks(result *StatusResult) string {
	var sb strings.Builder
	for _, r := range result.Resources {
		if r.Verbose == nil || len(r.Verbose.Pods) == 0 {
			continue
		}

		readyCount := 0
		for _, p := range r.Verbose.Pods {
			if p.Ready {
				readyCount++
			}
		}

		// Compute column widths for this block.
		nameWidth, phaseWidth := 0, 0
		for _, p := range r.Verbose.Pods {
			if len(p.Name) > nameWidth {
				nameWidth = len(p.Name)
			}
			if len(p.Phase) > phaseWidth {
				phaseWidth = len(p.Phase)
			}
		}

		// Block header: "Kind/Name (N/M ready):"
		// Ready ratio is colored by health (red/yellow/green); Kind/Name is plain.
		fmt.Fprintf(&sb, "\n%s/%s %s:\n",
			r.Kind, r.Name,
			output.FormatReadyRatio(readyCount, len(r.Verbose.Pods)),
		)
		for _, p := range r.Verbose.Pods {
			// Compute padding from raw string lengths BEFORE applying color — ANSI
			// escape codes inflate byte length but not visual width.
			namePad := strings.Repeat(" ", nameWidth-len(p.Name))
			phasePad := strings.Repeat(" ", phaseWidth-len(p.Phase))

			styledPhase := output.FormatPodPhase(p.Phase, p.Ready)

			// Detail: base text + optional restart count.
			// "(ready)" and "(not ready)" are supplementary/fallback → dim.
			// Reason text (OOMKilled, Error, …) is diagnostic → leave unstyled.
			// Restart count is colored by churn severity.
			var styledDetail string
			switch {
			case p.Ready:
				styledDetail = output.Dim("(ready)")
			case p.Reason != "":
				styledDetail = p.Reason
			default:
				styledDetail = output.Dim("(not ready)")
			}
			if p.Restarts > 0 {
				styledDetail += output.FormatRestartCount(p.Restarts,
					fmt.Sprintf(", %d restarts", p.Restarts))
			}

			fmt.Fprintf(&sb, "    %s%s   %s%s   %s\n",
				p.Name, namePad, styledPhase, phasePad, styledDetail)
		}
	}
	return sb.String()
}

// FormatStatusJSON renders the status result as JSON.
func formatStatusJSON(result *StatusResult) (string, error) {
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshaling status to JSON: %w", err)
	}
	return string(data), nil
}

// FormatStatusYAML renders the status result as YAML.
func formatStatusYAML(result *StatusResult) (string, error) {
	data, err := yaml.Marshal(result)
	if err != nil {
		return "", fmt.Errorf("marshaling status to YAML: %w", err)
	}
	return string(data), nil
}

// computeAge computes the human-readable age of a resource from its creation timestamp.
func computeAge(resource *unstructured.Unstructured) string {
	timestamp := resource.GetCreationTimestamp()
	if timestamp.IsZero() {
		return "<unknown>"
	}

	duration := time.Since(timestamp.Time)
	return FormatDuration(duration)
}

// FormatDuration converts a duration to a human-readable string (e.g., "5m", "2h", "3d").
func FormatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}

	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		hours := int(d.Hours())
		mins := int(d.Minutes()) - hours*60
		if mins > 0 {
			return fmt.Sprintf("%dh%dm", hours, mins)
		}
		return fmt.Sprintf("%dh", hours)
	default:
		days := int(d.Hours() / 24)
		return fmt.Sprintf("%dd", days)
	}
}

// FormatStatus formats the status result based on the output format.
func FormatStatus(result *StatusResult, format output.Format) (string, error) {
	switch format {
	case output.FormatJSON:
		return formatStatusJSON(result)
	case output.FormatYAML:
		return formatStatusYAML(result)
	case output.FormatWide:
		return formatStatusWide(result), nil
	case output.FormatTable:
		return FormatStatusTable(result), nil
	case output.FormatDir:
		// Dir format not supported for status - fall through to table
		return FormatStatusTable(result), nil
	default:
		return FormatStatusTable(result), nil
	}
}

// missingStatus is the status of a tracked resource that does not exist.
func missingStatus(m MissingResource) health.Status {
	return health.EvaluateMissing(health.MissingObject{ExpiresAfterFinish: m.Finished, Applied: m.Finished})
}
