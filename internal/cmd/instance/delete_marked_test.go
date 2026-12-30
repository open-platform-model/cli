package instance

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	fakedynamic "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	"github.com/open-platform-model/cli/internal/cmdutil"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/kubernetes/kubetest"
	"github.com/open-platform-model/cli/internal/output"
)

// clubObject is an object of the instance "guestbook". keep is the value of
// its keep annotation, and empty leaves the annotation off.
func clubObject(apiVersion, kind, namespace, name, keep string) *unstructured.Unstructured {
	obj := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": apiVersion, "kind": kind, "metadata": map[string]any{"name": name},
	}}
	obj.SetNamespace(namespace)
	obj.SetLabels(map[string]string{
		opmlabels.ManagedBy: opmlabels.ManagedByCLI, opmlabels.ModuleInstanceUUID: "uuid-1", opmlabels.ModuleInstanceName: "guestbook",
	})
	if keep != "" {
		obj.SetAnnotations(map[string]string{opmlabels.AnnotationKeep: keep})
	}
	return obj
}

// club is a cluster with the CLI-owned instance "guestbook" in the namespace
// "club", whose record lists objects. It serves the kind Elasticsearch as
// "elasticsearches", a name that no rule makes from the kind.
type club struct {
	client *kubernetes.Client
	fake   *fakedynamic.FakeDynamicClient
}

var elasticsearch = schema.GroupVersionKind{Group: "elasticsearch.k8s.elastic.co", Version: "v1", Kind: "Elasticsearch"}

func newClub(t *testing.T, objects ...*unstructured.Unstructured) *club {
	t.Helper()
	entries := make([]any, 0, len(objects))
	for _, o := range objects {
		gvk := o.GroupVersionKind()
		entries = append(entries, map[string]any{
			"group": gvk.Group, "kind": gvk.Kind, "namespace": o.GetNamespace(), "name": o.GetName(), "v": gvk.Version,
		})
	}
	mi := moduleInstanceObj("club", "guestbook")
	require.NoError(t, unstructured.SetNestedField(mi.Object, inventory.OwnerCLI, "spec", "owner"))
	require.NoError(t, unstructured.SetNestedField(mi.Object, "uuid-1", "status", "instanceUUID"))
	require.NoError(t, unstructured.SetNestedSlice(mi.Object, entries, "status", "inventory", "entries"))
	client, fake := fakeClusterClient(mi)
	served := kubetest.ResourcesWith(map[schema.GroupVersionKind]kubetest.Outcome{elasticsearch: {Resource: "elasticsearches"}})
	client.Resources = served
	for _, o := range objects {
		gvr, err := served.ResourceFor(context.Background(), o.GroupVersionKind())
		require.NoError(t, err)
		require.NoError(t, fake.Tracker().Create(gvr, o.DeepCopy(), o.GetNamespace()))
	}
	return &club{client: client, fake: fake}
}

// delete runs "opm instance delete guestbook -n club" with the flags; answer
// is what the person types at the question.
func (c *club) delete(t *testing.T, flags deleteFlags, answer string) (string, error) {
	t.Helper()
	var err error
	out := captureOutput(t, func() {
		err = confirmAndDelete(context.Background(), c.client, &cmdutil.InstanceSelectorFlags{InstanceName: "guestbook"}, "club",
			flags, strings.NewReader(answer), output.InstanceLogger("guestbook"))
	})
	return out, err
}

func (c *club) deleted() []string {
	var names []string
	for _, a := range c.fake.Actions() {
		if d, ok := a.(k8stesting.DeleteAction); ok {
			names = append(names, a.GetResource().Resource+"/"+d.GetName())
		}
	}
	return names
}

// closing is what a delete prints after "Instance deleted".
func closing(t *testing.T, out string) string {
	t.Helper()
	_, after, found := strings.Cut(out, "Instance deleted")
	require.True(t, found, "the delete ends with its success line:\n%s", out)
	return after
}

