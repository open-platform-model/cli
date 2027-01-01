package instance

import (
	"context"
	"fmt"
	"slices"
	"strings"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
)

// deleteView is what a delete knows of the instance when it asks.
type deleteView struct {
	inv        *inventory.Record
	live       []*unstructured.Unstructured
	unreadable []inventory.UnreadableEntry
	// deleteData is whether tracked claims are deleted, by the CLI or by the
	// controller.
	deleteData bool
	// asked is whether somebody is asked; else the lines are warnings.
	asked bool
}

// deleteNotes is what is said of the marked objects and the disks.
type deleteNotes struct {
	lines []string
	// exceptMarked is what a sentence about all tracked resources has to add
	// about the marked ones.
	exceptMarked string
	// trackedGoes is whether a claim that the instance tracks goes with its
	// owner.
	trackedGoes bool
}

// notes says what the delete keeps because of its mark, which disk claims go
// with a deleted object and how to keep them, and what opm could not find out.
// A failed read is one of the lines and stops nothing.
func (v deleteView) notes(ctx context.Context, client *kubernetes.Client) deleteNotes {
	var lines []string
	byController := inventory.ResolveOwnership(v.inv) == inventory.ModeControllerOwned
	if (byController && !v.inv.MayPrune()) || len(v.live)+len(v.unreadable) == 0 {
		return deleteNotes{}
	}
	support := inventory.KeepSupportOf(ctx, client, v.inv)
	split := v.judge(byController)
	marked := split.Marked

	tooOld := support.Known && !support.Knows
	if tooOld {
		split = v.withoutMarks(split)
	}

	staying := append(slices.Clone(split.Staying), split.Marked...)
	claims, unread := kubernetes.OwnedClaims(ctx, client, v.inv.Namespace, split.Going, staying)
	if tooOld {
		// Without a question the line would stand in every run, so it is
		// said only when it is about something.
		if v.asked || len(marked)+len(claims) > 0 {
			lines = append(lines, support.UnknownMark()+" "+v.adviceForOldController())
		}
		lines = append(lines, deletedMarkedLines(marked, split.Going)...)
	}
	stays := markedToStay(split.Marked, claims)
	lines = append(lines, markedLines(stays, support)...)
	lines = append(lines, claimLines(claims)...)
	if len(claims) > 0 && !tooOld {
		lines = append(lines, v.howToKeep(ctx, client, claims, support)...)
	}
	// A claim that goes or stays for another reason than its mark is not
	// reported: what the report says would not be true of it.
	marked = slices.DeleteFunc(slices.Clone(marked), func(obj *unstructured.Unstructured) bool {
		return goesWithOwner(obj, claims) || (tooOld && !slices.Contains(split.Going, obj))
	})
	for _, m := range kubernetes.WrongMarks(marked) {
		lines = append(lines, support.DescribeWrongMark(m))
	}
	for _, u := range unread {
		lines = append(lines, fmt.Sprintf("opm cannot tell which disk claims in namespace %s go too: %v", u.Namespace, u.Err))
	}
	return deleteNotes{
		lines:        lines,
		exceptMarked: exceptMarked(len(stays), support),
		trackedGoes:  slices.ContainsFunc(v.live, func(obj *unstructured.Unstructured) bool { return goesWithOwner(obj, claims) }),
	}
}

// judge splits the tracked objects by what the delete does with them. The
// controller deletes with its own rights what opm could not read; opm deletes
// no such object.
func (v deleteView) judge(byController bool) kubernetes.DeleteSplit {
	split := kubernetes.JudgeDelete(v.live, v.inv.InstanceUUID, v.inv.PreviousInstanceUUID, v.deleteData)
	unread := unreadObjects(v.unreadable, v.deleteData)
	if byController {
		split.Going = append(split.Going, unread...)
	} else {
		split.Staying = append(split.Staying, unread...)
	}
	return split
}

// withoutMarks is split for a controller that does not know the mark: it
// deletes a marked object, but for a claim that it keeps in any case.
func (v deleteView) withoutMarks(split kubernetes.DeleteSplit) kubernetes.DeleteSplit {
	for _, obj := range split.Marked {
		if !v.deleteData && kubernetes.IsDataClaim(obj.GroupVersionKind().Group, obj.GetKind()) {
			split.Staying = append(split.Staying, obj)
		} else {
			split.Going = append(split.Going, obj)
		}
	}
	split.Marked = nil
	return split
}

func (v deleteView) adviceForOldController() string {
	if v.asked {
		return "To keep one, answer n and upgrade the controller first, or set spec.prune to false."
	}
	return "To keep one, upgrade the controller first, or set spec.prune to false."
}

// howToKeep is the command that marks each object that takes a claim along.
func (v deleteView) howToKeep(ctx context.Context, client *kubernetes.Client, claims []kubernetes.OwnedClaim, support inventory.KeepSupport) []string {
	var commands []string
	for i := range claims {
		for _, owner := range claims[i].Owners {
			format := "  kubectl annotate %s %s=true"
			// kubectl refuses to change a value without the flag. What opm
			// could not read may have one.
			if _, set := owner.GetAnnotations()[opmlabels.AnnotationKeep]; set || owner.GetUID() == "" {
				format = "  kubectl annotate %s %s=true --overwrite"
			}
			command := fmt.Sprintf(format, kubernetes.KubectlArgsOf(ctx, client, owner), opmlabels.AnnotationKeep)
			if !slices.Contains(commands, command) {
				commands = append(commands, command)
			}
		}
	}
	which := "that object"
	if len(commands) > 1 {
		which = "such an object"
	}
	how := "mark it before the delete:"
	if v.asked {
		how = "answer n, mark it, and run the delete again:"
	}
	lines := append([]string{fmt.Sprintf("To keep %s and what belongs to it, %s", which, how)}, commands...)
	if !support.Known {
		lines = append(lines, fmt.Sprintf("A controller older than %s does not know the mark and deletes a marked object too.", inventory.KeepMarkSince))
	}
	return lines
}

