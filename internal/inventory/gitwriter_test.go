package inventory

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/cli/internal/kubernetes"
)

// The record is read from the cluster, so that what tells of Git survives the
// read.
func TestGitWriter(t *testing.T) {
	manager := func(name string, operation metav1.ManagedFieldsOperationType) []metav1.ManagedFieldsEntry {
		return []metav1.ManagedFieldsEntry{
			{Manager: kubernetes.FieldManager, Operation: metav1.ManagedFieldsOperationApply, APIVersion: APIVersionModuleInstance},
			{Manager: name, Operation: operation, APIVersion: APIVersionModuleInstance, FieldsType: "FieldsV1",
				FieldsV1: metav1.NewFieldsV1(`{"f:spec":{"f:owner":{}}}`)},
		}
	}
	const apply, update = metav1.ManagedFieldsOperationApply, metav1.ManagedFieldsOperationUpdate
	for name, tc := range map[string]struct {
		labels, annotations map[string]string
		managers            []metav1.ManagedFieldsEntry
		want                string
	}{
		"a Kustomization of Flux": {labels: map[string]string{
			"kustomize.toolkit.fluxcd.io/name": "apps", "kustomize.toolkit.fluxcd.io/namespace": "flux-system"}, want: "Flux"},
		"a HelmRelease of Flux": {labels: map[string]string{
			"helm.toolkit.fluxcd.io/name": "shop", "helm.toolkit.fluxcd.io/namespace": "shop"}, want: "Flux"},
		"the manager of Flux": {managers: manager("kustomize-controller", apply), want: "Flux"},
		"the annotation of Argo CD": {annotations: map[string]string{
			"argocd.argoproj.io/tracking-id": "apps:opmodel.dev/ModuleInstance:shop/shop"}, want: "Argo CD"},
		"the label of Argo CD":   {labels: map[string]string{"argocd.argoproj.io/instance": "apps"}, want: "Argo CD"},
		"the manager of Argo CD": {managers: manager("argocd-controller", apply), want: "Argo CD"},
		"nothing":                {},
		"the CLI and the controller": {managers: manager("opm-controller", update),
			labels: map[string]string{"app.kubernetes.io/managed-by": "opm-cli"}},
		"a person": {managers: manager("kubectl-edit", update),
			annotations: map[string]string{"kubectl.kubernetes.io/last-applied-configuration": "{}"}},
		// A label that many tools and people set, and no sign of Argo CD.
		"the common label of an app": {labels: map[string]string{"app.kubernetes.io/instance": "shop"}},
	} {
		t.Run(name, func(t *testing.T) {
			obj := &unstructured.Unstructured{Object: map[string]any{
				"apiVersion": APIVersionModuleInstance, "kind": KindModuleInstance,
				"metadata": map[string]any{"name": "shop", "namespace": "shop"},
				"spec":     map[string]any{"owner": OwnerController},
			}}
			obj.SetLabels(tc.labels)
			obj.SetAnnotations(tc.annotations)
			obj.SetManagedFields(tc.managers)
			rec, err := GetRecord(context.Background(), newDynamicClient(obj), "shop", "shop")
			require.NoError(t, err)
			require.NotNil(t, rec)

			assert.Equal(t, tc.want, GitWriter(rec))
		})
	}
}
