package inventory

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strings"
	"time"

	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/util/retry"

	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
)

// fieldManager is the server-side-apply field manager the CLI owns on the
// ModuleInstance CR. It matches the resource-apply manager so a single actor
// owns both the instance's workloads and its inventory record.
const fieldManager = opmlabels.ManagedByCLI // "opm-cli"

// GetRecord reads the ModuleInstance CR for an instance by name and namespace.
// A NotFound response is returned as (nil, nil) — the "no inventory" /
// first-apply signal.
func GetRecord(ctx context.Context, client *kubernetes.Client, name, namespace string) (*Record, error) {
	obj, err := client.ResourceClient(ModuleInstanceGVR, namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		if apierrors.IsNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("getting ModuleInstance %q: %w", name, err)
	}
	return recordFromUnstructured(obj), nil
}

// ListRecords lists ModuleInstance CRs in a namespace (pass "" for a
// cluster-wide list), sorted alphabetically by name.
func ListRecords(ctx context.Context, client *kubernetes.Client, namespace string) ([]*Record, error) {
	list, err := client.ResourceClient(ModuleInstanceGVR, namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("listing ModuleInstances: %w", err)
	}

	records := make([]*Record, 0, len(list.Items))
	for i := range list.Items {
		item := &list.Items[i]
		if item.GetName() == "" {
			output.Warn("skipping ModuleInstance with no name", "namespace", item.GetNamespace())
			continue
		}
		if !interpretableInventory(item) {
			output.Warn("skipping ModuleInstance with malformed status.inventory",
				"name", item.GetName(), "namespace", item.GetNamespace())
			continue
		}
		records = append(records, recordFromUnstructured(item))
	}

	sort.Slice(records, func(i, j int) bool {
		return records[i].Name < records[j].Name
	})
	return records, nil
}

// FindRecordByInstanceUUID resolves an instance by listing ModuleInstance CRs
// in a namespace and matching status.instanceUUID. Returns (nil, nil) when no
// CR carries the UUID.
func FindRecordByInstanceUUID(ctx context.Context, client *kubernetes.Client, namespace, instanceUUID string) (*Record, error) {
	records, err := ListRecords(ctx, client, namespace)
	if err != nil {
		return nil, err
	}
	for _, r := range records {
		if r.InstanceUUID == instanceUUID {
			return r, nil
		}
	}
	return nil, nil
}

// SpecInput is the desired ModuleInstance spec the CLI server-side-applies.
//
// Every field the opm-cli manager owns must be present on every apply. Under
// server-side apply a manager's document is its COMPLETE declared intent: a
// field this manager previously owned but now omits is released, and — since
// no other manager claims these fields — pruned from the live object. So an
// apply that means to change one field still carries the others at their
// current values. Restating an unchanged value is a no-op; omitting it is a
// deletion. (Verified against a live API server; see TestSSA_* in
// tests/integration/ssa-ownership.)
type SpecInput struct {
	Name      string
	Namespace string
	// Owner is the spec.owner marker. Empty omits the field entirely, which
	// the CRD reads as controller-managed — use it only to leave an already
	// absent owner absent, never to "not change" a set one (that prunes it).
	Owner         string
	ModulePath    string
	ModuleVersion string
	// Values is the single unified values blob. Nil omits spec.values — which
	// DELETES any existing values on an update. Pass the current values to
	// leave them unchanged.
	Values map[string]any
	// SourceLocal stamps the render-provenance annotation when true; when false
	// the annotation is omitted so SSA field ownership removes any prior value.
	SourceLocal bool
	// SkippedContracts are "<component>=<fqn>" pairs; empty omits the
	// skipped-contracts annotation so server-side apply removes any prior
	// value.
	SkippedContracts []string
	// ExpiringJobs are "<namespace>/<name>" of the Jobs the cluster deletes
	// after they finish; empty omits the annotation.
	ExpiringJobs []string
}

