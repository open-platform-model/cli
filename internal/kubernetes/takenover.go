package kubernetes

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
)

// takenOverRemovals names, sorted, the fields of live that the apply of
// rendered removes because it takes over what the controller applied: the
// controller holds them, no writer outside the OPM runtimes does, and rendered
// does not have them. A dry run cannot show this, since it takes nothing over.
// With applied, the dry run of the apply, the fields are removed from it too.
func takenOverRemovals(live, rendered, applied *unstructured.Unstructured) []string {
	if _, ok := takeOverControllerFields(live); !ok {
		return nil
	}
	theirs, others := map[string]any{}, map[string]any{}
	for _, e := range live.GetManagedFields() {
		set := fieldSet(e.FieldsV1)
		switch {
		case e.Manager == opmlabels.ManagedByController && e.Operation == metav1.ManagedFieldsOperationApply && e.Subresource == "":
			theirs = set
		case !slices.Contains(runtimeManagers, e.Manager):
			others = union(others, set)
		}
	}
	var target any
	if applied != nil {
		target = applied.Object
	}
	var removed []string
	dropFields("", theirs, others, rendered.Object, target, &removed)
	slices.Sort(removed)
	return removed
}

func fieldSet(fields *metav1.FieldsV1) map[string]any {
	var out map[string]any
	if raw, err := json.Marshal(fields); err == nil {
		_ = json.Unmarshal(raw, &out) //nolint:errcheck // an unreadable set holds no field
	}
	return out
}

// dropFields walks the FieldsV1 set beside the rendered and the applied value
// at path: a field or list item of the set that rendered lacks and others do
// not hold is appended to removed and deleted from applied, which it returns.
func dropFields(path string, set, others map[string]any, rendered, applied any, removed *[]string) any {
	for _, key := range slices.Sorted(maps.Keys(set)) {
		below, _ := set[key].(map[string]any) //nolint:errcheck // a set holds sets
		foreign, held := others[key].(map[string]any)
		kind, rest, _ := strings.Cut(key, ":")
		switch kind {
		case "f":
			name := strings.TrimPrefix(path+"."+rest, ".")
			want, _ := rendered.(map[string]any) //nolint:errcheck // no map has no field
			have, _ := applied.(map[string]any)  //nolint:errcheck // no map has no field
			value, ok := want[rest]
			if ok {
				next := dropFields(name, below, foreign, value, have[rest], removed)
				if have != nil && next != nil {
					have[rest] = next
				}
				continue
			}
			if !held {
				*removed = append(*removed, name)
				delete(have, rest)
			}
		case "k":
			var keys map[string]any
			if json.Unmarshal([]byte(rest), &keys) != nil {
				continue
			}
			want, have := itemWith(rendered, keys), itemWith(applied, keys)
			if want >= 0 {
				var target any
				if have >= 0 {
					target = applied.([]any)[have] //nolint:errcheck // itemWith found it in a list
				}
				dropFields(path+"["+rest+"]", below, foreign, rendered.([]any)[want], target, removed) //nolint:errcheck // itemWith found it in a list
				continue
			}
			if !held {
				*removed = append(*removed, path+"["+rest+"]")
				if have >= 0 {
					list := applied.([]any) //nolint:errcheck // itemWith found it in a list
					applied = slices.Concat(list[:have], list[have+1:])
				}
			}
		}
	}
	return applied
}

// itemWith is the index of the item of list whose fields hold keys, else -1.
func itemWith(list any, keys map[string]any) int {
	items, ok := list.([]any)
	if !ok {
		return -1
	}
	return slices.IndexFunc(items, func(item any) bool {
		m, ok := item.(map[string]any)
		if !ok {
			return false
		}
		for k, v := range keys {
			if have, found := m[k]; found && !reflect.DeepEqual(fmt.Sprint(have), fmt.Sprint(v)) {
				return false
			}
		}
		return true
	})
}
