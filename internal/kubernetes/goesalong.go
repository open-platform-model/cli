package kubernetes

import (
	"cmp"
	"context"
	"slices"

	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"
	"github.com/open-platform-model/library/opm/k8s/ownership"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// DeleteSplit is what a delete does with the objects that were read for it.
type DeleteSplit struct {
	// Going are deleted, Marked are kept by their keep annotation, and Staying
	// are kept for another reason.
	Going, Marked, Staying []*unstructured.Unstructured
}

// JudgeDelete splits live by the verdict that the delete of the instance uuid,
// known before as previous, asks. It sends no request.
func JudgeDelete(live []*unstructured.Unstructured, uuid, previous string, deleteData bool) DeleteSplit {
	var split DeleteSplit
	for _, obj := range live {
		verdict := JudgeLive(obj, uuid, previous)
		keptClaim := !deleteData && IsDataClaim(obj.GroupVersionKind().Group, obj.GetKind())
		switch {
		case releasedByUser(obj):
			split.Staying = append(split.Staying, obj)
		case verdict.Skip == ownership.SkipMarkedKeep:
			split.Marked = append(split.Marked, obj)
		case verdict.Proceed() && !keptClaim:
			split.Going = append(split.Going, obj)
		default:
			split.Staying = append(split.Staying, obj)
		}
	}
	return split
}

// OwnedClaim is a PersistentVolumeClaim that goes with its owner.
type OwnedClaim struct {
	Namespace, Name string
	// Owners are its owners that go.
	Owners []*unstructured.Unstructured
	// AlsoOwnedBy are its owners outside the instance, as "Kind/name".
	AlsoOwnedBy []string
}

// UnreadClaims is a namespace whose claims could not be listed.
type UnreadClaims struct {
	Namespace string
	Err       error
}

// OwnedClaims lists the claims that belong directly to an object of going and
// to none of staying: Kubernetes deletes them when their last owner is gone.
// It lists each namespace that holds an object of going once, and
// instanceNamespace for an object without a namespace, so a claim that such an
// object owns elsewhere is not found. An object without a UID, one the caller
// could not read, is matched by group, kind and name.
//
// A claim that is in going itself, or that is being deleted, is not returned.
func OwnedClaims(ctx context.Context, client *Client, instanceNamespace string, going, staying []*unstructured.Unstructured) ([]OwnedClaim, []UnreadClaims) {
	namespaces := make([]string, 0, len(going))
	for _, obj := range going {
		namespaces = append(namespaces, cmp.Or(obj.GetNamespace(), instanceNamespace))
	}
	slices.Sort(namespaces)

	var claims []OwnedClaim
	var unread []UnreadClaims
	for _, namespace := range slices.Compact(namespaces) {
		found, err := listClaims(ctx, client, namespace)
		if err != nil {
			unread = append(unread, UnreadClaims{Namespace: namespace, Err: err})
			continue
		}
		slices.SortFunc(found, func(a, b unstructured.Unstructured) int { return cmp.Compare(a.GetName(), b.GetName()) })
		for i := range found {
			if claim, goes := goesAlong(&found[i], going, staying); goes {
				claims = append(claims, claim)
			}
		}
	}
	return claims, unread
}

func listClaims(ctx context.Context, client *Client, namespace string) ([]unstructured.Unstructured, error) {
	resource, err := client.ResourceClientFor(ctx, schema.GroupVersionKind{Version: "v1", Kind: KindPersistentVolumeClaim}, namespace)
	if err != nil {
		return nil, err
	}
	list, err := resource.List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}
	return list.Items, nil
}

// goesAlong reports whether claim loses its last owner in the instance when
// the objects of going are deleted.
func goesAlong(claim *unstructured.Unstructured, going, staying []*unstructured.Unstructured) (OwnedClaim, bool) {
	result := OwnedClaim{Namespace: claim.GetNamespace(), Name: claim.GetName()}
	isClaim := func(obj *unstructured.Unstructured) bool {
		return IsDataClaim(obj.GroupVersionKind().Group, obj.GetKind()) && obj.GetNamespace() == claim.GetNamespace() && obj.GetName() == claim.GetName()
	}
	if claim.GetDeletionTimestamp() != nil || slices.ContainsFunc(going, isClaim) {
		return result, false
	}
	for _, ref := range claim.GetOwnerReferences() {
		owns := func(obj *unstructured.Unstructured) bool { return refersTo(ref, claim.GetNamespace(), obj) }
		if slices.ContainsFunc(staying, owns) {
			return result, false
		}
		if i := slices.IndexFunc(going, owns); i >= 0 {
			result.Owners = append(result.Owners, going[i])
			continue
		}
		result.AlsoOwnedBy = append(result.AlsoOwnedBy, ref.Kind+"/"+ref.Name)
	}
	return result, len(result.Owners) > 0
}

// refersTo reports whether ref, on an object in namespace, names obj.
func refersTo(ref metav1.OwnerReference, namespace string, obj *unstructured.Unstructured) bool {
	if obj.GetUID() != "" {
		return ref.UID == obj.GetUID()
	}
	gvk := obj.GroupVersionKind()
	return schema.FromAPIVersionAndKind(ref.APIVersion, ref.Kind).GroupKind() == gvk.GroupKind() && ref.Name == obj.GetName() &&
		(obj.GetNamespace() == "" || obj.GetNamespace() == namespace)
}

// Marked is what a report says of an object that its keep annotation holds.
func Marked(ctx context.Context, client *Client, obj *unstructured.Unstructured) LeftBehindResource {
	return markedResource(ctx, client, k8sinventory.NewEntry(obj))
}

// KubectlArgsOf is what follows a kubectl verb to name obj.
func KubectlArgsOf(ctx context.Context, client *Client, obj *unstructured.Unstructured) string {
	r := Marked(ctx, client, obj)
	return r.KubectlArgs()
}
