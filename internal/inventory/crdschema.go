package inventory

import (
	"context"
	"encoding/json"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"

	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
)

// readModuleInstanceCRD reads the ModuleInstance CRD. A CRD is a
// cluster-scoped object, so a user with rights in one namespace may not read
// it. The API's OpenAPI document, which every signed-in user can read, holds
// the same schema, and the returned object is then built from it. It returns
// a NotFound error when the API does not serve the kind, and nil with no
// error when neither source can be read, so that nothing can be checked.
func readModuleInstanceCRD(ctx context.Context, client *kubernetes.Client) (*unstructured.Unstructured, error) {
	crd, err := client.Dynamic.Resource(crdGVR).Get(ctx, CRDNameModuleInstances, metav1.GetOptions{})
	if !apierrors.IsForbidden(err) {
		return crd, err
	}

	root, served, openAPIErr := openAPIModuleInstance(client)
	switch {
	case openAPIErr != nil:
		output.Debug("cannot check the ModuleInstance CRD: reading it was denied and the OpenAPI document could not be read",
			"error", openAPIErr)
		return nil, nil
	case !served:
		return nil, apierrors.NewNotFound(crdGVR.GroupResource(), CRDNameModuleInstances)
	}
	return &unstructured.Unstructured{Object: map[string]any{
		"spec": map[string]any{"versions": []any{map[string]any{
			"name": VersionV1Alpha1, "served": true, "storage": true,
			"schema": map[string]any{"openAPIV3Schema": root},
		}}},
	}}, nil
}

// ReadModuleInstanceCRD is the ModuleInstance CRD, or nil when its schema
// cannot be read: what depends on it is then not known.
func ReadModuleInstanceCRD(ctx context.Context, client *kubernetes.Client) *unstructured.Unstructured {
	crd, err := readModuleInstanceCRD(ctx, client)
	if err != nil {
		output.Debug("the ModuleInstance CRD could not be read", "error", err)
		return nil
	}
	return crd
}

// openAPIModuleInstance is the schema of ModuleInstance in the API's OpenAPI
// document; served is false when the API does not serve the kind.
func openAPIModuleInstance(client *kubernetes.Client) (root map[string]any, served bool, err error) {
	paths, err := client.Clientset.Discovery().OpenAPIV3().Paths()
	if err != nil {
		return nil, false, err
	}
	gv, ok := paths["apis/"+APIVersionModuleInstance]
	if !ok {
		return nil, false, nil
	}
	data, err := gv.Schema(runtime.ContentTypeJSON)
	if err != nil {
		return nil, false, err
	}
	var doc struct {
		Components struct {
			Schemas map[string]map[string]any `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, false, err
	}
	for _, s := range doc.Components.Schemas {
		kinds, _, _ := unstructured.NestedSlice(s, "x-kubernetes-group-version-kind") //nolint:errcheck // a schema of no kind is skipped
		for _, k := range kinds {
			if m, ok := k.(map[string]any); ok && m["kind"] == KindModuleInstance && m["group"] == GroupOpmodel {
				return s, true, nil
			}
		}
	}
	return nil, false, nil
}
