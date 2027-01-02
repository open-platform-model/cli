package kubernetes

import (
	"context"
	"errors"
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
	err := WaitHealthy(ctx, client, objs, start, nil)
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
			"migrate": {shopJob("migrate"), failedJob("migrate")},
			"web":     {rollingOut("web")},
			"seed":    {completeJob("seed")},
			"api":     {rollingOut("api"), stuckDeployment("api")},
		})

		took, err := healthWait(t, client, shopJob("migrate"), rollingOut("web"), shopJob("seed"), rollingOut("api"))

		require.Error(t, err)
		assert.Equal(t, WaitPollInterval, took, "it ends at the second look")
		assert.Equal(t, map[string]int{"migrate": 2, "web": 2, "seed": 1, "api": 2}, reads)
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

// oldReport is the Deployment x, stuck, whose report is still about the generation
// before the apply.
func oldReport() *unstructured.Unstructured {
	return shopDeployment("x", 1, 0, "False", "ProgressDeadlineExceeded")
}

// A report that was there before the apply says nothing about it: the cause can
// be repaired, and Kubernetes takes the report back only later.
func TestWaitHealthy_AnOldReportOfAStuckRolloutIsWaitedOut(t *testing.T) {
	for name, states := range map[string][]*unstructured.Unstructured{
		"it stays until the app is healthy":             {stuckDeployment("x"), stuckDeployment("x"), stuckDeployment("x"), rolledOut("x")},
		"only the number of pods changed":               {oldReport(), stuckDeployment("x"), stuckDeployment("x"), rolledOut("x")},
		"it goes away before the app is healthy":        {oldReport(), stuckDeployment("x"), rollingOut("x"), rolledOut("x")},
		"the first look finds it for the new version":   {stuckDeployment("x"), rollingOut("x"), rollingOut("x"), rolledOut("x")},
		"it stays about the version before for a while": {oldReport(), oldReport(), stuckDeployment("x"), rolledOut("x")},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				client, reads := watchedCluster(readings{"x": states})

				_, err := healthWait(t, client, rollingOut("x"))

				require.NoError(t, err)
				assert.Equal(t, len(states), reads["x"])
			})
		})
	}
}

func TestWaitHealthy_ARolloutThatStaysStuckIsWaitedForUntilTheTimeIsOver(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client, _ := watchedCluster(readings{"x": {oldReport(), stuckDeployment("x")}, "web": {rolledOut("web")}})

		took, err := healthWait(t, client, rollingOut("x"), rollingOut("web"))

		require.EqualError(t, err, "timed out after 5m0s waiting for Deployment/x in shop to become ready")
		assert.Equal(t, waitBudget, took)
	})
}

// Once the report was away, it is news when it comes back.
func TestWaitHealthy_EndsWhenARolloutGetsStuckAgain(t *testing.T) {
	for name, away := range map[string]*unstructured.Unstructured{
		"after it moved on": rollingOut("x"),
		"after the controller of Kubernetes took it back for the version before": shopDeployment("x", 1, 0, "True", "NewReplicaSetCreated"),
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				client, reads := watchedCluster(readings{"x": {stuckDeployment("x"), stuckDeployment("x"), away, stuckDeployment("x")}})

				_, err := healthWait(t, client, rollingOut("x"))

				require.Error(t, err)
				assert.Equal(t, []string{"Deployment/x: ProgressDeadlineExceeded"}, failures(t, err))
				assert.Equal(t, 4, reads["x"])
			})
		})
	}
}

// A Deployment that was only just made has no status at the first look.
func TestWaitHealthy_EndsWhenANewDeploymentGetsStuck(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		made := stuckDeployment("x")
		delete(made.Object, "status")
		client, reads := watchedCluster(readings{"x": {made, stuckDeployment("x")}})

		_, err := healthWait(t, client, made)

		require.Error(t, err)
		assert.Equal(t, []string{"Deployment/x: ProgressDeadlineExceeded"}, failures(t, err))
		assert.Equal(t, 2, reads["x"])
	})
}

// A look that could not read the Deployment did not find it without the report.
func TestWaitHealthy_AFailedReadIsNoLookWithoutTheReport(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client, reads := watchedCluster(readings{"x": {stuckDeployment("x"), stuckDeployment("x"), rolledOut("x")}})
		tries := 0
		client.Dynamic.(*dynamicfake.FakeDynamicClient).PrependReactor("get", "deployments", func(k8stesting.Action) (bool, runtime.Object, error) {
			tries++
			if tries == 1 || tries == 3 {
				return true, nil, apierrors.NewServiceUnavailable("it restarts")
			}
			return false, nil, nil
		})

		_, err := healthWait(t, client, rollingOut("x"))

		require.NoError(t, err)
		assert.Equal(t, 3, reads["x"])
	})
}

