package instance

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	k8stesting "k8s.io/client-go/testing"

	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"
	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	"github.com/open-platform-model/cli/internal/controller"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes/kubetest"
	"github.com/open-platform-model/cli/internal/output"
)

const (
	claimKind   = "PersistentVolumeClaim"
	clusterKind = "postgresql.cnpg.io/v1"
	markCommand = "kubectl annotate clusters.postgresql.cnpg.io guestbook-db -n club opmodel.dev/keep=true"
)

// clubCluster is a tracked database Cluster, with the UID "uid-<name>".
func clubCluster(name, keep string) *unstructured.Unstructured {
	obj := clubObject(clusterKind, "Cluster", "club", name, keep)
	obj.SetUID(types.UID("uid-" + name))
	return obj
}

// belongsTo makes owners the owners of claim.
func belongsTo(claim *unstructured.Unstructured, owners ...*unstructured.Unstructured) *unstructured.Unstructured {
	refs := make([]metav1.OwnerReference, 0, len(owners))
	for _, o := range owners {
		refs = append(refs, metav1.OwnerReference{APIVersion: o.GetAPIVersion(), Kind: o.GetKind(), Name: o.GetName(), UID: o.GetUID()})
	}
	claim.SetOwnerReferences(refs)
	return claim
}

// operatorClaim is a claim that an operator made: it carries no label of OPM,
// and no record lists it.
func operatorClaim(name string, owners ...*unstructured.Unstructured) *unstructured.Unstructured {
	claim := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "v1", "kind": claimKind, "metadata": map[string]any{"name": name, "namespace": "club"},
	}}
	return belongsTo(claim, owners...)
}

// add puts objects into the cluster that the record does not list.
func (c *club) add(t *testing.T, objects ...*unstructured.Unstructured) *club {
	t.Helper()
	for _, o := range objects {
		require.NoError(t, c.fake.Tracker().Add(o.DeepCopy()))
	}
	return c
}

// deny makes every request with verb on resource fail as forbidden.
func (c *club) deny(verb, resource string) *club {
	c.fake.PrependReactor(verb, resource, func(a k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewForbidden(a.GetResource().GroupResource(), "", assert.AnError)
	})
	return c
}

// requests counts the requests with verb on resource.
func (c *club) requests(verb, resource string) int {
	n := 0
	for _, a := range c.fake.Actions() {
		if a.GetVerb() == verb && a.GetResource().Resource == resource {
			n++
		}
	}
	return n
}

// managedByController hands the instance to a running controller with
// spec.prune and spec.dataPolicy as given. version is what its Platform
// reports; empty is a Platform that may not be read.
func (c *club) managedByController(t *testing.T, version string, prune bool, dataPolicy string) *club {
	t.Helper()
	got, err := c.fake.Tracker().Get(inventory.ModuleInstanceGVR, "club", "guestbook")
	require.NoError(t, err)
	mi := got.(*unstructured.Unstructured)
	mi.SetFinalizers([]string{inventory.CleanupFinalizer})
	require.NoError(t, unstructured.SetNestedField(mi.Object, inventory.OwnerController, "spec", "owner"))
	require.NoError(t, unstructured.SetNestedField(mi.Object, prune, "spec", "prune"))
	if dataPolicy != "" {
		require.NoError(t, unstructured.SetNestedField(mi.Object, dataPolicy, "spec", "dataPolicy"))
	}
	require.NoError(t, c.fake.Tracker().Update(inventory.ModuleInstanceGVR, mi, "club"))
	for _, o := range readyController(moduleInstanceCRD(true)) {
		require.NoError(t, c.fake.Tracker().Add(o))
	}
	c.add(t, &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": inventory.PlatformGVR.GroupVersion().String(), "kind": inventory.KindPlatform,
		"metadata": map[string]any{"name": inventory.PlatformSingletonName},
		"status":   map[string]any{"controllerVersion": version},
	}})
	if version == "" {
		c.deny("get", "platforms")
	}
	return c
}

// question is what a delete prints up to its question, which it answers no.
func (c *club) question(t *testing.T, flags deleteFlags) string {
	t.Helper()
	out, err := c.delete(t, flags, "n\n")
	require.NoError(t, err, out)
	assert.Empty(t, c.deleted(), "the answer no deletes nothing")
	before, _, found := strings.Cut(out, "[y/N]")
	require.True(t, found, "the question is asked:\n%s", out)
	return before
}

// assertNothingGoesAlong holds that out speaks of no claim that goes along.
func assertNothingGoesAlong(t *testing.T, out string) {
	t.Helper()
	assert.NotContains(t, out, "disk claim")
	assert.NotContains(t, out, "kubectl annotate")
}

