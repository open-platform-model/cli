package kubernetes

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func TestBringsWebhook(t *testing.T) {
	converting := clusterObject("apiextensions.k8s.io/v1", "CustomResourceDefinition", "", "foos.example.com")
	converting.Object["spec"] = map[string]any{"conversion": map[string]any{"strategy": "Webhook"}}
	for name, tc := range map[string]struct {
		obj  *unstructured.Unstructured
		want bool
	}{
		"validating": {clusterObject("admissionregistration.k8s.io/v1", "ValidatingWebhookConfiguration", "", "w"), true},
		"mutating":   {clusterObject("admissionregistration.k8s.io/v1", "MutatingWebhookConfiguration", "", "w"), true},
		"conversion": {converting, true},
		"apiservice": {clusterObject("apiregistration.k8s.io/v1", "APIService", "", "v1.example.com"), true},
		"plain CRD":  {clusterObject("apiextensions.k8s.io/v1", "CustomResourceDefinition", "", "bars.example.com"), false},
		"deployment": {clusterObject("apps/v1", "Deployment", "apps", "d"), false},
	} {
		assert.Equal(t, tc.want, bringsWebhook([]*unstructured.Unstructured{tc.obj}), name)
	}
}
