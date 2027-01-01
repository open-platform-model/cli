package kubernetes

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"

	"github.com/open-platform-model/library/opm/k8s/fieldowner"
	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	"github.com/open-platform-model/cli/internal/output"
)

// runtimeManagers are the field managers the OPM runtimes apply with.
var runtimeManagers = []string{opmlabels.ManagedByCLI, opmlabels.ManagedByController}

// RemovedSecretKeys is the keys of the live Secret that the apply of rendered
// removes itself, since a server-side apply alone would leave them.
func RemovedSecretKeys(live, rendered *unstructured.Unstructured) []string {
	return fieldowner.RemovedSecretKeys(fieldowner.Input{Live: live, Rendered: rendered, Managers: runtimeManagers})
}

// KeptReplicas reports that the apply of rendered keeps the live replica count
// of a workload that no longer renders one, and the hand-over that does it.
func KeptReplicas(live, rendered *unstructured.Unstructured) (fieldowner.ReplicasHandover, bool) {
	return fieldowner.HandOverReplicas(fieldowner.Input{Live: live, Rendered: rendered, Managers: runtimeManagers})
}

// removedKeyNotes words the keys an apply removes from a Secret.
func removedKeyNotes(keys []string, dryRun bool) []string {
	verb := "removes key"
	if dryRun {
		verb = "would remove key"
	}
	notes := make([]string, 0, len(keys))
	for _, k := range keys {
		notes = append(notes, verb+" "+k)
	}
	return notes
}

// transitionAttempts bounds how often a transition reads the object again
// after another writer changed it.
const transitionAttempts = 3

// beforeApply does, on the live object of rendered, what the apply that
// follows cannot do on its own: it takes over the fields the controller
// applied before the instance came back to the CLI, removes the Secret keys
// the module dropped, and hands the replica count over before the apply stops
// rendering it. A dry run changes nothing and only says what would be removed.
// It judges what the apply sends: rendered without the fields that the object
// names as unmanaged. current is live as the last write or read answered it.
// changed reports a write; notes are lines for the user. An error means that
// the object must not be applied.
func beforeApply(ctx context.Context, resources dynamic.ResourceInterface, rendered, live *unstructured.Unstructured, dryRun bool) (current *unstructured.Unstructured, changed bool, notes []string, err error) {
	if dryRun {
		rendered, _ = leaveUnmanaged(rendered, live)
		notes = removedKeyNotes(RemovedSecretKeys(live, rendered), true)
		for _, field := range takenOverRemovals(live, rendered, nil) {
			notes = append(notes, "would remove "+field+", which the controller applied")
		}
		return live, len(notes) > 0, notes, nil
	}
	for attempt := 1; ; attempt++ {
		var did bool
		var note []string
		send, _ := leaveUnmanaged(rendered, live)
		live, did, note, err = transition(ctx, resources, send, live)
		changed = changed || did
		notes = append(notes, note...)
		if err == nil || !apierrors.IsConflict(err) || attempt == transitionAttempts {
			return live, changed, notes, err
		}
		live, err = resources.Get(ctx, rendered.GetName(), metav1.GetOptions{})
		if err != nil {
			return nil, changed, notes, fmt.Errorf("reading the live object again: %w", err)
		}
	}
}