func TestInstanceDelete_TheQuestionNamesTheClaimOfADatabase(t *testing.T) {
	db := clubCluster("guestbook-db", "")
	c := newClub(t, clubObject("apps/v1", "Deployment", "club", "guestbook-web", ""), db).
		add(t, operatorClaim("guestbook-db-1", db), operatorClaim("of-somebody"))

	q := c.question(t, deleteFlags{})

	assert.Contains(t, q, "This disk claim goes too. It belongs to an object that is deleted:")
	assert.Contains(t, q, "club/guestbook-db-1, belongs to Cluster/club/guestbook-db\n")
	assert.Contains(t, q, "To keep that object and what belongs to it, answer n, mark it, and run the delete again:")
	assert.Contains(t, q, markCommand)
	assert.NotContains(t, q, "also belongs to")
	assert.NotContains(t, q, "of-somebody")
	assert.NotContains(t, q, "Marked to stay")
	assert.Less(t, strings.Index(q, markCommand), strings.Index(q, "Delete the resources for"), "the question comes last")
	assert.Contains(t, q, "the PersistentVolumeClaims it tracks are kept")
	assert.Equal(t, 1, c.requests("list", "persistentvolumeclaims"))
	assert.Zero(t, c.requests("get", "platforms"), "an instance of the CLI asks for no controller")
}

// The claim of a marked owner stays with it, and only the mark is named.
func TestInstanceDelete_TheQuestionNamesAMarkedObject(t *testing.T) {
	db := clubCluster("guestbook-db", "true")
	c := newClub(t, clubObject("v1", "Secret", "club", "web", ""), db).add(t, operatorClaim("guestbook-db-1", db))

	q := c.question(t, deleteFlags{})

	_, list, found := strings.Cut(q, "Marked to stay:")
	require.True(t, found, q)
	assert.Contains(t, list, "Cluster/club/guestbook-db\n")
	assert.NotContains(t, q, "guestbook-db-1")
	assert.NotContains(t, q, "Secret/club/web")
	assertNothingGoesAlong(t, q)
}

func TestInstanceDelete_TheQuestionWithoutMarksAndClaims(t *testing.T) {
	c := newClub(t, clubObject("v1", "Secret", "club", "web", ""), clubObject("v1", "Secret", "club", "login", "false"))

	q := c.question(t, deleteFlags{})

	assert.True(t, strings.HasPrefix(strings.TrimSpace(q), "Delete the resources for"), "nothing stands before the question:\n%s", q)
}

// A marked object of another instance stays because of its owner. Its mark is
// not this instance's, and neither is its claim.
func TestInstanceDelete_TheQuestionDoesNotNameTheMarkOfAnotherInstance(t *testing.T) {
	theirs := clubCluster("theirs", "true")
	theirs.SetLabels(map[string]string{opmlabels.ManagedBy: opmlabels.ManagedByCLI, opmlabels.ModuleInstanceUUID: "uuid-other"})
	c := newClub(t, clubObject("v1", "Secret", "club", "web", ""), clubObject("v1", "Secret", "club", "login", "true"), theirs).
		add(t, operatorClaim("theirs-1", theirs))

	q := c.question(t, deleteFlags{})

	assert.Contains(t, q, "Marked to stay:")
	assert.Contains(t, q, "Secret/club/login")
	assert.NotContains(t, q, "theirs")
}

// A tracked claim goes along with its owner, marked or not: Kubernetes does
// not know the mark. It is named once, and --delete-data does not name it a
// second time.
func TestInstanceDelete_ATrackedClaimGoesWithItsOwner(t *testing.T) {
	const line = "club/photos, belongs to Cluster/club/guestbook-db"
	for name, tc := range map[string]struct {
		keep       string
		deleteData bool
		goesAlong  bool
	}{
		"unmarked":                {"", false, true},
		"marked":                  {"true", false, true},
		"marked, --delete-data":   {"true", true, true},
		"unmarked, --delete-data": {"", true, false},
	} {
		t.Run(name, func(t *testing.T) {
			db := clubCluster("guestbook-db", "")
			c := newClub(t, db, belongsTo(clubObject("v1", claimKind, "club", "photos", tc.keep), db))

			q := c.question(t, deleteFlags{DeleteData: tc.deleteData})

			assert.Equal(t, tc.goesAlong, strings.Contains(q, line), q)
			assert.Equal(t, !tc.goesAlong, strings.Contains(q, "will be deleted:"), q)
			assert.Equal(t, 1, strings.Count(q, "club/photos"), q)
			assert.NotContains(t, q, "Marked to stay")
		})
	}
}

func TestInstanceDelete_AnOwnerWithAnotherUID(t *testing.T) {
	before := clubCluster("guestbook-db", "")
	before.SetUID("uid-before")
	c := newClub(t, clubCluster("guestbook-db", "")).add(t, operatorClaim("guestbook-db-1", before))

	assertNothingGoesAlong(t, c.question(t, deleteFlags{}))
}

// Every tracked object stays: there is nothing to look for.
func TestInstanceDelete_NothingGoesSoNoClaimIsListed(t *testing.T) {
	c := newClub(t, clubCluster("guestbook-db", "true"), clubObject("v1", claimKind, "club", "photos", ""),
		clubObject("v1", "Namespace", "", "club", ""))

	q := c.question(t, deleteFlags{})

	assert.Contains(t, q, "Cluster/club/guestbook-db")
	assert.Zero(t, c.requests("list", "persistentvolumeclaims"))
}