// ApplySpec server-side-applies the complete CLI-owned ModuleInstance spec
// document (owner, module reference, values, managed labels, and the
// provenance and skipped-contracts annotations) and returns the resulting metadata.generation.
// Create-or-update is handled by the apply semantics.
//
// It writes only while the instance has the owner of in, and never over a
// record that changed since that was read. The error is ErrOwnerChanged when
// the instance has another owner; nothing was written then.
//
// This is the single writer for the CLI-owned spec. Targeted single-field
// variants are not possible with this field manager — see SpecInput.
func ApplySpec(ctx context.Context, client *kubernetes.Client, in SpecInput) (int64, error) {
	rec, err := ApplySpecRecord(ctx, client, in)
	if err != nil {
		return 0, err
	}
	return rec.Generation, nil
}

// ApplySpecRecord is ApplySpec that returns the record as the API server holds
// it after the write. Its status is what the cluster holds, so a caller sees
// there whether another command wrote the inventory since it read the record.
func ApplySpecRecord(ctx context.Context, client *kubernetes.Client, in SpecInput) (*Record, error) {
	spec := map[string]any{
		"module": moduleRef(in.ModulePath, in.ModuleVersion),
	}
	if in.Owner != "" {
		spec["owner"] = in.Owner
	}

	obj := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": APIVersionModuleInstance,
		"kind":       KindModuleInstance,
		"metadata": map[string]any{
			"name":      in.Name,
			"namespace": in.Namespace,
			"labels":    crLabels(in.Name, in.Namespace),
		},
		"spec": spec,
	}}

	// An empty map is written as no spec.values at all. Server-side apply of
	// {} over earlier values reaches the API server as null, which the CRD
	// refuses.
	var values map[string]any
	if len(in.Values) > 0 {
		var err error
		values, err = jsonNormalizeMap(in.Values)
		if err != nil {
			return nil, fmt.Errorf("normalizing spec.values for ModuleInstance %q: %w", in.Name, err)
		}
		if err := unstructured.SetNestedMap(obj.Object, values, "spec", "values"); err != nil {
			return nil, fmt.Errorf("setting spec.values for ModuleInstance %q: %w", in.Name, err)
		}
	}

	if annotations := specAnnotations(in); len(annotations) > 0 {
		obj.SetAnnotations(annotations)
	}

	var applied *unstructured.Unstructured
	err := retry.OnError(recordBackoff, func(err error) bool { return apierrors.IsConflict(err) && ctx.Err() == nil }, func() error {
		current, err := ownedBy(ctx, client, in.Name, in.Namespace, in.Owner)
		if err != nil {
			return err
		}
		obj.SetResourceVersion("")
		if current != nil {
			obj.SetResourceVersion(current.ResourceVersion)
			if in.Owner == "" && current.Owner != "" {
				spec["owner"] = current.Owner // leaving it out would remove it
			}
		}
		applied, err = applySpecDocument(ctx, client, obj, values)
		return err
	})
	if err != nil {
		return nil, err
	}
	output.Debug("applied ModuleInstance spec", "name", in.Name, "namespace", in.Namespace, "owner", in.Owner)
	return recordFromUnstructured(applied), nil
}

// recordBackoff spaces the attempts to write a spec while others change the
// record at the same moment.
var recordBackoff = wait.Backoff{Steps: 10, Duration: 10 * time.Millisecond, Factor: 1.5, Jitter: 1}

