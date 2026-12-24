package apply

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
	workflowrender "github.com/open-platform-model/cli/internal/workflow/render"
	"github.com/open-platform-model/library/opm/module"
)

func controllerOwnedRequest(result *workflowrender.Result) Request {
	return Request{Result: result, Log: output.InstanceLogger("test")}
}

// A local render describes bytes the controller cannot fetch. Refused before any
// write, so the failure costs nothing and leaves the CR untouched.
func TestThinEditor_RefusesLocalSourceModule(t *testing.T) {
	result := &workflowrender.Result{
		Instance:    module.InstanceMetadata{Name: "podinfo", Namespace: "demo"},
		Module:      module.ModuleMetadata{Name: "podinfo"},
		SourceLocal: true,
	}

	err := executeThinEditor(context.Background(), controllerOwnedRequest(result),
		&inventory.Record{Owner: inventory.OwnerController, Name: "podinfo", Namespace: "demo"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "local bytes")
	assert.Contains(t, err.Error(), "publish the module")
}

func TestThinEditor_RefusesIncompleteModuleReference(t *testing.T) {
	result := &workflowrender.Result{
		Instance: module.InstanceMetadata{Name: "podinfo", Namespace: "demo"},
		Module:   module.ModuleMetadata{},
	}

	err := executeThinEditor(context.Background(), controllerOwnedRequest(result),
		&inventory.Record{Owner: inventory.OwnerController, Name: "podinfo", Namespace: "demo"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "module reference")
}

// A dry-run against a controller-owned instance must preview the spec edit, not
// the CLI-executor render-and-apply it will never perform.
func TestPreviewThinEditor_DescribesTheSpecEditOnly(t *testing.T) {
	result := &workflowrender.Result{
		Instance: module.InstanceMetadata{Name: "podinfo", Namespace: "demo"},
		Module: module.ModuleMetadata{
			ModulePath: "testing.opmodel.dev/modules/cli/podinfo@v0", Name: "podinfo", Version: "0.1.4",
		},
	}

	err := previewThinEditor(context.Background(), controllerOwnedRequest(result),
		&inventory.Record{Owner: inventory.OwnerController, Name: "podinfo", Namespace: "demo"})

	require.NoError(t, err)
}

// The preview runs the same gates as the real edit, so a local-bytes render is
// rejected at dry-run rather than deferred to the apply that follows it.
func TestPreviewThinEditor_RefusesLocalSourceModule(t *testing.T) {
	result := &workflowrender.Result{
		Instance:    module.InstanceMetadata{Name: "podinfo", Namespace: "demo"},
		Module:      module.ModuleMetadata{Name: "podinfo"},
		SourceLocal: true,
	}

	err := previewThinEditor(context.Background(), controllerOwnedRequest(result),
		&inventory.Record{Owner: inventory.OwnerController, Name: "podinfo", Namespace: "demo"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "local bytes")
}

// The controller renders a controller-managed instance and never skips, so
// --skip-unprovided is refused as a validation error before any spec write,
// on the real edit and on the dry-run preview alike. The request carries no
// client: reaching a write would panic.
func TestThinEditor_RefusesSkipUnprovided(t *testing.T) {
	result := &workflowrender.Result{
		Instance: module.InstanceMetadata{Name: "hello", Namespace: "demo"},
		Module: module.ModuleMetadata{
			ModulePath: "testing.opmodel.dev/modules/cli/podinfo@v0", Name: "podinfo", Version: "0.1.4",
		},
	}
	req := controllerOwnedRequest(result)
	req.Options.SkipUnprovided = true
	rec := &inventory.Record{Owner: inventory.OwnerController, Name: "hello", Namespace: "demo"}

	for name, run := range map[string]func() error{
		"apply":   func() error { return executeThinEditor(context.Background(), req, rec) },
		"dry-run": func() error { return previewThinEditor(context.Background(), req, rec) },
	} {
		t.Run(name, func(t *testing.T) {
			err := run()
			require.Error(t, err)
			var exitErr *opmexit.ExitError
			require.ErrorAs(t, err, &exitErr)
			assert.Equal(t, opmexit.ExitValidationError, exitErr.Code)
			assert.Equal(t, `--skip-unprovided has no effect on instance "hello": the opm-controller renders it and does not skip provider-fulfilled contracts. Install a provider for the contract instead`, err.Error())
		})
	}
}

// The controller decides what a controller-managed instance prunes, so
// --delete-data only draws a warning there, on the real edit and on the
// dry-run preview, and without the flag nothing mentions it. The local-source
// refusal ends both runs before any write.
func TestThinEditor_DeleteDataWarnsOnControllerManaged(t *testing.T) {
	result := &workflowrender.Result{
		Instance:    module.InstanceMetadata{Name: "podinfo", Namespace: "demo"},
		Module:      module.ModuleMetadata{Name: "podinfo"},
		SourceLocal: true,
	}
	rec := &inventory.Record{Owner: inventory.OwnerController, Name: "podinfo", Namespace: "demo"}

	for _, deleteData := range []bool{true, false} {
		for name, run := range map[string]func(Request) error{
			"apply":   func(req Request) error { return executeThinEditor(context.Background(), req, rec) },
			"dry-run": func(req Request) error { return previewThinEditor(context.Background(), req, rec) },
		} {
			// The request's logger binds the log writer when it is built.
			logBuf := captureLog(t)
			req := controllerOwnedRequest(result)
			req.Options.DeleteData = deleteData
			require.Error(t, run(req), name)
			if deleteData {
				line := logLine(logBuf.String(), DeleteDataControllerManagedNote)
				require.NotEmpty(t, line, "%s: %s", name, logBuf.String())
				assert.Contains(t, line, "WARN", name)
				continue
			}
			assert.NotContains(t, logBuf.String(), "--delete-data", name)
		}
	}
}

// The note must name the setting the controller obeys. "has no effect" alone
// sent the user nowhere.
func TestDeleteDataControllerManagedNote_NamesTheDataPolicy(t *testing.T) {
	assert.Contains(t, DeleteDataControllerManagedNote, "--delete-data does not change what the controller does")
	assert.Contains(t, DeleteDataControllerManagedNote, "spec.dataPolicy")
	assert.Contains(t, DeleteDataControllerManagedNote, "PersistentVolumeClaims")
	// No released controller had the field when this was written: the note
	// must not promise that every controller keeps claims.
	assert.Contains(t, DeleteDataControllerManagedNote, "an older controller deletes them")
}

// With no controller in the cluster the spec is still written, and the command
// says at once that nothing applies it instead of waiting out the timeout.
func TestThinEditor_NoControllerIsSaidAtOnce(t *testing.T) {
	result := &workflowrender.Result{
		Instance: module.InstanceMetadata{Name: "hello", Namespace: "demo"},
		Module: module.ModuleMetadata{
			ModulePath: "testing.opmodel.dev/modules/cli/podinfo@v0", Name: "podinfo", Version: "0.1.4",
		},
	}
	gvr := inventory.ModuleInstanceGVR
	dyn := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{gvr: "ModuleInstanceList"})
	var written int
	dyn.PrependReactor("patch", gvr.Resource, func(k8stesting.Action) (bool, runtime.Object, error) {
		written++
		return true, &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": "opmodel.dev/v1alpha1", "kind": "ModuleInstance",
			"metadata": map[string]any{"name": "hello", "namespace": "demo", "generation": int64(2)},
		}}, nil
	})
	req := controllerOwnedRequest(result)
	req.K8sClient = &kubernetes.Client{Dynamic: dyn}
	req.Options.Timeout = time.Minute
	start := time.Now()

	err := executeThinEditor(context.Background(), req, &inventory.Record{Owner: inventory.OwnerController, Name: "hello", Namespace: "demo"})

	var exitErr *opmexit.ExitError
	require.ErrorAs(t, err, &exitErr)
	assert.Equal(t, opmexit.ExitValidationError, exitErr.Code)
	assert.Contains(t, err.Error(), "the spec of demo/hello is written, but no opm controller is running")
	assert.Equal(t, 1, written)
	assert.Less(t, time.Since(start), 10*time.Second)
}