func TestInstanceDelete_AClaimWithTwoOwners(t *testing.T) {
	t.Run("one stays", func(t *testing.T) {
		goes, stays := clubCluster("guestbook-db", ""), clubCluster("archive", "true")
		c := newClub(t, goes, stays).add(t, operatorClaim("shared", goes, stays))

		q := c.question(t, deleteFlags{})

		assert.Contains(t, q, "Cluster/club/archive")
		assert.NotContains(t, q, "club/shared")
		assertNothingGoesAlong(t, q)
	})
	t.Run("both go", func(t *testing.T) {
		first, second := clubCluster("guestbook-db", ""), clubCluster("archive", "")
		c := newClub(t, first, second).add(t, operatorClaim("shared", first, second))

		q := c.question(t, deleteFlags{})

		assert.Equal(t, 1, strings.Count(q, "club/shared"), "the claim is named once:\n%s", q)
		assert.Contains(t, q, "This disk claim goes too.")
		assert.NotEmpty(t, lineWith(q, "club/shared", "Cluster/club/guestbook-db", "Cluster/club/archive"), q)
		assert.Contains(t, q, "To keep such an object and what belongs to it, answer n, mark it, and run the delete again:")
		assert.Contains(t, q, markCommand)
		assert.Contains(t, q, "kubectl annotate clusters.postgresql.cnpg.io archive -n club opmodel.dev/keep=true")
	})
	t.Run("one is outside", func(t *testing.T) {
		db := clubCluster("guestbook-db", "")
		backup := clubObject(clusterKind, "Backup", "club", "nightly", "")
		backup.SetUID("uid-nightly")
		c := newClub(t, db).add(t, operatorClaim("guestbook-db-1", db, backup))

		q := c.question(t, deleteFlags{})

		line := lineWith(q, "club/guestbook-db-1")
		assert.Contains(t, line, "belongs to Cluster/club/guestbook-db; also belongs to Backup/nightly, and stays as long as that is there")
	})
}

func TestInstanceDelete_TwoClaimsOfOneOwner(t *testing.T) {
	db := clubCluster("guestbook-db", "")
	c := newClub(t, db).add(t, operatorClaim("guestbook-db-1", db), operatorClaim("guestbook-db-2", db))

	q := c.question(t, deleteFlags{})

	assert.Contains(t, q, "These disk claims go too. They belong to objects that are deleted:")
	assert.Contains(t, q, "club/guestbook-db-1, belongs to")
	assert.Contains(t, q, "club/guestbook-db-2, belongs to")
	assert.Contains(t, q, "To keep that object and what belongs to it,")
	assert.Equal(t, 1, strings.Count(q, "kubectl annotate"), q)
}

// The command names the kind as the cluster serves it, and gives no namespace
// for an object that has none.
func TestInstanceDelete_TheCommandThatMarksEachOwner(t *testing.T) {
	search := clubObject("elasticsearch.k8s.elastic.co/v1", "Elasticsearch", "club", "search", "")
	search.SetUID("uid-search")
	pool := clubObject("storage.example.com/v1", "Pool", "", "disks", "")
	pool.SetUID("uid-disks")
	c := newClub(t, search, pool).add(t, operatorClaim("index", search), operatorClaim("block", pool))

	q := c.question(t, deleteFlags{})

	assert.Contains(t, q, "kubectl annotate elasticsearches.elasticsearch.k8s.elastic.co search -n club opmodel.dev/keep=true")
	assert.Contains(t, q, "kubectl annotate pools.storage.example.com disks opmodel.dev/keep=true")
	assert.Contains(t, lineWith(q, "club/block"), "belongs to Pool/disks")
}

// Without the right to list the claims the question says so and is asked, and
// the delete goes on after a yes.
func TestInstanceDelete_ClaimsThatCannotBeListed(t *testing.T) {
	cluster := func() *club {
		db := clubCluster("guestbook-db", "")
		return newClub(t, db, clubObject("v1", "Secret", "club", "login", "true")).
			add(t, operatorClaim("guestbook-db-1", db)).deny("list", "persistentvolumeclaims")
	}

	q := cluster().question(t, deleteFlags{})
	assert.NotEmpty(t, lineWith(q, "opm cannot tell which disk claims in namespace club go too: ", "forbidden"), q)
	assert.Contains(t, q, "Secret/club/login", "what is known is still said")
	assert.NotContains(t, q, "guestbook-db-1")

	c := cluster()
	out, err := c.delete(t, deleteFlags{}, "y\n")
	require.NoError(t, err, out)
	assert.Equal(t, []string{"clusters/guestbook-db", "moduleinstances/guestbook"}, c.deleted())

	c = cluster()
	out, err = c.delete(t, deleteFlags{SkipConfirm: true}, "")
	require.NoError(t, err, out)
	assert.NotEmpty(t, lineWith(out, "WARN", "opm cannot tell which disk claims in namespace club go too"), out)
	assert.Equal(t, []string{"clusters/guestbook-db", "moduleinstances/guestbook"}, c.deleted())
}

// One namespace that cannot be listed does not hide the claims of another.
func TestInstanceDelete_ClaimsOfOneNamespaceCannotBeListed(t *testing.T) {
	db := clubCluster("guestbook-db", "")
	c := newClub(t, db, clubObject("v1", "Secret", "games", "web", "")).add(t, operatorClaim("guestbook-db-1", db))
	c.fake.PrependReactor("list", "persistentvolumeclaims", func(a k8stesting.Action) (bool, runtime.Object, error) {
		if a.GetNamespace() != "games" {
			return false, nil, nil
		}
		return true, nil, apierrors.NewForbidden(claimGVR.GroupResource(), "", assert.AnError)
	})

	q := c.question(t, deleteFlags{})

	assert.Contains(t, q, "club/guestbook-db-1, belongs to Cluster/club/guestbook-db")
	assert.Contains(t, q, "opm cannot tell which disk claims in namespace games go too")
	assert.NotContains(t, q, "in namespace club go too")
}

