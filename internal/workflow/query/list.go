package query

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/open-platform-model/library/opm/k8s/health"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	opmexit "github.com/open-platform-model/cli/internal/exit"

	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
	"gopkg.in/yaml.v3"
)

type InstanceSummary struct {
	Name        string `json:"name" yaml:"name"`
	Module      string `json:"module" yaml:"module"`
	Namespace   string `json:"namespace" yaml:"namespace"`
	Version     string `json:"version" yaml:"version"`
	Status      string `json:"status" yaml:"status"`
	ReadyCount  int    `json:"readyCount" yaml:"readyCount"`
	TotalCount  int    `json:"totalCount" yaml:"totalCount"`
	InstanceID  string `json:"instanceID" yaml:"instanceID"`
	LastApplied string `json:"lastApplied" yaml:"lastApplied"`
	Age         string `json:"age" yaml:"age"`
	Owner       string `json:"owner" yaml:"owner"`
	// Reason says why an instance is not ready beyond its resources: what the
	// controller reports, or an apply that did not finish.
	Reason string `json:"reason,omitempty" yaml:"reason,omitempty"`
	// AppliedVersion is the version the controller applied, when it is not
	// Version.
	AppliedVersion string `json:"appliedVersion,omitempty" yaml:"appliedVersion,omitempty"`
}

type instanceHealthResult struct {
	index  int
	status health.Status
	ready  int
	total  int
}

func EvaluateInstanceHealth(ctx context.Context, client *kubernetes.Client, inventories []*inventory.Record, concurrency int, logDiscoveryFailures bool) []InstanceSummary {
	summaries := make([]InstanceSummary, len(inventories))
	for i, inv := range inventories {
		summaries[i] = BuildInstanceSummary(inv)
	}

	var wg sync.WaitGroup
	sem := make(chan struct{}, concurrency)
	results := make([]instanceHealthResult, len(inventories))

	for i, inv := range inventories {
		wg.Add(1)
		go func(idx int, inv *inventory.Record) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			live, missing, unreadable, err := inventory.DiscoverResourcesFromInventory(ctx, client, inv)
			if err != nil {
				if logDiscoveryFailures {
					output.Debug("failed to discover resources for instance", "instance", inv.Name, "error", err)
				}
				results[idx] = instanceHealthResult{index: idx, status: health.Unknown}
				return
			}

			// An unreadable resource is never silent: it counts as not ready and
			// gets one warning per instance (status names each resource).
			if n := len(unreadable); n > 0 {
				output.Warn(fmt.Sprintf("instance %q in %q: could not read %d tracked resource(s); run 'opm instance status' for details",
					inv.Name, inv.Namespace, n))
			}

			status, ready, total := health.Aggregate(evaluateAll(live), len(missing)+len(unreadable))
			if total == 0 && inv.InventoryKnown() {
				status = health.Ready
			}
			if inv.ApplyUnfinished() {
				status = health.NotReady
			}
			if c := controllerStatus(inv); c != nil && !c.OK() {
				status = health.NotReady
			}
			results[idx] = instanceHealthResult{index: idx, status: status, ready: ready, total: total}
		}(i, inv)
	}
	wg.Wait()

	for _, r := range results {
		summaries[r.index].Status = string(r.status)
		summaries[r.index].ReadyCount = r.ready
		summaries[r.index].TotalCount = r.total
	}

	return summaries
}

// evaluateAll judges each live object with health.Evaluate.
func evaluateAll(live []*unstructured.Unstructured) []health.Status {
	statuses := make([]health.Status, len(live))
	for i, obj := range live {
		statuses[i] = health.Evaluate(obj)
	}
	return statuses
}

