package kubernetes

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	"github.com/open-platform-model/cli/internal/kubernetes/kubetest"
)

// objectNames is the names of objs, in order.
func objectNames(objs []*unstructured.Unstructured) []string {
	names := make([]string, 0, len(objs))
	for _, o := range objs {
		names = append(names, o.GetName())
	}
	return names
}

// JudgeDelete puts each object in one group, and in the one in which a dry run
// of the delete reports it.
func TestJudgeDelete_AnswersAsTheDeleteDoes(t *testing.T) {
	const claimKind = "PersistentVolumeClaim"
	object := func(kind, name, uuid string) *unstructured.Unstructured {
		return owned("v1", kind, name, "default", opmlabels.ManagedByCLI, uuid)
	}
	released := object(claimKind, "released", testInstanceUUID)
	released.SetLabels(map[string]string{opmlabels.ManagedBy: opmlabels.ManagedByCLI})
	namespace := makeUnstructured("v1", "Namespace", "namespace", "")
	setOwnership(namespace, opmlabels.ManagedByCLI, testInstanceUUID)
	live := []*unstructured.Unstructured{
		object("Secret", "plain", testInstanceUUID),
		withKeep(object("Secret", "marked", testInstanceUUID), "true"),
		withKeep(object("Secret", "misspelled", testInstanceUUID), "ture"),
		withKeep(object("Secret", "false", testInstanceUUID), "false"),
		object("Secret", "earlier", "uuid-before"),
		withKeep(object("Secret", "earlier-marked", "uuid-before"), "true"),
		withKeep(object("Secret", "theirs", "uuid-other"), "true"),
		withKeep(owned("v1", "Secret", "foreign", "default", "", ""), "true"),
		object(claimKind, "claim", testInstanceUUID),
		withKeep(object(claimKind, "marked-claim", testInstanceUUID), "true"),
		withKeep(released, "true"),
		withKeep(namespace, "true"),
	}

	for _, deleteData := range []bool{false, true} {
		split := JudgeDelete(live, testInstanceUUID, "uuid-before", deleteData)

		going := []string{"plain", "false", "earlier"}
		staying := []string{"theirs", "foreign", "claim", "released", "namespace"}
		if deleteData {
			going = append(going, "claim")
			staying = []string{"theirs", "foreign", "released", "namespace"}
		}
		assert.ElementsMatch(t, going, objectNames(split.Going), "deleteData=%v", deleteData)
		assert.ElementsMatch(t, []string{"marked", "misspelled", "earlier-marked", "marked-claim"}, objectNames(split.Marked), "deleteData=%v", deleteData)
		assert.ElementsMatch(t, staying, objectNames(split.Staying), "deleteData=%v", deleteData)

		result, _ := deleteIn(t, DeleteOptions{DryRun: true, DeleteData: deleteData, PreviousInstanceUUID: "uuid-before"}, live, live)
		assert.Len(t, split.Going, result.Deleted, "as many go as the delete says")
		assert.ElementsMatch(t, resourceNames(result.Marked), objectNames(split.Marked))
	}
}

func TestJudgeDelete_Nothing(t *testing.T) {
	assert.Equal(t, DeleteSplit{}, JudgeDelete(nil, testInstanceUUID, "", true))
}

// database is a Cluster of CloudNativePG as the API server stores it.
func database(namespace, name string) *unstructured.Unstructured {
	return withUID(makeUnstructured("postgresql.cnpg.io/v1", "Cluster", name, namespace), "uid-"+name)
}

func ownerRef(obj *unstructured.Unstructured) metav1.OwnerReference {
	return metav1.OwnerReference{APIVersion: obj.GetAPIVersion(), Kind: obj.GetKind(), Name: obj.GetName(), UID: obj.GetUID()}
}

// claimOf is a claim that belongs to owners.
func claimOf(namespace, name string, owners ...metav1.OwnerReference) *unstructured.Unstructured {
	claim := makeUnstructured("v1", "PersistentVolumeClaim", name, namespace)
	claim.SetOwnerReferences(owners)
	return claim
}

// claimClient is a cluster that holds claims, in which the claims of the
// namespaces denied may not be listed.
func claimClient(claims []*unstructured.Unstructured, denied ...string) (*Client, *dynamicfake.FakeDynamicClient) {
	objs := make([]runtime.Object, 0, len(claims))
	for _, c := range claims {
		objs = append(objs, c.DeepCopy())
	}
	gvr := schema.GroupVersionResource{Version: "v1", Resource: "persistentvolumeclaims"}
	dyn := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
		map[schema.GroupVersionResource]string{gvr: "PersistentVolumeClaimList"}, objs...)
	for _, namespace := range denied {
		dyn.PrependReactor("list", "persistentvolumeclaims", func(a k8stesting.Action) (bool, runtime.Object, error) {
			if a.GetNamespace() != namespace {
				return false, nil, nil
			}
			return true, nil, apierrors.NewForbidden(gvr.GroupResource(), "", assert.AnError)
		})
	}
	return &Client{Resources: kubetest.Resources(), Dynamic: dyn}, dyn
}

