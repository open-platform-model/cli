package apply

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// A port that is named with its number stays beside the one of the module, and
// two ports of one name are not valid. The refusal points to the annotation.
// To name the whole list works.
func TestExecute_ARefusalPointsToTheFieldsThatTheObjectKeeps(t *testing.T) {
	withReleasedCLIVersion(t)
	const byNumber = `.spec.ports[port=8080,protocol="TCP"]`
	const pointer = "the object keeps " + byNumber + ", named in opmodel.dev/unmanaged-fields: look there first"
	rendered := service(80)
	portsOf(rendered)[0].(map[string]any)["protocol"] = "TCP"

	logBuf := captureLog(t)
	cluster := newManagedCluster(t)
	cluster.applyAs(byCLI, rendered)
	cluster.editAs(byEdit, rendered, func(live *unstructured.Unstructured) {
		setPort(8080)(live)
		setUnmanaged(byNumber)(live)
	})

	for _, dryRun := range []bool{true, false} {
		logBuf.Reset()
		require.Error(t, cluster.execute(Options{DryRun: dryRun}, rendered))
		line := logLine(unquoted(logBuf.String()), "ERRO", "Duplicate value")
		assert.Contains(t, line, pointer, logBuf.String())
	}
	assert.Empty(t, cluster.stored(), "the check refuses it before the first write")

	// In a namespace that the apply changes, the check is left out.
	namespace := shop("v1", "Namespace", nil)
	delete(namespace.Object, "spec")
	namespace.SetName("default")
	namespace.SetNamespace("")
	logBuf.Reset()
	require.Error(t, cluster.execute(Options{}, namespace, rendered))
	assert.Contains(t, logLine(unquoted(logBuf.String()), "ERRO", "Duplicate value"), pointer, logBuf.String())

	cluster.editAs(byEdit, rendered, setUnmanaged(".spec.ports"))
	logBuf.Reset()
	require.NoError(t, cluster.execute(Options{}, rendered), logBuf.String())
	cluster.assertPorts(rendered, map[string]int64{"http": 8080})
}

// Without a field that is kept, or with one that has the value of the module,
// the annotation has no part in the refusal.
func TestExecute_ARefusalOfTheModuleAloneNamesNoAnnotation(t *testing.T) {
	withReleasedCLIVersion(t)
	for name, edit := range map[string]func(*unstructured.Unstructured){
		"no annotation":           func(*unstructured.Unstructured) {},
		"the value of the module": setUnmanaged(".spec.replicas"),
	} {
		t.Run(name, func(t *testing.T) {
			logBuf := captureLog(t)
			cluster := newManagedCluster(t)
			cluster.applyAs(byCLI, web(2, "shop:1"))
			cluster.editAs(byEdit, web(2, "shop:1"), edit)
			broken := web(2, "shop:1")
			delete(containersOf(broken)[0].(map[string]any), "image")

			require.Error(t, cluster.execute(Options{}, broken))

			assert.NotEmpty(t, logLine(logBuf.String(), "ERRO", "Required value"), logBuf.String())
			assert.NotContains(t, logBuf.String(), opmlabels.AnnotationUnmanagedFields)
		})
	}
}

// The annotation prune of the namespace is about what the instance removes, and
// named fields are about what it applies. Neither changes the other.
func TestExecute_NamedFieldsInANamespaceThatKeepsOrDeletes(t *testing.T) {
	withReleasedCLIVersion(t)
	for _, prune := range []string{"true", "false"} {
		t.Run(prune, func(t *testing.T) {
			logBuf := captureLog(t)
			namespace := shop("v1", "Namespace", nil)
			delete(namespace.Object, "spec")
			namespace.SetName("default")
			namespace.SetNamespace("")
			namespace.SetAnnotations(map[string]string{opmlabels.AnnotationPrune: prune})
			cluster := manageFields(t, newApplyCluster(recordOf("uuid-1", secretEntry("old")), namespace,
				naming(ownLive("Secret", "default", "old", "uuid-1"), ".data.password")))
			cluster.applyAs(byCLI, web(2, "shop:1"))
			cluster.editAs(byEdit, web(2, "shop:1"), func(live *unstructured.Unstructured) {
				scale(5)(live)
				setUnmanaged(".spec.replicas")(live)
			})

			require.NoError(t, cluster.execute(Options{}, web(2, "shop:2")), logBuf.String())

			cluster.assertWeb(5, "shop:2")
			requireLeaves(t, logBuf.String(), web(2, "shop:2"), ".spec.replicas")
			assert.Equal(t, []string{"secrets/old"}, cluster.deletes(), "named fields protect no object")
			if warning := logLine(logBuf.String(), "WARN", opmlabels.AnnotationPrune); prune == "false" {
				assert.NotEmpty(t, warning, logBuf.String())
			} else {
				assert.Empty(t, warning)
			}
		})
	}
}
