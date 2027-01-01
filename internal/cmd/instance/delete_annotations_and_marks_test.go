package instance

import (
	"context"
	"strings"
	"testing"
	"time"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	k8sfake "k8s.io/client-go/kubernetes/fake"

	"github.com/open-platform-model/cli/internal/cmdutil"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/output"
)

// The annotations of a namespace decide about all objects of an app, and the
// keep annotation about one object. These tests hold the two together.

// decide writes what the controller reports about pruning into the instance.
func (c *club) decide(t *testing.T, d decided) *club {
	t.Helper()
	got, err := c.fake.Tracker().Get(inventory.ModuleInstanceGVR, "club", "guestbook")
	require.NoError(t, err)
	mi, ok := got.(*unstructured.Unstructured)
	require.True(t, ok)
	d.write(t, mi)
	require.NoError(t, c.fake.Tracker().Update(inventory.ModuleInstanceGVR, mi, "club"))
	return c
}

// annotated puts the Namespace "club" with the annotations into the cluster.
func (c *club) annotated(t *testing.T, annotations map[string]string) *club {
	t.Helper()
	ns := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "v1", "kind": "Namespace", "metadata": map[string]any{"name": "club"},
	}}
	ns.SetAnnotations(annotations)
	c.client.Clientset = k8sfake.NewClientset(&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "club", Annotations: annotations}})
	return c.add(t, ns)
}

func markedAndPlain() []*unstructured.Unstructured {
	return []*unstructured.Unstructured{
		clubObject("v1", "Secret", "club", "login", "true"), clubObject("v1", "Secret", "club", "web", ""),
	}
}

const markedLogin = "Marked to stay:\n  Secret/club/login\n"

// The mark on one object counts more than an annotation of the namespace that
// says delete.
func TestInstanceDelete_AMarkInANamespaceThatSaysDelete(t *testing.T) {
	c := newClub(t, markedAndPlain()...).managedByController(t, "1.8.0", true, "").
		decide(t, decided{value: true, from: inventory.PruneFromNamespace}).
		annotated(t, map[string]string{opmlabels.AnnotationPrune: "true"})

	q := c.question(t, deleteFlags{})

	assert.Contains(t, q, markedLogin)
	assertNamesAnnotation(t, q, opmlabels.AnnotationPrune, "club")
	assert.Contains(t, q, saysTheyGo+" (but not the 1 marked to stay)")
}

// Where everything stays, the reason is the namespace, and the mark adds
// nothing.
func TestInstanceDelete_AMarkInANamespaceThatSaysKeep(t *testing.T) {
	c := newClub(t, markedAndPlain()...).managedByController(t, "1.8.0", true, "").
		decide(t, decided{spec: yes(), value: false, from: inventory.PruneFromNamespace}).
		annotated(t, map[string]string{opmlabels.AnnotationPrune: "false"})

	q := c.question(t, deleteFlags{})

	assertNamesAnnotation(t, q, opmlabels.AnnotationPrune, "club")
	assert.Contains(t, q, saysTheyStay)
	assert.NotContains(t, q, "arked to stay")
}

// While the controller has not looked at the last change, the delete may
// remove the objects. The question then names the marked ones and the disks
// that go along, and what an older controller does.
func TestInstanceDelete_AnUnsettledAnswerNamesTheMarkedObjectsAndTheDisks(t *testing.T) {
	db := clubCluster("guestbook-db", "")
	undecided := func(version string) string {
		return newClub(t, append(markedAndPlain(), db)...).add(t, operatorClaim("guestbook-db-1", db)).
			managedByController(t, version, true, "").
			decide(t, decided{value: false, from: inventory.PruneFromDefault}).
			annotated(t, map[string]string{opmlabels.AnnotationPrune: "true"}).
			question(t, deleteFlags{})
	}

	q := undecided("1.8.0")
	assert.Contains(t, q, saysTheyMay+" the tracked resources (but not the 1 marked to stay)")
	assert.Contains(t, q, markedLogin)
	assert.Contains(t, q, "guestbook-db-1, belongs to Cluster/club/guestbook-db")

	// Here only the change that the controller has not seen speaks for a
	// removal: the report and the annotation do not.
	unseen := func(version string) string {
		return newClub(t, markedAndPlain()...).managedByController(t, version, true, "").
			decide(t, decided{value: false, from: inventory.PruneFromDefault, unseen: true}).
			question(t, deleteFlags{})
	}
	q = unseen("1.8.0")
	assert.Contains(t, q, saysTheyMay)
	assert.Contains(t, q, markedLogin)
	assert.Contains(t, unseen("1.6.0"), "does not know the mark")

	q = undecided("1.6.0")
	assert.Contains(t, q, "does not know the mark")
	assert.NotContains(t, q, "Marked to stay")
}

// The annotation that changes while the question is open stops the delete,
// also when an object is marked.
func TestInstanceDelete_TheAnnotationChangesWhileItAsksAboutAMarkedObject(t *testing.T) {
	c := newClub(t, markedAndPlain()...).managedByController(t, "1.8.0", true, "").
		decide(t, decided{value: false, from: inventory.PruneFromDefault})
	in := &onAnswer{
		change: func() { c.annotated(t, map[string]string{opmlabels.AnnotationPrune: "true"}) },
		answer: strings.NewReader("y\n"),
	}

	var err error
	out := captureOutput(t, func() {
		err = confirmAndDelete(context.Background(), c.client, &cmdutil.InstanceSelectorFlags{InstanceName: "guestbook"}, "club",
			deleteFlags{Timeout: 5 * time.Second}, in, output.InstanceLogger("guestbook"))
	})

	assert.Contains(t, out, saysTheyStay)
	requireExitCode(t, err, opmexit.ExitValidationError)
	assert.Contains(t, err.Error(), "Nothing was deleted")
	assert.Empty(t, c.deleted())
}

