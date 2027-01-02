package kubernetes

import (
	"bytes"
	"context"
	"fmt"
	"reflect"
	"strings"

	"github.com/gonvenience/ytbx"
	"github.com/homeport/dyff/pkg/dyff"
	"gopkg.in/yaml.v3"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/open-platform-model/cli/internal/output"
)

// ResourceState represents the state of a resource in a diff comparison.
type ResourceState string

const (
	// ResourceModified means the resource exists both locally and on the cluster with differences.
	ResourceModified ResourceState = "modified"
	// ResourceAdded means the resource exists locally but not on the cluster.
	ResourceAdded ResourceState = "added"
	// ResourceOrphaned means the resource exists on the cluster but not in the local render.
	ResourceOrphaned ResourceState = "orphaned"
	// ResourceUnchanged means the resource exists both locally and on the cluster with no differences.
	ResourceUnchanged ResourceState = "unchanged"
)

// resourceDiff contains the diff details for a single resource.
type resourceDiff struct {
	// Kind is the Kubernetes resource kind.
	Kind string
	// Name is the resource name.
	Name string
	// Namespace is the resource namespace.
	Namespace string
	// State indicates whether the resource is modified, added, or orphaned.
	State ResourceState
	// Diff is the human-readable diff output (only for modified resources).
	Diff string
	// Refused is the API server's refusal of the dry run of the apply; the
	// Diff then compares only the fields the render holds.
	Refused error
	// Notes are lines that say what the apply does beside the difference.
	Notes []string
	// Object is the rendered object.
	Object *unstructured.Unstructured
}

// DiffResult contains the full diff output.
type DiffResult struct {
	// Resources is the list of resource diffs.
	Resources []resourceDiff
	// Modified is the count of modified resources.
	Modified int
	// Added is the count of added resources.
	Added int
	// Orphaned is the count of orphaned resources.
	Orphaned int
	// Unchanged is the count of unchanged resources.
	Unchanged int
	// Errors lists the rendered resources that could not be read (any error
	// other than NotFound) or compared. Such a resource is in no count above,
	// so a result with Errors is incomplete whatever IsEmpty says.
	Errors []*DiffError
	// Partial lists the resources whose comparison could not use a dry run of
	// the apply, so that it cannot show every change.
	Partial []*DiffError
	// NoDryRun reports that the caller may not send a dry run.
	NoDryRun bool
	// LeftAlone lists what the apply leaves alone, an entry for each resource
	// with something to name, also for one that counts as unchanged.
	LeftAlone []LeftAlone
	// WrongMarks are the rendered resources whose keep annotation has, after
	// an apply, a value that is not allowed.
	WrongMarks []WrongMark
}

// DiffError is a rendered resource Diff could not read or compare.
type DiffError struct {
	Kind      string
	Namespace string
	Name      string
	Err       error

	// Object is the rendered object, in DiffResult.Partial.
	Object *unstructured.Unstructured
}

func (e *DiffError) Error() string {
	if e.Namespace == "" {
		return fmt.Sprintf("%s/%s: %v", e.Kind, e.Name, e.Err)
	}
	return fmt.Sprintf("%s/%s/%s: %v", e.Kind, e.Namespace, e.Name, e.Err)
}

func (e *DiffError) Unwrap() error { return e.Err }

// IsEmpty returns true if there are no differences among the resources that
// were compared. It says nothing about the resources in Errors.
func (r *DiffResult) IsEmpty() bool {
	return r.Modified == 0 && r.Added == 0 && r.Orphaned == 0
}

// SummaryLine returns a human-readable summary of the diff.
func (r *DiffResult) SummaryLine() string {
	if r.IsEmpty() {
		return "No differences found"
	}

	var parts []string
	if r.Modified > 0 {
		parts = append(parts, fmt.Sprintf("%d modified", r.Modified))
	}
	if r.Added > 0 {
		parts = append(parts, fmt.Sprintf("%d added", r.Added))
	}
	if r.Orphaned > 0 {
		parts = append(parts, fmt.Sprintf("%d orphaned", r.Orphaned))
	}
	return strings.Join(parts, ", ")
}

