package kubernetes

import (
	"context"
	"fmt"
	"slices"

	"github.com/open-platform-model/library/opm/k8s/disks"
	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"

	"github.com/open-platform-model/cli/internal/output"
)

var claimGVR = schema.GroupVersionResource{Version: "v1", Resource: "persistentvolumeclaims"}

// DiskRefusalError says that an apply of the render would start an app on
// another disk than the one that holds its data. The rule and the words are
// the library's; no flag lifts it.
type DiskRefusalError struct{ Moves []disks.Move }

func (e *DiskRefusalError) Error() string { return disks.Message(e.Moves) }

// DiskCheck says whose disks CheckDisks judges and by what.
type DiskCheck struct {
	// Instance is the instance name its claims are labeled with.
	Instance string
	// SameRender says that the render is the one last applied with success,
	// as the digest the instance's record holds tells: a restore of it may go
	// back onto the claim it mounts.
	SameRender bool
	// AllowUnreadable names a StatefulSet the caller may not read in a warning
	// and judges it as absent from the render, instead of failing. It is for a
	// caller who does not apply the objects and needs no right on them.
	AllowUnreadable bool
	// IgnoresUnmanaged is that of DiffOptions.
	IgnoresUnmanaged func() bool
}

// CheckDisks reads the live StatefulSets and claims of the rendered
// StatefulSets of the instance and returns a *DiskRefusalError when the new
// version would leave data behind. It writes nothing. A render without a
// StatefulSet reads nothing.
//
// A claim the caller may not read is judged by the running StatefulSet alone.
// A StatefulSet the caller may not read fails the check, unless
// check.AllowUnreadable is set.
func CheckDisks(ctx context.Context, client *Client, rendered []*unstructured.Unstructured, check DiskCheck) error {
	checked, sets, err := liveStatefulSets(ctx, client, rendered, check)
	if err != nil {
		return err
	}
	names := disks.ClaimNames(checked, sets)
	if len(names) == 0 {
		return nil
	}
	claims, unreadable, err := readClaims(ctx, client, check.Instance, names)
	if err != nil {
		return err
	}
	moves := disks.Moves(disks.Input{
		Rendered: checked, StatefulSets: sets, Claims: claims, Unreadable: unreadable,
		SameRender: check.SameRender,
	})
	if len(moves) == 0 {
		return nil
	}
	return &DiskRefusalError{Moves: moves}
}

// liveStatefulSets reads the live StatefulSet of each rendered one. checked is
// rendered as the apply sends it, without those that could not be read.
func liveStatefulSets(ctx context.Context, client *Client, rendered []*unstructured.Unstructured, check DiskCheck) (checked, live []*unstructured.Unstructured, err error) {
	for _, obj := range rendered {
		gvk := obj.GroupVersionKind()
		if gvk.Group != "apps" || gvk.Kind != kindStatefulSet {
			checked = append(checked, obj)
			continue
		}
		var got *unstructured.Unstructured
		sets, err := client.ResourceClientFor(ctx, gvk, obj.GetNamespace())
		if err == nil {
			got, err = sets.Get(ctx, obj.GetName(), metav1.GetOptions{})
		}
		switch {
		case err == nil:
			live = append(live, got)
			if send, _ := leaveUnmanaged(obj, got); send != obj && !asked(check.IgnoresUnmanaged) {
				obj = send
			}
		case apierrors.IsNotFound(err) || IsKindNotServed(err):
		case apierrors.IsForbidden(err) && check.AllowUnreadable:
			output.Warn(fmt.Sprintf("could not read StatefulSet %s/%s, so its disks are not checked here: %v", obj.GetNamespace(), obj.GetName(), err))
			continue
		default:
			return nil, nil, fmt.Errorf("checking the disks of StatefulSet %s/%s: %w", obj.GetNamespace(), obj.GetName(), err)
		}
		checked = append(checked, obj)
	}
	return checked, live, nil
}

// readClaims reads the claims that carry the instance label in the namespaces
// of names, and each of names by name, because a claim made by hand can lack
// the label. A claim the API server forbids to read is returned in unreadable.
func readClaims(ctx context.Context, client *Client, instance string, names []types.NamespacedName) (claims []*unstructured.Unstructured, unreadable map[types.NamespacedName]string, err error) {
	unreadable = map[types.NamespacedName]string{}
	seen := map[types.NamespacedName]bool{}
	var namespaces []string
	for _, n := range names {
		if !slices.Contains(namespaces, n.Namespace) {
			namespaces = append(namespaces, n.Namespace)
		}
	}
	selector := metav1.ListOptions{LabelSelector: opmlabels.ModuleInstanceName + "=" + instance}
	unlisted := map[string]error{}
	for _, ns := range namespaces {
		list, err := client.ResourceClient(claimGVR, ns).List(ctx, selector)
		switch {
		case apierrors.IsForbidden(err):
			unlisted[ns] = err
			continue
		case err != nil:
			return nil, nil, fmt.Errorf("checking the disks: listing PersistentVolumeClaims in namespace %s: %w", ns, err)
		}
		for i := range list.Items {
			claim := &list.Items[i]
			seen[types.NamespacedName{Namespace: claim.GetNamespace(), Name: claim.GetName()}] = true
			claims = append(claims, claim)
		}
	}
	for _, n := range names {
		if seen[n] {
			continue
		}
		claim, err := client.ResourceClient(claimGVR, n.Namespace).Get(ctx, n.Name, metav1.GetOptions{})
		switch {
		case err == nil:
			claims = append(claims, claim)
		case apierrors.IsNotFound(err):
		case apierrors.IsForbidden(err):
			unreadable[n] = "get persistentvolumeclaims in namespace " + n.Namespace
		default:
			return nil, nil, fmt.Errorf("checking the disks: reading PersistentVolumeClaim %s/%s: %w", n.Namespace, n.Name, err)
		}
	}
	for _, ns := range namespaces {
		if err, ok := unlisted[ns]; ok {
			warnUnlisted(ns, names, unreadable, err)
		}
	}
	return claims, unreadable, nil
}

// warnUnlisted says what the check of a namespace whose claims may not be
// listed still rests on: the claims read by name, or none.
func warnUnlisted(namespace string, names []types.NamespacedName, unreadable map[types.NamespacedName]string, listErr error) {
	for _, n := range names {
		if _, forbidden := unreadable[n]; n.Namespace == namespace && !forbidden {
			output.Warn(fmt.Sprintf("could not list the PersistentVolumeClaims of namespace %s, so a disk under an unexpected name is not checked: %v", namespace, listErr))
			return
		}
	}
	output.Warn(fmt.Sprintf("may not read any PersistentVolumeClaim of namespace %s, so no disk was checked there; "+
		"only a running StatefulSet that shows a change of disk stops the apply: %v", namespace, listErr))
}
