package kubernetes

import (
	"encoding/base64"
	"fmt"
	"maps"
	"slices"
	"strings"

	"k8s.io/apimachinery/pkg/api/equality"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/structured-merge-diff/v7/fieldpath"
	"sigs.k8s.io/structured-merge-diff/v7/value"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
)

// FieldChange is a field that an apply would change.
type FieldChange struct {
	path   fieldpath.Path
	before string
	after  string
}

// String is the field in the form that kubectl prints in a conflict, and its
// value before and after. It never holds a value of a Secret.
func (c FieldChange) String() string {
	if c.before == c.after {
		return c.path.String() + "  changed"
	}
	return fmt.Sprintf("%s  %s -> %s", c.path, c.before, c.after)
}

// Within reports that the change is at the field path or below it.
func (c FieldChange) Within(path string) bool {
	for i := range c.path {
		if c.path[:i+1].String() == path {
			return true
		}
	}
	return false
}

// AppliedField is a field of a live object that the CLI applied and that a
// build does not give, or gives with another value.
type AppliedField struct {
	// Path has the form that kubectl prints in a conflict.
	Path string
	// Absent says that the build does not have the field.
	Absent bool
}

// FieldsBeside are the fields of live that the last apply of the CLI set and
// that rendered does not have, or has with another value. A list entry that
// rendered does not have counts as one field. What another program changed
// since is not among them: it took the field from the CLI.
func FieldsBeside(live, rendered *unstructured.Unstructured) []AppliedField {
	others := fieldsOf(live, func(e metav1.ManagedFieldsEntry) bool { return !slices.Contains(runtimeManagers, e.Manager) })
	rendered = withData(rendered)
	var beside []AppliedField
	seen := map[string]bool{}
	for path := range appliedByCLI(live).Leaves().All() {
		if isSecret(live) && *path[0].FieldName == "stringData" {
			// The API server keeps these under data, and keeps no owner there.
			path = slices.Concat(fieldpath.MakePathOrDie("data"), path[1:])
			if others.Has(path) {
				continue
			}
		}
		is, _, ok := follow(live.Object, path)
		if !ok {
			continue
		}
		want, depth, ok := follow(rendered.Object, path)
		if ok && sameValue(path, want, is) {
			continue
		}
		if !ok {
			path = path[:cutAt(path, depth)]
		}
		if text := path.String(); !seen[text] {
			seen[text] = true
			beside = append(beside, AppliedField{Path: text, Absent: !ok})
		}
	}
	return beside
}

// AppliedByCLI reports that the CLI applied obj and holds fields of it.
func AppliedByCLI(obj *unstructured.Unstructured) bool { return !appliedByCLI(obj).Empty() }

func appliedByCLI(obj *unstructured.Unstructured) *fieldpath.Set {
	return fieldsOf(obj, func(e metav1.ManagedFieldsEntry) bool {
		return e.Manager == fieldManagerName && e.Operation == metav1.ManagedFieldsOperationApply
	})
}

// fieldsOf are the managed fields of obj that the entries hold which want
// picks. An entry that cannot be read holds none.
func fieldsOf(obj *unstructured.Unstructured, want func(metav1.ManagedFieldsEntry) bool) *fieldpath.Set {
	all := fieldpath.NewSet()
	for _, e := range obj.GetManagedFields() {
		if e.FieldsV1 == nil || e.Subresource != "" || !want(e) {
			continue
		}
		set := &fieldpath.Set{}
		if err := set.FromJSON(e.FieldsV1.GetRawReader()); err == nil {
			all = all.Union(set)
		}
	}
	return all
}

func anyManager(metav1.ManagedFieldsEntry) bool { return true }

// cutAt is how much of path names what is missing when the element at depth is
// the first that is not there: the list entry, or else the whole path.
func cutAt(path fieldpath.Path, depth int) int {
	for i := depth; i < len(path); i++ {
		if path[i].FieldName == nil {
			return i + 1
		}
	}
	return len(path)
}