// applySpecDocument sends the document obj, whose spec.values are values.
func applySpecDocument(ctx context.Context, client *kubernetes.Client, obj *unstructured.Unstructured, values map[string]any) (*unstructured.Unstructured, error) {
	applied, err := ssaApplyReturning(ctx, client, obj, obj.GetName(), obj.GetNamespace())
	if err != nil {
		return nil, err
	}
	// The same merge stores an empty map nested in the values as null when
	// the map had keys before. Applying the same document again restores it.
	if holdsEmptyMap(values) {
		stored, _, _ := unstructured.NestedFieldNoCopy(applied.Object, "spec", "values") //nolint:errcheck // a missing field differs below
		if !reflect.DeepEqual(stored, any(values)) {
			obj.SetResourceVersion(applied.GetResourceVersion())
			return ssaApplyReturning(ctx, client, obj, obj.GetName(), obj.GetNamespace())
		}
	}
	return applied, nil
}

// holdsEmptyMap reports whether a map nested in v, at any depth of maps, has
// no keys.
func holdsEmptyMap(v map[string]any) bool {
	for _, child := range v {
		if m, ok := child.(map[string]any); ok && (len(m) == 0 || holdsEmptyMap(m)) {
			return true
		}
	}
	return false
}

// specAnnotations is the one annotations map a spec apply carries: the
// render-provenance annotation for a local render and the skipped-contracts
// annotation when the render skipped anything (its pairs sorted and
// deduplicated). An annotation left out is removed by server-side apply.
func specAnnotations(in SpecInput) map[string]string {
	annotations := map[string]string{}
	if in.SourceLocal {
		annotations[AnnotationSource] = SourceLocal
	}
	if len(in.ExpiringJobs) > 0 {
		jobs := slices.Sorted(slices.Values(in.ExpiringJobs))
		annotations[AnnotationExpiringJobs] = strings.Join(jobs, ",")
	}
	if len(in.SkippedContracts) > 0 {
		pairs := append([]string(nil), in.SkippedContracts...)
		sort.Strings(pairs)
		annotations[AnnotationSkippedContracts] = strings.Join(slices.Compact(pairs), ",")
	}
	return annotations
}

// StatusInput is the CLI-owned status subset written on the status subresource.
// The CLI never writes conditions, observedGeneration, lastAttempted*,
// failureCounters, history, or nextRetryAt (enhancement 0006).
type StatusInput struct {
	Name      string
	Namespace string
	// ResourceVersion, when set, makes the write fail with a Conflict if the
	// CR changed since it had that version.
	ResourceVersion         string
	Inventory               Inventory
	InstanceUUID            string
	PreviousInstanceUUID    string
	LastAppliedRenderDigest string
	LastAppliedSourceDigest string
	LastAppliedConfigDigest string
	LastAppliedAt           string
	// ClearDigests writes the three lastApplied digests as "", for a record
	// that no full apply stands behind. Leaving them out would keep the value
	// of another field manager, such as the controller.
	ClearDigests bool
	// RequiredContracts is the instance's contract demand. An empty list is
	// written, so that it clears an earlier value; nil omits the field, for a
	// CRD that does not have it.
	RequiredContracts []string
	// Tasks is the record of applied tasks, written as required contracts
	// are: empty clears it, nil omits the field.
	Tasks []Task
}

// ApplyStatus server-side-applies the CLI-owned status subset on the status
// subresource with field manager opm-cli.
func ApplyStatus(ctx context.Context, client *kubernetes.Client, in StatusInput) error {
	status := map[string]any{
		"inventory": inventoryToWire(in.Inventory),
	}
	setIfNotEmpty(status, "instanceUUID", in.InstanceUUID)
	setIfNotEmpty(status, "previousInstanceUUID", in.PreviousInstanceUUID)
	setIfNotEmpty(status, "lastAppliedRenderDigest", in.LastAppliedRenderDigest)
	setIfNotEmpty(status, "lastAppliedSourceDigest", in.LastAppliedSourceDigest)
	setIfNotEmpty(status, "lastAppliedConfigDigest", in.LastAppliedConfigDigest)
	setIfNotEmpty(status, "lastAppliedAt", in.LastAppliedAt)
	if in.ClearDigests {
		status["lastAppliedRenderDigest"] = ""
		status["lastAppliedSourceDigest"] = ""
		status["lastAppliedConfigDigest"] = ""
	}
	if in.RequiredContracts != nil {
		contracts := make([]any, 0, len(in.RequiredContracts))
		for _, fqn := range in.RequiredContracts {
			contracts = append(contracts, fqn)
		}
		status["requiredContracts"] = contracts
	}

	if in.Tasks != nil {
		status["tasks"] = tasksToWire(in.Tasks)
	}

	obj := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": APIVersionModuleInstance,
		"kind":       KindModuleInstance,
		"metadata": map[string]any{
			"name":      in.Name,
			"namespace": in.Namespace,
		},
		"status": status,
	}}
	if in.ResourceVersion != "" {
		obj.SetResourceVersion(in.ResourceVersion)
	}

	if err := ssaApply(ctx, client, obj, in.Name, in.Namespace, "status"); err != nil {
		return err
	}
	output.Debug("applied ModuleInstance status", "name", in.Name, "revision", in.Inventory.Revision)
	return nil
}

