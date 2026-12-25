package apply

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/charmbracelet/log"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"

	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"
	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/k8s/ownership"

	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
)

// relabelKept gives the identity current to each object the record keeps
// although the render no longer holds it: a claim that was kept, or an object
// --no-prune skipped. Without this such an object is forgotten after the next
// change of identity. Only the instance's own objects, known by the earlier
// identities, are patched, and only that label.
//
// stuck is the identity of an object that could not be patched, for the record
// to keep as its earlier one; empty when every kept object carries current.
func relabelKept(ctx context.Context, client *kubernetes.Client, kept []k8sinventory.Entry, current string, earlier []string, instanceLog *log.Logger) (stuck string) {
	if current == "" || len(earlier) == 0 {
		return ""
	}
	for _, e := range kept {
		if kubernetes.IsProtectedKind(e.Group, e.Kind) {
			continue
		}
		id, err := relabelOne(ctx, client, e, current, earlier)
		if err == nil {
			continue
		}
		if id == "" {
			id = earlier[0]
		}
		stuck = id
		instanceLog.Warn(fmt.Sprintf("%s/%s/%s is kept and could not be given the identity of the instance, so the record keeps the earlier one too: "+
			"allow patch on it and apply again", e.Kind, e.Namespace, e.Name), "error", err)
	}
	return stuck
}

// relabelOne patches the identity label of one kept object, with its UID and
// resourceVersion as preconditions. id is the identity it carries, empty when
// it could not be read.
func relabelOne(ctx context.Context, client *kubernetes.Client, e k8sinventory.Entry, current string, earlier []string) (id string, err error) {
	resources, err := client.ResourceClientFor(ctx, schema.GroupVersionKind{Group: e.Group, Version: e.Version, Kind: e.Kind}, e.Namespace)
	if err != nil {
		return "", err
	}
	live, err := resources.Get(ctx, e.Name, metav1.GetOptions{})
	switch {
	case apierrors.IsNotFound(err):
		return "", nil
	case err != nil:
		return "", err
	}
	id = live.GetLabels()[opmlabels.ModuleInstanceUUID]
	for _, also := range earlier {
		if id != also || id == current {
			continue
		}
		judged := live.DeepCopy()
		kubernetes.AsOwnedBy(judged, also, current)
		verdict := ownership.CanDelete(ownership.DeleteInput{
			Object:       ownership.Object{Group: e.Group, Kind: e.Kind, Namespace: e.Namespace, Name: e.Name},
			Live:         judged,
			InstanceUUID: current,
		})
		if !verdict.Proceed() {
			return id, nil
		}
		patch, err := json.Marshal(map[string]any{"metadata": map[string]any{
			"uid": live.GetUID(), "resourceVersion": live.GetResourceVersion(),
			"labels": map[string]any{opmlabels.ModuleInstanceUUID: current},
		}})
		if err != nil {
			return id, err
		}
		_, err = resources.Patch(ctx, e.Name, types.MergePatchType, patch, metav1.PatchOptions{FieldManager: opmlabels.ManagedByCLI})
		return id, err
	}
	return id, nil
}

// keptEntries is the entries the render does not hold.
func keptEntries(req Request, entries []k8sinventory.Entry) []k8sinventory.Entry {
	sent, _ := withoutRegistrations(req.Result.Resources)
	return k8sinventory.StaleSet(entries, CurrentInventoryEntries(sent))
}

// relabelAfterRecord relabels what the written record keeps beyond the render
// and returns the identity an object still carries that could not be patched.
// A ModuleInstance CRD without status.previousInstanceUUID keeps one identity
// alone, so nothing is relabelled then.
func relabelAfterRecord(ctx context.Context, req Request, prevRecord *inventory.Record, entries []k8sinventory.Entry, instanceLog *log.Logger) string {
	if req.omitPreviousIdentity {
		return ""
	}
	current := req.Result.Instance.UUID
	var earlier []string
	for _, id := range []string{previousIdentity(prevRecord), recordedIdentity(prevRecord)} {
		if id != "" && id != current {
			earlier = append(earlier, id)
		}
	}
	return relabelKept(ctx, req.K8sClient, keptEntries(req, entries), current, earlier, instanceLog)
}

// nameStuckIdentity writes the record again with stuck as its earlier
// identity, when the record names another one. The record of an unfinished
// apply keeps what it has: there the identity of the running objects comes
// first.
func nameStuckIdentity(ctx context.Context, req Request, written inventory.StatusInput, stuck string, instanceLog *log.Logger) {
	if stuck == "" || stuck == written.PreviousInstanceUUID || written.ClearDigests {
		return
	}
	rec, err := inventory.GetRecord(ctx, req.K8sClient, written.Name, written.Namespace)
	if err == nil && rec != nil && rec.Inventory.Digest == written.Inventory.Digest {
		written.PreviousInstanceUUID = stuck
		written.ResourceVersion = rec.ResourceVersion
		err = inventory.ApplyStatus(ctx, req.K8sClient, written)
	}
	if err != nil {
		instanceLog.Warn("failed to record the identity of the kept object; apply again", "error", err)
	}
}