// The lines of the question are warnings when nobody is asked, and tell
// nobody to answer. They change nothing about what is deleted.
func TestInstanceDelete_WithoutAQuestionTheLinesAreWarnings(t *testing.T) {
	for name, tc := range map[string]struct {
		flags   deleteFlags
		deleted []string
	}{
		"--yes":     {deleteFlags{SkipConfirm: true}, []string{"clusters/guestbook-db", "moduleinstances/guestbook"}},
		"--dry-run": {deleteFlags{DryRun: true}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			db := clubCluster("guestbook-db", "")
			c := newClub(t, db, clubObject("v1", "Secret", "club", "login", "true")).add(t, operatorClaim("guestbook-db-1", db))

			out, err := c.delete(t, tc.flags, "")

			require.NoError(t, err, out)
			for _, text := range []string{
				"Marked to stay:", "Secret/club/login",
				"This disk claim goes too. It belongs to an object that is deleted:",
				"club/guestbook-db-1, belongs to Cluster/club/guestbook-db",
				"To keep that object and what belongs to it, mark it before the delete:", markCommand,
			} {
				assert.NotEmpty(t, lineWith(out, "WARN", text), "a warning says %q:\n%s", text, out)
			}
			assert.NotContains(t, out, "answer n")
			assert.NotContains(t, out, "[y/N]")
			assert.Equal(t, tc.deleted, c.deleted())
		})
	}
}

func TestInstanceDelete_NoWarningWithoutACause(t *testing.T) {
	for _, flags := range []deleteFlags{{SkipConfirm: true}, {DryRun: true}} {
		out, err := newClub(t, clubObject("v1", "Secret", "club", "web", "")).delete(t, flags, "")
		require.NoError(t, err, out)
		assert.NotContains(t, out, "WARN")
	}
}

// opm does not delete an object of its own instance that it could not read:
// its claim does not go, and a claim that it shares with another object stays.
func TestInstanceDelete_AnUnreadableObjectStays(t *testing.T) {
	db := clubCluster("guestbook-db", "")
	web := clubObject("apps/v1", "Deployment", "club", "web", "")
	web.SetUID("uid-web")
	c := newClub(t, web, db).
		add(t, operatorClaim("guestbook-db-1", db), operatorClaim("shared", web, db), operatorClaim("cache", web)).
		deny("get", "clusters")

	q := c.question(t, deleteFlags{})

	assert.Contains(t, q, "club/cache, belongs to Deployment/club/web")
	assert.NotContains(t, q, "guestbook-db-1")
	assert.NotContains(t, q, "club/shared")
}

// The controller deletes what opm could not read, so its claims are found by
// the kind and the name of the owner.
func TestInstanceDelete_TheControllerDeletesAnUnreadableObject(t *testing.T) {
	db := clubCluster("guestbook-db", "")
	c := newClub(t, db).add(t, operatorClaim("guestbook-db-1", db), operatorClaim("other-1", clubCluster("other", ""))).
		managedByController(t, "1.7.0", true, "").deny("get", "clusters")

	q := c.question(t, deleteFlags{})

	assert.Contains(t, q, "club/guestbook-db-1, belongs to Cluster/club/guestbook-db")
	assert.NotContains(t, q, "other-1")
}

// A controller that knows the mark: the question of its instance is the one of
// an instance of the CLI, and speaks of no version.
func TestInstanceDelete_AControllerThatKnowsTheMark(t *testing.T) {
	db := clubCluster("guestbook-db", "")
	c := newClub(t, db, clubObject("v1", "Secret", "club", "login", "true")).add(t, operatorClaim("guestbook-db-1", db)).
		managedByController(t, "1.7.0", true, "")

	q := c.question(t, deleteFlags{})

	assert.Contains(t, q, "Marked to stay:")
	assert.Contains(t, q, "Secret/club/login")
	assert.Contains(t, q, "club/guestbook-db-1, belongs to Cluster/club/guestbook-db")
	assert.Contains(t, q, markCommand)
	assert.NotContains(t, q, "1.7.0")
	assert.Less(t, strings.Index(q, markCommand), strings.Index(q, "Delete the ModuleInstance for"))
}

// An older controller deletes marked objects, and their claims go with them.
// The mark is not advised.
func TestInstanceDelete_AnOlderControllerDeletesMarkedObjects(t *testing.T) {
	const (
		says   = "The controller in this cluster (1.6.0) does not know the mark opmodel.dev/keep and deletes marked objects too."
		asked  = "To keep one, answer n and upgrade the controller first, or set spec.prune to false."
		warned = "To keep one, upgrade the controller first, or set spec.prune to false."
	)
	cluster := func() *club {
		db := clubCluster("guestbook-db", "true")
		return newClub(t, db).add(t, operatorClaim("guestbook-db-1", db)).managedByController(t, "1.6.0", true, "")
	}

	q := cluster().question(t, deleteFlags{})
	assert.Contains(t, q, says)
	assert.Contains(t, q, asked)
	assert.Contains(t, q, "club/guestbook-db-1, belongs to Cluster/club/guestbook-db")
	assert.NotContains(t, q, "Marked to stay")
	assert.NotContains(t, q, "kubectl annotate")

	for _, flags := range []deleteFlags{{SkipConfirm: true, Timeout: 5 * time.Second}, {DryRun: true}} {
		out, err := cluster().delete(t, flags, "")
		require.NoError(t, err, out)
		assert.NotEmpty(t, lineWith(out, "WARN", says), out)
		assert.NotEmpty(t, lineWith(out, "WARN", warned), out)
		assert.NotContains(t, out, "answer n")
		assert.NotContains(t, out, "kubectl annotate")
	}
}

