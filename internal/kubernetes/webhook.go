package kubernetes

import (
	"errors"
	"net/http"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// bringsWebhook reports that objs hold something the API server calls to
// answer requests: an admission webhook, a conversion webhook of a
// CustomResourceDefinition, or an APIService. When that service is down, the
// dry runs of its own app fail, and the apply that repairs it must still run.
func bringsWebhook(objs []*unstructured.Unstructured) bool {
	for _, obj := range objs {
		gvk := obj.GroupVersionKind()
		switch {
		case gvk.Group == "admissionregistration.k8s.io" &&
			(gvk.Kind == "ValidatingWebhookConfiguration" || gvk.Kind == "MutatingWebhookConfiguration"):
			return true
		case gvk.Group == "apiregistration.k8s.io" && gvk.Kind == "APIService":
			return true
		case isCRD(gvk):
			strategy, _, _ := unstructured.NestedString(obj.Object, "spec", "conversion", "strategy") //nolint:errcheck // a malformed CRD brings none
			if strategy == "Webhook" {
				return true
			}
		}
	}
	return false
}

// serverError reports an answer of the API server with a code of 500 to 599.
// A request that got no answer has none.
func serverError(err error) bool {
	var status apierrors.APIStatus
	if !errors.As(err, &status) {
		return false
	}
	code := status.Status().Code
	return code >= http.StatusInternalServerError && code < 600
}

// NoVerdict reports a dry run of an object of r's apply that says nothing
// although it got no answer: the apply brings the webhook that may be down,
// and goes on. Each removal then still waits for the turn of its own object.
func (r *ApplyResult) NoVerdict(err error) bool {
	return r.bringsWebhook && serverError(err)
}