// DeleteCR deletes the ModuleInstance CR. NotFound is treated as success
// (idempotent delete). With a resourceVersion the delete fails with a Conflict
// when the CR changed since it had that version; "" deletes it as it is.
func DeleteCR(ctx context.Context, client *kubernetes.Client, name, namespace, resourceVersion string) error {
	opts := metav1.DeleteOptions{}
	if resourceVersion != "" {
		opts.Preconditions = &metav1.Preconditions{ResourceVersion: &resourceVersion}
	}
	err := client.ResourceClient(ModuleInstanceGVR, namespace).Delete(ctx, name, opts)
	if err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("deleting ModuleInstance %q: %w", name, err)
	}
	output.Debug("deleted ModuleInstance CR", "name", name, "namespace", namespace)
	return nil
}

// ErrRecordChanged reports that another command wrote the inventory of the
// record while this one ran.
var ErrRecordChanged = errors.New("another opm command changed the record while this one ran")

// deleteAttempts bounds how often DeleteUnchanged reads a record again that
// changed in fields other than the inventory.
const deleteAttempts = 5

// DeleteUnchanged deletes the ModuleInstance CR that rec was read from, unless
// another command wrote its inventory since: then the CR stays, because it can
// list objects the caller never saw, and the error is ErrRecordChanged.
// NotFound is treated as success.
func DeleteUnchanged(ctx context.Context, client *kubernetes.Client, rec *Record) error {
	resourceVersion := rec.ResourceVersion
	for attempt := 1; ; attempt++ {
		err := DeleteCR(ctx, client, rec.Name, rec.Namespace, resourceVersion)
		if err == nil || !apierrors.IsConflict(err) || attempt == deleteAttempts {
			return err
		}
		current, err := GetRecord(ctx, client, rec.Name, rec.Namespace)
		switch {
		case err != nil:
			return err
		case current == nil:
			return nil
		case current.ChangedSince(rec):
			return fmt.Errorf("deleting ModuleInstance %q: %w", rec.Name, ErrRecordChanged)
		}
		resourceVersion = current.ResourceVersion
	}
}

func ssaApply(ctx context.Context, client *kubernetes.Client, obj *unstructured.Unstructured, name, namespace string, subresources ...string) error {
	_, err := ssaApplyReturning(ctx, client, obj, name, namespace, subresources...)
	return err
}

// ssaApplyReturning is ssaApply that hands back the server's view of the
// applied object — callers that must observe the resulting metadata.generation
// (the ownership flip, the thin-editor spec edit) need it to know which
// generation a follow-on reconcile wait is waiting for.
func ssaApplyReturning(ctx context.Context, client *kubernetes.Client, obj *unstructured.Unstructured, name, namespace string, subresources ...string) (*unstructured.Unstructured, error) {
	data, err := json.Marshal(obj.Object)
	if err != nil {
		return nil, fmt.Errorf("marshaling ModuleInstance %q: %w", name, err)
	}
	applied, err := client.ResourceClient(ModuleInstanceGVR, namespace).Patch(
		ctx, name, types.ApplyPatchType, data,
		metav1.PatchOptions{FieldManager: fieldManager, Force: output.BoolPtr(true)},
		subresources...,
	)
	if err != nil {
		return nil, fmt.Errorf("applying ModuleInstance %q: %w", name, err)
	}
	return applied, nil
}

