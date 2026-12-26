package kubernetes

import (
	"context"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	"github.com/open-platform-model/cli/internal/output"
)

// EventScope says which objects' events belong to an instance while the
// events are watched, so that objects made after the start count too: the
// pods and ReplicaSets of a rollout, the pods of a restart and the Jobs of a
// schedule.
type EventScope struct {
	client    *Client
	namespace string
	// known holds the answer for every UID seen: in the instance or not.
	known map[types.UID]bool
	// tracked names the instance's objects, which keep belonging to it when
	// they are deleted and created again under the same name.
	tracked map[trackedName]bool
}

type trackedName struct{ kind, name string }

// NewEventScope reads the objects the instance has now.
func NewEventScope(ctx context.Context, client *Client, opts EventsOptions) (*EventScope, error) {
	children, err := DiscoverChildren(ctx, client, opts.InventoryLive, opts.Namespace)
	if err != nil {
		return nil, err
	}
	scope := &EventScope{client: client, namespace: opts.Namespace, known: eventUIDs(opts, children), tracked: map[trackedName]bool{}}
	for _, obj := range opts.InventoryLive {
		if obj.GetNamespace() == opts.Namespace {
			scope.tracked[trackedName{obj.GetKind(), obj.GetName()}] = true
		}
	}
	return scope, nil
}

// Has reports whether the object an event is about belongs to the instance.
// An object it has not seen belongs when one of its owners does.
func (s *EventScope) Has(ctx context.Context, ref corev1.ObjectReference) bool {
	if in, seen := s.known[ref.UID]; seen {
		return in
	}
	if s.tracked[trackedName{ref.Kind, ref.Name}] {
		s.known[ref.UID] = true
		return true
	}
	return s.adopt(ctx, ref.Kind, ref.Name, ref.UID, ownerDepth)
}

// ownerDepth is the longest chain of owners below an instance's object: a pod,
// its ReplicaSet or Job, and the Deployment or CronJob.
const ownerDepth = 3

// adopt reads the owners of one object. A read that fails gives no answer and
// is asked again on the next event.
func (s *EventScope) adopt(ctx context.Context, kind, name string, uid types.UID, depth int) bool {
	owners, err := s.ownersOf(ctx, kind, name, uid)
	if err != nil {
		output.Debug("could not read the owner of an event's object", "kind", kind, "name", name, "error", err)
		return false
	}
	for _, owner := range owners {
		in, seen := s.known[owner.UID]
		switch {
		case seen:
		case s.tracked[trackedName{owner.Kind, owner.Name}]:
			in = true
			s.known[owner.UID] = true
		case depth > 1:
			in = s.adopt(ctx, owner.Kind, owner.Name, owner.UID, depth-1)
		}
		if in {
			s.known[uid] = true
			return true
		}
	}
	s.known[uid] = false
	return false
}

// ownersOf is the owner references of the object with the name and UID; none
// for a kind that no workload creates.
func (s *EventScope) ownersOf(ctx context.Context, kind, name string, uid types.UID) ([]metav1.OwnerReference, error) {
	var obj metav1.Object
	var err error
	switch kind {
	case kindPod:
		obj, err = s.client.Clientset.CoreV1().Pods(s.namespace).Get(ctx, name, metav1.GetOptions{})
	case kindReplicaSet:
		obj, err = s.client.Clientset.AppsV1().ReplicaSets(s.namespace).Get(ctx, name, metav1.GetOptions{})
	case kindJob:
		obj, err = s.client.Clientset.BatchV1().Jobs(s.namespace).Get(ctx, name, metav1.GetOptions{})
	default:
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// Another object holds the name now; it says nothing about this one.
	if obj.GetUID() != uid {
		return nil, nil
	}
	return obj.GetOwnerReferences(), nil
}