// The question warns of an older controller before anybody has marked
// anything: that is when the mark may be the plan.
func TestInstanceDelete_AnOlderControllerAndNoMark(t *testing.T) {
	q := newClub(t, clubObject("v1", "Secret", "club", "web", "")).managedByController(t, "1.6.0", true, "").question(t, deleteFlags{})

	assert.Contains(t, q, "The controller in this cluster (1.6.0) does not know the mark opmodel.dev/keep")
}

// Without spec.prune nothing is deleted, so nothing is said or asked.
func TestInstanceDelete_AControllerWithoutPrune(t *testing.T) {
	db := clubCluster("guestbook-db", "")
	c := newClub(t, db, clubObject("v1", "Secret", "club", "login", "true")).add(t, operatorClaim("guestbook-db-1", db)).
		managedByController(t, "1.6.0", false, "Delete")

	q := c.question(t, deleteFlags{})

	assert.NotContains(t, q, "1.6.0")
	assert.NotContains(t, q, "Marked to stay")
	assert.NotContains(t, q, "login")
	assertNothingGoesAlong(t, q)
	assert.Zero(t, c.requests("list", "persistentvolumeclaims"))
	assert.Zero(t, c.requests("get", "platforms"))
}

// With a version that opm cannot read, a marked object is named with the
// version from which a controller keeps it.
func TestInstanceDelete_AControllerOfUnknownVersion(t *testing.T) {
	for name, version := range map[string]string{"the Platform may not be read": "", "no version": "latest"} {
		t.Run(name, func(t *testing.T) {
			q := newClub(t, clubCluster("guestbook-db", "true")).managedByController(t, version, true, "").question(t, deleteFlags{})

			_, list, found := strings.Cut(q, "Marked to stay (a controller older than 1.7.0 deletes them, and their disk claims with them):")
			require.True(t, found, q)
			assert.Contains(t, list, "Cluster/club/guestbook-db")
			assert.NotContains(t, q, "does not know the mark")

			q = newClub(t, clubObject("v1", "Secret", "club", "web", "")).managedByController(t, version, true, "").question(t, deleteFlags{})

			assert.NotContains(t, q, "1.7.0")
			assert.NotContains(t, q, "does not know the mark")
		})
	}
}

// With spec.dataPolicy Delete the mark is all that keeps a tracked claim, and
// an older controller deletes it.
func TestInstanceDelete_AMarkedClaimUnderTheDataPolicyDelete(t *testing.T) {
	cluster := func(version string) *club {
		return newClub(t, clubObject("v1", claimKind, "club", "photos", "true"), clubObject("v1", claimKind, "club", "cache", "")).
			managedByController(t, version, true, "Delete")
	}

	_, list, found := strings.Cut(cluster("1.7.0").question(t, deleteFlags{}), "Marked to stay:")
	require.True(t, found)
	assert.Contains(t, list, claimKind+"/club/photos")
	assert.NotContains(t, list, "club/cache")

	q := cluster("1.6.0").question(t, deleteFlags{})
	assert.NotContains(t, q, "Marked to stay")
	assert.Contains(t, q, "does not know the mark opmodel.dev/keep")
	_, list, found = strings.Cut(q, "Marked, but this controller deletes them:\n")
	require.True(t, found, q)
	assert.True(t, strings.HasPrefix(list, "  "+claimKind+"/club/photos\n"), list)
}

// After the cleanup of the controller a marked object that is still there is
// kept. One that is being deleted, one without a mark and one of another
// instance are worded as before.
func TestInstanceDelete_TheControllerKeptAMarkedObject(t *testing.T) {
	ending := clubObject("v1", "Secret", "club", "ending", "true")
	now := metav1.Now()
	ending.SetDeletionTimestamp(&now)
	ending.SetFinalizers([]string{"example.com/hold"})
	theirs := clubObject("v1", "Secret", "club", "theirs", "true")
	theirs.SetLabels(map[string]string{opmlabels.ManagedBy: opmlabels.ManagedByController, opmlabels.ModuleInstanceUUID: "uuid-other"})
	c := newClub(t, clubCluster("guestbook-db", "true"), clubObject("v1", "Secret", "club", "web", ""), ending, theirs).
		managedByController(t, "1.7.0", true, "")

	out, err := c.delete(t, deleteFlags{SkipConfirm: true, Timeout: 5 * time.Second}, "")

	require.NoError(t, err, out)
	assert.Equal(t, []string{"moduleinstances/guestbook"}, c.deleted(), "opm deletes the record alone")
	line := lineWith(out, "Cluster/club/guestbook-db", "= kept")
	require.NotEmpty(t, line, out)
	assert.Contains(t, line, "INFO")
	assert.Contains(t, closing(t, out), "kubectl delete clusters.postgresql.cnpg.io guestbook-db -n club")
	assert.NotEmpty(t, lineWith(out, "Secret/club/web", output.StatusLeftBehind), out)
	assert.NotEmpty(t, lineWith(out, "Secret/club/theirs", output.StatusLeftBehind), out)
	assert.NotEmpty(t, lineWith(out, "Secret/club/ending", output.StatusTerminating), out)
	assert.NotContains(t, out, "kubectl delete secrets")
}