// listedNamespaces is the namespace of each list request, in order.
func listedNamespaces(dyn *dynamicfake.FakeDynamicClient) []string {
	var namespaces []string
	for _, a := range dyn.Actions() {
		if a.GetVerb() == "list" {
			namespaces = append(namespaces, a.GetNamespace())
		}
	}
	return namespaces
}

// claimLines is what OwnedClaims found, as "<namespace>/<name> < <going
// owners> + <owners outside>".
func claimLines(claims []OwnedClaim) []string {
	lines := make([]string, 0, len(claims))
	for _, c := range claims {
		line := c.Namespace + "/" + c.Name + " <"
		for _, o := range c.Owners {
			line += " " + o.GetKind() + "/" + o.GetName()
		}
		for _, o := range c.AlsoOwnedBy {
			line += " + " + o
		}
		lines = append(lines, line)
	}
	return lines
}

// Which claims go, by their owners.
func TestOwnedClaims_ByTheOwners(t *testing.T) {
	db, other, stays := database("club", "db"), database("club", "other"), database("club", "stays")
	unread := makeUnstructured("postgresql.cnpg.io/v1", "Cluster", "unread", "club")
	renamed := func(ref metav1.OwnerReference, change func(*metav1.OwnerReference)) metav1.OwnerReference {
		change(&ref)
		return ref
	}
	backup := metav1.OwnerReference{APIVersion: "postgresql.cnpg.io/v1", Kind: "Backup", Name: "nightly", UID: "uid-nightly"}
	deleting := claimOf("club", "data", ownerRef(db))
	now := metav1.Now()
	deleting.SetDeletionTimestamp(&now)
	deleting.SetFinalizers([]string{"kubernetes.io/pvc-protection"})

	tests := []struct {
		name           string
		claim          *unstructured.Unstructured
		going, staying []*unstructured.Unstructured
		want           []string
	}{
		{"its owner goes", claimOf("club", "data", ownerRef(db)), []*unstructured.Unstructured{db}, nil, []string{"club/data < Cluster/db"}},
		{"its owner stays", claimOf("club", "data", ownerRef(stays)), []*unstructured.Unstructured{db}, []*unstructured.Unstructured{stays}, nil},
		{"no owner", claimOf("club", "data"), []*unstructured.Unstructured{db}, nil, nil},
		{"an owner outside only", claimOf("club", "data", backup), []*unstructured.Unstructured{db}, nil, nil},
		{"two owners, both go", claimOf("club", "data", ownerRef(db), ownerRef(other)), []*unstructured.Unstructured{db, other}, nil,
			[]string{"club/data < Cluster/db Cluster/other"}},
		{"two owners, one stays", claimOf("club", "data", ownerRef(db), ownerRef(stays)), []*unstructured.Unstructured{db}, []*unstructured.Unstructured{stays}, nil},
		{"also an owner outside", claimOf("club", "data", ownerRef(db), backup), []*unstructured.Unstructured{db}, nil,
			[]string{"club/data < Cluster/db + Backup/nightly"}},
		{"an owner outside and one that stays", claimOf("club", "data", ownerRef(db), backup, ownerRef(stays)),
			[]*unstructured.Unstructured{db}, []*unstructured.Unstructured{stays}, nil},
		{"an owner of the same name with another UID",
			claimOf("club", "data", renamed(ownerRef(db), func(r *metav1.OwnerReference) { r.UID = "uid-new" })), []*unstructured.Unstructured{db}, nil, nil},
		{"the claim stays for itself", claimOf("club", "data", ownerRef(db)), []*unstructured.Unstructured{db},
			[]*unstructured.Unstructured{claimOf("club", "data", ownerRef(db))}, []string{"club/data < Cluster/db"}},
		{"the claim goes for itself", claimOf("club", "data", ownerRef(db)),
			[]*unstructured.Unstructured{db, claimOf("club", "data", ownerRef(db))}, nil, nil},
		{"the claim is being deleted", deleting, []*unstructured.Unstructured{db}, nil, nil},
		{"an owner without a UID", claimOf("club", "data", renamed(ownerRef(unread), func(r *metav1.OwnerReference) { r.UID = "uid-any" })),
			[]*unstructured.Unstructured{unread}, nil, []string{"club/data < Cluster/unread"}},
		{"an owner without a UID, in another API version",
			claimOf("club", "data", renamed(ownerRef(unread), func(r *metav1.OwnerReference) { r.APIVersion, r.UID = "postgresql.cnpg.io/v2", "uid-any" })),
			[]*unstructured.Unstructured{unread}, nil, []string{"club/data < Cluster/unread"}},
		{"an owner without a UID, in another API group",
			claimOf("club", "data", renamed(ownerRef(unread), func(r *metav1.OwnerReference) { r.APIVersion, r.UID = "cluster.x-k8s.io/v1", "uid-any" })),
			[]*unstructured.Unstructured{unread}, nil, nil},
		{"an owner without a UID stays",
			claimOf("club", "data", ownerRef(db), renamed(ownerRef(unread), func(r *metav1.OwnerReference) { r.UID = "uid-any" })),
			[]*unstructured.Unstructured{db}, []*unstructured.Unstructured{unread}, nil},
		{"an owner without a UID, in another namespace",
			claimOf("games", "data", renamed(ownerRef(unread), func(r *metav1.OwnerReference) { r.UID = "uid-any" })),
			[]*unstructured.Unstructured{unread, database("games", "chess")}, nil, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			client, dyn := claimClient([]*unstructured.Unstructured{tc.claim})

			claims, unreadable := OwnedClaims(context.Background(), client, "club", tc.going, tc.staying)

			assert.ElementsMatch(t, tc.want, claimLines(claims))
			assert.Empty(t, unreadable)
			for _, a := range dyn.Actions() {
				assert.Equal(t, "list", a.GetVerb(), "it only lists")
			}
		})
	}
}