func recordFromUnstructured(obj *unstructured.Unstructured) *Record {
	rec := &Record{
		Name:                    obj.GetName(),
		Namespace:               obj.GetNamespace(),
		UID:                     string(obj.GetUID()),
		ResourceVersion:         obj.GetResourceVersion(),
		Terminating:             obj.GetDeletionTimestamp() != nil,
		Finalizers:              obj.GetFinalizers(),
		LastAppliedVersion:      nestedString(obj.Object, "status", "lastAppliedVersion"),
		Owner:                   nestedString(obj.Object, "spec", "owner"),
		ModulePath:              nestedString(obj.Object, "spec", "module", "path"),
		ModuleVersion:           nestedString(obj.Object, "spec", "module", "version"),
		ServiceAccountName:      nestedString(obj.Object, "spec", "serviceAccountName"),
		InstanceUUID:            nestedString(obj.Object, "status", "instanceUUID"),
		PreviousInstanceUUID:    nestedString(obj.Object, "status", "previousInstanceUUID"),
		LastAppliedRenderDigest: nestedString(obj.Object, "status", "lastAppliedRenderDigest"),
		LastAppliedSourceDigest: nestedString(obj.Object, "status", "lastAppliedSourceDigest"),
		LastAppliedConfigDigest: nestedString(obj.Object, "status", "lastAppliedConfigDigest"),
		LastAppliedAt:           nestedString(obj.Object, "status", "lastAppliedAt"),
		Generation:              obj.GetGeneration(),
		Conditions:              conditionsFromUnstructured(obj),
	}

	//nolint:errcheck // best-effort read; a wrong-typed status.observedGeneration reads as 0 (not yet reconciled)
	if observed, ok, _ := unstructured.NestedInt64(obj.Object, "status", "observedGeneration"); ok {
		rec.ObservedGeneration = observed
	}

	//nolint:errcheck // best-effort read; a wrong-typed spec.values reads as absent
	if values, ok, _ := unstructured.NestedMap(obj.Object, "spec", "values"); ok {
		rec.SpecValues = values
	}

	//nolint:errcheck // best-effort read; a wrong-typed spec.prune reads as not set
	if prune, ok, _ := unstructured.NestedBool(obj.Object, "spec", "prune"); ok {
		rec.SpecPrune = &prune
	}
	rec.PruneReport = pruneReportFrom(obj)
	rec.Prune, _ = rec.decidePrune()

	//nolint:errcheck // best-effort read; a wrong-typed limit reads as absent
	if limit, ok, _ := unstructured.NestedInt64(obj.Object, "spec", "revisionHistoryLimit"); ok {
		rec.RevisionHistoryLimit = &limit
	}

	//nolint:errcheck // best-effort read; absent or wrong-typed spec.dataPolicy reads as empty, which the controller treats as Keep
	if dataPolicy, ok, _ := unstructured.NestedString(obj.Object, "spec", "dataPolicy"); ok {
		rec.DataPolicy = dataPolicy
	}

	//nolint:errcheck // best-effort read; a wrong-typed status.requiredContracts reads as none
	if contracts, ok, _ := unstructured.NestedStringSlice(obj.Object, "status", "requiredContracts"); ok {
		rec.RequiredContracts = contracts
	}

	//nolint:errcheck // best-effort read; a wrong-typed status.inventory yields empty inventory
	if invMap, ok, _ := unstructured.NestedMap(obj.Object, "status", "inventory"); ok {
		rec.Inventory = inventoryFromWire(invMap)
	} else {
		rec.Inventory = Inventory{Entries: []k8sinventory.Entry{}}
	}

	rec.Suspended, _, _ = unstructured.NestedBool(obj.Object, "spec", "suspend") //nolint:errcheck // best-effort read; a wrong type reads as not suspended
	rec.gitWriter = gitWriterOf(obj)
	rec.Tasks = tasksFromUnstructured(obj)
	rec.Revisions = revisionsFromUnstructured(obj)
	rec.ExpiringJobs = splitList(obj.GetAnnotations()[AnnotationExpiringJobs])
	if obj.GetAnnotations()[AnnotationSource] == SourceLocal {
		rec.SourceLocal = true
	}
	return rec
}