// The question changes nothing about what a yes deletes, with and without
// --delete-data.
func TestInstanceDelete_TheSameObjectsAreDeleted(t *testing.T) {
	for _, deleteData := range []bool{false, true} {
		db := clubCluster("guestbook-db", "")
		c := newClub(t, db, clubCluster("archive", "true"), clubObject("v1", "Secret", "club", "web", ""),
			clubObject("v1", claimKind, "club", "cache", ""), clubObject("v1", claimKind, "club", "photos", "true")).
			add(t, operatorClaim("guestbook-db-1", db))

		out, err := c.delete(t, deleteFlags{DeleteData: deleteData}, "y\n")

		require.NoError(t, err, out)
		want := []string{"clusters/guestbook-db", "secrets/web", "moduleinstances/guestbook"}
		if deleteData {
			want = append(want, "persistentvolumeclaims/cache")
		}
		got := c.deleted()
		assert.ElementsMatch(t, want, got)
		assert.Equal(t, len(got)-1, slices.Index(got, "moduleinstances/guestbook"), "the record goes last")
	}
}

// An older controller deletes marked objects. The lines name them, but not a
// claim that this controller keeps for another reason.
func TestInstanceDelete_AnOlderControllerNamesTheMarkedObjectsItDeletes(t *testing.T) {
	cluster := func(keep string) *club {
		return newClub(t, clubObject("v1", "Secret", "club", "login", keep), clubObject("v1", "ConfigMap", "club", "page", ""),
			clubObject("v1", claimKind, "club", "photos", keep)).managedByController(t, "1.6.0", true, "")
	}

	_, list, found := strings.Cut(cluster("true").question(t, deleteFlags{}), "Marked, but this controller deletes them:\n")
	require.True(t, found)
	assert.True(t, strings.HasPrefix(list, "  Secret/club/login\n"), list)
	assert.NotContains(t, list, "page")
	assert.NotContains(t, list, claimKind+"/club/photos")
	assert.NotContains(t, list, "marked to stay")

	out, err := cluster("true").delete(t, deleteFlags{DryRun: true}, "")
	require.NoError(t, err, out)
	assert.NotEmpty(t, lineWith(out, "WARN", "Secret/club/login"), out)

	assert.NotContains(t, cluster("").question(t, deleteFlags{}), "Marked, but")
}

// What the controller does is said without the objects that their mark keeps,
// in the question and in the dry run.
func TestInstanceDelete_WhatTheControllerDeletesLeavesOutTheMarkedObjects(t *testing.T) {
	cluster := func(version, keep, dataPolicy string) *club {
		return newClub(t, clubObject("v1", claimKind, "club", "photos", keep), clubObject("v1", "Secret", "club", "login", keep),
			clubObject("v1", "ConfigMap", "club", "page", "")).managedByController(t, version, true, dataPolicy)
	}
	for version, but := range map[string]string{
		"1.7.0": " (but not the 2 marked to stay)",
		"":      " (a controller from 1.7.0 on keeps the 2 marked to stay)",
	} {
		assert.Contains(t, cluster(version, "true", "Delete").question(t, deleteFlags{}),
			"the controller deletes its tracked resources"+but+", PersistentVolumeClaims and the data on them included.")
		assert.Contains(t, cluster(version, "true", "").question(t, deleteFlags{}),
			"the controller deletes its tracked resources"+but+" and keeps PersistentVolumeClaims")

		out, err := cluster(version, "true", "Delete").delete(t, deleteFlags{DryRun: true}, "")
		require.NoError(t, err, out)
		assert.Contains(t, out, "would prune its 3 tracked resource(s)"+but+", PersistentVolumeClaims")
	}

	assert.NotContains(t, cluster("1.7.0", "", "Delete").question(t, deleteFlags{}), "marked to stay")
	assert.NotContains(t, cluster("1.6.0", "true", "Delete").question(t, deleteFlags{}), "marked to stay")
}

// Nobody is asked and nothing is marked, but a disk goes: the way to keep it
// is said, as in the question.
func TestInstanceDelete_AnOlderControllerAndADiskWithoutAQuestion(t *testing.T) {
	db := clubCluster("guestbook-db", "")
	c := newClub(t, db).add(t, operatorClaim("guestbook-db-1", db)).managedByController(t, "1.6.0", true, "")

	out, err := c.delete(t, deleteFlags{DryRun: true}, "")

	require.NoError(t, err, out)
	assert.NotEmpty(t, lineWith(out, "WARN", "club/guestbook-db-1, belongs to Cluster/club/guestbook-db"), out)
	assert.NotEmpty(t, lineWith(out, "WARN", "To keep one, upgrade the controller first, or set spec.prune to false."), out)
}