// transition returns live as its last write answered it.
func transition(ctx context.Context, resources dynamic.ResourceInterface, rendered, live *unstructured.Unstructured) (current *unstructured.Unstructured, changed bool, notes []string, err error) {
	if merged, ok := takeOverControllerFields(live); ok {
		for _, field := range takenOverRemovals(live, rendered, nil) {
			notes = append(notes, "removes "+field+", which the controller applied")
		}
		live, err = mergePatch(ctx, resources, live, map[string]any{"metadata": map[string]any{"managedFields": merged}})
		if err != nil {
			return nil, false, nil, fmt.Errorf("taking over the fields the controller applied: %w", err)
		}
		changed = true
	}
	if keys := RemovedSecretKeys(live, rendered); len(keys) > 0 {
		data := map[string]any{}
		for _, k := range keys {
			data[k] = nil
		}
		live, err = mergePatch(ctx, resources, live, map[string]any{"data": data})
		if err != nil {
			return nil, changed, nil, fmt.Errorf("removing %s from the Secret: %w", strings.Join(keys, ", "), err)
		}
		changed, notes = true, append(notes, removedKeyNotes(keys, false)...)
	}
	if handover, ok := KeptReplicas(live, rendered); ok {
		data, err := json.Marshal(handover.Apply)
		if err != nil {
			return nil, changed, notes, err
		}
		live, err = resources.Patch(ctx, rendered.GetName(), types.ApplyPatchType, data, metav1.PatchOptions{
			FieldManager: handover.Manager,
			Force:        output.BoolPtr(false),
		})
		if err != nil {
			return nil, changed, notes, fmt.Errorf("keeping the replica count: %w", err)
		}
		changed = true
	}
	return live, changed, notes, nil
}

// mergePatch sends a merge patch that holds only while live is current.
func mergePatch(ctx context.Context, resources dynamic.ResourceInterface, live *unstructured.Unstructured, patch map[string]any) (*unstructured.Unstructured, error) {
	metadata, ok := patch["metadata"].(map[string]any)
	if !ok {
		metadata = map[string]any{}
		patch["metadata"] = metadata
	}
	if version := live.GetResourceVersion(); version != "" {
		metadata["resourceVersion"] = version
	}
	data, err := json.Marshal(patch)
	if err != nil {
		return nil, err
	}
	return resources.Patch(ctx, live.GetName(), types.MergePatchType, data, metav1.PatchOptions{FieldManager: fieldManagerName})
}

// takeOverControllerFields returns the managed fields of live with what the
// controller applied counted as applied by the CLI. After a hand-over in both
// directions the two hold the same fields, and server-side apply removes a
// field only when no manager holds it any more. ok is false when there is
// nothing to take over, or the two applied at different API versions, whose
// field sets cannot be joined.
func takeOverControllerFields(live *unstructured.Unstructured) (merged []metav1.ManagedFieldsEntry, ok bool) {
	managed := live.GetManagedFields()
	applied := func(manager string) int {
		return slices.IndexFunc(managed, func(e metav1.ManagedFieldsEntry) bool {
			return e.Manager == manager && e.Operation == metav1.ManagedFieldsOperationApply && e.Subresource == "" && e.FieldsV1 != nil
		})
	}
	theirs := applied(opmlabels.ManagedByController)
	if theirs < 0 {
		return nil, false
	}
	merged = slices.Clone(managed)
	ours := applied(opmlabels.ManagedByCLI)
	if ours < 0 {
		merged[theirs].Manager = opmlabels.ManagedByCLI
		return merged, true
	}
	if managed[ours].APIVersion != managed[theirs].APIVersion {
		return nil, false
	}
	fields, err := joinFields(managed[ours].FieldsV1, managed[theirs].FieldsV1)
	if err != nil {
		return nil, false
	}
	merged[ours].FieldsV1 = fields
	return append(merged[:theirs], merged[theirs+1:]...), true
}

// joinFields is the union of two FieldsV1 sets.
func joinFields(a, b *metav1.FieldsV1) (*metav1.FieldsV1, error) {
	var x, y map[string]any
	for _, in := range []struct {
		from *metav1.FieldsV1
		into *map[string]any
	}{{a, &x}, {b, &y}} {
		raw, err := json.Marshal(in.from)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, in.into); err != nil {
			return nil, err
		}
	}
	raw, err := json.Marshal(union(x, y))
	if err != nil {
		return nil, err
	}
	out := &metav1.FieldsV1{}
	return out, json.Unmarshal(raw, out)
}

func union(a, b map[string]any) map[string]any {
	out := maps.Clone(a)
	if out == nil {
		out = map[string]any{}
	}
	for k, v := range b {
		have, ok := out[k]
		if !ok {
			out[k] = v
			continue
		}
		x, xok := have.(map[string]any)
		y, yok := v.(map[string]any)
		if xok && yok && !reflect.DeepEqual(x, y) {
			out[k] = union(x, y)
		}
	}
	return out
}