// goesWithOwner reports whether obj is one of claims.
func goesWithOwner(obj *unstructured.Unstructured, claims []kubernetes.OwnedClaim) bool {
	return kubernetes.IsDataClaim(obj.GroupVersionKind().Group, obj.GetKind()) &&
		slices.ContainsFunc(claims, func(c kubernetes.OwnedClaim) bool {
			return c.Namespace == obj.GetNamespace() && c.Name == obj.GetName()
		})
}

// markedToStay is marked without a claim whose owner goes: Kubernetes does not
// know the mark.
func markedToStay(marked []*unstructured.Unstructured, goAlong []kubernetes.OwnedClaim) []*unstructured.Unstructured {
	return slices.DeleteFunc(slices.Clone(marked), func(obj *unstructured.Unstructured) bool { return goesWithOwner(obj, goAlong) })
}

// markedLines names the objects that their mark keeps.
func markedLines(stay []*unstructured.Unstructured, support inventory.KeepSupport) []string {
	if len(stay) == 0 {
		return nil
	}
	head := "Marked to stay:"
	if !support.Known {
		head = fmt.Sprintf("Marked to stay (a controller older than %s deletes them, and their disk claims with them):", inventory.KeepMarkSince)
	}
	return append([]string{head}, objectLines(stay)...)
}

// exceptMarked is what follows "its tracked resources" when stay of them are
// marked to stay.
func exceptMarked(stay int, support inventory.KeepSupport) string {
	switch {
	case stay == 0:
		return ""
	case !support.Known:
		return fmt.Sprintf(" (a controller from %s on keeps the %d marked to stay)", inventory.KeepMarkSince, stay)
	default:
		return fmt.Sprintf(" (but not the %d marked to stay)", stay)
	}
}

// deletedMarkedLines names the marked objects that a controller deletes
// because it does not know the mark.
func deletedMarkedLines(marked, going []*unstructured.Unstructured) []string {
	var deleted []*unstructured.Unstructured
	for _, obj := range marked {
		if slices.Contains(going, obj) {
			deleted = append(deleted, obj)
		}
	}
	if len(deleted) == 0 {
		return nil
	}
	return append([]string{"Marked, but this controller deletes them:"}, objectLines(deleted)...)
}

func objectLines(objects []*unstructured.Unstructured) []string {
	lines := make([]string, 0, len(objects))
	for _, obj := range objects {
		lines = append(lines, "  "+objectName(obj))
	}
	return lines
}

// claimLines names the claims that go with a deleted object.
func claimLines(claims []kubernetes.OwnedClaim) []string {
	if len(claims) == 0 {
		return nil
	}
	lines := []string{"This disk claim goes too. It belongs to an object that is deleted:"}
	if len(claims) > 1 {
		lines[0] = "These disk claims go too. They belong to objects that are deleted:"
	}
	for i := range claims {
		c := &claims[i]
		owners := make([]string, 0, len(c.Owners))
		for _, o := range c.Owners {
			owners = append(owners, objectName(o))
		}
		line := fmt.Sprintf("  %s/%s, belongs to %s", c.Namespace, c.Name, strings.Join(owners, " and "))
		switch len(c.AlsoOwnedBy) {
		case 0:
		case 1:
			line += fmt.Sprintf("; also belongs to %s, and stays as long as that is there", c.AlsoOwnedBy[0])
		default:
			line += fmt.Sprintf("; also belongs to %s, and stays as long as one of them is there", strings.Join(c.AlsoOwnedBy, " and "))
		}
		lines = append(lines, line)
	}
	return lines
}

// unreadObjects stands in for the tracked objects that could not be read and
// that a delete can remove. They carry no UID.
func unreadObjects(unreadable []inventory.UnreadableEntry, deleteData bool) []*unstructured.Unstructured {
	var objects []*unstructured.Unstructured
	for _, u := range unreadable {
		e := u.Entry
		if kubernetes.IsProtectedKind(e.Group, e.Kind) || (!deleteData && kubernetes.IsDataClaim(e.Group, e.Kind)) {
			continue
		}
		obj := &unstructured.Unstructured{}
		obj.SetGroupVersionKind(schema.GroupVersionKind{Group: e.Group, Version: e.Version, Kind: e.Kind})
		obj.SetNamespace(e.Namespace)
		obj.SetName(e.Name)
		objects = append(objects, obj)
	}
	return objects
}

// objectName is "<kind>/<namespace>/<name>", without the namespace for an
// object that has none.
func objectName(obj *unstructured.Unstructured) string {
	if obj.GetNamespace() == "" {
		return obj.GetKind() + "/" + obj.GetName()
	}
	return obj.GetKind() + "/" + obj.GetNamespace() + "/" + obj.GetName()
}