// The controller keeps claims by its data policy. A marked claim is still
// named as marked, and not under the advice to change the policy.
func TestInstanceDelete_TheControllerKeptAMarkedClaim(t *testing.T) {
	c := newClub(t, clubObject("v1", claimKind, "club", "photos", "true"), clubObject("v1", claimKind, "club", "cache", "")).
		managedByController(t, "1.7.0", true, "")

	out, err := c.delete(t, deleteFlags{SkipConfirm: true, Timeout: 5 * time.Second}, "")

	require.NoError(t, err, out)
	assert.NotEmpty(t, lineWith(out, claimKind+"/club/photos", "= kept"), out)
	assert.Contains(t, out, "Kept 1 marked object.")
	assert.Contains(t, out, "The instance tracked 1 PersistentVolumeClaim(s).")
	assert.Equal(t, 1, strings.Count(out, "kubectl delete pvc cache"), out)
	assert.NotContains(t, out, "kubectl delete pvc photos")

	out, err = newClub(t, clubObject("v1", claimKind, "club", "photos", "true")).managedByController(t, "1.7.0", true, "").
		delete(t, deleteFlags{SkipConfirm: true, Timeout: 5 * time.Second}, "")

	require.NoError(t, err, out)
	assert.Contains(t, out, "Kept 1 marked object.")
	assert.NotContains(t, out, "spec.dataPolicy to Delete")
}

// What the question names as going is not reported as kept afterwards.
func TestInstanceDelete_AClaimThatGoesWithItsOwnerIsNotReportedAsKept(t *testing.T) {
	for _, keep := range []string{"", "true"} {
		for _, dryRun := range []bool{false, true} {
			db := clubCluster("guestbook-db", "")
			c := newClub(t, db, belongsTo(clubObject("v1", claimKind, "club", "photos", keep), db))

			out, err := c.delete(t, deleteFlags{SkipConfirm: true, DryRun: dryRun}, "")

			require.NoError(t, err, out)
			word := "- deleted"
			if dryRun {
				word = "would delete"
			}
			assert.NotEmpty(t, lineWith(out, claimKind+"/club/photos", word, "belongs to Cluster/guestbook-db"), out)
			assert.NotContains(t, out, "= kept")
			assert.NotContains(t, out, "Kept 1")
			assert.NotContains(t, out, "would be kept")
		}
	}
}

// The result says what the delete did, also when the owner was marked while
// the question stood.
func TestInstanceDelete_AnOwnerMarkedDuringTheQuestionKeepsItsClaim(t *testing.T) {
	db := clubCluster("guestbook-db", "")
	c := newClub(t, db, belongsTo(clubObject("v1", claimKind, "club", "photos", ""), db))
	c.fake.PrependReactor("list", "persistentvolumeclaims", func(k8stesting.Action) (bool, runtime.Object, error) {
		return false, nil, c.fake.Tracker().Update(kubetest.GVR(db), clubCluster("guestbook-db", "true"), "club")
	})

	out, err := c.delete(t, deleteFlags{}, "y\n")

	require.NoError(t, err, out)
	assert.Equal(t, []string{"moduleinstances/guestbook"}, c.deleted())
	assert.NotEmpty(t, lineWith(out, "Cluster/club/guestbook-db", "= kept"), out)
	assert.NotEmpty(t, lineWith(out, claimKind+"/club/photos", "= kept"), out)
	assert.NotContains(t, out, "- deleted")
}

// A claim stays with an owner outside the instance, and after a failed delete
// nothing is said to be gone.
func TestInstanceDelete_AClaimThatCanStayIsReportedAsKept(t *testing.T) {
	db, web := clubCluster("guestbook-db", ""), clubObject("v1", "Secret", "club", "web", "")
	backup := clubObject(clusterKind, "Backup", "club", "nightly", "")
	backup.SetUID("uid-nightly")

	out, err := newClub(t, db, belongsTo(clubObject("v1", claimKind, "club", "photos", ""), db, backup)).
		delete(t, deleteFlags{SkipConfirm: true}, "")
	require.NoError(t, err, out)
	assert.NotEmpty(t, lineWith(out, claimKind+"/club/photos", "= kept"), out)

	out, err = newClub(t, db, web, belongsTo(clubObject("v1", claimKind, "club", "photos", ""), db)).deny("delete", "secrets").
		delete(t, deleteFlags{SkipConfirm: true}, "")
	require.Error(t, err)
	assert.NotEmpty(t, lineWith(out, claimKind+"/club/photos", "= kept"), out)
}

// --wait waits for the claim that goes along too.
func TestInstanceDelete_WaitsForTheClaimThatGoesAlong(t *testing.T) {
	shortPoll(t)
	db := clubCluster("guestbook-db", "")
	c := newClub(t, db, belongsTo(clubObject("v1", claimKind, "club", "photos", ""), db))

	out, err := c.delete(t, deleteFlags{SkipConfirm: true, Wait: true, Timeout: 40 * time.Millisecond}, "")

	require.Error(t, err, "the claim is still there")
	assert.NotEmpty(t, lineWith(out, claimKind+"/club/photos", output.StatusTerminating), out)
	assert.NotContains(t, out, "all resources have been deleted")
}

