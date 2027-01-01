package apply

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
)

// One object carries both annotations: each keeps what it is about, whoever
// set it, and a second apply changes nothing.
func TestExecute_AMarkAndNamedFieldsOnOneObject(t *testing.T) {
	withReleasedCLIVersion(t)
	const keepField = ".metadata.annotations.opmodel.dev/keep"
	for name, tc := range map[string]struct {
		first, render *unstructured.Unstructured
		byHand        func(*unstructured.Unstructured)
		keep          string
		leaves        []string
		warns         string
	}{
		"both set by hand": {
			first: web(2, "shop:1"), render: keeping(web(2, "shop:2"), "false"),
			byHand: markAnd("true", func(obj *unstructured.Unstructured) { scale(5)(obj); setUnmanaged(".spec.replicas")(obj) }),
			keep:   "true", leaves: []string{".spec.replicas"},
		},
		"the module says both": {
			first: naming(keeping(web(2, "shop:1"), "true"), ".spec.replicas"), render: naming(keeping(web(2, "shop:2"), "true"), ".spec.replicas"),
			byHand: scale(5),
			keep:   "true", leaves: []string{".spec.replicas"},
		},
		"a wrong value of the module, and a mark set by hand": {
			first: naming(web(2, "shop:1"), ".spec.replicas"), render: naming(keeping(web(2, "shop:2"), "False"), ".spec.replicas"),
			byHand: markAnd("true", scale(5)),
			keep:   "true", leaves: []string{".spec.replicas"}, warns: `"False"`,
		},
		"the mark itself is a named field": {
			first: naming(keeping(web(2, "shop:1"), "true"), keepField, ".spec.replicas"), render: naming(keeping(web(2, "shop:2"), "true"), keepField, ".spec.replicas"),
			byHand: markAnd("false", scale(5)),
			keep:   "false", leaves: []string{".spec.replicas", keepField},
		},
	} {
		t.Run(name, func(t *testing.T) {
			logBuf := captureLog(t)
			cluster := newManagedCluster(t)
			cluster.applyAs(byCLI, tc.first)
			cluster.editAs(byEdit, tc.first, tc.byHand)
			check := func() {
				t.Helper()
				requireLeaves(t, logBuf.String(), tc.render, tc.leaves...)
				if tc.warns == "" {
					assert.NotContains(t, logBuf.String(), "WARN")
				} else {
					assert.Contains(t, logLine(logBuf.String(), "WARN", "opmodel.dev/keep"), tc.warns)
				}
				logBuf.Reset()
			}

			require.NoError(t, cluster.dryRun([]*unstructured.Unstructured{tc.render}, tc.render), logBuf.String())
			check()

			require.NoError(t, cluster.execute(Options{}, tc.render), logBuf.String())
			cluster.assertWeb(5, "shop:2")
			assert.Equal(t, tc.keep, cluster.keepValue(tc.render))
			check()

			cluster.unchangedBy(func() {
				require.NoError(t, cluster.execute(Options{}, tc.render), logBuf.String())
			}, tc.render)
			assert.NotEmpty(t, logLine(logBuf.String(), "Deployment/default/shop", "unchanged"), logBuf.String())
			check()
		})
	}
}

// A marked object that an earlier version left behind is none of this
// version, so its health does not count.
func TestExecute_WaitLeavesOutAMarkedObjectOfAnEarlierVersion(t *testing.T) {
	withReleasedCLIVersion(t)
	withItsOwnClock(t, func(t *testing.T) {
		logBuf := captureLog(t)
		job := migrationJob("v1", failedConditions)
		job.SetLabels(map[string]string{"component.opmodel.dev/name": "app", opmlabels.ManagedBy: opmlabels.ManagedByCLI, opmlabels.ModuleInstanceUUID: "uuid-1"})
		cluster := newApplyCluster(
			recordOf("uuid-1", configMapEntry("one"), map[string]any{"group": "batch", "kind": "Job", "namespace": "default", "name": "migrate", "v": "v1", "component": "app"}),
			marked(job), renderedConfigMap("one"))

		stdout, took, err := executeWaiting(t, cluster.request(Options{}, "one"))

		require.NoError(t, err, logBuf.String())
		assert.Less(t, took, 5*time.Second)
		assert.Contains(t, stdout, "Instance healthy")
		assert.NotEmpty(t, logLine(logBuf.String(), "Job/default/migrate", "= kept"), logBuf.String())
		assert.Empty(t, cluster.deletes())
	})
}