// Comparer wraps the diff comparison logic. It uses dyff by default but
// can be replaced with a different implementation.
type Comparer interface {
	// Compare compares two YAML documents and returns a human-readable diff.
	// Returns empty string if there are no differences.
	Compare(rendered, live *unstructured.Unstructured) (string, error)
}

// dyffComparer is the default comparer implementation using homeport/dyff.
type dyffComparer struct{}

// NewComparer creates a new Comparer using dyff.
func NewComparer() Comparer {
	return &dyffComparer{}
}

// Compare compares two unstructured resources using dyff for semantic YAML comparison.
func (c *dyffComparer) Compare(rendered, live *unstructured.Unstructured) (string, error) {
	// Marshal both to YAML for dyff comparison
	renderedYAML, err := yaml.Marshal(rendered.Object)
	if err != nil {
		return "", fmt.Errorf("marshaling rendered resource: %w", err)
	}

	liveYAML, err := yaml.Marshal(live.Object)
	if err != nil {
		return "", fmt.Errorf("marshaling live resource: %w", err)
	}

	// Parse YAML documents for dyff
	renderedDocs, err := ytbx.LoadDocuments(renderedYAML)
	if err != nil {
		return "", fmt.Errorf("parsing rendered YAML: %w", err)
	}

	liveDocs, err := ytbx.LoadDocuments(liveYAML)
	if err != nil {
		return "", fmt.Errorf("parsing live YAML: %w", err)
	}

	renderedInput := ytbx.InputFile{
		Location:  "rendered",
		Documents: renderedDocs,
	}

	liveInput := ytbx.InputFile{
		Location:  "cluster",
		Documents: liveDocs,
	}

	// Compare using dyff (live as "from", rendered as "to")
	report, err := dyff.CompareInputFiles(liveInput, renderedInput)
	if err != nil {
		return "", fmt.Errorf("comparing resources: %w", err)
	}

	// No differences
	if len(report.Diffs) == 0 {
		return "", nil
	}

	// Format the report
	var buf bytes.Buffer
	writer := &dyff.HumanReport{
		Report:     report,
		OmitHeader: true,
	}
	if err := writer.WriteReport(&buf); err != nil {
		return "", fmt.Errorf("formatting diff report: %w", err)
	}

	return buf.String(), nil
}

// stripServerManagedFields removes well-known server-only fields from a
// Kubernetes object map. These fields are never present in rendered output
// and are always noise in diff comparisons.
func stripServerManagedFields(obj map[string]interface{}) {
	// Remove top-level status block
	delete(obj, "status")

	// Remove server-managed metadata fields
	meta, ok := obj["metadata"].(map[string]interface{})
	if !ok {
		return
	}
	delete(meta, "managedFields")
	delete(meta, "uid")
	delete(meta, "resourceVersion")
	delete(meta, "creationTimestamp")
	delete(meta, "generation")
}

// projectLiveToRendered recursively walks the rendered object and retains
// only matching paths in a deep copy of the live object. Fields present in
// live but absent from rendered are server-managed noise and get stripped.
func projectLiveToRendered(rendered, live map[string]interface{}) map[string]interface{} {
	result := make(map[string]interface{})

	for key, renderedVal := range rendered {
		liveVal, exists := live[key]
		if !exists {
			// Key exists in rendered but not in live — keep rendered value
			// so dyff can show it as a diff (addition).
			result[key] = renderedVal
			continue
		}

		renderedMap, renderedIsMap := renderedVal.(map[string]interface{})
		liveMap, liveIsMap := liveVal.(map[string]interface{})

		if renderedIsMap && liveIsMap {
			// Both are maps — recurse
			projected := projectLiveToRendered(renderedMap, liveMap)
			// Keep the projected map if it has content, or if the rendered
			// map was empty (author explicitly declared an empty map — preserve
			// it so both sides match and dyff sees no spurious diff).
			if len(projected) > 0 || len(renderedMap) == 0 {
				result[key] = projected
			}
			continue
		}

		renderedSlice, renderedIsSlice := renderedVal.([]interface{})
		liveSlice, liveIsSlice := liveVal.([]interface{})

		if renderedIsSlice && liveIsSlice {
			result[key] = projectSlice(renderedSlice, liveSlice)
			continue
		}

		// Scalar or type mismatch — keep the live value
		result[key] = liveVal
	}

	return result
}

