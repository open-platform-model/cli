package kubernetes

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"

	"github.com/open-platform-model/cli/internal/kubernetes/kubetest"
)

// waitBudget is far longer than a wait that ends at a look takes. The tests
// run in a synctest bubble, so that the time of a wait passes at once.
const waitBudget = 5 * time.Minute

// readings is what the cluster answers to each read of an object, by name. The
// last one stays; nil reads as NotFound.
type readings map[string][]*unstructured.Unstructured

// watchedCluster answers reads from r and counts them by name.
func watchedCluster(r readings) (client *Client, reads map[string]int) {
	reads = map[string]int{}
	dyn := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())
	dyn.PrependReactor("get", "*", func(action k8stesting.Action) (bool, runtime.Object, error) {
		name := action.(k8stesting.GetAction).GetName()
		states := r[name]
		at := min(reads[name], len(states)-1)
		reads[name]++
		if at < 0 || states[at] == nil {
			return true, nil, apierrors.NewNotFound(action.GetResource().GroupResource(), name)
		}
		return true, states[at].DeepCopy(), nil
	})
	return &Client{Resources: kubetest.Resources(), Dynamic: dyn}, reads
}

// healthWait runs WaitHealthy for the objects and returns how long it took.
func healthWait(t *testing.T, client *Client, objs ...*unstructured.Unstructured) (time.Duration, error) {
	t.Helper()
	start := time.Now()
	ctx, cancel := context.WithDeadline(t.Context(), start.Add(waitBudget))
	defer cancel()
	err := WaitHealthy(ctx, client, objs, start)
	return time.Since(start), err
}

func shopJob(name string, conditions ...any) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "batch/v1", "kind": "Job",
		"metadata": map[string]any{"name": name, "namespace": "shop", "uid": "uid-" + name},
		"status":   map[string]any{"conditions": conditions},
	}}
}

func failedJob(name string) *unstructured.Unstructured {
	return shopJob(name,
		map[string]any{"type": "FailureTarget", "status": "True", "reason": "BackoffLimitExceeded"},
		map[string]any{"type": "Failed", "status": "True", "reason": "BackoffLimitExceeded"})
}

func completeJob(name string) *unstructured.Unstructured {
	return shopJob(name, map[string]any{"type": "Complete", "status": "True"})
}

// shopDeployment is the second generation of a Deployment of one replica, of
// which available are there, with the condition Progressing.
func shopDeployment(name string, observed, available int64, progressing, reason string) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "apps/v1", "kind": "Deployment",
		"metadata": map[string]any{"name": name, "namespace": "shop", "generation": int64(2)},
		"spec":     map[string]any{"replicas": int64(1)},
		"status": map[string]any{
			"observedGeneration": observed,
			"replicas":           int64(1), "updatedReplicas": int64(1), "availableReplicas": available,
			"conditions": []any{map[string]any{"type": "Progressing", "status": progressing, "reason": reason}},
		},
	}}
}

func rollingOut(name string) *unstructured.Unstructured {
	return shopDeployment(name, 2, 0, "True", "ReplicaSetUpdated")
}

func rolledOut(name string) *unstructured.Unstructured {
	return shopDeployment(name, 2, 1, "True", "NewReplicaSetAvailable")
}

func stuckDeployment(name string) *unstructured.Unstructured {
	return shopDeployment(name, 2, 0, "False", "ProgressDeadlineExceeded")
}

// failures is what a FailedError names, as "Kind/name: reason".
func failures(t *testing.T, err error) []string {
	t.Helper()
	var failed *FailedError
	require.ErrorAs(t, err, &failed)
	names := make([]string, 0, len(failed.Failed))
	for _, f := range failed.Failed {
		require.NotNil(t, f.Object)
		names = append(names, f.Object.GetKind()+"/"+f.Object.GetName()+": "+f.Reason)
	}
	return names
}

