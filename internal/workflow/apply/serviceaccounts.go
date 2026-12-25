package apply

import (
	"context"
	"fmt"

	"github.com/charmbracelet/log"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/open-platform-model/cli/internal/kubernetes"
)

// defaultServiceAccount exists in every namespace.
const defaultServiceAccount = "default"

var serviceAccountGVR = schema.GroupVersionResource{Version: "v1", Resource: "serviceaccounts"}

// warnMissingServiceAccounts names, once each, every service account a pod
// of the render asks for that neither the render nor the cluster holds: such
// pods do not start, while the apply itself succeeds. An account that cannot
// be read is not mentioned.
func warnMissingServiceAccounts(ctx context.Context, client *kubernetes.Client, resources []*unstructured.Unstructured, instanceLog *log.Logger) {
	rendered := map[string]bool{}
	for _, r := range resources {
		if gvk := r.GroupVersionKind(); gvk.Group == "" && gvk.Kind == "ServiceAccount" {
			rendered[r.GetNamespace()+"/"+r.GetName()] = true
		}
	}
	asked := map[string]bool{}
	for _, r := range resources {
		name := podServiceAccount(r)
		key := r.GetNamespace() + "/" + name
		if name == "" || name == defaultServiceAccount || rendered[key] || asked[key] {
			continue
		}
		asked[key] = true
		_, err := client.ResourceClient(serviceAccountGVR, r.GetNamespace()).Get(ctx, name, metav1.GetOptions{})
		if apierrors.IsNotFound(err) {
			instanceLog.Warn(fmt.Sprintf("%s/%s runs as service account %q, which neither the module renders nor namespace %q holds: its pods do not start until the account exists",
				r.GetKind(), r.GetName(), name, r.GetNamespace()))
		}
	}
}

// podServiceAccount is the service account the pods of obj run as; empty when
// obj makes no pods or names none.
func podServiceAccount(obj *unstructured.Unstructured) string {
	var path []string
	switch gvk := obj.GroupVersionKind(); {
	case gvk.Group == "" && gvk.Kind == "Pod":
		path = []string{"spec"}
	case gvk.Group == "apps", gvk.Group == "batch" && gvk.Kind == "Job":
		path = []string{"spec", "template", "spec"}
	case gvk.Group == "batch" && gvk.Kind == "CronJob":
		path = []string{"spec", "jobTemplate", "spec", "template", "spec"}
	default:
		return ""
	}
	name, _, _ := unstructured.NestedString(obj.Object, append(path, "serviceAccountName")...) //nolint:errcheck // a wrong type names none
	return name
}
