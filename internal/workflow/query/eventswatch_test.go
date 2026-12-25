package query

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/watch"
	k8sfake "k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/open-platform-model/cli/internal/kubernetes"
)

// Watch shows the events of objects that start after it: the ReplicaSet and
// pod of a rollout and a task created again, and none of another app's.
func TestWatchEvents_FollowsLaterObjects(t *testing.T) {
	owned := func(kind, name, uid string) []metav1.OwnerReference {
		return []metav1.OwnerReference{{Kind: kind, Name: name, UID: types.UID(uid)}}
	}
	meta := func(name, uid string, owners []metav1.OwnerReference) metav1.ObjectMeta {
		return metav1.ObjectMeta{Name: name, Namespace: "apps", UID: types.UID(uid), OwnerReferences: owners}
	}
	clientset := k8sfake.NewClientset()
	events := watch.NewFake()
	clientset.PrependWatchReactor("events", k8stesting.DefaultWatchReactor(events, nil))

	object := func(apiVersion, kind, name, uid string) *unstructured.Unstructured {
		o := &unstructured.Unstructured{}
		o.SetAPIVersion(apiVersion)
		o.SetKind(kind)
		o.SetName(name)
		o.SetNamespace("apps")
		o.SetUID(types.UID(uid))
		return o
	}
	opts := kubernetes.EventsOptions{Namespace: "apps", InventoryLive: []*unstructured.Unstructured{
		object("apps/v1", "Deployment", "web", "deploy"), object("batch/v1", "Job", "migrate", "job-old"),
	}}

	event := func(kind, name, uid, reason string) *corev1.Event {
		return &corev1.Event{
			ObjectMeta:     metav1.ObjectMeta{Name: reason, Namespace: "apps"},
			InvolvedObject: corev1.ObjectReference{Kind: kind, Name: name, UID: types.UID(uid)},
			Reason:         reason,
		}
	}
	done := make(chan error, 1)
	out := captureStdout(t, func() {
		go func() {
			done <- WatchEvents(context.Background(), &kubernetes.Client{Clientset: clientset}, opts, "demo")
		}()
		// The objects appear only now, after the watch has started. A send
		// on the fake watcher returns once the watch loop has taken it.
		events.Add(event("Deployment", "web", "deploy", "Started"))
		ctx := context.Background()
		_, err := clientset.AppsV1().ReplicaSets("apps").Create(ctx, &appsv1.ReplicaSet{ObjectMeta: meta("web-2", "rs2", owned("Deployment", "web", "deploy"))}, metav1.CreateOptions{})
		require.NoError(t, err)
		for _, pod := range []*corev1.Pod{
			{ObjectMeta: meta("web-2-a", "pod2", owned("ReplicaSet", "web-2", "rs2"))},
			{ObjectMeta: meta("migrate-b", "pod3", owned("Job", "migrate", "job-new"))},
			{ObjectMeta: meta("other-a", "pod4", owned("ReplicaSet", "other", "rs9"))},
		} {
			_, err = clientset.CoreV1().Pods("apps").Create(ctx, pod, metav1.CreateOptions{})
			require.NoError(t, err)
		}
		_, err = clientset.BatchV1().Jobs("apps").Create(ctx, &batchv1.Job{ObjectMeta: meta("migrate", "job-new", nil)}, metav1.CreateOptions{})
		require.NoError(t, err)
		events.Add(event("Pod", "web-2-a", "pod2", "ImagePullBackOff"))
		events.Add(event("ReplicaSet", "web-2", "rs2", "SuccessfulCreate"))
		events.Add(event("Pod", "migrate-b", "pod3", "Scheduled"))
		events.Add(event("Job", "migrate", "job-new", "Completed"))
		events.Add(event("Pod", "other-a", "pod4", "ForeignEvent"))
		events.Stop()
		require.NoError(t, <-done)
	})

	for _, reason := range []string{"Started", "ImagePullBackOff", "SuccessfulCreate", "Scheduled", "Completed"} {
		assert.Contains(t, out, reason)
	}
	assert.NotContains(t, out, "ForeignEvent")
}
