package kubernetes

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	k8sfake "k8s.io/client-go/kubernetes/fake"
)

// An instance with no resource still has events of its own.
func TestGetModuleEvents_ShowsTheInstanceOwnEvents(t *testing.T) {
	event := &corev1.Event{
		ObjectMeta:     metav1.ObjectMeta{Name: "e1", Namespace: "apps"},
		InvolvedObject: corev1.ObjectReference{Kind: "ModuleInstance", Name: "demo", UID: types.UID("mi-uid")},
		Type:           "Warning", Reason: "RenderFailed",
	}
	client := &Client{Clientset: k8sfake.NewClientset(event)}

	result, err := GetModuleEvents(context.Background(), client, EventsOptions{Namespace: "apps", InstanceName: "demo", InstanceUID: "mi-uid"})

	require.NoError(t, err)
	require.Len(t, result.Events, 1)
	assert.Equal(t, "RenderFailed", result.Events[0].Reason)
}
