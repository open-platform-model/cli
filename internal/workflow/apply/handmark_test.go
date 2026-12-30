package apply

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	"github.com/open-platform-model/cli/internal/kubernetes/kubetest"
	"github.com/open-platform-model/cli/internal/output"
)

// colored is the Secret "db" as the module renders it, with one value and the
// keep annotation.
func colored(color, keep string) *unstructured.Unstructured {
	obj := keeping(demoSecret("db"), keep)
	obj.Object["data"] = map[string]any{"color": color}
	return obj
}

// servingSecrets holds objs and applies a Secret with the field ownership of
// the API server.
func servingSecrets(objs ...*unstructured.Unstructured) *applyCluster {
	c := newApplyCluster(objs...)
	c.dyn.PrependReactor("patch", "secrets", kubetest.ServerSideApply(c.dyn.Tracker()))
	return c
}

// db is the Secret "db" as the cluster holds it.
func (c *applyCluster) db(t *testing.T) *unstructured.Unstructured {
	t.Helper()
	got, err := c.dyn.Tracker().Get(secretGVR, "default", "db")
	require.NoError(t, err)
	return got.(*unstructured.Unstructured)
}

// annotate sets the keep annotation of the Secret "db" as a person does.
func (c *applyCluster) annotate(t *testing.T, value string) {
	t.Helper()
	require.NoError(t, c.dyn.Tracker().Update(secretGVR, kubetest.Annotated(t, c.db(t), opmlabels.AnnotationKeep, value), "default"))
}

// execute runs an apply that renders objs beside the ConfigMap "keep", and
// returns what it logs.
func (c *applyCluster) execute(t *testing.T, opts Options, objs ...*unstructured.Unstructured) string {
	t.Helper()
	logBuf := captureLog(t)
	captureStdout(t, func() {
		require.NoError(t, Execute(context.Background(), c.rendering(opts, objs...)))
	})
	return logBuf.String()
}

// A person marks an object whose module says "false". Each apply after it
// leaves the mark, and a version without the object keeps the object.
func TestExecute_AMarkSetByHandStays(t *testing.T) {
	withReleasedCLIVersion(t)
	cluster := servingSecrets()
	cluster.execute(t, Options{}, colored("red", "false"))
	cluster.annotate(t, "true")

	preview := cluster.execute(t, Options{DryRun: true}, colored("red", "false"))
	assert.Equal(t, 1, linesWith(preview, "Secret/default/db", output.StatusUnchanged), preview)

	changed := cluster.execute(t, Options{}, colored("blue", "false"))
	assert.Equal(t, 1, linesWith(changed, "Secret/default/db", output.StatusConfigured), changed)
	assert.Equal(t, map[string]any{"color": "blue"}, cluster.db(t).Object["data"])
	assert.Equal(t, "true", cluster.db(t).GetAnnotations()[opmlabels.AnnotationKeep])

	again := cluster.execute(t, Options{}, colored("blue", "false"))
	assert.Equal(t, 1, linesWith(again, "Secret/default/db", output.StatusUnchanged), again)
	assert.Equal(t, "true", cluster.db(t).GetAnnotations()[opmlabels.AnnotationKeep])

	gone := cluster.execute(t, Options{})
	assert.Equal(t, 1, linesWith(gone, "Secret/default/db", "= kept"), gone)
	assert.Empty(t, cluster.deletes())
}

// The mark of an earlier version goes with the version that says "false", and
// the object goes with the version that no longer has it.
func TestExecute_TheMarkOfTheModuleIsTakenOff(t *testing.T) {
	withReleasedCLIVersion(t)
	cluster := servingSecrets()
	cluster.execute(t, Options{}, colored("red", "true"))

	cluster.execute(t, Options{}, colored("red", "false"))
	assert.Equal(t, "false", cluster.db(t).GetAnnotations()[opmlabels.AnnotationKeep])

	cluster.execute(t, Options{})
	assert.Equal(t, []string{"secrets/db"}, cluster.deletes())
}

// A wrong value set by hand stays too, and each run reports it.
func TestExecute_AWrongValueSetByHandStays(t *testing.T) {
	runBoth(t, func(t *testing.T, dryRun bool) {
		cluster := servingSecrets()
		cluster.execute(t, Options{}, colored("red", "false"))
		cluster.annotate(t, "ture")

		log := cluster.execute(t, Options{DryRun: dryRun}, colored("blue", "false"))

		assertReports(t, log, wrongValue("Secret/default/db", "ture", untilCorrect))
		assert.Equal(t, "ture", cluster.db(t).GetAnnotations()[opmlabels.AnnotationKeep])
	})
}
