package inventory

import (
	"context"
	"testing"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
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
		{"the default keeps", nil, pruneStatus(false, "Default"), 2, false, []string{"by default"}},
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

// Before the controller has looked at the last change, the record holds the
// answer that the controller will most likely reach, and says that it is not
// settled.
func TestRecord_PruneBeforeTheControllerHasLooked(t *testing.T) {
	tests := []struct {
		name      string
		spec      any
		status    any
		want      bool
		unsettled bool
		reason    string
	}{
		{"spec.prune set over the default", true, pruneStatus(false, "Default"), true, true, "spec.prune is set"},
		{"the annotation still keeps", true, pruneStatus(false, "Namespace"), false, true, "opmodel.dev/prune"},
		{"the annotation still deletes", nil, pruneStatus(true, "Namespace"), true, true, "opmodel.dev/prune"},
		{"another change under the default", nil, pruneStatus(false, "Default"), false, true, "spec.prune is not set"},
		{"spec.prune taken away", nil, pruneStatus(false, "Spec"), true, true, "has not looked"},
		{"spec.prune false", false, pruneStatus(true, "Spec"), false, false, "spec.prune is false"},
		{"an older controller", true, nil, true, false, "spec.prune is set"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec, err := GetRecord(context.Background(), newDynamicClient(decidedInstance(tt.spec, tt.status, 2, 1)), "web", "shop")

			require.NoError(t, err)
			assert.Equal(t, tt.want, rec.Prune)
			assert.Equal(t, tt.unsettled, rec.PruneUnsettled())
			assert.Contains(t, rec.PruneReason(), tt.reason)
		})
	}
}

// A value that is not allowed keeps the resources, and is not called "false".
func TestPruneReason_NamesAWrongValueAsOne(t *testing.T) {
	r := &Record{Namespace: "shop", PruneReport: &PruneReport{From: PruneFromNamespace, Message: "wrong"}}
	assert.Contains(t, r.PruneReason(), "has a value that is not allowed")
	assert.NotContains(t, r.PruneReason(), `"false"`)
}

// The annotation that the namespace has now counts before the controller has
// reported it, in the order of the controller.
func TestComparePrune_TheAnnotationOfNowDecides(t *testing.T) {
	yes := opmlabels.NamespaceMark{Set: true, Value: true, Written: "true"}
	no := opmlabels.NamespaceMark{Set: true, Written: "false"}
	wrong := opmlabels.NamespaceMark{Set: true, Invalid: true, Written: "ture"}
	tests := []struct {
		name      string
		spec      any
		status    any
		observed  int64
		mark      opmlabels.NamespaceMark
		want      bool
		unsettled bool
		reason    string
	}{
		{"yes, set a moment ago", nil, pruneStatus(false, "Default"), 2, yes, true, true, `opmodel.dev/prune on the namespace shop is "true"`},
		{"no, set a moment ago", true, pruneStatus(true, "Spec"), 2, no, false, true, `opmodel.dev/prune on the namespace shop is "false"`},
		{"a wrong value, set a moment ago", true, pruneStatus(true, "Spec"), 2, wrong, false, true, "has a value that is not allowed"},
		{"no, and spec.prune set a moment ago", true, pruneStatus(false, "Default"), 1, no, false, true, "opmodel.dev/prune"},
		{"corrected from no to yes", nil, pruneStatus(false, "Namespace"), 2, yes, true, true, `is "true"`},
		{"taken off, spec.prune true", true, pruneStatus(false, "Namespace"), 2, opmlabels.NamespaceMark{}, true, true, "spec.prune is set"},
		{"taken off, the default is not known", nil, pruneStatus(false, "Namespace"), 2, opmlabels.NamespaceMark{}, true, true, "has not looked"},
		{"spec.prune false", false, pruneStatus(false, "Spec"), 2, yes, false, false, "spec.prune is false"},
		{"as reported", nil, pruneStatus(true, "Namespace"), 2, yes, true, false, `is "true"`},
		{"none, and the default decided", nil, pruneStatus(true, "Default"), 1, opmlabels.NamespaceMark{}, true, true, "by default"},
		{"an older controller", nil, nil, 2, yes, false, false, "spec.prune is not set"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec, err := GetRecord(context.Background(), newDynamicClient(decidedInstance(tt.spec, tt.status, 2, tt.observed)), "web", "shop")
			require.NoError(t, err)

			rec.ComparePrune(NamespaceMarks{Namespace: "shop", Prune: tt.mark})

			assert.Equal(t, tt.want, rec.Prune)
			assert.Equal(t, tt.unsettled, rec.PruneUnsettled())
			assert.Contains(t, rec.PruneReason(), tt.reason)
		})
	}
}
