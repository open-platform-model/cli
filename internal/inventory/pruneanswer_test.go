package inventory

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// decidedInstance is a controller-owned ModuleInstance "web" in "shop". A nil
// specPrune or prune leaves spec.prune or status.prune out.
func decidedInstance(specPrune, prune any, generation, observed int64) *unstructured.Unstructured {
	spec := map[string]any{"owner": OwnerController}
	if specPrune != nil {
		spec["prune"] = specPrune
	}
	status := map[string]any{"observedGeneration": observed}
	if prune != nil {
		status["prune"] = prune
	}
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": APIVersionModuleInstance, "kind": KindModuleInstance,
		"metadata": map[string]any{"name": "web", "namespace": "shop", "generation": generation},
		"spec":     spec,
		"status":   status,
	}}
}

func pruneStatus(value bool, from string) map[string]any {
	return map[string]any{"value": value, "from": from}
}

// The record holds the answer the controller reports in status.prune, and
// spec.prune where the controller reports none. A spec.prune that says no is a
// no at once.
func TestRecord_PruneIsTheValueThatCounts(t *testing.T) {
	tests := []struct {
		name     string
		spec     any
		status   any
		observed int64
		want     bool
		reason   []string
	}{
		{"the annotation keeps what the spec would delete", true, pruneStatus(false, "Namespace"), 2, false, []string{"opmodel.dev/prune", "shop"}},
		{"the annotation deletes", nil, pruneStatus(true, "Namespace"), 2, true, []string{"opmodel.dev/prune", "shop"}},
		{"the default deletes", nil, pruneStatus(true, "Default"), 2, true, []string{"default"}},
		{"the default keeps", nil, pruneStatus(false, "Default"), 2, false, nil},
		{"the spec deletes", true, pruneStatus(true, "Spec"), 2, true, []string{"spec.prune"}},
		{"the spec keeps", false, pruneStatus(false, "Spec"), 2, false, []string{"spec.prune"}},
		{"the spec keeps before the controller has seen it", false, pruneStatus(true, "Namespace"), 1, false, []string{"spec.prune"}},
		{"an older controller, spec.prune true", true, nil, 2, true, []string{"spec.prune"}},
		{"an older controller, spec.prune false", false, nil, 2, false, []string{"spec.prune"}},
		{"an older controller, spec.prune not set", nil, nil, 2, false, []string{"spec.prune"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := newDynamicClient(decidedInstance(tt.spec, tt.status, 2, tt.observed))

			rec, err := GetRecord(context.Background(), client, "web", "shop")

			require.NoError(t, err)
			require.NotNil(t, rec)
			assert.Equal(t, tt.want, rec.Prune)
			for _, part := range tt.reason {
				assert.Contains(t, rec.PruneReason(), part)
			}
			if len(tt.reason) > 0 && tt.reason[0] == "spec.prune" {
				assert.NotContains(t, rec.PruneReason(), "opmodel.dev/prune")
			}
		})
	}
}
