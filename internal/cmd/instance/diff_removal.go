package instance

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/log"
	"github.com/open-platform-model/library/opm/k8s/disks"
	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"
	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/k8s/ownership"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
)

// What the diff says of an orphaned resource.
const (
	fateRemoved = "will be removed on next apply"
	fateNoPrune = "kept: --no-prune removes nothing"
	fateClaim   = "kept: pass --delete-data to remove it and its data"
	// fateMarked is an object the keep annotation holds.
	fateMarked = "kept: " + kubernetes.MarkedReason
	// fateByController is an object that the controller of the instance prunes.
	fateByController = "the controller removes it"
	// fateMayGo is the same while it cannot be told what the controller decides.
	fateMayGo   = "the controller may remove it"
	fateUnknown = "cannot tell whether the next apply removes it"
	// fateReleased is a claim the user took the instance label off.
	fateReleased = "kept: it no longer has the instance label, and the next apply stops tracking it"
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
	set(removal.Released, fateReleased)
	set(removal.Marked, fateMarked)

	_, leftBehind, err := inventory.PreviewPruneStaleResources(ctx, client, removal.Prunable, rec.InstanceUUID, rec.PreviousInstanceUUID)
	namer := inventory.NewOwnerNamer(client, rec.Namespace)
	for i := range leftBehind {
		if leftBehind[i].Skip == ownership.SkipMarkedKeep {
			set([]k8sinventory.Entry{leftBehind[i].Entry}, fateMarked)
			continue
		}
		set([]k8sinventory.Entry{leftBehind[i].Entry}, "left behind: "+namer.Name(ctx, leftBehind[i].Reason))
	}
	var pruneErr *inventory.PruneError
	if errors.As(err, &pruneErr) {
		set(pruneErr.Failed, fateUnknown)
	}
	return fates
}

// controllerFates says what the controller does with each stale entry of an
// instance it manages: its spec, the
// annotation of its namespace and the default of the controller decide, and no
// flag of the CLI does.
func controllerFates(rec *inventory.Record, stale []k8sinventory.Entry, live []*unstructured.Unstructured) map[string]string {
	released := map[string]bool{}
	for _, obj := range live {
		if kubernetes.IsDataClaim(obj.GroupVersionKind().Group, obj.GetKind()) && disks.Released(obj.GetLabels()) {
			released[fateKey(obj.GetKind(), obj.GetNamespace(), obj.GetName())] = true
		}
	}
	// The lines are about resources, so spec.prune is named as the instance's.
	reason := strings.Replace(rec.PruneReason(), "spec.prune is", "spec.prune of the instance is", 1)
	goes := fateByController
	if rec.PruneDecidedBy() == "" {
		goes = fateMayGo
	}
	fates := map[string]string{}
	for _, e := range stale {
		fate := goes + ": " + reason
		switch {
		case !rec.Prune:
			fate = "kept: " + reason
		case kubernetes.IsProtectedKind(e.Group, e.Kind):
			fate = "left behind: " + kubernetes.ProtectedKindReason
		case kubernetes.IsDataClaim(e.Group, e.Kind) && rec.DataPolicy != dataPolicyDelete:
			fate = "kept: spec.dataPolicy of the instance is not Delete"
		case released[fateKey(e.Kind, e.Namespace, e.Name)]:
			fate = "no longer has the instance label: controller 1.5.0 and later keep it, an older controller removes it"
		}
		fates[fateKey(e.Kind, e.Namespace, e.Name)] = fate
	}
	return fates
}

// nameMarks corrects, in fates, what the controller does with an object that
// it would remove but for its keep annotation: the version of the controller
// decides whether it keeps the object.
func nameMarks(ctx context.Context, client *kubernetes.Client, rec *inventory.Record, live []*unstructured.Unstructured, fates map[string]string) {
	var marked []string
	for _, obj := range markedOf(rec, live) {
		if key := fateKey(obj.GetKind(), obj.GetNamespace(), obj.GetName()); strings.HasPrefix(fates[key], fateByController) || strings.HasPrefix(fates[key], fateMayGo) {
			marked = append(marked, key)
		}
	}
	if len(marked) == 0 {
		return
	}
	fate := fateMarked
	switch support := inventory.ControllerKnowsKeep(ctx, client); {
	case !support.Known:
		fate = fmt.Sprintf("%s: controller %s and later keep it, an older controller removes it", kubernetes.MarkedReason, inventory.KeepMarkSince)
	case !support.Knows:
		fate = fmt.Sprintf("%s: controller %s does not know the mark %s", fateByController, support.Version, opmlabels.AnnotationKeep)
	}
	for _, key := range marked {
		fates[key] = fate
	}
}

// markedOf is the objects of live that the keep annotation holds for the
// instance of rec.
func markedOf(rec *inventory.Record, live []*unstructured.Unstructured) []*unstructured.Unstructured {
	if rec == nil {
		return nil
	}
	return kubernetes.JudgeDelete(live, rec.InstanceUUID, rec.PreviousInstanceUUID, false).Marked
}

// warnWrongMarks prints one warning per keep annotation whose value is not
// allowed.
func warnWrongMarks(ctx context.Context, client *kubernetes.Client, rec *inventory.Record, wrong []kubernetes.WrongMark, instanceLog *log.Logger) {
	if len(wrong) == 0 {
		return
	}
	support := inventory.KeepSupportOf(ctx, client, rec)
	for _, m := range wrong {
		instanceLog.Warn(support.DescribeWrongMark(m))
	}
}
