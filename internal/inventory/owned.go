package inventory

import (
	"context"
	"errors"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"
	"github.com/open-platform-model/library/opm/k8s/ownership"

	"github.com/open-platform-model/cli/internal/kubernetes"
)

// OwnedStale is the stale entries that are still the instance's, in input
// order: what the delete verdict of a prune would delete, what only its
// keep annotation holds, the protected kinds
// and claims that are the instance's too, and every entry that could not be
// read. An entry that is gone, or whose object belongs to someone else, is
// left out, so that no record claims it.
func OwnedStale(ctx context.Context, client *kubernetes.Client, stale []k8sinventory.Entry, instanceUUID string, also ...string) []k8sinventory.Entry {
	prunable, protected := SplitProtected(stale)
	wouldPrune, leftBehind, err := PreviewPruneStaleResources(ctx, client, prunable, instanceUUID, also...)
	var pruneErr *PruneError
	switch {
	case errors.As(err, &pruneErr):
		wouldPrune = append(wouldPrune, pruneErr.Failed...)
	case err != nil:
		wouldPrune = prunable
	}
	owned := wouldPrune
	for i := range leftBehind {
		if leftBehind[i].Skip == ownership.SkipMarkedKeep {
			owned = append(owned, leftBehind[i].Entry)
		}
	}
	for _, e := range protected {
		live, err := getEntry(ctx, client, e)
		if apierrors.IsNotFound(err) {
			continue
		}
		if err == nil {
			for _, id := range also {
				kubernetes.AsOwnedBy(live, id, instanceUUID)
			}
			// The object is named without its kind, so that the protection of
			// the kind does not answer before its ownership is judged.
			object := ownership.Object{Namespace: e.Namespace, Name: e.Name}
			if !ownership.CanDelete(ownership.DeleteInput{Object: object, Live: live, InstanceUUID: instanceUUID}).Owned() {
				continue
			}
		}
		owned = append(owned, e)
	}

	var out []k8sinventory.Entry
	for _, e := range stale {
		for _, o := range owned {
			if k8sinventory.SameObject(e, o) {
				out = append(out, e)
				break
			}
		}
	}
	return out
}

// SplitMarked reads each of entries and splits off, in input order, the ones
// that only their keep annotation holds for the instance known by owner and,
// before, by also. An entry that cannot be read counts as without the
// annotation.
func SplitMarked(ctx context.Context, client *kubernetes.Client, entries []k8sinventory.Entry, owner, also string) (marked, others []k8sinventory.Entry) {
	for _, e := range entries {
		live, err := getEntry(ctx, client, e)
		if err == nil && kubernetes.JudgeLive(live, owner, also).Skip == ownership.SkipMarkedKeep {
			marked = append(marked, e)
		} else {
			others = append(others, e)
		}
	}
	return marked, others
}

// WrongMarksOf reads each of marked, entries that their keep annotation holds,
// and returns the wrong values among them. An entry that cannot be read gives
// none.
func WrongMarksOf(ctx context.Context, client *kubernetes.Client, marked []k8sinventory.Entry) []kubernetes.WrongMark {
	var wrong []kubernetes.WrongMark
	for _, e := range marked {
		if live, err := getEntry(ctx, client, e); err == nil {
			wrong = append(wrong, kubernetes.WrongMarks([]*unstructured.Unstructured{live})...)
		}
	}
	return wrong
}