// projectSlice projects a live slice to match the structure of a rendered
// slice. For lists of maps, elements are matched by the "name" field;
// if no "name" field exists, index-based matching is used.
// For scalar lists, the live list is kept as-is.
func projectSlice(rendered, live []interface{}) []interface{} {
	if len(rendered) == 0 {
		return live
	}

	// Check if this is a list of maps
	if _, ok := rendered[0].(map[string]interface{}); !ok {
		// Scalar list — keep the live list as-is
		return live
	}

	liveByName := buildNameIndex(live)

	result := make([]interface{}, 0, len(rendered))
	for i, renderedItem := range rendered {
		renderedMap, ok := renderedItem.(map[string]interface{})
		if !ok {
			// Non-map element in a mixed list — keep as-is from live by index
			if i < len(live) {
				result = append(result, live[i])
			} else {
				result = append(result, renderedItem)
			}
			continue
		}

		// Try matching by name first
		var liveMap map[string]interface{}
		if name, ok := renderedMap["name"].(string); ok {
			liveMap = liveByName[name]
		}

		// Fall back to index-based matching
		if liveMap == nil && i < len(live) {
			if m, ok := live[i].(map[string]interface{}); ok {
				liveMap = m
			}
		}

		if liveMap != nil {
			projected := projectLiveToRendered(renderedMap, liveMap)
			if len(projected) > 0 {
				result = append(result, projected)
			}
		} else {
			// No matching live element — keep rendered (will show as addition)
			result = append(result, renderedItem)
		}
	}

	return result
}

// buildNameIndex builds a lookup of live slice elements by their "name" field.
// If any name appears more than once, name-based matching is unreliable
// (e.g., parentRefs with multiple refs to the same gateway) so nil is returned
// to force index-based matching for the entire list.
func buildNameIndex(live []interface{}) map[string]map[string]interface{} {
	index := make(map[string]map[string]interface{})
	for _, item := range live {
		m, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		name, ok := m["name"].(string)
		if ok {
			if _, exists := index[name]; exists {
				return nil
			}
			index[name] = m
		}
	}
	return index
}

// fetchLiveState fetches a single resource from the cluster. An object of a
// kind the cluster does not serve does not exist, so that answer is a
// NotFound error like the one a read of an absent object gives; a discovery
// request that fails is returned as it is.
func fetchLiveState(ctx context.Context, client *Client, resource *unstructured.Unstructured) (*unstructured.Unstructured, error) {
	name := resource.GetName()
	gvk := resource.GroupVersionKind()

	resourceClient, err := client.ResourceClientFor(ctx, gvk, resource.GetNamespace())
	if IsKindNotServed(err) {
		return nil, apierrors.NewNotFound(schema.GroupResource{Group: gvk.Group, Resource: gvk.Kind}, name)
	}
	if err != nil {
		return nil, err
	}
	return resourceClient.Get(ctx, name, metav1.GetOptions{})
}

// resourceKey generates a unique key for a resource based on GVK, namespace, and name.
func resourceKey(gvk schema.GroupVersionKind, namespace, name string) string {
	return fmt.Sprintf("%s/%s/%s/%s/%s", gvk.Group, gvk.Version, gvk.Kind, namespace, name)
}

