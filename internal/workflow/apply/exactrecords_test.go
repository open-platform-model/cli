package apply

import (
	"context"
	"errors"
	"testing"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/k8s/object"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	k8stesting "k8s.io/client-go/testing"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
)

// A number that cannot be kept stops the apply before anything is written.
func TestExecute_RefusesAValueThatCannotBeKept(t *testing.T) {
	cluster := newApplyCluster()
	req := cluster.request(Options{}, "one")
	req.Result.ValuesError = &object.NumberRangeError{Field: "values.id"}

	err := Execute(context.Background(), req)

	requireExitCode(t, err, opmexit.ExitValidationError)
	assert.Contains(t, err.Error(), "values.id")
	assert.Empty(t, cluster.writes())
}

// keptClusterOf is an instance recorded under "uuid-old" that keeps a claim,
// while the render now has the identity "uuid-1".
func keptClusterOf() *applyCluster {
	old := cliOwnedInstanceWith("demo", "default", configMapEntry("keep"), claimEntry("data"))
	old.Object["status"].(map[string]any)["instanceUUID"] = "uuid-old"
	claim := liveClaim("data")
	labels := claim.GetLabels()
	labels[opmlabels.ModuleInstanceUUID] = "uuid-old"
	labels[opmlabels.ModuleInstanceName] = "demo"
	claim.SetLabels(labels)
	keep := renderedConfigMap("keep")
	return newApplyCluster(old, claim, keep)
}

func claimIdentity(t *testing.T, c *applyCluster) string {
	t.Helper()
	live, err := c.dyn.Tracker().Get(schema.GroupVersionResource{Version: "v1", Resource: "persistentvolumeclaims"}, "default", "data")
	require.NoError(t, err)
	return live.(*unstructured.Unstructured).GetLabels()[opmlabels.ModuleInstanceUUID]
}

func TestExecute_AKeptClaimGetsTheNewIdentity(t *testing.T) {
	withReleasedCLIVersion(t)
	captureLog(t)
	cluster := keptClusterOf()

	require.NoError(t, Execute(context.Background(), cluster.request(Options{}, "keep")))

	assert.Equal(t, "uuid-1", claimIdentity(t, cluster))
}

// Without the right to patch the claim the record keeps the identity the claim
// carries, through any number of changes.
func TestExecute_AClaimThatCannotBePatchedKeepsItsIdentityOnRecord(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	cluster := keptClusterOf()
	cluster.dyn.PrependReactor("patch", "persistentvolumeclaims", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewForbidden(schema.GroupResource{Resource: "persistentvolumeclaims"}, "data", errors.New("RBAC"))
	})
	// The record already follows one change: the claim is two behind.
	req := cluster.request(Options{}, "keep")
	record := cliOwnedInstanceWith("demo", "default", configMapEntry("keep"), claimEntry("data"))
	status := record.Object["status"].(map[string]any)
	status["instanceUUID"], status["previousInstanceUUID"] = "uuid-middle", "uuid-old"
	require.NoError(t, cluster.dyn.Tracker().Update(inventory.ModuleInstanceGVR, record, "default"))

	require.NoError(t, Execute(context.Background(), req))

	written := cluster.writtenDocument(t, "status")["status"].(map[string]any)
	assert.Equal(t, "uuid-old", written["previousInstanceUUID"])
	assert.Contains(t, logBuf.String(), "could not be given the identity")
}