func TestWaitHealthy_EndsAtTheLookThatShowsAFailure(t *testing.T) {
	tests := map[string]struct {
		before, failed *unstructured.Unstructured
		want, message  string
	}{
		"a Job": {
			before: shopJob("x"), failed: failedJob("x"),
			want: "Job/x: JobFailed", message: "Job/x in shop has failed (JobFailed)",
		},
		"a Deployment": {
			before: rollingOut("x"), failed: stuckDeployment("x"),
			want: "Deployment/x: ProgressDeadlineExceeded", message: "Deployment/x in shop has failed (ProgressDeadlineExceeded)",
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				client, reads := watchedCluster(readings{
					"x":   {tt.before, tt.before, tt.failed},
					"web": {rollingOut("web")},
				})

				took, err := healthWait(t, client, tt.before, rollingOut("web"))

				require.Error(t, err)
				assert.Less(t, took, 10*time.Second, "it does not wait until the time is over")
				assert.Equal(t, 3, reads["x"])
				assert.Equal(t, []string{tt.want}, failures(t, err))
				assert.Equal(t, tt.message, err.Error())
			})
		})
	}
}

// The look that finds a failure reads the other objects too, so that one run
// shows all that has to be repaired.
func TestWaitHealthy_NamesAllThatFailed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client, reads := watchedCluster(readings{
			"migrate": {failedJob("migrate")},
			"web":     {rollingOut("web")},
			"seed":    {completeJob("seed")},
			"api":     {stuckDeployment("api")},
		})

		took, err := healthWait(t, client, shopJob("migrate"), rollingOut("web"), shopJob("seed"), rollingOut("api"))

		require.Error(t, err)
		assert.Zero(t, took, "it ends at the first look")
		assert.Equal(t, map[string]int{"migrate": 1, "web": 1, "seed": 1, "api": 1}, reads)
		assert.Equal(t, []string{"Job/migrate: JobFailed", "Deployment/api: ProgressDeadlineExceeded"}, failures(t, err))
		assert.Regexp(t, `Job/migrate in shop.*JobFailed.*Deployment/api in shop.*ProgressDeadlineExceeded`, err.Error())
		assert.NotContains(t, err.Error(), "web")
		assert.NotContains(t, err.Error(), "seed")
	})
}

// A failure counts also when it is the last object that the wait is for, and
// when another one cannot be read.
func TestWaitHealthy_AFailureIsNotHiddenByTheOtherObjects(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client, _ := watchedCluster(readings{"web": {rolledOut("web")}, "migrate": {shopJob("migrate"), failedJob("migrate")}})
		_, err := healthWait(t, client, rollingOut("web"), shopJob("migrate"))
		require.Error(t, err)
		assert.Equal(t, []string{"Job/migrate: JobFailed"}, failures(t, err))
	})
	synctest.Test(t, func(t *testing.T) {
		client, _ := watchedCluster(readings{"migrate": {failedJob("migrate")}})
		client.Dynamic.(*dynamicfake.FakeDynamicClient).PrependReactor("get", "deployments", func(k8stesting.Action) (bool, runtime.Object, error) {
			return true, nil, apierrors.NewServiceUnavailable("it restarts")
		})
		took, err := healthWait(t, client, rollingOut("web"), shopJob("migrate"))
		require.Error(t, err)
		assert.Less(t, took, 10*time.Second)
		assert.Equal(t, []string{"Job/migrate: JobFailed"}, failures(t, err))
	})
}