// DiffOptions configures a Diff operation.
type DiffOptions struct {
	// InventoryLive is the list of live resources pre-fetched from the inventory
	// Secret by the caller. Orphan detection uses set-difference against this list.
	// When nil, no live resources are known and no orphans are reported.
	InventoryLive []*unstructured.Unstructured

	// FieldManager is the field manager of the apply. When set, a resource
	// that exists is compared with what a server-side dry run of that apply
	// would store, so that added and removed fields show and server defaults
	// do not. Empty compares only the fields the render holds.
	FieldManager string

	// IgnoresUnmanaged is set when the apply does not know the annotation
	// opmodel.dev/unmanaged-fields: that of an older controller.
	// It is asked only when an object names fields; nil means that it does.
	IgnoresUnmanaged func() bool
	// TakesOffMarks is set when the apply overwrites a keep mark that was set
	// by hand: that of a controller that does not know the mark.
	TakesOffMarks bool
}

// asSent is what the apply that the diff looks ahead to sends of module over
// live, and what it leaves alone: left when it does not know the annotation.
// A wrong keep annotation that only the module has goes into result.
func (o DiffOptions) asSent(module, live *unstructured.Unstructured, left LeftAlone, result *DiffResult) (*unstructured.Unstructured, LeftAlone) {
	marked := module
	if !o.TakesOffMarks {
		result.WrongMarks = append(result.WrongMarks, leftOutMark(module, live)...)
		marked = withoutOverwrittenMark(module, live)
	}
	send, named := leaveUnmanaged(marked, live)
	if send != marked && asked(o.IgnoresUnmanaged) {
		return marked, left
	}
	return send, named
}

// Diff compares rendered resources against the live cluster state and returns categorized results.
// A resource whose live read fails with anything but NotFound, or whose comparison fails, is
// returned in DiffResult.Errors and the remaining resources are still compared; the caller must
// not report a result with Errors as free of differences.
// instanceName is unused but kept for caller context (logging reserved for future use).
func Diff(ctx context.Context, client *Client, resources []*unstructured.Unstructured, instanceName string, comparer Comparer, opts ...DiffOptions) (*DiffResult, error) {
	var diffOpts DiffOptions
	if len(opts) > 0 {
		diffOpts = opts[0]
	}

	result := &DiffResult{}

	// Build a set of rendered resource keys for orphan detection
	renderedKeys := make(map[string]bool)
	for _, res := range resources {
		key := resourceKey(res.GroupVersionKind(), res.GetNamespace(), res.GetName())
		renderedKeys[key] = true
	}

	// Compare each rendered resource against live state
	judged := make([]judgedObject, 0, len(resources))
	var shown []*LeftAlone
	for _, res := range resources {
		_, left := leaveUnmanaged(res, nil)
		judged = append(judged, judgedObject{rendered: res, left: &left})
		kind := res.GetKind()
		name := res.GetName()
		ns := res.GetNamespace()

		live, err := fetchLiveState(ctx, client, res)
		if err != nil {
			// Resource not found on cluster -> added
			if apierrors.IsNotFound(err) {
				result.Resources = append(result.Resources, resourceDiff{
					Kind:      kind,
					Name:      name,
					Namespace: ns,
					State:     ResourceAdded,
					Object:    res,
				})
				result.Added++
				result.addWrongMark(res)
				continue
			}
			// Any other error: the live state is unknown, so the resource
			// is neither changed nor unchanged.
			result.Errors = append(result.Errors, &DiffError{
				Kind: kind, Namespace: ns, Name: name,
				Err: fmt.Errorf("reading the live object: %w", err),
			})
			continue
		}

		module := res
		res, left = diffOpts.asSent(res, live, left, result)

		var notes []string
		if diffOpts.FieldManager != "" {
			notes = removedKeyNotes(RemovedSecretKeys(live, res), true)
			for _, field := range takenOverRemovals(live, res, nil) {
				notes = append(notes, "would remove "+field+", which the controller applied")
			}
		}

		diffOutput, refused, err := compareLive(ctx, client, comparer, res, live, diffOpts.FieldManager, result)
		if err != nil {
			result.Errors = append(result.Errors, &DiffError{
				Kind: kind, Namespace: ns, Name: name,
				Err: fmt.Errorf("comparing with the live object: %w", err),
			})
			continue
		}

		refused = left.pointToKept(refused)
		shown = append(shown, &left)

		if diffOutput == "" && refused == nil && len(notes) == 0 {
			// No differences
			result.Resources = append(result.Resources, resourceDiff{
				Kind:      kind,
				Name:      name,
				Namespace: ns,
				State:     ResourceUnchanged,
			})
			result.Unchanged++
		} else {
			result.Resources = append(result.Resources, resourceDiff{
				Kind:      kind,
				Name:      name,
				Namespace: ns,
				State:     ResourceModified,
				Diff:      diffOutput,
				Refused:   refused,
				Notes:     notes,
				Object:    module,
			})
			result.Modified++
		}
	}

	dropComponentLines(judged)
	result.LeftAlone = withSomethingToName(shown)

	// Detect orphaned resources (on cluster but not in local render)
	orphans := findOrphans(renderedKeys, diffOpts.InventoryLive)
	for _, orphan := range orphans {
		result.Resources = append(result.Resources, resourceDiff{
			Kind:      orphan.GetKind(),
			Name:      orphan.GetName(),
			Namespace: orphan.GetNamespace(),
			State:     ResourceOrphaned,
		})
		result.Orphaned++
	}

	return result, nil
}

