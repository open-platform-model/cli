package kubernetes

import (
	"context"
	"fmt"
	"strings"

	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"
	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/k8s/ownership"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// MarkedReason says why an object that carries the keep annotation stays.
const MarkedReason = "marked with " + opmlabels.AnnotationKeep

// JudgeLive is the delete verdict for an object the caller has read, for the
// instance known by owner and, while objects may still carry it, by also.
func JudgeLive(live *unstructured.Unstructured, owner, also string) ownership.DeleteVerdict {
	judged := live.DeepCopy()
	AsOwnedBy(judged, also, owner)
	return ownership.CanDelete(ownership.DeleteInput{
		Object: entryObject(k8sinventory.NewEntry(live)), Live: judged, InstanceUUID: owner,
	})
}

// kubectlResource is the name by which kubectl finds the kind of e: the
// resource the cluster serves it as, with its API group. When the cluster does
// not say, it is the kind in small letters, which kubectl accepts too.
func kubectlResource(ctx context.Context, client *Client, e k8sinventory.Entry) string {
	name := strings.ToLower(e.Kind)
	if gvr, err := client.ResourceFor(ctx, entryGVK(e)); err == nil {
		name = gvr.Resource
	}
	if e.Group != "" {
		name += "." + e.Group
	}
	return name
}

// markedResource is the entry of DeleteResult.Marked for e.
func markedResource(ctx context.Context, client *Client, e k8sinventory.Entry) LeftBehindResource {
	return LeftBehindResource{
		Kind: e.Kind, Namespace: e.Namespace, Name: e.Name,
		Reason: MarkedReason, Resource: kubectlResource(ctx, client, e),
	}
}

// KubectlArgs is what follows a kubectl verb to name the resource.
func (r *LeftBehindResource) KubectlArgs() string {
	args := fmt.Sprintf("%s %s", r.Resource, r.Name)
	if r.Namespace != "" {
		args += " -n " + r.Namespace
	}
	return args
}
