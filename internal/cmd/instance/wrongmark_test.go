package instance

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/kubernetes/kubetest"
	"github.com/open-platform-model/cli/internal/output"
)

const (
	// anyWrongValue is in every report of a wrong value.
	anyWrongValue = "opmodel.dev/keep has the value"
	untilCorrect  = "The object is kept until it is corrected"
	olderDeletes  = "The controller in this cluster (1.6.0) does not know the annotation and deletes the object all the same"
	anyController = "A controller from 1.7.0 on keeps the object until it is corrected, an older one deletes it"
)

// wrongValue is the report of the wrong value of object; then is what happens
// to the object.
func wrongValue(object, value, then string) string {
	return fmt.Sprintf(`%s: the annotation opmodel.dev/keep has the value %q; allowed are "true" and "false". %s`, object, value, then)
}

// keepingSecret is a Secret of the instance with the keep annotation value,
// which can be empty.
func keepingSecret(name, value string) *unstructured.Unstructured {
	obj := clubObject("v1", "Secret", "club", name, "")
	obj.SetAnnotations(map[string]string{opmlabels.AnnotationKeep: value})
	return obj
}

// ofAnother gives obj to another instance.
func ofAnother(obj *unstructured.Unstructured) *unstructured.Unstructured {
	obj.SetLabels(map[string]string{opmlabels.ManagedBy: opmlabels.ManagedByCLI, opmlabels.ModuleInstanceUUID: "uuid-other"})
	return obj
}

// assertWarns holds that out warns with each text once, and of no other wrong
// value.
func assertWarns(t *testing.T, out string, texts ...string) {
	t.Helper()
	for _, text := range texts {
		assert.NotEmpty(t, lineWith(out, "WARN", text), "a warning says %q:\n%s", text, out)
		assert.Equal(t, 1, strings.Count(out, text), out)
	}
	assert.Equal(t, len(texts), strings.Count(out, anyWrongValue), out)
}

// assertAsks holds that one line of the question q is text.
func assertAsks(t *testing.T, q, text string) {
	t.Helper()
	n := 0
	for _, line := range strings.Split(q, "\n") {
		if strings.TrimSpace(line) == text {
			n++
		}
	}
	assert.Equal(t, 1, n, "one line of the question is %q:\n%s", text, q)
	assert.Equal(t, 1, strings.Count(q, anyWrongValue), q)
	assert.Less(t, strings.Index(q, text), strings.Index(q, "Delete the "), "the question comes last")
}

// unasked are the runs of a delete in which nobody is asked.
var unasked = map[string]deleteFlags{
	"--yes": {SkipConfirm: true, Timeout: 5 * time.Second}, "--dry-run": {DryRun: true},
}

func TestInstanceDelete_TheQuestionReportsAWrongKeepValue(t *testing.T) {
	report := wrongValue("Cluster/club/guestbook-db", "ture", untilCorrect)
	cluster := func() *club {
		return newClub(t, clubObject("v1", "Secret", "club", "web", ""), clubCluster("guestbook-db", "ture"))
	}

	q := cluster().question(t, deleteFlags{})
	_, list, found := strings.Cut(q, "Marked to stay:")
	require.True(t, found, q)
	assert.Contains(t, list, "Cluster/club/guestbook-db\n")
	assertAsks(t, q, report)

	c := cluster()
	out, err := c.delete(t, deleteFlags{}, "y\n")
	require.NoError(t, err, out)
	assert.Equal(t, 1, strings.Count(out, anyWrongValue), "the delete does not say it again:\n%s", out)
	assert.Equal(t, []string{"secrets/web", "moduleinstances/guestbook"}, c.deleted())
	assert.NotEmpty(t, lineWith(out, "Cluster/club/guestbook-db", "= kept"), out)
}

// Whatever the value is but "true" and "false", the object is kept and
// reported, and the delete ends as without it.
func TestInstanceDelete_ReportsAWrongKeepValueWithoutAQuestion(t *testing.T) {
	for _, value := range []string{"ture", "True", "false ", "yes", ""} {
		for name, flags := range unasked {
			t.Run(fmt.Sprintf("%q/%s", value, name), func(t *testing.T) {
				c := newClub(t, clubObject("v1", "Secret", "club", "web", ""), keepingSecret("login", value))

				out, err := c.delete(t, flags, "")

				require.NoError(t, err, out)
				assertWarns(t, out, wrongValue("Secret/club/login", value, untilCorrect))
				assert.NotEmpty(t, lineWith(out, "Secret/club/login", "= kept"), out)
				if flags.DryRun {
					assert.Empty(t, c.deleted())
				} else {
					assert.Equal(t, []string{"secrets/web", "moduleinstances/guestbook"}, c.deleted())
				}
			})
		}
	}
}