// Each Deployment has its own report: that of one is not news because another
// one, here of the same name, was seen without.
func TestWaitHealthy_JudgesTheReportOfEachDeploymentAlone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		inNamespace := func(obj *unstructured.Unstructured, namespace string) *unstructured.Unstructured {
			obj.SetNamespace(namespace)
			return obj
		}
		client, _ := watchedCluster(nil)
		looks := map[string]int{}
		client.Dynamic.(*dynamicfake.FakeDynamicClient).PrependReactor("get", "deployments", func(action k8stesting.Action) (bool, runtime.Object, error) {
			namespace := action.GetNamespace()
			looks[namespace]++
			if namespace == "fresh" && looks[namespace] < 4 {
				return true, inNamespace(rollingOut("x"), namespace), nil
			}
			return true, inNamespace(stuckDeployment("x"), namespace), nil
		})

		_, err := healthWait(t, client, inNamespace(rollingOut("x"), "fresh"), inNamespace(rollingOut("x"), "old"))

		require.EqualError(t, err, "Deployment/x in fresh has failed (ProgressDeadlineExceeded)")
		assert.Equal(t, map[string]int{"fresh": 4, "old": 4}, looks)
	})
}

// A task does not recover, so its failure counts from the first look on, and
// the error does not name the old report beside it.
func TestWaitHealthy_ATaskThatHadFailedBeforeEndsItAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client, _ := watchedCluster(readings{"migrate": {failedJob("migrate")}, "api": {stuckDeployment("api")}})

		took, err := healthWait(t, client, rollingOut("api"), shopJob("migrate"))

		require.EqualError(t, err, "Job/migrate in shop has failed (JobFailed)")
		assert.Zero(t, took)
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

// An object that was healthy is read again at each look, so the wait ends well
// only when all objects are healthy at the same one.
func TestWaitHealthy_AnObjectThatBreaksWhileAnotherIsSlowCounts(t *testing.T) {
	for name, tt := range map[string]struct {
		web     []*unstructured.Unstructured
		wantErr string
	}{
		"it stays broken": {
			web:     []*unstructured.Unstructured{rolledOut("web"), rollingOut("web")},
			wantErr: "timed out after 5m0s waiting for Deployment/web in shop to become ready",
		},
		"it gets stuck": {
			web:     []*unstructured.Unstructured{rolledOut("web"), stuckDeployment("web")},
			wantErr: "Deployment/web in shop has failed (ProgressDeadlineExceeded)",
		},
		"it recovers": {
			web: []*unstructured.Unstructured{rolledOut("web"), rollingOut("web"), rollingOut("web"), rollingOut("web"), rolledOut("web")},
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				client, reads := watchedCluster(readings{"web": tt.web, "slow": {shopJob("slow"), shopJob("slow"), completeJob("slow")}})

				_, err := healthWait(t, client, rollingOut("web"), shopJob("slow"))

				if tt.wantErr != "" {
					require.EqualError(t, err, tt.wantErr)
					return
				}
				require.NoError(t, err)
				assert.Equal(t, 5, reads["web"])
				assert.Equal(t, 3, reads["slow"], "a completed task is not read again")
			})
		})
	}
}

// A task that was seen complete may be cleaned up before the others are
// healthy. One that is gone without that is reported, as any other object.
func TestWaitHealthy_ATaskThatIsCleanedUpWhileItWaits(t *testing.T) {
	slow := []*unstructured.Unstructured{rollingOut("web"), rollingOut("web"), rollingOut("web"), rolledOut("web")}
	synctest.Test(t, func(t *testing.T) {
		client, _ := watchedCluster(readings{"web": slow, "seed": {completeJob("seed"), nil}})
		took, err := healthWait(t, client, rollingOut("web"), shopJob("seed"))
		require.NoError(t, err)
		assert.Less(t, took, 10*time.Second)
	})
	synctest.Test(t, func(t *testing.T) {
		client, _ := watchedCluster(readings{"web": slow, "seed": {shopJob("seed"), nil}})
		took, err := healthWait(t, client, rollingOut("web"), shopJob("seed"))
		require.EqualError(t, err, "Job/seed in shop was applied and has since disappeared")
		assert.Less(t, took, 10*time.Second)
	})
}