// The marked object stays, the other goes, the record goes. Without a question
// its name is a warning before the delete, and what the delete then reports of
// it is none. The closing text names the command that deletes it.
func TestInstanceDelete_KeepsAMarkedObject(t *testing.T) {
	c := newClub(t, clubObject("v1", "Secret", "club", "web", ""),
		clubObject("postgresql.cnpg.io/v1", "Cluster", "club", "guestbook-db", "true"))

	out, err := c.delete(t, deleteFlags{SkipConfirm: true}, "")

	require.NoError(t, err, out)
	assert.Equal(t, []string{"secrets/web", "moduleinstances/guestbook"}, c.deleted(), "the record goes last")
	line := lineWith(out, "Cluster/club/guestbook-db", "= kept")
	require.NotEmpty(t, line, "the marked object is listed as kept:\n%s", out)
	assert.Contains(t, line, "INFO")
	assert.NotContains(t, closing(t, out), "WARN")
	assert.NotContains(t, out, "left behind")
	assert.NotContains(t, out, "every resource", "not every resource was deleted")
	assert.NotContains(t, out, "all resources")

	end := closing(t, out)
	assert.Contains(t, end, "Kept 1 marked object. OPM no longer tracks it.")
	assert.Contains(t, end, "Applying the instance again takes it back. To delete it:")
	assert.Contains(t, end, "kubectl delete clusters.postgresql.cnpg.io guestbook-db -n club\n")
	assert.NotContains(t, end, "--delete-data", "no claim was kept for lack of the flag")
}

// Each kept object has a command that works: the resource name is the one the
// cluster serves, a core resource has no group, and an object of the cluster
// has no namespace.
func TestInstanceDelete_TheCommandForEachMarkedObject(t *testing.T) {
	c := newClub(t,
		clubObject("elasticsearch.k8s.elastic.co/v1", "Elasticsearch", "club", "search", "true"),
		clubObject("v1", "Secret", "club", "login", "ture"),
		clubObject("rbac.authorization.k8s.io/v1", "ClusterRole", "", "reader", "true"),
	)

	out, err := c.delete(t, deleteFlags{SkipConfirm: true}, "")

	require.NoError(t, err, out)
	assert.Equal(t, []string{"moduleinstances/guestbook"}, c.deleted())
	end := closing(t, out)
	assert.Contains(t, end, "Kept 3 marked objects.")
	assert.Contains(t, end, "kubectl delete elasticsearches.elasticsearch.k8s.elastic.co search -n club\n")
	assert.Contains(t, end, "kubectl delete secrets login -n club\n")
	assert.Contains(t, end, "kubectl delete clusterroles.rbac.authorization.k8s.io reader")
	assert.NotContains(t, lineWith(end, "clusterroles.rbac.authorization.k8s.io"), " -n ")
}

// A marked and an unmarked claim: each is named once, and --delete-data is
// offered for the unmarked one only. With the flag the marked one still stays.
func TestInstanceDelete_MarkedAndUnmarkedClaim(t *testing.T) {
	const kind = "PersistentVolumeClaim"
	c := newClub(t, clubObject("v1", kind, "club", "photos", "true"), clubObject("v1", kind, "club", "cache", ""))

	out, err := c.delete(t, deleteFlags{SkipConfirm: true}, "")

	require.NoError(t, err, out)
	assert.Equal(t, []string{"moduleinstances/guestbook"}, c.deleted())
	assert.NotEmpty(t, lineWith(out, kind+"/club/photos", "= kept"), out)
	assert.NotEmpty(t, lineWith(out, kind+"/club/cache", "= kept"), out)
	end := closing(t, out)
	assert.Contains(t, end, "Kept 1 marked object.")
	assert.Contains(t, end, "kubectl delete persistentvolumeclaims photos -n club")
	assert.Contains(t, end, "Kept 1 PersistentVolumeClaim(s)")
	assert.Contains(t, end, "kubectl delete pvc cache -n club")
	assert.Contains(t, end, "--delete-data")
	assert.Equal(t, 1, strings.Count(end, "photos"), end)
	assert.Equal(t, 1, strings.Count(end, "cache"), end)

	c = newClub(t, clubObject("v1", kind, "club", "photos", "true"), clubObject("v1", kind, "club", "cache", ""))

	out, err = c.delete(t, deleteFlags{SkipConfirm: true, DeleteData: true}, "")

	require.NoError(t, err, out)
	assert.Equal(t, []string{"persistentvolumeclaims/cache", "moduleinstances/guestbook"}, c.deleted())
	assert.NotEmpty(t, lineWith(out, kind+"/club/photos", "= kept"), out)
	assert.NotContains(t, out, "left behind")
	end = closing(t, out)
	assert.Contains(t, end, "kubectl delete persistentvolumeclaims photos -n club")
	assert.NotContains(t, end, "--delete-data")
}

