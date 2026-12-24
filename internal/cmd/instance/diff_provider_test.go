package instance

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"

	"github.com/open-platform-model/cli/internal/output"
)

func diffClaim(active bool) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "opmodel.dev/v1alpha1",
		"kind":       "TransformerRegistration",
		"metadata":   map[string]any{"name": "apps.demo"},
		"status":     map[string]any{"active": active},
	}}
}

// recordWithClaim is the record of "demo" whose inventory holds the
// registration.
func recordWithClaim(t *testing.T, owner string) *unstructured.Unstructured {
	t.Helper()
	rec := ownedModuleInstance("apps", "demo", owner)
	require.NoError(t, unstructured.SetNestedSlice(rec.Object, []any{
		map[string]any{"group": "opmodel.dev", "kind": "TransformerRegistration", "name": "apps.demo", "v": "v1alpha1"},
	}, "status", "inventory", "entries"))
	return rec
}

func TestExecuteInstanceDiff_Registration(t *testing.T) {
	const reported = "TransformerRegistration/apps.demo"
	cases := map[string]struct {
		live     func(t *testing.T) []runtime.Object
		rendered bool
		reported string
	}{
		"no record": {
			live:     func(*testing.T) []runtime.Object { return nil },
			rendered: true,
		},
		"cli-owned": {
			live:     func(*testing.T) []runtime.Object { return []runtime.Object{ownedModuleInstance("apps", "demo", "cli")} },
			rendered: true,
		},
		"cli-owned, recorded and serving": {
			live: func(t *testing.T) []runtime.Object {
				return []runtime.Object{recordWithClaim(t, "cli"), diffClaim(true)}
			},
			rendered: true,
		},
		"cli-owned, recorded and not serving": {
			live: func(t *testing.T) []runtime.Object {
				return []runtime.Object{recordWithClaim(t, "cli"), diffClaim(false)}
			},
			rendered: true,
			reported: reported + " [orphaned",
		},
		"controller-owned": {
			live: func(*testing.T) []runtime.Object {
				return []runtime.Object{ownedModuleInstance("apps", "demo", "controller")}
			},
			rendered: true,
			reported: reported + " [new resource]",
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			client, _ := fakeClusterClient(append(c.live(t), renderedConfigMap("a", "1"))...)
			resources := []*unstructured.Unstructured{renderedConfigMap("a", "1")}
			if c.rendered {
				resources = append(resources, diffClaim(false))
			}

			out, err := runDiff(t, func() error {
				return executeInstanceDiff(context.Background(), client, resources,
					"demo", "apps", "uuid-1", output.InstanceLogger("demo"))
			})

			require.NoError(t, err, out)
			if c.reported == "" {
				assert.Contains(t, out, noDifferences)
				assert.NotContains(t, out, reported)
				return
			}
			assert.Contains(t, out, c.reported)
		})
	}
}