// An app the CLI owns is deleted although the namespace speaks against it. The
// question names the annotations and the marked object, and the marked object
// stays.
func TestInstanceDelete_TheCLINamesTheAnnotationsAndTheMark(t *testing.T) {
	for name, flags := range map[string]deleteFlags{"asked": {}, "--yes": {SkipConfirm: true}} {
		t.Run(name, func(t *testing.T) {
			c := newClub(t, markedAndPlain()...).annotated(t, bothAnnotations())

			out, err := c.delete(t, flags, "y\n")

			require.NoError(t, err, out)
			assertNamesAnnotation(t, out, opmlabels.AnnotationSuspend, "club")
			assertNamesAnnotation(t, out, opmlabels.AnnotationPrune, "club")
			assert.Contains(t, out, "Marked to stay:")
			assert.Contains(t, c.deleted(), "secrets/web")
			assert.NotContains(t, c.deleted(), "secrets/login")
		})
	}
}

// The diff names the mark for the marked object and the annotation of the
// namespace for the others.
func TestDiff_NamesTheMarkAndTheAnnotation(t *testing.T) {
	goes := newClub(t, markedAndPlain()...).managedByController(t, "1.8.0", true, "").
		decide(t, decided{value: true, from: inventory.PruneFromNamespace}).
		annotated(t, map[string]string{opmlabels.AnnotationPrune: "true"}).diff(t)
	assert.Contains(t, lineWith(goes, "Secret/login"), "kept: marked with opmodel.dev/keep")
	assertNamesAnnotation(t, lineWith(goes, "Secret/web"), opmlabels.AnnotationPrune, "club")
	assert.Contains(t, lineWith(goes, "Secret/web"), fateByController)

	stays := newClub(t, markedAndPlain()...).managedByController(t, "1.8.0", true, "").
		decide(t, decided{spec: yes(), value: false, from: inventory.PruneFromNamespace}).
		annotated(t, map[string]string{opmlabels.AnnotationPrune: "false"}).diff(t)
	for _, object := range []string{"Secret/login", "Secret/web"} {
		assertNamesAnnotation(t, lineWith(stays, object, "kept:"), opmlabels.AnnotationPrune, "club")
	}
}

// The diff follows the annotation that the namespace has now, also before the
// controller has reported it.
func TestDiff_FollowsAnAnnotationThatIsNotReportedYet(t *testing.T) {
	diff := func(d decided, value string) string {
		return newClub(t, markedAndPlain()...).managedByController(t, "1.8.0", true, "").decide(t, d).
			annotated(t, map[string]string{opmlabels.AnnotationPrune: value}).diff(t)
	}

	goes := diff(decided{value: false, from: inventory.PruneFromDefault}, "true")
	assert.Contains(t, lineWith(goes, "Secret/login"), "kept: marked with opmodel.dev/keep")
	assert.Contains(t, lineWith(goes, "Secret/web"), fateByController)
	assertNamesAnnotation(t, lineWith(goes, "Secret/web"), opmlabels.AnnotationPrune, "club")

	stays := diff(decided{spec: yes(), value: true, from: inventory.PruneFromSpec}, "false")
	assertNamesAnnotation(t, lineWith(stays, "Secret/web", "kept:"), opmlabels.AnnotationPrune, "club")
}

// The diff answers also before the controller has looked at the instance at
// all: the annotation counts, and without one the objects may go.
func TestDiff_AnswersBeforeTheFirstReport(t *testing.T) {
	diff := func(annotations map[string]string) string {
		c := newClub(t, markedAndPlain()...).managedByController(t, "1.8.0", true, "").decide(t, decided{})
		crds := schema.GroupVersionResource{Group: "apiextensions.k8s.io", Version: "v1", Resource: "customresourcedefinitions"}
		require.NoError(t, c.fake.Tracker().Update(crds, withPruneReport(t, moduleInstanceCRD(true)), ""))
		return c.annotated(t, annotations).diff(t)
	}

	goes := diff(map[string]string{opmlabels.AnnotationPrune: "true"})
	assert.Contains(t, lineWith(goes, "Secret/web"), fateByController)
	assertNamesAnnotation(t, lineWith(goes, "Secret/web"), opmlabels.AnnotationPrune, "club")
	assert.Contains(t, lineWith(goes, "Secret/login"), "kept: marked with opmodel.dev/keep")

	may := diff(nil)
	assert.Contains(t, lineWith(may, "Secret/web"), fateMayGo)
	assert.Contains(t, lineWith(may, "Secret/login"), "kept: marked with opmodel.dev/keep")

	stays := diff(map[string]string{opmlabels.AnnotationPrune: "false"})
	assertNamesAnnotation(t, lineWith(stays, "Secret/web", "kept:"), opmlabels.AnnotationPrune, "club")
}