// The question of --delete-data does not call a marked claim one that will be
// deleted.
func TestInstanceDelete_TheQuestionDoesNotListAMarkedClaim(t *testing.T) {
	const kind = "PersistentVolumeClaim"
	c := newClub(t, clubObject("v1", kind, "club", "photos", "true"), clubObject("v1", kind, "club", "cache", "false"))

	out, err := c.delete(t, deleteFlags{DeleteData: true}, "n\n")

	require.NoError(t, err, out)
	assert.Empty(t, c.deleted())
	_, list, found := strings.Cut(out, "will be deleted:")
	require.True(t, found, out)
	assert.Contains(t, list, "club/cache")
	assert.NotContains(t, list, "club/photos")
}

// A dry run lists the marked object as kept, does not count it as one that
// would be deleted, and deletes nothing.
func TestInstanceDelete_DryRunListsAMarkedObjectAsKept(t *testing.T) {
	c := newClub(t, clubObject("v1", "Secret", "club", "web", ""), clubObject("v1", "Secret", "club", "login", "true"))

	out, err := c.delete(t, deleteFlags{DryRun: true}, "")

	require.NoError(t, err, out)
	assert.Empty(t, c.deleted())
	line := lineWith(out, "Secret/club/login", "= kept")
	require.NotEmpty(t, line, out)
	assert.Contains(t, line, "INFO")
	assert.NotEmpty(t, lineWith(out, "Secret/club/web", output.StatusWouldDelete), out)
	assert.Contains(t, out, "dry run complete: 1 resources would be deleted")
	assert.NotContains(t, out, "left behind")
}

// The mark is judged after the ownership: a marked object of another instance
// is left behind, with its owner as the reason, and gets no command.
func TestInstanceDelete_MarkedObjectOfAnotherInstance(t *testing.T) {
	theirs := clubObject("v1", "Secret", "club", "theirs", "true")
	theirs.SetLabels(map[string]string{opmlabels.ManagedBy: opmlabels.ManagedByCLI, opmlabels.ModuleInstanceUUID: "uuid-other"})
	c := newClub(t, theirs, clubObject("v1", "Secret", "club", "login", "true"))

	out, err := c.delete(t, deleteFlags{SkipConfirm: true}, "")

	require.NoError(t, err, out)
	assert.Equal(t, []string{"moduleinstances/guestbook"}, c.deleted())
	line := lineWith(out, "Secret/club/theirs", output.StatusLeftBehind)
	require.NotEmpty(t, line, out)
	assert.Contains(t, line, "belongs to")
	assert.NotEmpty(t, lineWith(out, "Secret/club/login", "= kept"), out)
	assert.Contains(t, out, "1 resource(s) left behind", "the marked one is not counted")
	assert.NotContains(t, out, "kubectl delete secrets theirs")
	assert.Contains(t, out, "kubectl delete secrets login -n club")
}

// When a delete fails the record is kept, so the marked object is still
// tracked: the text that says otherwise is not printed.
func TestInstanceDelete_NoClosingTextAfterAFailure(t *testing.T) {
	c := newClub(t, clubObject("v1", "Secret", "club", "web", ""), clubObject("v1", "Secret", "club", "login", "true"))
	c.fake.PrependReactor("delete", "secrets", func(a k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewForbidden(a.GetResource().GroupResource(), "web", assert.AnError)
	})

	out, err := c.delete(t, deleteFlags{SkipConfirm: true}, "")

	var exitErr *opmexit.ExitError
	require.ErrorAs(t, err, &exitErr)
	assert.Equal(t, opmexit.ExitGeneralError, exitErr.Code)
	assert.NotContains(t, c.deleted(), "moduleinstances/guestbook")
	assert.NotEmpty(t, lineWith(out, "Secret/club/login", "= kept"), out)
	assert.Contains(t, out, "The ModuleInstance was kept")
	assert.NotContains(t, out, "no longer tracks")
	assert.NotContains(t, out, "kubectl delete")
}
