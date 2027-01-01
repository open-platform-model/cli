package apply

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/validation/field"
)

// A change to a fixed field is told without the value that the server sends.
func TestRefusalLine(t *testing.T) {
	obj := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "apps/v1", "kind": "Deployment",
		"metadata": map[string]any{"name": "web", "namespace": "shop"}}}
	fixed := apierrors.NewInvalid(schema.GroupKind{Group: "apps", Kind: "Deployment"}, "web",
		field.ErrorList{field.Invalid(field.NewPath("spec", "selector"), "a-long-dump", "field is immutable")})

	line := RefusalLine(obj, fixed)

	assert.Contains(t, line, "Deployment/shop/web: spec.selector cannot be changed")
	assert.NotContains(t, line, "a-long-dump")
	assert.Equal(t, "Deployment/web: no", RefusalLine(obj, errors.New("no")))
}
