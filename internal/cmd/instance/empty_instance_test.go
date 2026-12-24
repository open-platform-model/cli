package instance

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	k8sfake "k8s.io/client-go/kubernetes/fake"

	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
)

// emptyRecord is an instance whose written inventory is empty.
func emptyRecord() *inventory.Record {
	return &inventory.Record{Name: "demo", Namespace: "apps", UID: "mi-uid", Owner: inventory.OwnerCLI,
		Inventory: inventory.Inventory{Revision: 1}}
}

func TestShowInstanceEvents_ListsTheInstanceOwnEvents(t *testing.T) {
	client := &kubernetes.Client{Clientset: k8sfake.NewClientset(&corev1.Event{
		ObjectMeta:     metav1.ObjectMeta{Name: "e1", Namespace: "apps"},
		InvolvedObject: corev1.ObjectReference{Kind: "ModuleInstance", Name: "demo", UID: types.UID("mi-uid")},
		Type:           "Warning", Reason: "RenderFailed",
	})}

	var err error
	out := captureOutput(t, func() {
		err = showInstanceEvents(context.Background(), client, kubernetes.EventsOptions{Namespace: "apps", OutputFormat: output.FormatTable},
			emptyRecord(), nil, false, "demo")
	})

	require.NoError(t, err)
	assert.Contains(t, out, "RenderFailed")
}

func TestShowInstanceTree_AnEmptyInstanceIsNotNotFound(t *testing.T) {
	client, _ := fakeClusterClient()
	var err error
	captureOutput(t, func() {
		err = showInstanceTree(context.Background(), client, emptyRecord(), nil, nil, 2, output.FormatTable, output.InstanceLogger("demo"))
	})
	require.NoError(t, err)
}
