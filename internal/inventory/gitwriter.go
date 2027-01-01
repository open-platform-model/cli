package inventory

import (
	"maps"
	"slices"
	"strings"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// gitWriters are the programs that write objects from Git, and what each
// leaves on an object: labels and annotations of its own, and its name as a
// field manager.
var gitWriters = []struct {
	name     string
	marks    []string
	managers []string
}{
	{"Flux", []string{"kustomize.toolkit.fluxcd.io/", "helm.toolkit.fluxcd.io/"}, []string{"kustomize-controller", "helm-controller"}},
	{"Argo CD", []string{"argocd.argoproj.io/tracking-id", "argocd.argoproj.io/instance"}, []string{"argocd-controller", "argocd-application-controller"}},
}

// GitWriter is "Flux" or "Argo CD" when that program writes the record, else
// empty.
func GitWriter(rec *Record) string { return rec.gitWriter }

func gitWriterOf(obj *unstructured.Unstructured) string {
	marks := slices.Concat(slices.Collect(maps.Keys(obj.GetLabels())), slices.Collect(maps.Keys(obj.GetAnnotations())))
	for _, writer := range gitWriters {
		for _, prefix := range writer.marks {
			if slices.ContainsFunc(marks, func(mark string) bool { return strings.HasPrefix(mark, prefix) }) {
				return writer.name
			}
		}
		for _, entry := range obj.GetManagedFields() {
			if slices.Contains(writer.managers, entry.Manager) {
				return writer.name
			}
		}
	}
	return ""
}