// withSomethingToName keeps the objects with a field or a line to name.
func withSomethingToName(all []*LeftAlone) []LeftAlone {
	var named []LeftAlone
	for _, left := range all {
		if len(left.Fields)+len(left.Ignored) > 0 {
			named = append(named, *left)
		}
	}
	return named
}

// addWrongMark records the wrong keep annotation of obj, if it has one.
func (r *DiffResult) addWrongMark(obj *unstructured.Unstructured) {
	r.WrongMarks = append(r.WrongMarks, WrongMarks([]*unstructured.Unstructured{obj})...)
}

// findOrphans returns resources that exist in inventoryLive but are not present
// in the rendered resource set. When inventoryLive is nil the set is empty and
// no orphans are reported (first-time diff where no instance has been deployed yet).
func findOrphans(renderedKeys map[string]bool, inventoryLive []*unstructured.Unstructured) []*unstructured.Unstructured {
	output.Debug("orphan detection from inventory", "liveCount", len(inventoryLive))

	var orphans []*unstructured.Unstructured
	for _, live := range inventoryLive {
		key := resourceKey(live.GroupVersionKind(), live.GetNamespace(), live.GetName())
		if !renderedKeys[key] {
			orphans = append(orphans, live)
		}
	}

	return orphans
}

// compareLive compares a resource that exists. With a field manager the other
// side is the dry run of the apply; without one, and when the dry run gives no
// object, it is the live object cut to the fields the render holds. refused is
// the API server's refusal of the dry run.
func compareLive(ctx context.Context, client *Client, comparer Comparer, rendered, live *unstructured.Unstructured, manager string, result *DiffResult) (diff string, refused, err error) {
	if manager != "" {
		send := rendered
		if IsDataClaim(rendered.GroupVersionKind().Group, rendered.GetKind()) {
			send = guardPVCResize(ctx, client, rendered, live)
		}
		applied, dryErr := DryRunApply(ctx, client, send, manager)
		if dryErr == nil {
			result.addWrongMark(answeredMark(applied, rendered, live))
			before, after := live.DeepCopy(), applied.DeepCopy()
			applyTransitions(after, live, rendered)
			stripServerManagedFields(before.Object)
			stripServerManagedFields(after.Object)
			maskSecret(before, after)
			diff, err = comparer.Compare(after, before)
			return diff, nil, err
		}
		partial := &DiffError{Kind: rendered.GetKind(), Namespace: rendered.GetNamespace(), Name: rendered.GetName(), Err: dryErr, Object: rendered}
		switch DryRunVerdictOf(ctx, client, rendered, dryErr) {
		case DryRunRefused:
			refused = dryErr
		case DryRunDenied:
			result.NoDryRun = true
		case DryRunNoVerdict:
			result.Partial = append(result.Partial, partial)
		}
	}

	result.addWrongMark(markAfterApply(rendered, live))

	// Filter the live object to the fields present in the rendered output:
	// strip server metadata, then project to rendered paths.
	rendered, live = rendered.DeepCopy(), live.DeepCopy()
	stripServerManagedFields(live.Object)
	live.Object = projectLiveToRendered(rendered.Object, live.Object)
	maskSecret(live, rendered)
	diff, err = comparer.Compare(rendered, live)
	return diff, refused, err
}

