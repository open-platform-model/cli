package inventory

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8sclient "k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	k8stesting "k8s.io/client-go/testing"

	"github.com/open-platform-model/cli/internal/kubernetes"
)

// forbiddenCRDClient is a client of a user who may not read CRDs, against an
// API whose OpenAPI index is paths and whose opmodel.dev document is doc.
func forbiddenCRDClient(t *testing.T, paths, doc string) *kubernetes.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/openapi/v3":
			_, _ = w.Write([]byte(paths))
		case "/openapi/v3/apis/opmodel.dev/v1alpha1":
			_, _ = w.Write([]byte(doc))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)

	dyn := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())
	dyn.PrependReactor("get", "customresourcedefinitions", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewForbidden(crdGVR.GroupResource(), CRDNameModuleInstances, errors.New("cluster scope"))
	})
	return &kubernetes.Client{Dynamic: dyn, Clientset: k8sclient.NewForConfigOrDie(&rest.Config{Host: srv.URL})}
}

const openAPIPaths = `{"paths":{"apis/opmodel.dev/v1alpha1":{"serverRelativeURL":"/openapi/v3/apis/opmodel.dev/v1alpha1"}}}`

func openAPIDoc(specProps, statusProps string) string {
	return `{"components":{"schemas":{"dev.opmodel.v1alpha1.ModuleInstance":{
		"x-kubernetes-group-version-kind":[{"group":"opmodel.dev","kind":"ModuleInstance","version":"v1alpha1"}],
		"properties":{"spec":{"properties":{` + specProps + `}},"status":{"properties":{` + statusProps + `}}}}}}}`
}

func TestCRDGates_ForbiddenReadUsesTheOpenAPIDocument(t *testing.T) {
	ctx := context.Background()

	client := forbiddenCRDClient(t, openAPIPaths, openAPIDoc(`"owner":{}`, `"inventory":{},"requiredContracts":{}`))
	require.NoError(t, GateCRDPresent(ctx, client))
	records, err := ReadCRDFieldFloor(ctx, client)
	require.NoError(t, err)
	assert.True(t, records)

	outdated := forbiddenCRDClient(t, openAPIPaths, openAPIDoc(``, `"inventory":{}`))
	_, err = ReadCRDFieldFloor(ctx, outdated)
	require.ErrorContains(t, err, "missing required fields")

	absent := forbiddenCRDClient(t, `{"paths":{}}`, ``)
	require.ErrorContains(t, GateCRDPresent(ctx, absent), "ModuleInstance CRD not found")
}

// With neither source readable nothing can be checked, and the apply goes on.
func TestCRDGates_NothingReadableDoesNotRefuse(t *testing.T) {
	client := forbiddenCRDClient(t, `not json`, ``)
	require.NoError(t, GateCRDPresent(context.Background(), client))
	require.NoError(t, GateCRDFieldFloor(context.Background(), client))
}