// nestedString reads a string at the given path, best-effort: a missing or
// wrong-typed field yields "".
func nestedString(obj map[string]any, fields ...string) string {
	v, _, _ := unstructured.NestedString(obj, fields...) //nolint:errcheck // best-effort read; wrong-typed field → ""
	return v
}

// interpretableInventory reports whether a CR's status.inventory is either
// absent or a well-formed object. A present-but-malformed status.inventory
// (e.g. a scalar) means the CR cannot be interpreted and should be skipped.
func interpretableInventory(obj *unstructured.Unstructured) bool {
	raw, found, err := unstructured.NestedFieldNoCopy(obj.Object, "status", "inventory")
	if err != nil || !found {
		return true // absent inventory is fine (first apply / no status yet)
	}
	_, ok := raw.(map[string]any)
	return ok
}

// moduleRef builds the spec.module reference document. Shared by the full spec
// apply and the thin-editor spec edit so the two writers cannot drift.
func moduleRef(path, version string) map[string]any {
	return map[string]any{
		"path":    path,
		"version": version,
	}
}

func crLabels(name, namespace string) map[string]any {
	return map[string]any{
		opmlabels.ManagedBy:               opmlabels.ManagedByCLI,
		opmlabels.ModuleInstanceName:      name,
		opmlabels.ModuleInstanceNamespace: namespace,
	}
}

func setIfNotEmpty(m map[string]any, key, value string) {
	if value != "" {
		m[key] = value
	}
}

// jsonNormalizeMap is in with every value of a type unstructured objects
// hold: the converter panics on the other Go integer types. No number is
// rounded; one that fits neither int64 nor float64 is refused.
func jsonNormalizeMap(in map[string]any) (map[string]any, error) {
	data, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var out map[string]any
	if err := dec.Decode(&out); err != nil {
		return nil, err
	}
	for key, value := range out {
		out[key] = exactNumbers(value)
	}
	return out, nil
}

// exactNumbers replaces every json.Number below v: a whole number inside
// int64 by that number, any other by its float64.
func exactNumbers(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k := range t {
			t[k] = exactNumbers(t[k])
		}
	case []any:
		for i := range t {
			t[i] = exactNumbers(t[i])
		}
	case json.Number:
		if n, err := t.Int64(); err == nil {
			return n
		}
		f, _ := t.Float64() //nolint:errcheck // json.Marshal wrote it, so it parses
		return f
	}
	return v
}

// splitList is the parts of a comma-joined annotation value.
func splitList(value string) []string {
	if value == "" {
		return nil
	}
	return strings.Split(value, ",")
}

// pruneReportFrom reads status.prune, nil when the controller reports none.
func pruneReportFrom(obj *unstructured.Unstructured) *PruneReport {
	//nolint:errcheck // best-effort read; a wrong-typed value reads as no report
	value, ok, _ := unstructured.NestedBool(obj.Object, "status", "prune", "value")
	if !ok {
		return nil
	}
	return &PruneReport{
		Value:   value,
		From:    nestedString(obj.Object, "status", "prune", "from"),
		Message: nestedString(obj.Object, "status", "prune", "message"),
	}
}
