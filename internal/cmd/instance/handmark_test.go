package instance

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	authorizationv1 "k8s.io/api/authorization/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	k8sfake "k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	"github.com/open-platform-model/cli/internal/kubernetes/kubetest"
	"github.com/open-platform-model/cli/internal/output"
)

// markedByHand is the Secret "login" that manager applied with the value "false" and
// that a person then gave the value.
func markedByHand(t *testing.T, manager, value string) *unstructured.Unstructured {
	t.Helper()
	return kubetest.Annotated(t, kubetest.Applied(t, nil, keepingSecret("login", "false"), manager), opmlabels.AnnotationKeep, value)
}

// diffServed diffs a render of objs in a cluster that answers the dry run
// with the field ownership of the API server.
func (c *club) diffServed(t *testing.T, objs ...*unstructured.Unstructured) (string, error) {
	t.Helper()
	c.fake.PrependReactor("patch", "secrets", kubetest.ServerSideApply(c.fake.Tracker()))
	return runDiff(t, func() error {
		return executeInstanceDiff(context.Background(), c.client, objs, "guestbook", "club", "uuid-1", output.InstanceLogger("guestbook"))
	})
}

func TestDiff_NoDifferenceOfAMarkSetByHand(t *testing.T) {
	for name, cluster := range map[string]func(t *testing.T) *club{
		"the CLI": func(t *testing.T) *club {
			return newClub(t, markedByHand(t, opmlabels.ManagedByCLI, "true"))
		},
		"a controller that knows the mark": func(t *testing.T) *club {
			return newClub(t, markedByHand(t, opmlabels.ManagedByController, "true")).managedByController(t, "1.7.0", true, "")
		},
	} {
		t.Run(name, func(t *testing.T) {
			out, err := cluster(t).diffServed(t, keepingSecret("login", "false"))

			require.NoError(t, err, out)
			assert.Contains(t, out, noDifferences)
			assert.NotContains(t, out, opmlabels.AnnotationKeep)
		})
	}
}

// An older controller writes the value of the module over the mark, and the
// diff shows that.
func TestDiff_AnOlderControllerTakesOffAMarkSetByHand(t *testing.T) {
	c := newClub(t, markedByHand(t, opmlabels.ManagedByController, "true")).managedByController(t, "1.6.0", true, "")

	out, err := c.diffServed(t, keepingSecret("login", "false"))

	require.NoError(t, err, out)
	assert.NotContains(t, out, noDifferences)
	assert.Contains(t, out, opmlabels.AnnotationKeep)
}

// A controller that knows the mark leaves it also when the module writes a
// wrong value, and an older one writes that value.
func TestDiff_AnotherValueOfTheModuleOverAMarkSetByHand(t *testing.T) {
	for version, shown := range map[string]bool{"1.6.0": true, "1.7.0": false} {
		for hand, module := range map[string]string{"true": "False", "ture": "true"} {
			t.Run(version+", the module says "+module, func(t *testing.T) {
				live := markedByHand(t, opmlabels.ManagedByController, hand)

				out, err := newClub(t, live).managedByController(t, version, true, "").diffServed(t, keepingSecret("login", module))

				require.NoError(t, err, out)
				assert.Equal(t, !shown, strings.Contains(out, noDifferences), out)
				if hand == "true" {
					assert.Equal(t, !shown, strings.Contains(out, `has the value "False" in the module`), out)
				}
			})
		}
	}
}

// The diff does not promise that the mark stays when it cannot know which
// controller applies the object, whether that one deletes anything or not.
func TestDiff_AWrongValueOfTheModuleAndAnUnknownController(t *testing.T) {
	for _, prune := range []bool{true, false} {
		live := markedByHand(t, opmlabels.ManagedByController, "true")

		out, err := newClub(t, live).managedByController(t, "", prune, "").diffServed(t, keepingSecret("login", "False"))

		require.NoError(t, err, out)
		assert.Contains(t, out, "an older one writes this value over it", "prune %v", prune)
		assert.NotContains(t, out, "The mark set by hand stays", "prune %v", prune)
	}
}

// The version of the controller is read only when the module writes the
// annotation.
func TestDiff_NoReadOfTheVersionWithoutNeed(t *testing.T) {
	c := newClub(t, markedByHand(t, opmlabels.ManagedByController, "true")).managedByController(t, "1.6.0", true, "")

	rendered := keepingSecret("login", "true")
	rendered.SetAnnotations(nil)

	out, err := c.diffServed(t, rendered)

	require.NoError(t, err, out)
	assert.Zero(t, c.requests("get", "platforms"))
}

// An object that opm could not read may carry a value.
func TestInstanceDelete_TheCommandForAnUnreadableOwnerOverwrites(t *testing.T) {
	db := clubCluster("guestbook-db", "false")
	c := newClub(t, db).add(t, operatorClaim("guestbook-db-1", db)).
		managedByController(t, "1.7.0", true, "").deny("get", "clusters")

	assert.Contains(t, c.question(t, deleteFlags{}), "guestbook-db -n club opmodel.dev/keep=true --overwrite\n")
}

