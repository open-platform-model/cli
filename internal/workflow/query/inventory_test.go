package query

import (
	"context"
	"errors"
	"net"
	"net/url"
	"os"
	"syscall"
	"testing"

	"github.com/open-platform-model/cli/internal/kubernetes/kubetest"

	opmexit "github.com/open-platform-model/cli/internal/exit"

	"github.com/charmbracelet/log"
	"github.com/open-platform-model/cli/internal/cmdutil"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"
)

func makeCRClient(objs ...*unstructured.Unstructured) *kubernetes.Client {
	scheme := runtime.NewScheme()
	runtimeObjs := make([]runtime.Object, len(objs))
	for i, o := range objs {
		runtimeObjs[i] = o
	}
	listKinds := map[schema.GroupVersionResource]string{
		inventory.ModuleInstanceGVR: "ModuleInstanceList", inventory.ModulePackageGVR: "ModulePackageList",
	}
	return &kubernetes.Client{
		Resources: kubetest.Resources(),
		Dynamic:   dynamicfake.NewSimpleDynamicClientWithCustomListKinds(scheme, listKinds, runtimeObjs...),
	}
}

// makeModuleInstanceCR builds a ModuleInstance CR with the CLI's spec/status
// subset for tests.
func makeModuleInstanceCR(name, namespace, instanceID string) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": inventory.APIVersionModuleInstance,
		"kind":       inventory.KindModuleInstance,
		"metadata": map[string]any{
			"name":      name,
			"namespace": namespace,
		},
		"spec": map[string]any{
			"owner": inventory.OwnerCLI,
			"module": map[string]any{
				"path":    "opmodel.dev/modules/myapp@v0",
				"version": "0.1.0",
			},
		},
		"status": map[string]any{
			"instanceUUID": instanceID,
			"inventory": map[string]any{
				"revision": int64(1),
				"count":    int64(0),
				"entries":  []any{},
			},
		},
	}}
}

func silentLogger() *log.Logger { return log.New(nil) }

func TestResolveInventory_ByInstanceName_Success(t *testing.T) {
	cr := makeModuleInstanceCR("myapp", "default", "uuid-abc-123")
	client := makeCRClient(cr)
	ctx := context.Background()
	rsf := &cmdutil.InstanceSelectorFlags{InstanceName: "myapp", Namespace: "default"}
	inv, live, missing, _, err := ResolveInventory(ctx, client, rsf, "default", silentLogger())
	require.NoError(t, err)
	require.NotNil(t, inv)
	assert.Equal(t, "myapp", inv.Name)
	assert.Equal(t, "uuid-abc-123", inv.InstanceUUID)
	assert.Empty(t, live)
	assert.Empty(t, missing)
}

func TestResolveInventory_ByInstanceID_Success(t *testing.T) {
	cr := makeModuleInstanceCR("myapp", "production", "uuid-xyz-789")
	client := makeCRClient(cr)
	ctx := context.Background()
	rsf := &cmdutil.InstanceSelectorFlags{InstanceName: "myapp", InstanceID: "uuid-xyz-789", Namespace: "production"}
	inv, live, missing, _, err := ResolveInventory(ctx, client, rsf, "production", silentLogger())
	require.NoError(t, err)
	require.NotNil(t, inv)
	assert.Equal(t, "uuid-xyz-789", inv.InstanceUUID)
	assert.Empty(t, live)
	assert.Empty(t, missing)
}

func TestResolveInventory_ByInstanceID_NoInstanceName(t *testing.T) {
	cr := makeModuleInstanceCR("myapp", "default", "uuid-nnn-000")
	client := makeCRClient(cr)
	ctx := context.Background()
	rsf := &cmdutil.InstanceSelectorFlags{InstanceID: "uuid-nnn-000", Namespace: "default"}
	inv, live, _, _, err := ResolveInventory(ctx, client, rsf, "default", silentLogger())
	require.NoError(t, err)
	require.NotNil(t, inv)
	assert.Empty(t, live)
	assert.Equal(t, "uuid-nnn-000", inv.InstanceUUID)
}

func TestResolveInventory_NotFound(t *testing.T) {
	client := makeCRClient()
	ctx := context.Background()
	rsf := &cmdutil.InstanceSelectorFlags{InstanceName: "nonexistent", Namespace: "default"}
	inv, live, missing, _, err := ResolveInventory(ctx, client, rsf, "default", silentLogger())
	require.Error(t, err)
	assert.Nil(t, inv)
	assert.Nil(t, live)
	assert.Nil(t, missing)
	var exitErr *opmexit.ExitError
	require.True(t, errors.As(err, &exitErr))
	assert.Equal(t, opmexit.ExitNotFound, exitErr.Code)
}