// The question does not call a tracked claim kept that it names as going.
func TestInstanceDelete_TheQuestionExceptsATrackedClaimThatGoes(t *testing.T) {
	db := clubCluster("guestbook-db", "")
	claims := func(owner ...*unstructured.Unstructured) string {
		return newClub(t, db, belongsTo(clubObject("v1", claimKind, "club", "photos", ""), owner...),
			clubObject("v1", claimKind, "club", "cache", "")).question(t, deleteFlags{})
	}

	assert.Contains(t, claims(db), "the other PersistentVolumeClaims it tracks are kept)?")
	assert.Contains(t, claims(), "the PersistentVolumeClaims it tracks are kept)?")
}

// Each sentence about what the controller deletes leaves out the marked
// objects, whatever opm knows of the claims.
func TestControllerManagedDeletePrompt_LeavesOutTheMarkedObjects(t *testing.T) {
	const but = " (but not the 2 marked to stay)"
	pvc := []k8sinventory.Entry{{Version: "v1", Kind: claimKind, Namespace: "club", Name: "photos"}}
	for name, claims := range map[string]controllerClaims{
		"no claim":  {},
		"deleted":   {tracked: pvc, dataPolicy: "Delete", field: controller.FieldPresent},
		"kept":      {tracked: pvc, field: controller.FieldPresent},
		"undecided": {tracked: pvc},
	} {
		claims.exceptMarked = but
		assert.Contains(t, controllerManagedDeletePrompt("guestbook", "", "club", &inventory.Record{SpecPrune: yes(), Prune: true}, claims), "deletes its tracked resources"+but, name)
	}

	out, err := newClub(t, clubObject("v1", "Secret", "club", "login", "true"), clubObject("v1", "Secret", "club", "mail", "true")).
		managedByController(t, "1.7.0", true, "").delete(t, deleteFlags{SkipConfirm: true, Timeout: 5 * time.Second}, "")
	require.NoError(t, err, out)
	assert.Contains(t, out, "the controller prunes its resources"+but)
}

// Without a question an older controller is named only when it matters.
func TestInstanceDelete_AnOlderControllerWithoutACause(t *testing.T) {
	for _, flags := range unasked {
		out, err := newClub(t, clubObject("v1", "Secret", "club", "web", "")).managedByController(t, "1.6.0", true, "").delete(t, flags, "")

		require.NoError(t, err, out)
		assert.NotContains(t, out, "does not know the mark")
	}
}

// The command that marks an object has its limit beside it when the version
// of the controller is not known.
func TestInstanceDelete_TheCommandForAControllerOfUnknownVersion(t *testing.T) {
	db := clubCluster("guestbook-db", "")
	q := newClub(t, db).add(t, operatorClaim("guestbook-db-1", db)).managedByController(t, "", true, "").question(t, deleteFlags{})

	_, after, found := strings.Cut(q, markCommand+"\n")
	require.True(t, found, q)
	assert.True(t, strings.HasPrefix(after, "A controller older than 1.7.0 does not know the mark and deletes a marked object too.\n"), after)
}

// The mark does not decide about these claims, so its value is not reported.
func TestInstanceDelete_NoReportOfAValueThatDecidesNothing(t *testing.T) {
	db := clubCluster("guestbook-db", "")
	assert.NotContains(t, newClub(t, db, belongsTo(clubObject("v1", claimKind, "club", "photos", "ture"), db)).question(t, deleteFlags{}), anyWrongValue)
	assert.NotContains(t, newClub(t, clubObject("v1", claimKind, "club", "photos", "ture")).
		managedByController(t, "1.6.0", true, "").question(t, deleteFlags{}), anyWrongValue)
}

// A dry run kept nothing yet.
func TestInstanceDelete_ADryRunDoesNotCloseWithKeptObjects(t *testing.T) {
	out, err := newClub(t, clubObject("v1", "Secret", "club", "login", "true")).delete(t, deleteFlags{DryRun: true}, "")

	require.NoError(t, err, out)
	assert.NotContains(t, out, "no longer tracks")
}

func TestInstanceDelete_AClaimWithSeveralOwnersOutside(t *testing.T) {
	db := clubCluster("guestbook-db", "")
	first, second := clubObject(clusterKind, "Backup", "club", "nightly", ""), clubObject(clusterKind, "Backup", "club", "weekly", "")
	first.SetUID("uid-nightly")
	second.SetUID("uid-weekly")

	q := newClub(t, db).add(t, operatorClaim("guestbook-db-1", db, first, second)).question(t, deleteFlags{})

	assert.Contains(t, q, "also belongs to Backup/nightly and Backup/weekly, and stays as long as one of them is there")
}

// What a delete never removes is not said to go when it cannot be read.
func TestUnreadObjects(t *testing.T) {
	listed := []string{"Namespace", claimKind, "Secret"}
	unread := make([]inventory.UnreadableEntry, 0, len(listed))
	for _, kind := range listed {
		unread = append(unread, inventory.UnreadableEntry{Entry: k8sinventory.Entry{Version: "v1", Kind: kind, Name: "x"}})
	}
	kinds := func(deleteData bool) (out []string) {
		for _, obj := range unreadObjects(unread, deleteData) {
			out = append(out, obj.GetKind())
		}
		return out
	}

	assert.Equal(t, []string{"Secret"}, kinds(false))
	assert.Equal(t, []string{claimKind, "Secret"}, kinds(true))
}