// Each object is reported once, one of the cluster and a claim among them,
// and --delete-data changes nothing about it.
func TestInstanceDelete_ReportsEachWrongKeepValueOnce(t *testing.T) {
	reports := []string{
		wrongValue("ClusterRole/reader", "ture", untilCorrect),
		wrongValue("Secret/club/login", "yes", untilCorrect),
		wrongValue(claimKind+"/club/photos", "True", untilCorrect),
	}
	for _, deleteData := range []bool{false, true} {
		for name, flags := range unasked {
			t.Run(fmt.Sprintf("deleteData=%v/%s", deleteData, name), func(t *testing.T) {
				c := newClub(t, clubObject("rbac.authorization.k8s.io/v1", "ClusterRole", "", "reader", "ture"),
					keepingSecret("login", "yes"), clubObject("v1", claimKind, "club", "photos", "True"), keepingSecret("fine", "true"))
				flags.DeleteData = deleteData

				out, err := c.delete(t, flags, "")

				require.NoError(t, err, out)
				assertWarns(t, out, reports...)
				if !flags.DryRun {
					assert.Equal(t, []string{"moduleinstances/guestbook"}, c.deleted())
				}
			})
		}
	}
}

// An allowed value, no annotation, and the value of an object that belongs to
// another instance are not reported.
func TestInstanceDelete_NoReportOfAKeepValue(t *testing.T) {
	cluster := func() *club {
		return newClub(t, keepingSecret("login", "true"), keepingSecret("old", "false"), clubObject("v1", "Secret", "club", "web", ""),
			ofAnother(keepingSecret("theirs", "ture")))
	}

	assert.NotContains(t, cluster().question(t, deleteFlags{}), anyWrongValue)
	for name, flags := range unasked {
		out, err := cluster().delete(t, flags, "")
		require.NoError(t, err, out)
		assert.NotContains(t, out, anyWrongValue, name)
		assert.NotEmpty(t, lineWith(out, "Secret/club/theirs", output.StatusLeftBehind), out)
	}
}

// The value of an object that cannot be read is not known, so nothing is said
// of it, and the value of another is still reported.
func TestInstanceDelete_AWrongKeepValueBesideAnUnreadableObject(t *testing.T) {
	c := newClub(t, clubCluster("guestbook-db", "ture"), keepingSecret("login", "ture")).deny("get", "clusters")

	assertAsks(t, c.question(t, deleteFlags{}), wrongValue("Secret/club/login", "ture", untilCorrect))
}

// The report says what the controller of the instance does with the object.
func TestInstanceDelete_AWrongKeepValueAndTheController(t *testing.T) {
	for name, tc := range map[string]struct{ version, then string }{
		"knows the mark": {"1.7.0", untilCorrect},
		"is older":       {"1.6.0", olderDeletes},
		"cannot be read": {"", anyController},
	} {
		t.Run(name, func(t *testing.T) {
			report := wrongValue("Secret/club/login", "ture", tc.then)
			cluster := func() *club {
				return newClub(t, keepingSecret("login", "ture"), clubObject("v1", "Secret", "club", "web", "")).
					managedByController(t, tc.version, true, "")
			}

			assertAsks(t, cluster().question(t, deleteFlags{}), report)
			for _, flags := range unasked {
				c := cluster()
				out, err := c.delete(t, flags, "")
				require.NoError(t, err, out)
				assertWarns(t, out, report)
				if !flags.DryRun {
					assert.Equal(t, []string{"moduleinstances/guestbook"}, c.deleted())
				}
			}
		})
	}
}

// Without spec.prune no controller deletes an object, so none is said to.
func TestInstanceDelete_AWrongKeepValueAndAControllerWithoutPrune(t *testing.T) {
	q := newClub(t, keepingSecret("login", "ture")).managedByController(t, "1.6.0", false, "").question(t, deleteFlags{})

	assert.NotContains(t, q, "deletes the object")
}