// forbidConfigMapGets makes every ConfigMap GET on client fail with Forbidden.
func forbidConfigMapGets(t *testing.T, client *kubernetes.Client) {
	t.Helper()
	fake, ok := client.Dynamic.(*dynamicfake.FakeDynamicClient)
	require.True(t, ok)
	fake.PrependReactor("get", "configmaps", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewForbidden(schema.GroupResource{Resource: "configmaps"}, "settings", nil)
	})
}

// withEntries sets the CR's status.inventory entries.
func withEntries(cr *unstructured.Unstructured, entries ...map[string]any) *unstructured.Unstructured {
	list := make([]any, len(entries))
	for i, e := range entries {
		list[i] = e
	}
	inv := cr.Object["status"].(map[string]any)["inventory"].(map[string]any)
	inv["entries"] = list
	inv["count"] = int64(len(entries))
	return cr
}

func TestResolveInventory_ReturnsUnreadable(t *testing.T) {
	cr := withEntries(makeModuleInstanceCR("guarded", "default", "uuid-abc-123"),
		map[string]any{"kind": "ConfigMap", "namespace": "default", "name": "settings", "v": "v1"})
	client := makeCRClient(cr)
	forbidConfigMapGets(t, client)
	rsf := &cmdutil.InstanceSelectorFlags{InstanceName: "guarded", Namespace: "default"}

	inv, live, missing, unreadable, err := ResolveInventory(context.Background(), client, rsf, "default", silentLogger())
	require.NoError(t, err)
	require.NotNil(t, inv)
	assert.Empty(t, live)
	assert.Empty(t, missing)
	require.Len(t, unreadable, 1)
	assert.Equal(t, "settings", unreadable[0].Entry.Name)
	assert.True(t, apierrors.IsForbidden(unreadable[0].Err))
}

// A failed read of the ModuleInstance record itself stops the command with an
// exit code chosen by its cause, and ResolveInventory prints the error itself
// (Printed), so the command does not print it a second time. Only per-resource
// reads become unreadable entries.
func TestResolveInventory_RecordReadErrorExitsByCause(t *testing.T) {
	moduleInstances := schema.GroupResource{Group: "opmodel.dev", Resource: "moduleinstances"}
	// The error client-go returns when the API server refuses the connection.
	refusedDial := &url.Error{
		Op:  "Get",
		URL: "https://127.0.0.1:1/apis/opmodel.dev/v1alpha1/namespaces/default/moduleinstances/guarded",
		Err: &net.OpError{
			Op:   "dial",
			Net:  "tcp",
			Addr: &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 1},
			Err:  os.NewSyscallError("connect", syscall.ECONNREFUSED),
		},
	}

	paths := []struct {
		name string
		verb string
		rsf  *cmdutil.InstanceSelectorFlags
	}{
		{"by name", "get", &cmdutil.InstanceSelectorFlags{InstanceName: "guarded", Namespace: "default"}},
		{"by uuid", "list", &cmdutil.InstanceSelectorFlags{InstanceID: "uuid-abc-123", Namespace: "default"}},
	}
	causes := []struct {
		name     string
		err      error
		wantCode int
	}{
		{"forbidden", apierrors.NewForbidden(moduleInstances, "guarded", nil), opmexit.ExitPermissionDenied},
		{"refused dial", refusedDial, opmexit.ExitConnectivityError},
		{"internal server error", apierrors.NewInternalError(errors.New("etcd is down")), opmexit.ExitGeneralError},
	}

	for _, p := range paths {
		for _, c := range causes {
			t.Run(p.name+"/"+c.name, func(t *testing.T) {
				client := makeCRClient()
				fake, ok := client.Dynamic.(*dynamicfake.FakeDynamicClient)
				require.True(t, ok)
				fake.PrependReactor(p.verb, "moduleinstances", func(k8stesting.Action) (bool, runtime.Object, error) {
					return true, nil, c.err
				})

				inv, _, _, unreadable, err := ResolveInventory(context.Background(), client, p.rsf, "default", silentLogger())
				assert.Nil(t, inv)
				assert.Nil(t, unreadable)
				var exitErr *opmexit.ExitError
				require.ErrorAs(t, err, &exitErr)
				assert.Equal(t, c.wantCode, exitErr.Code, "exit code")
				assert.True(t, exitErr.Printed, "ResolveInventory logs the error, so it must mark it Printed")
			})
		}
	}
}