// follow is the value at path in root. When it is not there, depth is the
// index of the first element that is missing.
func follow(root any, path fieldpath.Path) (at any, depth int, ok bool) {
	at = root
	for i, element := range path {
		next, found := child(at, element)
		if !found || next == nil {
			return nil, i, false
		}
		at = next
	}
	return at, len(path), true
}

func child(in any, element fieldpath.PathElement) (any, bool) {
	if element.FieldName != nil {
		fields, ok := in.(map[string]any)
		if !ok {
			return nil, false
		}
		next, ok := fields[*element.FieldName]
		return next, ok
	}
	items, ok := in.([]any)
	if !ok {
		return nil, false
	}
	at := slices.IndexFunc(items, func(item any) bool {
		switch {
		case element.Key != nil:
			return hasKey(item, *element.Key)
		case element.Value != nil:
			return fmt.Sprint(item) == fmt.Sprint((*element.Value).Unstructured())
		}
		return false
	})
	if element.Index != nil && *element.Index < len(items) {
		at = *element.Index
	}
	if at < 0 {
		return nil, false
	}
	return items[at], true
}

// hasKey reports that item is the list entry that key names.
func hasKey(item any, key value.FieldList) bool {
	fields, ok := item.(map[string]any)
	if !ok {
		return false
	}
	for _, k := range key {
		have, ok := fields[k.Name]
		if !ok {
			have, ok = keyDefaults[k.Name]
		}
		if !ok || fmt.Sprint(have) != fmt.Sprint(k.Value.Unstructured()) {
			return false
		}
	}
	return true
}

// keyDefaults are the values the API server gives to a field that is part of
// the key of a list and that a build may leave out.
var keyDefaults = map[string]any{"protocol": "TCP"}

// quantityFields hold quantities, which the API server stores in their normal
// form.
var quantityFields = []string{"limits", "requests", "hard", "sizeLimit", "averageValue"}

// sameValue compares a value of a build with the one in the cluster without the
// help of the API server.
func sameValue(path fieldpath.Path, want, is any) bool {
	if equality.Semantic.DeepEqual(want, is) || bothRuntimes(path, want, is) {
		return true
	}
	if fields, ok := want.(map[string]any); ok && len(fields) == 0 {
		// An empty object asks for no field.
		_, same := is.(map[string]any)
		return same
	}
	if !slices.ContainsFunc(path, func(e fieldpath.PathElement) bool {
		return e.FieldName != nil && slices.Contains(quantityFields, *e.FieldName)
	}) {
		return false
	}
	a, errA := resource.ParseQuantity(fmt.Sprint(want))
	b, errB := resource.ParseQuantity(fmt.Sprint(is))
	return errA == nil && errB == nil && a.Cmp(b) == 0
}

// bothRuntimes reports the managed-by label with the name of an OPM runtime on
// each side, which is how a move shows and no change of anybody.
func bothRuntimes(path fieldpath.Path, one, other any) bool {
	last := path[len(path)-1]
	return last.FieldName != nil && *last.FieldName == opmlabels.ManagedBy &&
		slices.Contains(runtimeManagers, fmt.Sprint(one)) && slices.Contains(runtimeManagers, fmt.Sprint(other))
}

func isSecret(obj *unstructured.Unstructured) bool {
	gvk := obj.GroupVersionKind()
	return gvk.Group == "" && gvk.Kind == "Secret"
}

// withData is obj, or for a Secret with stringData a copy that has it where the
// API server stores it.
func withData(obj *unstructured.Unstructured) *unstructured.Unstructured {
	plain, ok := obj.Object["stringData"].(map[string]any)
	if !isSecret(obj) || !ok {
		return obj
	}
	obj = obj.DeepCopy()
	data, _ := obj.Object["data"].(map[string]any) //nolint:errcheck // an absent field holds no keys
	if data == nil {
		data = map[string]any{}
	}
	for key, text := range plain {
		data[key] = base64.StdEncoding.EncodeToString([]byte(fmt.Sprint(text)))
	}
	obj.Object["data"] = data
	delete(obj.Object, "stringData")
	return obj
}

