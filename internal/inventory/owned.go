package inventory

import (
	"context"
	"errors"

	apierrors "k8s.io/apimachinery/pkg/api/errors"

	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"
	"github.com/open-platform-model/library/opm/k8s/ownership"

	"github.com/open-platform-model/cli/internal/kubernetes"
)

func firstOf(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

// OwnedStale is the stale entries that are still the instance's, in input
// order: what the delete verdict of a prune would delete, the protected kinds
// and claims that are the instance's too, and every entry that could not be
// read. An entry that is gone, or whose object belongs to someone else, is
// left out, so that no record claims it.
func OwnedStale(ctx context.Context, client *kubernetes.Client, stale []k8sinventory.Entry, instanceUUID string, also ...string) []k8sinventory.Entry {
	prunable, protected := SplitProtected(stale)
	wouldPrune, _, err := PreviewPruneStaleResources(ctx, client, prunable, instanceUUID, also...)
	var pruneErr *PruneError
	switch {
	case errors.As(err, &pruneErr):
		wouldPrune = append(wouldPrune, pruneErr.Failed...)
	case err != nil:
		wouldPrune = prunable
	}
	owned := wouldPrune
	for _, e := range protected {
		live, err := getEntry(ctx, client, e)
		if apierrors.IsNotFound(err) {
			continue
		}
		if err == nil {
			kubernetes.AsOwnedBy(live, firstOf(also), instanceUUID)
			// The object is named without its kind, so that the protection of
			// the kind does not answer before its ownership is judged.
			object := ownership.Object{Namespace: e.Namespace, Name: e.Name}
			if !ownership.CanDelete(ownership.DeleteInput{Object: object, Live: live, InstanceUUID: instanceUUID}).Proceed() {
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
