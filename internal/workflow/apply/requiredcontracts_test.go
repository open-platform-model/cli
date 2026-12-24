package apply

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	k8stesting "k8s.io/client-go/testing"
)

const (
	backupContract  = "opmodel.dev/catalogs/opm/traits/backup@v4"
	restoreContract = "opmodel.dev/catalogs/opm/traits/restore@v4"
)

// statusWritten is the status document of the last status write.
func (c *applyCluster) statusWritten(t *testing.T) map[string]any {
	t.Helper()
	var out map[string]any
	for _, a := range c.dyn.Actions() {
		patch, ok := a.(k8stesting.PatchAction)
		if !ok || a.GetSubresource() != "status" {
			continue
		}
		var body map[string]any
		require.NoError(t, json.Unmarshal(patch.GetPatch(), &body))
		out, _ = body["status"].(map[string]any)
	}
	require.NotNil(t, out, "a status write was issued")
	return out
}

// clusterWithContractsField is a cluster whose ModuleInstance CRD has
// status.requiredContracts.
func clusterWithContractsField(t *testing.T) *applyCluster {
	t.Helper()
	cluster := newApplyCluster()
	crd := makeModuleInstanceCRD(true, true)
	version := crd.Object["spec"].(map[string]any)["versions"].([]any)[0].(map[string]any)
	require.NoError(t, unstructured.SetNestedField(version, "array",
		"schema", "openAPIV3Schema", "properties", "status", "properties", "requiredContracts", "type"))
	require.NoError(t, unstructured.SetNestedSlice(crd.Object, []any{version}, "spec", "versions"))
	require.NoError(t, cluster.dyn.Tracker().Update(crdGVR, crd, ""))
	return cluster
}

func TestExecute_RecordsRequiredContracts(t *testing.T) {
	cases := map[string]struct {
		required []string
		want     []any
	}{
		"contracts":  {required: []string{backupContract, restoreContract}, want: []any{backupContract, restoreContract}},
		"empty list": {required: []string{}, want: []any{}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			withReleasedCLIVersion(t)
			captureLog(t)
			cluster := clusterWithContractsField(t)
			req := cluster.request(Options{}, "app")
			req.Result.RequiredContracts = c.required

			require.NoError(t, Execute(context.Background(), req))

			assert.Equal(t, c.want, cluster.statusWritten(t)["requiredContracts"])
		})
	}
}

func TestExecute_CRDWithoutRequiredContractsIsNotWritten(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	cluster := newApplyCluster()
	req := cluster.request(Options{}, "app")
	req.Result.RequiredContracts = []string{backupContract}

	require.NoError(t, Execute(context.Background(), req))

	assert.NotContains(t, cluster.statusWritten(t), "requiredContracts")
	assert.Contains(t, logBuf.String(), "status.requiredContracts")
}
