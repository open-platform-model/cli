package kubernetes

import (
	"sync"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/managedfields"
	"k8s.io/client-go/applyconfigurations"
	"k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/structured-merge-diff/v7/typed"
)

// schemas knows how server-side apply compares the kinds of Kubernetes itself.
var schemas = sync.OnceValue(func() managedfields.TypeConverter { return applyconfigurations.NewTypeConverter(scheme.Scheme) })

// FieldsOnlyIn are the fields of one build of an object that the other one does
// not have, or has with another value, in the form that kubectl prints in a
// conflict. A list entry that is
// missing counts once. A kind that client-go does not know has lists that are one
// value, as for server-side apply without a schema.
func FieldsOnlyIn(object, other *unstructured.Unstructured) []string {
	object, other = withData(object), withData(other)
	differs, err := compareBuilds(schemas(), other, object)
	if err != nil {
		differs, err = compareBuilds(managedfields.NewDeducedTypeConverter(), other, object)
	}
	if err != nil {
		return nil // no build of a module is an object without a type
	}
	var fields []string
	seen := map[string]bool{}
	for path := range differs.Added.Union(differs.Modified).Leaves().All() {
		is, _, ok := follow(object.Object, path)
		if !ok {
			continue // a null, which asks for nothing
		}
		want, depth, there := follow(other.Object, path)
		if there && sameValue(path, want, is) {
			continue
		}
		if !there {
			path = path[:cutAt(path, depth)]
		}
		if text := path.String(); !seen[text] {
			seen[text] = true
			fields = append(fields, text)
		}
	}
	return fields
}

func compareBuilds(types managedfields.TypeConverter, before, after *unstructured.Unstructured) (*typed.Comparison, error) {
	was, err := types.ObjectToTyped(before, typed.AllowDuplicates)
	if err != nil {
		return nil, err
	}
	is, err := types.ObjectToTyped(after, typed.AllowDuplicates)
	if err != nil {
		return nil, err
	}
	return was.Compare(is)
}
