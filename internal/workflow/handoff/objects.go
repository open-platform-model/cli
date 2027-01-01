package handoff

import (
	"context"
	"reflect"
	"slices"

	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"
	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"

	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
)

// objectKey names an object whatever version its kind was recorded in.
type objectKey struct{ group, kind, namespace, name string }

func keyOf(e k8sinventory.Entry) objectKey {
	return objectKey{e.Group, e.Kind, e.Namespace, e.Name}
}

func keyOfObject(obj *unstructured.Unstructured) objectKey {
	return objectKey{obj.GroupVersionKind().Group, obj.GetKind(), obj.GetNamespace(), obj.GetName()}
}

// objectState is what a move must leave as it is.
type objectState struct {
	uid types.UID
	// pods is the pod template of a workload, nil for any other object.
	pods any
	// namesCLI says that its managed-by label names the CLI.
	namesCLI bool
}

// Objects are the objects of an instance at one moment.
type Objects struct {
	recorded   []k8sinventory.Entry
	live       map[objectKey]objectState
	unreadable map[objectKey]inventory.UnreadableEntry
}

// NewObjects is the state of the objects that rec tracks, as
// inventory.DiscoverResourcesFromInventory found them.
func NewObjects(rec *inventory.Record, live []*unstructured.Unstructured, unreadable []inventory.UnreadableEntry) Objects {
	o := Objects{recorded: rec.Inventory.Entries, live: map[objectKey]objectState{}, unreadable: map[objectKey]inventory.UnreadableEntry{}}
	for _, obj := range live {
		pods, _, _ := unstructured.NestedFieldNoCopy(obj.Object, "spec", "template") //nolint:errcheck // an object without one has no pods
		o.live[keyOfObject(obj)] = objectState{uid: obj.GetUID(), pods: pods, namesCLI: namesCLI(obj)}
	}
	for _, u := range unreadable {
		o.unreadable[keyOf(u.Entry)] = u
	}
	return o
}

func namesCLI(obj *unstructured.Unstructured) bool {
	return obj.GetLabels()[opmlabels.ManagedBy] == opmlabels.ManagedByCLI
}

// namingCLI are the recorded objects that named the CLI as their manager.
func (o Objects) namingCLI() []k8sinventory.Entry {
	return slices.DeleteFunc(slices.Clone(o.recorded), func(e k8sinventory.Entry) bool { return !o.live[keyOf(e)].namesCLI })
}

// stillNamingCLI are those of entries that name the CLI now. The controller
// writes its own name on each object that it applies, so it has not applied
// these. A finished Job is not applied again, and what cannot be read says
// nothing.
func stillNamingCLI(ctx context.Context, client *kubernetes.Client, entries []k8sinventory.Entry) []k8sinventory.Entry {
	if len(entries) == 0 {
		return nil
	}
	some := &inventory.Record{}
	some.Inventory.Entries = entries
	live, _, _, _ := inventory.DiscoverResourcesFromInventory(ctx, client, some) //nolint:errcheck,dogsled // always nil, a failed read is reported per entry
	naming := map[objectKey]bool{}
	for _, obj := range live {
		naming[keyOfObject(obj)] = namesCLI(obj) && !kubernetes.JobFinished(obj)
	}
	return slices.DeleteFunc(slices.Clone(entries), func(e k8sinventory.Entry) bool { return !naming[keyOf(e)] })
}

// trackedBy are those of entries that rec tracks. The controller writes nothing
// to an object that the module no longer has, and takes it off its list.
func trackedBy(rec *inventory.Record, entries []k8sinventory.Entry) []k8sinventory.Entry {
	return slices.DeleteFunc(slices.Clone(entries), func(e k8sinventory.Entry) bool {
		return !slices.ContainsFunc(rec.Inventory.Entries, func(tracked k8sinventory.Entry) bool { return keyOf(tracked) == keyOf(e) })
	})
}

// Changes counts what happened to the objects of an instance.
type Changes struct {
	// Objects is how many the instance has.
	Objects int
	// Created, Deleted and Replaced count objects, Restarted the workloads
	// whose pod template changed.
	Created, Deleted, Replaced, Restarted int
	// Unreadable could not be read before or after; nothing is said of them.
	Unreadable []inventory.UnreadableEntry
}

// Any reports that an object is not as it was.
func (c Changes) Any() bool { return c.Created+c.Deleted+c.Replaced+c.Restarted > 0 }

// compare reads the objects of now, and those that were recorded before, and
// counts what is different.
func (o Objects) compare(ctx context.Context, client *kubernetes.Client, now *inventory.Record) Changes {
	both, recorded := o.withRecorded(now)
	live, _, unreadable, _ := inventory.DiscoverResourcesFromInventory(ctx, client, both) //nolint:errcheck // always nil, a failed read is reported per entry
	after := NewObjects(both, live, unreadable)

	var c Changes
	for _, e := range both.Inventory.Entries {
		key := keyOf(e)
		failure, failed := after.unreadable[key]
		_, isThere := after.live[key]
		if recorded[key] && (isThere || failed) {
			c.Objects++
		}
		if !failed {
			failure, failed = o.unreadable[key]
		}
		if failed {
			c.Unreadable = append(c.Unreadable, failure)
			continue
		}
		c.count(o.live[key], after.live[key])
	}
	return c
}

// withRecorded is now with the objects added that were recorded before and no
// longer are, and which of them now records.
func (o Objects) withRecorded(now *inventory.Record) (both *inventory.Record, recorded map[objectKey]bool) {
	all := *now
	all.Inventory.Entries = slices.Clone(now.Inventory.Entries)
	recorded = map[objectKey]bool{}
	for _, e := range now.Inventory.Entries {
		recorded[keyOf(e)] = true
	}
	for _, e := range o.recorded {
		if !recorded[keyOf(e)] {
			all.Inventory.Entries = append(all.Inventory.Entries, e)
		}
	}
	return &all, recorded
}

// count adds what happened to one object. The state of an object that is not
// there has no UID.
func (c *Changes) count(was, is objectState) {
	switch {
	case was.uid == is.uid && reflect.DeepEqual(was.pods, is.pods):
	case was.uid == "":
		c.Created++
	case is.uid == "":
		c.Deleted++
	case was.uid != is.uid:
		c.Replaced++
	default:
		c.Restarted++
	}
}