// A user who may only read gets the diff without a dry run.
func TestDiff_AMarkSetByHandWithoutTheRightToDryRun(t *testing.T) {
	readOnly := func(t *testing.T, live *unstructured.Unstructured) string {
		t.Helper()
		c := newClub(t, live)
		clientset := k8sfake.NewClientset()
		clientset.PrependReactor("create", "selfsubjectaccessreviews", func(k8stesting.Action) (bool, runtime.Object, error) {
			return true, &authorizationv1.SelfSubjectAccessReview{}, nil
		})
		c.client.Clientset = clientset
		c.deny("patch", "secrets")
		out, err := runDiff(t, func() error {
			return executeInstanceDiff(context.Background(), c.client, []*unstructured.Unstructured{keepingSecret("login", "false")},
				"guestbook", "club", "uuid-1", output.InstanceLogger("guestbook"))
		})
		require.NoError(t, err, out)
		return out
	}

	out := readOnly(t, markedByHand(t, opmlabels.ManagedByCLI, "true"))
	assert.NotContains(t, out, opmlabels.AnnotationKeep)
	assert.Contains(t, out, noDifferences)

	out = readOnly(t, kubetest.Applied(t, nil, keepingSecret("login", "true"), opmlabels.ManagedByCLI))
	assert.Contains(t, out, opmlabels.AnnotationKeep, "the mark of the module is taken off, and the diff says so")
}

func TestDiff_ShowsThatTheMarkOfTheModuleIsTakenOff(t *testing.T) {
	out, err := newClub(t, kubetest.Applied(t, nil, keepingSecret("login", "true"), opmlabels.ManagedByCLI)).
		diffServed(t, keepingSecret("login", "false"))

	require.NoError(t, err, out)
	assert.Contains(t, out, "Secret/login (club) [modified]")
	assert.Contains(t, out, opmlabels.AnnotationKeep)
}

// The mark stays, so a wrong value is still there after the next apply.
func TestDiff_ReportsAWrongValueThatStaysOverFalse(t *testing.T) {
	out, err := newClub(t, markedByHand(t, opmlabels.ManagedByCLI, "ture")).diffServed(t, keepingSecret("login", "false"))

	require.NoError(t, err, out)
	assertWarns(t, out, wrongValue("Secret/club/login", "ture", untilCorrect))
	assert.Contains(t, out, noDifferences)
}

// markCommands are the commands of out that mark an object, each as the whole
// line from "kubectl" on.
func markCommands(out string) []string {
	var commands []string
	for _, line := range strings.Split(out, "\n") {
		if i := strings.Index(line, "kubectl annotate"); i >= 0 {
			commands = append(commands, strings.TrimRight(line[i:], " "))
		}
	}
	return commands
}

// kubectl refuses to change an annotation that is there without --overwrite.
// An owner without the annotation gets the short command.
func TestInstanceDelete_TheCommandOverwritesAValueThatIsThere(t *testing.T) {
	const archive = "kubectl annotate clusters.postgresql.cnpg.io archive -n club opmodel.dev/keep=true"
	cluster := func() *club {
		db, other := clubCluster("guestbook-db", "false"), clubCluster("archive", "")
		other.SetAnnotations(map[string]string{"example.com/note": "mine"})
		return newClub(t, db, other).add(t, operatorClaim("guestbook-db-1", db), operatorClaim("archive-1", other))
	}
	want := []string{markCommand + " --overwrite", archive}

	assert.ElementsMatch(t, want, markCommands(cluster().question(t, deleteFlags{})))
	for name, flags := range unasked {
		out, err := cluster().delete(t, flags, "")
		require.NoError(t, err, out)
		assert.ElementsMatch(t, want, markCommands(out), name)
	}
	assert.ElementsMatch(t, want, markCommands(cluster().managedByController(t, "1.7.0", true, "").question(t, deleteFlags{})))
}

// With an unknown version the diff takes the controller for one that leaves
// the mark.
func TestDiff_AMarkSetByHandAndAnUnknownController(t *testing.T) {
	c := newClub(t, markedByHand(t, opmlabels.ManagedByController, "true")).managedByController(t, "", true, "")

	out, err := c.diffServed(t, keepingSecret("login", "false"))

	require.NoError(t, err, out)
	assert.Contains(t, out, noDifferences)
}

// The controller applied a wrong value, the app is back with opm, and the new
// version drops it: the next apply takes it off.
func TestDiff_NoReportOfAValueOfTheControllerThatTheModuleDrops(t *testing.T) {
	live := kubetest.Applied(t, nil, keepingSecret("login", "ture"), opmlabels.ManagedByController)
	rendered := keepingSecret("login", "false")
	rendered.SetAnnotations(nil)

	out, err := newClub(t, live).diffServed(t, rendered)

	require.NoError(t, err, out)
	assertWarns(t, out)
}
