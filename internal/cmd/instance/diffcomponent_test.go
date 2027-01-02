package instance

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	"github.com/open-platform-model/cli/internal/inventory"
)

// ofComponent is obj as the component renders it.
func ofComponent(obj *unstructured.Unstructured, component string) *unstructured.Unstructured {
	labels := obj.GetLabels()
	labels[opmlabels.ComponentName] = component
	obj.SetLabels(labels)
	return obj
}

// The diff warns where the apply warns: a module sets the annotation on a
// component, and each object of the component gets it.
func TestExecuteInstanceDiff_ALineThatFitsAnotherObjectOfTheComponent(t *testing.T) {
	const replicas, typo = ".spec.replicas", ".spec.replica"
	warning := func(kind, line string) string {
		return kind + `/shop: opmodel.dev/unmanaged-fields holds "` + line + `", which names no field that OPM can leave alone`
	}
	web := func(count int64, line string) *unstructured.Unstructured {
		return ofComponent(scaledShop(count, "shop:1", line), "web")
	}
	front := func(component string) *unstructured.Unstructured {
		return ofComponent(shopService(port{name: "http", number: 80}), component)
	}
	for name, tc := range map[string]struct {
		live, rendered []*unstructured.Unstructured
		unread         string
		warnings       []string
		leaves         int
	}{
		"a Service beside a Deployment": {
			live:     []*unstructured.Unstructured{web(5, replicas), naming(front("web"), replicas)},
			rendered: []*unstructured.Unstructured{naming(front("web"), replicas), web(2, replicas)},
			leaves:   1,
		},
		"the Deployment does not exist yet": {
			live:     []*unstructured.Unstructured{naming(front("web"), replicas)},
			rendered: []*unstructured.Unstructured{naming(front("web"), replicas), web(2, replicas)},
		},
		"the Deployment cannot be read": {
			live:     []*unstructured.Unstructured{web(5, replicas), naming(front("web"), replicas)},
			rendered: []*unstructured.Unstructured{naming(front("web"), replicas), web(2, replicas)},
			unread:   "deployments",
		},
		"no object of the component has the field": {
			live:     []*unstructured.Unstructured{web(2, typo), naming(front("web"), typo)},
			rendered: []*unstructured.Unstructured{naming(front("web"), typo), web(2, typo)},
			warnings: []string{warning("Service", typo), warning("Deployment", typo)},
		},
		"the line was set by hand": {
			live:     []*unstructured.Unstructured{web(5, replicas), naming(front("web"), replicas)},
			rendered: []*unstructured.Unstructured{front("web"), web(2, replicas)},
			warnings: []string{warning("Service", replicas)},
			leaves:   1,
		},
		"another component has the field": {
			live:     []*unstructured.Unstructured{web(5, replicas), naming(front("front"), replicas)},
			rendered: []*unstructured.Unstructured{naming(front("front"), replicas), web(2, replicas)},
			warnings: []string{warning("Service", replicas)},
			leaves:   1,
		},
	} {
		for owner, controller := range map[string]string{
			inventory.OwnerCLI: "none", inventory.OwnerController: inventory.UnmanagedFieldsSince,
		} {
			t.Run(name+", owner "+owner, func(t *testing.T) {
				out, err := diffUnmanagedUnread(t, owner, controller, nil, tc.unread, tc.live, tc.rendered...)

				if tc.unread == "" {
					require.NoError(t, err, out)
				} else {
					require.Error(t, err)
				}
				assert.Equal(t, len(tc.warnings), strings.Count(out, "which names no field"), out)
				for _, want := range tc.warnings {
					assert.Equal(t, 1, strings.Count(out, want), "%s once in:\n%s", want, out)
				}
				assert.Equal(t, tc.leaves, strings.Count(out, leavesReplicas), out)
			})
		}
	}
}