// fieldComparison finds the fields that differ between two states of an
// object.
type fieldComparison struct {
	secret bool
	// onlyWanted leaves out what the state after does not have. It is for a
	// build, which knows nothing of what the cluster added.
	onlyWanted bool
	// skip are fields that are not compared, nil for none.
	skip    *fieldpath.Set
	changes []FieldChange
}

// compareFields are the fields that differ between live and applied, the
// answer of the API server to an apply.
func compareFields(live, applied *unstructured.Unstructured) []FieldChange {
	c := fieldComparison{secret: isSecret(live)}
	c.run(live, applied, fieldsOf(live, anyManager).Union(fieldsOf(applied, anyManager)))
	return c.changes
}

// compareWanted are the fields of rendered that live does not have, or has with
// a value that somebody other than the CLI gave it. A value that the CLI
// applied can look different only because the API server stores another form.
func compareWanted(live, rendered *unstructured.Unstructured) []FieldChange {
	c := fieldComparison{secret: isSecret(live), onlyWanted: true, skip: appliedByCLI(live)}
	c.run(live, withData(rendered), fieldsOf(live, anyManager))
	return c.changes
}

func (c *fieldComparison) run(before, after *unstructured.Unstructured, known *fieldpath.Set) {
	before, after = before.DeepCopy(), after.DeepCopy()
	stripServerManagedFields(before.Object)
	stripServerManagedFields(after.Object)
	c.compare(nil, known, before.Object, after.Object)
}

// compare walks both values at path. known are the managed fields below path:
// they say by which fields the entries of a list are told apart. nil is an
// absent value.
func (c *fieldComparison) compare(path fieldpath.Path, known *fieldpath.Set, before, after any) {
	if after == nil && c.onlyWanted || isEmpty(before) && isEmpty(after) {
		return
	}
	if beforeFields, afterFields, ok := bothAs[map[string]any](before, after); ok {
		names := slices.AppendSeq(slices.Collect(maps.Keys(beforeFields)), maps.Keys(afterFields))
		slices.Sort(names)
		for _, name := range slices.Compact(names) {
			element := fieldpath.PathElement{FieldName: &name}
			c.compare(append(path.Copy(), element), below(known, element), beforeFields[name], afterFields[name])
		}
		return
	}
	if beforeItems, afterItems, ok := bothAs[[]any](before, after); ok && c.compareEntries(path, known, beforeItems, afterItems) {
		return
	}
	c.leaf(path, before, after)
}

// bothAs is both values as a T, of which one may be absent.
func bothAs[T any](before, after any) (b, a T, ok bool) {
	b, isB := before.(T)
	a, isA := after.(T)
	return b, a, (isB || before == nil) && (isA || after == nil)
}

func (c *fieldComparison) leaf(path fieldpath.Path, before, after any) {
	if equality.Semantic.DeepEqual(before, after) || len(path) == 0 || before != nil && after != nil && bothRuntimes(path, before, after) {
		return
	}
	if c.onlyWanted && (before == nil && isZero(after) || before != nil && sameValue(path, after, before) || c.skip.Has(path)) {
		return
	}
	c.changes = append(c.changes, FieldChange{path: path, before: c.word(path, before), after: c.word(path, after)})
}

// compareEntries compares two lists whose entries have a key. It reports false
// for a list that is one value.
func (c *fieldComparison) compareEntries(path fieldpath.Path, known *fieldpath.Set, before, after []any) bool {
	names, values := entryKeys(known)
	if len(names) == 0 && !values {
		return false
	}
	beforeEntries, ok := entriesByKey(before, names)
	if !ok {
		return false
	}
	afterEntries, ok := entriesByKey(after, names)
	if !ok {
		return false
	}
	for _, entry := range beforeEntries {
		other, found := entryOf(afterEntries, entry.key)
		switch at := append(path.Copy(), entry.key); {
		case found:
			c.compare(at, below(known, entry.key), entry.value, other)
		case !c.onlyWanted:
			c.leaf(at, entry.value, nil)
		}
	}
	for _, entry := range afterEntries {
		if _, found := entryOf(beforeEntries, entry.key); !found {
			c.leaf(append(path.Copy(), entry.key), nil, entry.value)
		}
	}
	return true
}

