package apply

import (
	"context"
	"testing"

	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/kubernetes/kubetest"
	"github.com/open-platform-model/cli/internal/output"
	workflowrender "github.com/open-platform-model/cli/internal/workflow/render"
	"github.com/open-platform-model/library/opm/module"
)

const guardedUUID = "0f0f0f0f-0000-5000-8000-000000000001"

func guardedResult(resources ...*unstructured.Unstructured) *workflowrender.Result {
	return &workflowrender.Result{
		Instance: module.InstanceMetadata{Name: "hello", Namespace: "demo", UUID: guardedUUID},
		Module: module.ModuleMetadata{
			ModulePath: "testing.opmodel.dev/modules/cli/podinfo@v0", Name: "podinfo", Version: "0.1.4",
		},
		Resources: resources,
	}
}

func prunedRecord(prune bool) *inventory.Record {
	return &inventory.Record{
		Name: "hello", Namespace: "demo", Owner: inventory.OwnerController, Prune: prune,
		Inventory: inventory.Inventory{Entries: []k8sinventory.Entry{
			{Version: "v1", Kind: "ConfigMap", Namespace: "demo", Name: "app-conf"},
			{Version: "v1", Kind: "PersistentVolumeClaim", Namespace: "demo", Name: "app-data"},
		}},
	}
}

// noWriteClient fails the test on any write.
func noWriteClient(t *testing.T) *kubernetes.Client {
	t.Helper()
	dyn := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())
	dyn.PrependReactor("*", "*", func(a k8stesting.Action) (bool, runtime.Object, error) {
		if a.GetVerb() != "get" && a.GetVerb() != "list" {
			t.Errorf("unexpected write: %s %s", a.GetVerb(), a.GetResource().Resource)
		}
		return false, nil, nil
	})
	return &kubernetes.Client{Dynamic: dyn, Resources: kubetest.Resources()}
}

// Under spec.prune the controller removes what the module no longer renders,
// so --no-prune is refused before the spec is written.
func TestThinEditor_RefusesNoPruneUnderSpecPrune(t *testing.T) {
	req := controllerOwnedRequest(guardedResult(liveManagedConfigMap("app-conf")))
	req.K8sClient = noWriteClient(t)
	req.Options.NoPrune = true

	for name, run := range map[string]func() error{
		"apply":   func() error { return executeThinEditor(context.Background(), req, prunedRecord(true)) },
		"dry-run": func() error { return previewThinEditor(context.Background(), req, prunedRecord(true)) },
	} {
		t.Run(name, func(t *testing.T) {
			err := run()
			requireExitCode(t, err, opmexit.ExitValidationError)
			assert.Contains(t, err.Error(), "--no-prune")
			assert.Contains(t, err.Error(), "spec.prune")
		})
	}
	require.NoError(t, previewThinEditor(context.Background(), req, prunedRecord(false)), "without spec.prune nothing is removed")
}

// Values that render nothing need --force under spec.prune, as they do for an
// instance of the CLI.
func TestThinEditor_RefusesAnEmptyRenderWithoutForce(t *testing.T) {
	req := controllerOwnedRequest(guardedResult())
	req.K8sClient = noWriteClient(t)

	for name, run := range map[string]func() error{
		"apply":   func() error { return executeThinEditor(context.Background(), req, prunedRecord(true)) },
		"dry-run": func() error { return previewThinEditor(context.Background(), req, prunedRecord(true)) },
	} {
		t.Run(name, func(t *testing.T) {
			err := run()
			require.Error(t, err)
			assert.Contains(t, err.Error(), "render produced 0 resources")
			assert.Contains(t, err.Error(), "because spec.prune is set")
			assert.Contains(t, err.Error(), "--force")
		})
	}

	req.Options.Force = true
	require.NoError(t, previewThinEditor(context.Background(), req, prunedRecord(true)))
	req.Options.Force = false
	require.NoError(t, previewThinEditor(context.Background(), req, prunedRecord(false)), "without spec.prune nothing is removed")
}

func TestPreviewThinEditor_ListsWhatTheControllerRemoves(t *testing.T) {
	req := controllerOwnedRequest(guardedResult())
	req.K8sClient = noWriteClient(t)
	req.Options.Force = true
	logs := captureLog(t)
	req.Log = output.InstanceLogger("hello")

	require.NoError(t, previewThinEditor(context.Background(), req, prunedRecord(true)))

	assert.Contains(t, logs.String(), "the controller would remove 1 resource(s)")
	assert.NotEmpty(t, logLine(logs.String(), "ConfigMap/demo/app-conf", output.StatusWouldPrune), logs.String())
	assert.NotEmpty(t, logLine(logs.String(), "PersistentVolumeClaim/demo/app-data", output.StatusKept), logs.String())
}

func modulePackage(name, uuid string) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": inventory.APIVersionModuleInstance, "kind": "ModulePackage",
		"metadata": map[string]any{"name": name, "namespace": "demo"},
		"status":   map[string]any{"instanceUUID": uuid},
	}}
}

func packageClient(listErr error, objs ...runtime.Object) *kubernetes.Client {
	dyn := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{
		inventory.ModuleInstanceGVR: "ModuleInstanceList", inventory.ModulePackageGVR: "ModulePackageList",
	}, objs...)
	if listErr != nil {
		dyn.PrependReactor("list", "modulepackages", func(k8stesting.Action) (bool, runtime.Object, error) {
			return true, nil, listErr
		})
	}
	return &kubernetes.Client{Dynamic: dyn, Resources: kubetest.Resources()}
}

// A ModulePackage with the same identity installs the instance already.
func TestExecute_RefusesASecondOwner(t *testing.T) {
	for name, dryRun := range map[string]bool{"apply dry run": true, "owner check": false} {
		t.Run(name, func(t *testing.T) {
			req := controllerOwnedRequest(guardedResult(liveManagedConfigMap("app-conf")))
			req.K8sClient = packageClient(nil, modulePackage("shop", guardedUUID), modulePackage("other", "another"))
			req.Options.DryRun = dryRun
			var err error
			if dryRun {
				err = Execute(context.Background(), req)
			} else {
				err = refuseSecondOwner(context.Background(), req, true)
			}
			requireExitCode(t, err, opmexit.ExitValidationError)
			assert.Contains(t, err.Error(), `ModulePackage "shop"`)
			assert.NotContains(t, err.Error(), "other")
			assert.Contains(t, err.Error(), "before any change")
		})
	}
}

// Without the CRD or the right to list packages the apply goes on.
func TestRefuseSecondOwner_GoesOnWhenPackagesCannotBeListed(t *testing.T) {
	gr := inventory.ModulePackageGVR.GroupResource()
	for name, listErr := range map[string]error{
		"no CRD":    apierrors.NewNotFound(gr, ""),
		"forbidden": apierrors.NewForbidden(gr, "", nil),
	} {
		t.Run(name, func(t *testing.T) {
			req := controllerOwnedRequest(guardedResult())
			req.K8sClient = packageClient(listErr)
			require.NoError(t, refuseSecondOwner(context.Background(), req, true))
		})
	}
	req := controllerOwnedRequest(guardedResult())
	req.K8sClient = packageClient(apierrors.NewServiceUnavailable("down"))
	require.Error(t, refuseSecondOwner(context.Background(), req, true), "any other failure stops the apply")
}
