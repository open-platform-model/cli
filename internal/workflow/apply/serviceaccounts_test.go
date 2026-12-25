package apply

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"

	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
)

func TestWarnMissingServiceAccounts(t *testing.T) {
	workload := func(name, account string) *unstructured.Unstructured {
		return &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": "apps/v1", "kind": "Deployment",
			"metadata": map[string]any{"name": name, "namespace": "apps"},
			"spec":     map[string]any{"template": map[string]any{"spec": map[string]any{"serviceAccountName": account}}},
		}}
	}
	account := func(name string) *unstructured.Unstructured {
		return &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": "v1", "kind": "ServiceAccount", "metadata": map[string]any{"name": name, "namespace": "apps"},
		}}
	}
	client := &kubernetes.Client{Dynamic: dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(), account("present"))}
	logs := captureLog(t)

	warnMissingServiceAccounts(context.Background(), client, []*unstructured.Unstructured{
		workload("a", "gone"), workload("b", "gone"), workload("c", "present"), workload("d", "default"),
		workload("e", "made"), account("made"),
	}, output.InstanceLogger("demo"))

	assert.Equal(t, 1, strings.Count(logs.String(), "which neither the module renders"), logs.String())
	assert.Contains(t, logs.String(), `"gone"`)
}