// diffOf diffs a render of objs against the instance, in a cluster that
// answers the dry run of an apply.
func (c *club) diffOf(t *testing.T, objs ...*unstructured.Unstructured) (string, error) {
	t.Helper()
	c.fake.PrependReactor("patch", "secrets", kubetest.KeepsAnnotations(c.fake.Tracker()))
	return runDiff(t, func() error {
		return executeInstanceDiff(context.Background(), c.client, objs, "guestbook", "club", "uuid-1", output.InstanceLogger("guestbook"))
	})
}

func plainSecret(name string) *unstructured.Unstructured {
	return clubObject("v1", "Secret", "club", name, "")
}

// A value set by hand is reported and is no difference.
func TestDiff_ReportsAWrongKeepValueSetByHand(t *testing.T) {
	out, err := newClub(t, keepingSecret("login", "ture")).diffOf(t, plainSecret("login"))

	require.NoError(t, err, out)
	assertWarns(t, out, wrongValue("Secret/club/login", "ture", untilCorrect))
	assert.Contains(t, out, noDifferences)
}

// The next apply corrects the first value. The others are allowed, or belong
// to another instance.
func TestDiff_NoReportOfAKeepValue(t *testing.T) {
	out, err := newClub(t, kubetest.Applied(t, nil, keepingSecret("login", "ture"), byCLI), keepingSecret("by-hand", "true"), keepingSecret("old", "false"),
		ofAnother(keepingSecret("theirs", "ture"))).
		diffOf(t, keepingSecret("login", "true"), plainSecret("by-hand"), keepingSecret("new", "true"), plainSecret("plain"))

	require.NoError(t, err, out)
	assert.Contains(t, out, "Secret/login (club) [modified]")
	assert.Contains(t, out, "Secret/theirs (club) [orphaned")
	assert.NotContains(t, out, anyWrongValue)
}

func TestDiff_ReportsAWrongKeepValueOfANewObjectAndAnOrphan(t *testing.T) {
	out, err := newClub(t, keepingSecret("old", "ture")).diffOf(t, keepingSecret("new", "yes"))

	require.NoError(t, err, out)
	assertWarns(t, out, wrongValue("Secret/club/new", "yes", untilCorrect), wrongValue("Secret/club/old", "ture", untilCorrect))
	assert.Contains(t, out, "1 added, 1 orphaned")
	assert.Contains(t, out, "Secret/old (club) [orphaned - kept: marked with opmodel.dev/keep]")
}

// Another object that cannot be read fails the diff as before, and the value
// is still reported.
func TestDiff_ReportsAWrongKeepValueBesideAFailedRead(t *testing.T) {
	c := newClub(t, keepingSecret("login", "ture")).deny("get", "configmaps")

	out, err := c.diffOf(t, plainSecret("login"), clubObject("v1", "ConfigMap", "club", "settings", ""))

	requireExitCode(t, err, opmexit.ExitPermissionDenied)
	assertWarns(t, out, wrongValue("Secret/club/login", "ture", untilCorrect))
}

func TestDiff_AWrongKeepValueAndTheController(t *testing.T) {
	for name, tc := range map[string]struct{ version, then string }{
		"knows the mark": {"1.7.0", untilCorrect},
		"is older":       {"1.6.0", olderDeletes},
		"cannot be read": {"", anyController},
	} {
		t.Run(name, func(t *testing.T) {
			out, err := newClub(t, keepingSecret("login", "ture"), keepingSecret("old", "ture")).
				managedByController(t, tc.version, true, "").diffOf(t, plainSecret("login"))

			require.NoError(t, err, out)
			assertWarns(t, out, wrongValue("Secret/club/login", "ture", tc.then), wrongValue("Secret/club/old", "ture", tc.then))
		})
	}
}

// Where nothing is marked the version of the controller is not asked for.
func TestDiff_NoReadOfTheControllersVersionWithoutAMark(t *testing.T) {
	c := newClub(t, plainSecret("login"), plainSecret("old")).managedByController(t, "1.6.0", true, "")

	out, err := c.diffOf(t, plainSecret("login"))

	require.NoError(t, err, out)
	assert.Zero(t, c.requests("get", "platforms"))
}
