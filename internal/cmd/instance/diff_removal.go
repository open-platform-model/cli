package instance

import (
	"context"
	"errors"
	"slices"

	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
)

// What the diff says of an orphaned resource.
const (
	fateRemoved = "will be removed on next apply"
	fateNoPrune = "kept: --no-prune removes nothing"
	fateClaim   = "kept: pass --delete-data to remove it and its data"
	fateUnknown = "cannot tell whether the next apply removes it"
)

func fateKey(kind, namespace, name string) string { return kind + "/" + namespace + "/" + name }

// onlyStale is the live objects that are in the stale set.
func onlyStale(live []*unstructured.Unstructured, stale []k8sinventory.Entry) []*unstructured.Unstructured {
	return slices.DeleteFunc(slices.Clone(live), func(obj *unstructured.Unstructured) bool {
		entry := k8sinventory.NewEntry(obj)
		return !slices.ContainsFunc(stale, func(s k8sinventory.Entry) bool { return k8sinventory.SameObject(s, entry) })
	})
}

// applyFates says what an apply of the CLI does with each stale entry, by the
// split apply itself uses and the delete verdict of its prune.
func applyFates(ctx context.Context, client *kubernetes.Client, rec *inventory.Record, stale []k8sinventory.Entry, flags removalFlags) map[string]string {
	fates := map[string]string{}
	set := func(entries []k8sinventory.Entry, fate string) {
		for _, e := range entries {
			fates[fateKey(e.Kind, e.Namespace, e.Name)] = fate
		}
	}
	if flags.NoPrune {
		set(stale, fateNoPrune)
		return fates
	}
	removal := inventory.PlanRemoval(ctx, client, stale, false, flags.DeleteData)
	set(removal.Protected, "left behind: "+kubernetes.ProtectedKindReason)
	set(removal.KeptClaims, fateClaim)

	_, leftBehind, err := inventory.PreviewPruneStaleResources(ctx, client, removal.Prunable, rec.InstanceUUID, rec.PreviousInstanceUUID)
	namer := inventory.NewOwnerNamer(client, rec.Namespace)
	for i := range leftBehind {
		set([]k8sinventory.Entry{leftBehind[i].Entry}, "left behind: "+namer.Name(ctx, leftBehind[i].Reason))
	}
	var pruneErr *inventory.PruneError
	if errors.As(err, &pruneErr) {
		set(pruneErr.Failed, fateUnknown)
	}
	return fates
}

// controllerFates says what the controller does with each stale entry of an
// instance it manages: its spec decides, and no flag of the CLI does.
func controllerFates(rec *inventory.Record, stale []k8sinventory.Entry) map[string]string {
	fates := map[string]string{}
	for _, e := range stale {
		fate := "the controller removes it"
		switch {
		case !rec.Prune:
			fate = "kept: spec.prune of the instance is not set"
		case kubernetes.IsProtectedKind(e.Group, e.Kind):
			fate = "left behind: " + kubernetes.ProtectedKindReason
		case kubernetes.IsDataClaim(e.Group, e.Kind) && rec.DataPolicy != dataPolicyDelete:
			fate = "kept: spec.dataPolicy of the instance is not Delete"
		}
		fates[fateKey(e.Kind, e.Namespace, e.Name)] = fate
	}
	return fates
}