// What stands in a diff for a value of a Secret.
const (
	hiddenValue   = "(hidden)"
	hiddenChanged = "(hidden, changed)"
)

// lastAppliedAnnotation holds a whole copy of an object, values included.
const lastAppliedAnnotation = "kubectl.kubernetes.io/last-applied-configuration"

// maskSecret replaces every value of a Secret, on both sides of a comparison,
// by a word that says whether it differs, so that a diff names the keys that
// change and never prints a value.
func maskSecret(before, after *unstructured.Unstructured) {
	gvk := after.GroupVersionKind()
	if gvk.Group != "" || gvk.Kind != "Secret" {
		return
	}
	for _, path := range [][]string{{"data"}, {"stringData"}, {"metadata", "annotations", lastAppliedAnnotation}} {
		old, oldOK, _ := unstructured.NestedFieldNoCopy(before.Object, path...)    //nolint:errcheck // a wrong type is masked whole
		updated, newOK, _ := unstructured.NestedFieldNoCopy(after.Object, path...) //nolint:errcheck // a wrong type is masked whole
		oldMap, _ := old.(map[string]any)                                          //nolint:errcheck // not a map is a single value
		newMap, _ := updated.(map[string]any)                                      //nolint:errcheck // not a map is a single value
		if oldMap == nil && newMap == nil {
			if oldOK {
				_ = unstructured.SetNestedField(before.Object, hiddenValue, path...) //nolint:errcheck // the path was just read
			}
			if newOK {
				value := hiddenValue
				if oldOK && !reflect.DeepEqual(old, updated) {
					value = hiddenChanged
				}
				_ = unstructured.SetNestedField(after.Object, value, path...) //nolint:errcheck // the path was just read
			}
			continue
		}
		for key, value := range newMap {
			previous, had := oldMap[key]
			newMap[key] = hiddenValue
			if had && !reflect.DeepEqual(previous, value) {
				newMap[key] = hiddenChanged
			}
		}
		for key := range oldMap {
			oldMap[key] = hiddenValue
		}
	}
}

// applyTransitions makes the dry run of an apply say what the apply does
// around it: the Secret keys it removes first, and the replica count it keeps.
func applyTransitions(applied, live, rendered *unstructured.Unstructured) {
	takenOverRemovals(live, rendered, applied)
	for _, key := range RemovedSecretKeys(live, rendered) {
		unstructured.RemoveNestedField(applied.Object, "data", key)
	}
	if _, ok := KeptReplicas(live, rendered); ok {
		if replicas, found, err := unstructured.NestedFieldCopy(live.Object, "spec", "replicas"); found && err == nil {
			_ = unstructured.SetNestedField(applied.Object, replicas, "spec", "replicas") //nolint:errcheck // the value was read from such an object
		}
	}
}
