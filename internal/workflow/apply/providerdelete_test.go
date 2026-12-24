package apply

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/cli/internal/inventory"
)

// A controller that does not know the force annotation holds the claim: its
// condition says what blocks, for the wait message of the delete.
func TestHeldMessage_ReadsTheClaimCondition(t *testing.T) {
	claim := claimObject("default.demo")
	claim.Object["status"] = map[string]any{"conditions": []any{
		map[string]any{"type": "Ready", "status": "False", "reason": "DependentsRemain", "message": "Deletion blocked: prov/co"},
	}}
	cluster := newApplyCluster(claim)

	held := HeldMessage(context.Background(), cluster.client, &inventory.Record{Name: "demo", Namespace: "default"}, []*unstructured.Unstructured{claim})

	assert.Equal(t, "Deletion blocked: prov/co", held)
}
