package modulecmd

import (
	"bytes"
	"context"
	"os"
	"testing"

	"github.com/open-platform-model/library/opm/module"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	fakedynamic "k8s.io/client-go/dynamic/fake"

	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/kubernetes/kubetest"
	"github.com/open-platform-model/cli/internal/output"
	workflowapply "github.com/open-platform-model/cli/internal/workflow/apply"
	"github.com/open-platform-model/cli/internal/workflow/render"
)

// Every flag of apply does one of three things on a controller-managed
// instance. A new flag fails this test until it is given one of them.
func TestModuleApply_EveryFlagOnAControllerManagedInstance(t *testing.T) {
	// honored: the flag works as its help says, or what it asks for holds
	// already.
	honored := []string{"values", "namespace", "version", "name", "instance-name", "kubeconfig", "context", "dry-run", "create-namespace", "force", "wait", "timeout", "allow-rolled-back"}
	// The others are refused or warned about.
	answered := map[string]struct {
		set  func(*workflowapply.Options)
		says string
	}{
		"no-prune":        {func(o *workflowapply.Options) { o.NoPrune = true }, "--no-prune"},
		"skip-unprovided": {func(o *workflowapply.Options) { o.SkipUnprovided = true }, "--skip-unprovided"},
		"delete-data":     {func(o *workflowapply.Options) { o.DeleteData = true }, "--delete-data"},
		"platform":        {func(o *workflowapply.Options) { o.Platform = "./p" }, "--platform"},
	}

	NewModuleApplyCmd(&config.GlobalConfig{}).Flags().VisitAll(func(f *pflag.Flag) {
		if _, ok := answered[f.Name]; !ok {
			assert.Contains(t, honored, f.Name, "say what --%s does on a controller-managed instance", f.Name)
		}
	})

	record := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": inventory.APIVersionModuleInstance, "kind": inventory.KindModuleInstance,
		"metadata": map[string]any{"name": "hello", "namespace": "demo"},
		"spec":     map[string]any{"owner": "controller", "prune": true},
	}}
	for name, tt := range answered {
		t.Run(name, func(t *testing.T) {
			client := &kubernetes.Client{Resources: kubetest.Resources(), Dynamic: fakedynamic.NewSimpleDynamicClientWithCustomListKinds(
				runtime.NewScheme(), map[schema.GroupVersionResource]string{
					inventory.ModuleInstanceGVR: "ModuleInstanceList", inventory.ModulePackageGVR: "ModulePackageList",
				}, record.DeepCopy())}
			result := &render.Result{
				Instance: module.InstanceMetadata{Name: "hello", Namespace: "demo", UUID: "uuid-hello"},
				Module: module.ModuleMetadata{
					ModulePath: "testing.opmodel.dev/modules/cli/podinfo@v0", Name: "podinfo", Version: "0.1.4",
				},
				Resources: []*unstructured.Unstructured{{Object: map[string]any{
					"apiVersion": "v1", "kind": "ConfigMap", "metadata": map[string]any{"name": "c", "namespace": "demo"},
				}}},
			}
			var err error
			var buf bytes.Buffer
			output.SetLogWriter(&buf)
			t.Cleanup(func() { output.SetLogWriter(os.Stderr) })
			func() {
				opts := workflowapply.Options{DryRun: true}
				tt.set(&opts)
				err = workflowapply.Execute(context.Background(), workflowapply.Request{
					Result: result, K8sClient: client, Log: output.InstanceLogger("hello"), Options: opts,
				})
			}()
			out := buf.String()
			if err != nil {
				out += err.Error()
			}
			require.Contains(t, out, tt.says)
		})
	}
}