func BuildInstanceSummary(inv *inventory.Record) InstanceSummary {
	s := InstanceSummary{
		Name:       inv.Name,
		Module:     inv.ModulePath,
		Namespace:  inv.Namespace,
		InstanceID: inv.InstanceUUID,
		Owner:      inventory.DisplayOwner(inv.Owner),
	}
	if inv.ModuleVersion != "" {
		s.Version = inv.ModuleVersion
	}
	s.LastApplied = inv.LastAppliedAt
	if inv.LastAppliedAt != "" {
		if t, err := time.Parse(time.RFC3339, inv.LastAppliedAt); err == nil {
			s.Age = kubernetes.FormatDuration(time.Since(t))
		}
	}
	if s.Version == "" {
		s.Version = "-"
	}
	if s.Module == "" {
		s.Module = "-"
	}
	if inv.ApplyUnfinished() {
		s.Reason = "the last apply did not finish"
	}
	if c := controllerStatus(inv); c != nil {
		if c.Waiting && !c.OK() {
			s.Reason = "waiting for the controller"
		} else if !c.OK() {
			s.Reason = c.Reason
		}
		if c.AppliedVersion != "" && c.AppliedVersion != c.WantedVersion {
			s.AppliedVersion = c.AppliedVersion
		}
	}
	if s.Age == "" {
		s.Age = "<unknown>"
	}
	return s
}

func RenderInstanceListOutput(summaries []InstanceSummary, format output.Format, allNamespaces bool) error {
	switch format { //nolint:exhaustive // output.ParseFormat constrains values before this switch
	case output.FormatJSON:
		data, err := json.MarshalIndent(summaries, "", "  ")
		if err != nil {
			return &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: fmt.Errorf("marshaling to JSON: %w", err)}
		}
		output.Println(string(data))
		return nil
	case output.FormatYAML:
		data, err := outputYAMLMarshal(summaries)
		if err != nil {
			return err
		}
		output.Println(strings.TrimSpace(string(data)))
		return nil
	case output.FormatWide:
		renderInstanceListTable(summaries, allNamespaces, true)
		return nil
	default:
		renderInstanceListTable(summaries, allNamespaces, false)
		return nil
	}
}

func outputYAMLMarshal(v any) ([]byte, error) {
	data, err := yaml.Marshal(v)
	if err != nil {
		return nil, &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: fmt.Errorf("marshaling to YAML: %w", err)}
	}
	return data, nil
}

func formatStatusColumn(status string, ready, total int) string {
	return fmt.Sprintf("%s (%d/%d)", output.FormatHealthStatus(status), ready, total)
}

func renderInstanceListTable(summaries []InstanceSummary, allNamespaces, wide bool) {
	// Compose headers from shared parts to avoid duplicated column literals.
	// APPLIED is the time since the last apply, not the age of the object.
	headers := []string{"NAME", "MODULE", "OWNER", "VERSION", "STATUS", "APPLIED"}
	if wide {
		headers = append(headers, "INSTANCE-ID", "LAST-APPLIED")
	}
	if allNamespaces {
		headers = append([]string{"NAMESPACE"}, headers...)
	}

	tbl := output.NewTable(headers...)
	for i := range summaries {
		s := &summaries[i]
		status := formatStatusColumn(s.Status, s.ReadyCount, s.TotalCount)
		if s.Reason != "" {
			status += " " + s.Reason
		}
		version := s.Version
		if s.AppliedVersion != "" {
			version += " (applied " + s.AppliedVersion + ")"
		}
		switch {
		case allNamespaces && wide:
			tbl.Row(s.Namespace, s.Name, s.Module, s.Owner, version, status, s.Age, s.InstanceID, s.LastApplied)
		case allNamespaces:
			tbl.Row(s.Namespace, s.Name, s.Module, s.Owner, version, status, s.Age)
		case wide:
			tbl.Row(s.Name, s.Module, s.Owner, version, status, s.Age, s.InstanceID, s.LastApplied)
		default:
			tbl.Row(s.Name, s.Module, s.Owner, version, status, s.Age)
		}
	}
	output.Println(tbl.String())
}