type listEntry struct {
	key   fieldpath.PathElement
	value any
}

func entryOf(entries []listEntry, key fieldpath.PathElement) (any, bool) {
	at := slices.IndexFunc(entries, func(e listEntry) bool { return e.key.Equals(key) })
	if at < 0 {
		return nil, false
	}
	return entries[at].value, true
}

// entryKeys says how the entries of the list are told apart whose managed
// fields are known: by the fields names, or by their values.
func entryKeys(known *fieldpath.Set) (names []string, values bool) {
	add := func(element fieldpath.PathElement) {
		values = values || element.Value != nil
		if element.Key == nil {
			return
		}
		for _, field := range *element.Key {
			if !slices.Contains(names, field.Name) {
				names = append(names, field.Name)
			}
		}
	}
	if known != nil {
		known.Members.Iterate(add)
		known.Children.Iterate(add)
	}
	return names, values
}

// entriesByKey gives each item its key, by the fields names or without them by
// its value. ok is false when two have the same one or one has none.
func entriesByKey(items []any, names []string) (entries []listEntry, ok bool) {
	for _, item := range items {
		var key fieldpath.PathElement
		if len(names) == 0 {
			key = fieldpath.ValueElement(value.NewValueInterface(item))
		} else {
			fields, isMap := item.(map[string]any)
			if !isMap {
				return nil, false
			}
			var parts value.FieldList
			for _, name := range names {
				part, given := fields[name]
				if !given {
					part, given = keyDefaults[name]
				}
				if given {
					parts = append(parts, value.Field{Name: name, Value: value.NewValueInterface(part)})
				}
			}
			if len(parts) == 0 {
				return nil, false
			}
			parts.Sort()
			key = fieldpath.PathElement{Key: &parts}
		}
		if _, twice := entryOf(entries, key); twice {
			return nil, false
		}
		entries = append(entries, listEntry{key: key, value: item})
	}
	return entries, true
}

func below(known *fieldpath.Set, element fieldpath.PathElement) *fieldpath.Set {
	if known == nil {
		return nil
	}
	next, ok := known.Children.Get(element)
	if !ok {
		return nil
	}
	return next
}

func isEmpty(v any) bool {
	switch v := v.(type) {
	case nil:
		return true
	case map[string]any:
		return len(v) == 0
	case []any:
		return len(v) == 0
	}
	return false
}

// isZero reports a value that the API server leaves out of what it stores.
func isZero(v any) bool { return v == "" || v == false || v == int64(0) || isEmpty(v) }

// longValue is the length from which on a value is not printed.
const longValue = 100

// word is a value as a line of the output shows it.
func (c *fieldComparison) word(path fieldpath.Path, v any) string {
	switch v := v.(type) {
	case nil:
		return "(none)"
	case map[string]any, []any:
		return "(set)"
	default:
		text := fmt.Sprint(v)
		switch {
		case c.secret && !isPlain(path):
			return hiddenValue
		case text == "":
			return `""`
		case len(text) > longValue || strings.ContainsAny(text, "\n\r\x1b"):
			return "(long text)"
		}
		return text
	}
}

// isPlain reports a field of a Secret that holds no secret value.
func isPlain(path fieldpath.Path) bool {
	if path[0].FieldName == nil {
		return false
	}
	switch *path[0].FieldName {
	case "type", "immutable":
		return true
	case "metadata":
		last := path[len(path)-1]
		return last.FieldName == nil || *last.FieldName != lastAppliedAnnotation
	}
	return false
}
