package instance

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes/kubetest"
	"github.com/open-platform-model/cli/internal/output"
)

// clubWeb is a Deployment of the instance that names its replicas.
func clubWeb(replicas int64) *unstructured.Unstructured {
	obj := naming(clubObject("apps/v1", "Deployment", "club", "web", ""), ".spec.replicas")
	obj.Object["spec"] = map[string]any{"replicas": replicas}
	return obj
}

// Right after the upgrade, the controller has not looked at the instance: it
// has reported nothing about the annotation of the namespace. What it leaves
// alone follows from its version, and what it removes from the annotation.
func TestDiff_NamedFieldsBeforeTheUpgradedControllerHasLooked(t *testing.T) {
	for name, tc := range map[string]struct {
		annotations map[string]string
		want        string
	}{
		"a namespace that says keep":   {map[string]string{opmlabels.AnnotationPrune: "false"}, "kept: the annotation opmodel.dev/prune on the namespace club"},
		"a namespace that says delete": {map[string]string{opmlabels.AnnotationPrune: "true"}, "the controller removes it: the annotation opmodel.dev/prune on the namespace club"},
		"a namespace without it":       {nil, "the controller may remove it: the controller has not looked"},
	} {
		t.Run(name, func(t *testing.T) {
			live := kubetest.Applied(t, nil, clubWeb(2), opmlabels.ManagedByController)
			require.NoError(t, unstructured.SetNestedField(live.Object, int64(5), "spec", "replicas"))
			c := newClub(t, live, naming(clubObject("v1", "Secret", "club", "old", ""), ".data.password")).
				managedByController(t, inventory.UnmanagedFieldsSince, true, "").decide(t, decided{}).annotated(t, tc.annotations)
			crds := schema.GroupVersionResource{Group: "apiextensions.k8s.io", Version: "v1", Resource: "customresourcedefinitions"}
			require.NoError(t, c.fake.Tracker().Update(crds, withPruneReport(t, moduleInstanceCRD(true)), ""))
			c.fake.PrependReactor("patch", "deployments", kubetest.ServerSideApply(c.fake.Tracker()))

			out, err := runDiff(t, func() error {
				return executeInstanceDiff(context.Background(), c.client, []*unstructured.Unstructured{clubWeb(2)},
					"guestbook", "club", "uuid-1", output.InstanceLogger("guestbook"))
			})

			require.NoError(t, err, out)
			assert.Contains(t, out, "Deployment/web: leaves .spec.replicas alone")
			assert.NotContains(t, out, "Deployment/web (club) [modified]")
			assert.Contains(t, lineWith(out, "Secret/old"), tc.want)
		})
	}
}