// Each namespace that holds an object that goes is listed once, and the claims
// come sorted. An object without a namespace asks for the namespace of the
// instance.
func TestOwnedClaims_EachNamespaceOnce(t *testing.T) {
	db, second, chess := database("club", "db"), database("club", "second"), database("games", "chess")
	role := withUID(makeUnstructured("rbac.authorization.k8s.io/v1", "ClusterRole", "reader", ""), "uid-reader")
	client, dyn := claimClient([]*unstructured.Unstructured{
		claimOf("games", "a", ownerRef(chess)), claimOf("club", "b", ownerRef(second)), claimOf("club", "a", ownerRef(db)),
		claimOf("home", "r", ownerRef(role)), claimOf("elsewhere", "r", ownerRef(role)),
	})

	claims, unreadable := OwnedClaims(context.Background(), client, "home",
		[]*unstructured.Unstructured{chess, second, role, db}, []*unstructured.Unstructured{database("kept", "kept")})

	assert.Equal(t, []string{"club/a < Cluster/db", "club/b < Cluster/second", "games/a < Cluster/chess", "home/r < ClusterRole/reader"}, claimLines(claims))
	assert.Empty(t, unreadable)
	assert.ElementsMatch(t, []string{"club", "games", "home"}, listedNamespaces(dyn))
}

// Nothing goes: nothing is asked.
func TestOwnedClaims_NothingGoes(t *testing.T) {
	stays := database("club", "stays")
	client, dyn := claimClient([]*unstructured.Unstructured{claimOf("club", "data", ownerRef(stays))})

	claims, unreadable := OwnedClaims(context.Background(), client, "club", nil, []*unstructured.Unstructured{stays})

	assert.Empty(t, claims)
	assert.Empty(t, unreadable)
	assert.Empty(t, dyn.Actions())
}

// A namespace that may not be listed is returned with its error, and the claims
// of the others are still found.
func TestOwnedClaims_NamespacesThatCannotBeListed(t *testing.T) {
	db, chess, book := database("club", "db"), database("games", "chess"), database("books", "book")
	client, _ := claimClient([]*unstructured.Unstructured{
		claimOf("club", "data", ownerRef(db)), claimOf("games", "data", ownerRef(chess)), claimOf("books", "data", ownerRef(book)),
	}, "games", "club")

	claims, unreadable := OwnedClaims(context.Background(), client, "club", []*unstructured.Unstructured{chess, db, book}, nil)

	assert.Equal(t, []string{"books/data < Cluster/book"}, claimLines(claims))
	require.Len(t, unreadable, 2)
	assert.Equal(t, "club", unreadable[0].Namespace)
	assert.Equal(t, "games", unreadable[1].Namespace)
	for _, u := range unreadable {
		assert.True(t, apierrors.IsForbidden(u.Err), "the error of the list is kept: %v", u.Err)
	}
}