// The objects count only as long as they are those of the caller.
func TestWaitHealthy_AsksWhetherTheObjectsStillStand(t *testing.T) {
	unreadable := errors.New("no answer")
	for name, tt := range map[string]struct {
		web     []*unstructured.Unstructured
		stands  func(look int) error
		wantErr string
		looks   int
	}{
		"they do": {
			web: []*unstructured.Unstructured{rolledOut("web")}, stands: func(int) error { return nil }, looks: 1,
		},
		"replaced, and healthy": {
			web:     []*unstructured.Unstructured{rollingOut("web"), rolledOut("web")},
			stands:  func(look int) error { return replacedAt(look, 2) },
			wantErr: "replaced", looks: 2,
		},
		"replaced, and failed": {
			web:     []*unstructured.Unstructured{rollingOut("web"), stuckDeployment("web")},
			stands:  func(look int) error { return replacedAt(look, 2) },
			wantErr: "replaced", looks: 2,
		},
		"replaced by a version without the object": {
			web:     []*unstructured.Unstructured{rollingOut("web"), nil},
			stands:  func(look int) error { return replacedAt(look, 2) },
			wantErr: "replaced", looks: 2,
		},
		"not known at first": {
			web: []*unstructured.Unstructured{rolledOut("web")},
			stands: func(look int) error {
				if look < 3 {
					return unreadable
				}
				return nil
			},
			looks: 3,
		},
		"never known": {
			web:     []*unstructured.Unstructured{rolledOut("web")},
			stands:  func(int) error { return unreadable },
			wantErr: "timed out after 5m0s: no answer",
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				client, _ := watchedCluster(readings{"web": tt.web})
				start, looks := time.Now(), 0
				ctx, cancel := context.WithDeadline(t.Context(), start.Add(waitBudget))
				defer cancel()

				err := WaitHealthy(ctx, client, []*unstructured.Unstructured{rollingOut("web")}, start, func(context.Context) error {
					looks++
					return tt.stands(looks)
				})

				if tt.wantErr != "" {
					require.EqualError(t, err, tt.wantErr)
				} else {
					require.NoError(t, err)
				}
				if tt.looks > 0 {
					assert.Equal(t, tt.looks, looks)
				}
			})
		})
	}
}

func replacedAt(look, at int) error {
	if look < at {
		return nil
	}
	return &HealthUnknownError{Message: "replaced"}
}

// A look that the end of the time cuts off did not reach all objects. Only
// what the last whole look found is named.
func TestWaitHealthy_ALookThatIsCutOffNamesNoHealthyObject(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		inner, _ := watchedCluster(readings{"slow": {rollingOut("slow")}, "web": {rolledOut("web")}, "api": {rolledOut("api")}})
		start := time.Now()
		ctx, cancel := context.WithDeadline(t.Context(), start.Add(5*time.Second))
		defer cancel()
		inner.Dynamic.(*dynamicfake.FakeDynamicClient).PrependReactor("get", "*", func(k8stesting.Action) (bool, runtime.Object, error) {
			time.Sleep(700 * time.Millisecond) // the cluster is slow
			if ctx.Err() != nil {
				return true, nil, ctx.Err()
			}
			return false, nil, nil
		})

		err := WaitHealthy(ctx, inner, []*unstructured.Unstructured{rollingOut("slow"), rollingOut("web"), rollingOut("api")}, start, nil)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "waiting for Deployment/slow in shop to become ready")
	})
}

// The library judges these. The cases hold what the command promises of it.
func TestHealthyPredicate_CustomResources(t *testing.T) {
	resource := func(apiVersion, kind, ready string, observed int64) *unstructured.Unstructured {
		return &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": apiVersion, "kind": kind,
			"metadata": map[string]any{"name": "x", "namespace": "shop", "generation": int64(2)},
			"status": map[string]any{
				"observedGeneration": observed,
				"conditions":         []any{map[string]any{"type": "Ready", "status": ready}},
			},
		}}
	}
	assert.True(t, HealthyPredicate(resource("example.com/v1", "Widget", "True", 2)))
	assert.False(t, HealthyPredicate(resource("example.com/v1", "Widget", "True", 1)), "the status is about an earlier generation")
	assert.False(t, HealthyPredicate(resource("serving.knative.dev/v1", "Service", "False", 2)), "no Service of Kubernetes")
	assert.True(t, HealthyPredicate(resource("serving.knative.dev/v1", "Service", "True", 2)))
}