// None of these is a failure for good, so the wait goes on and ends well when
// the object gets healthy.
func TestWaitHealthy_GoesOnWithoutAFailure(t *testing.T) {
	crashing := shopDeployment("x", 2, 0, "True", "ReplicaSetUpdated")
	require.NoError(t, unstructured.SetNestedField(crashing.Object, int64(1), "status", "unavailableReplicas"))
	retried := shopJob("x")
	require.NoError(t, unstructured.SetNestedField(retried.Object, int64(3), "status", "failed"))
	crashingPod := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "v1", "kind": "Pod",
		"metadata": map[string]any{"name": "x", "namespace": "shop"},
		"status": map[string]any{
			"phase":      "Running",
			"conditions": []any{map[string]any{"type": "Ready", "status": "False"}},
			"containerStatuses": []any{map[string]any{
				"restartCount": int64(7), "state": map[string]any{"waiting": map[string]any{"reason": "CrashLoopBackOff"}},
			}},
		},
	}}
	readyPod := crashingPod.DeepCopy()
	require.NoError(t, unstructured.SetNestedSlice(readyPod.Object,
		[]any{map[string]any{"type": "Ready", "status": "True"}}, "status", "conditions"))

	tests := map[string]struct{ pending, healthy *unstructured.Unstructured }{
		"the report of a stuck Deployment is about the version before": {
			shopDeployment("x", 1, 0, "False", "ProgressDeadlineExceeded"), rolledOut("x"),
		},
		"the pods of a Deployment crash":              {crashing, rolledOut("x")},
		"a pod crashes again and again":               {crashingPod, readyPod},
		"pods of a Job failed and it tries once more": {retried, completeJob("x")},
		"a Job says that it has not failed":           {shopJob("x", map[string]any{"type": "Failed", "status": "False"}), completeJob("x")},
		"a Job is about to fail, and its pods still end": {
			shopJob("x", map[string]any{"type": "FailureTarget", "status": "True"}), completeJob("x"),
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				client, reads := watchedCluster(readings{"x": {tt.pending, tt.pending, tt.pending, tt.healthy}})

				_, err := healthWait(t, client, tt.pending)

				require.NoError(t, err)
				assert.Equal(t, 4, reads["x"])
			})
		})
	}
}

// What ended a wait before still ends it in the same way.
func TestWaitHealthy_EndsAsWaitDoesWithoutAFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client, _ := watchedCluster(readings{"web": {rollingOut("web")}, "seed": {completeJob("seed")}})
		took, err := healthWait(t, client, rollingOut("web"), shopJob("seed"))
		require.EqualError(t, err, "timed out after 5m0s waiting for Deployment/web in shop to become ready")
		assert.Equal(t, waitBudget, took)
	})
	synctest.Test(t, func(t *testing.T) {
		client, _ := watchedCluster(readings{"web": {rollingOut("web"), nil}})
		_, err := healthWait(t, client, rollingOut("web"))
		require.EqualError(t, err, "Deployment/web in shop was applied and has since disappeared")
	})
}

// The waits of other commands go on beside a failure: an install of the
// controller, and a delete, which waits for failed tasks too.
func TestWait_AFailureEndsNoOtherWait(t *testing.T) {
	budget := func(t *testing.T) (context.Context, time.Time) {
		ctx, cancel := context.WithTimeout(t.Context(), waitBudget)
		t.Cleanup(cancel)
		return ctx, time.Now()
	}
	tests := map[string]struct {
		states []*unstructured.Unstructured
		wait   func(t *testing.T, client *Client, obj *unstructured.Unstructured) error
	}{
		"until an object is ready": {
			[]*unstructured.Unstructured{stuckDeployment("x"), stuckDeployment("x"), rolledOut("x")},
			func(t *testing.T, client *Client, obj *unstructured.Unstructured) error {
				ctx, start := budget(t)
				return Wait(ctx, client, []*unstructured.Unstructured{obj}, HealthyPredicate, start)
			},
		},
		"until an object is absent": {
			[]*unstructured.Unstructured{failedJob("x"), failedJob("x"), nil},
			func(t *testing.T, client *Client, obj *unstructured.Unstructured) error {
				ctx, start := budget(t)
				return WaitAbsent(ctx, client, []*unstructured.Unstructured{obj}, start)
			},
		},
		"until a deleted object is gone": {
			[]*unstructured.Unstructured{failedJob("x"), failedJob("x"), nil},
			func(t *testing.T, client *Client, obj *unstructured.Unstructured) error {
				ctx, start := budget(t)
				return WaitDeleted(ctx, client, []DeletedObject{{Entry: k8sinventory.NewEntry(obj), UID: obj.GetUID()}}, start, nil)
			},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				client, reads := watchedCluster(readings{"x": tt.states})
				require.NoError(t, tt.wait(t, client, tt.states[0]))
				assert.Equal(t, 3, reads["x"])
			})
		})
	}
}
