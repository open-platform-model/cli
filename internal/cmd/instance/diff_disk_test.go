package instance

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
)

// diff shows the refusal apply gives for a version that would leave a disk
// behind, after the differences, with apply's exit code, and writes nothing.
func TestExecuteInstanceDiff_ShowsTheDiskRefusal(t *testing.T) {
	set := func(spec map[string]any) *unstructured.Unstructured {
		return &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": "apps/v1", "kind": "StatefulSet",
			"metadata": map[string]any{"name": "demo-db", "namespace": "apps", "labels": map[string]any{
				opmlabels.ModuleInstanceName: "demo", opmlabels.ComponentName: "db",
			}},
			"spec": spec,
		}}
	}
	live := set(map[string]any{"template": map[string]any{"spec": map[string]any{"volumes": []any{
		map[string]any{"name": "data", "persistentVolumeClaim": map[string]any{"claimName": "demo-db-data"}},
	}}}})
	claim := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "v1", "kind": "PersistentVolumeClaim",
		"metadata": map[string]any{"name": "demo-db-data", "namespace": "apps"},
	}}
	client, fake := fakeClusterClient(live, claim)
	rendered := set(map[string]any{"volumeClaimTemplates": []any{map[string]any{"metadata": map[string]any{"name": "data"}}}})
	// The plain tracker cannot serve server-side apply.
	fake.PrependReactor("patch", "statefulsets", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, rendered.DeepCopy(), nil
	})

	out, err := runDiff(t, func() error {
		return executeInstanceDiff(context.Background(), client, []*unstructured.Unstructured{rendered},
			"demo", "apps", "", output.InstanceLogger("demo"))
	})

	requireExitCode(t, err, opmexit.ExitValidationError)
	var refusal *kubernetes.DiskRefusalError
	require.ErrorAs(t, err, &refusal)
	assert.Contains(t, err.Error(), "demo-db-data")
	assert.Contains(t, err.Error(), "data-demo-db-0")
	assert.Contains(t, out, "StatefulSet/demo-db (apps) [modified]")
	assert.NotContains(t, out, noDifferences)
	for _, a := range fake.Actions() {
		assert.Contains(t, []string{"get", "list", "patch"}, a.GetVerb(), "the only patch is the server-side dry run")
	}
}
