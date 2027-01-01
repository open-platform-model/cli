package apply

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes/kubetest"
)

var (
	jobGVR           = schema.GroupVersionResource{Group: "batch", Version: "v1", Resource: "jobs"}
	failedConditions = []any{map[string]any{"type": "Failed", "status": "True", "reason": "BackoffLimitExceeded"}}
)

const taskHasFailed = `instance "demo" was applied but is not healthy: Job/migrate in default has failed (JobFailed)
The resources are in place. Inspect them with:
  opm instance status demo -n default
A failed task that did not change does not run again at the next apply. Repair the cause, delete the task and apply again. This deletes the task and its pods, and no data of the app:
  kubectl delete job migrate -n default`

// executeWaiting applies with --wait in a bubble with its own clock, and
// returns what the command printed as its result and how long it took.
func executeWaiting(t *testing.T, req Request) (stdout string, took time.Duration, err error) {
	t.Helper()
	req.Options.Wait, req.Options.Timeout = true, 5*time.Minute
	start := time.Now()
	stdout = captureStdout(t, func() { err = Execute(context.Background(), req) })
	return stdout, time.Since(start), err
}

// changesAfterTheApply lets the live Job get the conditions at the second look
// of the wait, which is the first thing that reads it after the record of the
// apply is written.
func changesAfterTheApply(t *testing.T, cluster *applyCluster, conditions []any) {
	t.Helper()
	recorded, looks := false, 0
	cluster.dyn.PrependReactor("patch", "moduleinstances", func(action k8stesting.Action) (bool, runtime.Object, error) {
		recorded = recorded || action.GetSubresource() == "status"
		return false, nil, nil
	})
	cluster.dyn.PrependReactor("get", "jobs", func(k8stesting.Action) (bool, runtime.Object, error) {
		if recorded {
			looks++
		}
		if looks == 2 {
			require.NoError(t, cluster.dyn.Tracker().Update(jobGVR, migrationJob("v2", conditions), "default"))
		}
		return false, nil, nil
	})
}

// acceptedJobCluster holds the Job and takes its apply, as the API server does
// when nothing in it changed.
func acceptedJobCluster(live *unstructured.Unstructured) *applyCluster {
	cluster := newApplyCluster(cliOwnedInstance("demo", "default"), live)
	cluster.dyn.PrependReactor("patch", "jobs", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, live.DeepCopy(), nil
	})
	return cluster
}

func TestExecute_WaitEndsAtOnceWhenAnAppliedTaskFails(t *testing.T) {
	withReleasedCLIVersion(t)
	withItsOwnClock(t, func(t *testing.T) {
		captureLog(t)
		cluster := acceptedJobCluster(migrationJob("v2", nil))
		changesAfterTheApply(t, cluster, failedConditions)

		stdout, took, err := executeWaiting(t, jobRequest(cluster, Options{}))

		requireExitCode(t, err, opmexit.ExitGeneralError)
		assert.Equal(t, taskHasFailed, err.Error())
		assert.Less(t, took, 10*time.Second, "it does not wait until the time is over")
		assert.NotContains(t, stdout, "healthy")
		assert.NotEmpty(t, cluster.writtenDocument(t, "status"), "the apply is recorded")
	})
}

// stuckAPI is the Deployment api past its progress deadline.
func stuckAPI(t *testing.T) *unstructured.Unstructured {
	t.Helper()
	obj := waitDeployment("api", 2, 1, 1)
	require.NoError(t, unstructured.SetNestedSlice(obj.Object, []any{
		map[string]any{"type": "Progressing", "status": "False", "reason": "ProgressDeadlineExceeded"},
	}, "status", "conditions"))
	return obj
}

// atLook stores objs in the cluster of req right before the Deployment api is
// read for the given time.
func atLook(t *testing.T, req Request, look int, objs ...*unstructured.Unstructured) {
	t.Helper()
	dyn := req.K8sClient.Dynamic.(*dynamicfake.FakeDynamicClient)
	looks := 0
	dyn.PrependReactor("get", "deployments", func(action k8stesting.Action) (bool, runtime.Object, error) {
		if action.(k8stesting.GetAction).GetName() != "api" {
			return false, nil, nil
		}
		looks++
		if looks == look {
			for _, obj := range objs {
				require.NoError(t, dyn.Tracker().Update(kubetest.GVR(obj), obj, obj.GetNamespace()))
			}
		}
		return false, nil, nil
	})
}

// A rollout that was stuck before the apply is waited for: the command ends
// well when it gets healthy, and names it when the time is over.
func TestWaitForHealthy_AnOldReportOfAStuckRollout(t *testing.T) {
	for name, healthy := range map[string]bool{"gets healthy": true, "stays": false} {
		t.Run(name, func(t *testing.T) {
			withItsOwnClock(t, func(t *testing.T) {
				captureLog(t)
				objects := []*unstructured.Unstructured{stuckAPI(t)}
				req := waitRequest(t, objects, objects, 5*time.Minute)
				if healthy {
					atLook(t, req, 10, waitDeployment("api", 2, 2, 2))
				}
				start := time.Now()

				err := waitForHealthy(context.Background(), req, objects, req.Options.Timeout, req.Log)

				if healthy {
					require.NoError(t, err)
					return
				}
				requireExitCode(t, err, opmexit.ExitGeneralError)
				assert.Equal(t, 5*time.Minute, time.Since(start))
				assert.Contains(t, err.Error(), "Deployment/api in demo")
				assert.NotContains(t, err.Error(), "has failed")
			})
		})
	}
}

// One error names all that has failed, and what only takes its time is not
// among it.
func TestWaitForHealthy_NamesEachFailure(t *testing.T) {
	withItsOwnClock(t, func(t *testing.T) {
		captureLog(t)
		objects := []*unstructured.Unstructured{waitDeployment("web", 2, 1, 1), waitDeployment("api", 2, 1, 1), migrationJob("v1", nil)}
		req := waitRequest(t, objects, objects, 5*time.Minute)
		atLook(t, req, 2, stuckAPI(t), migrationJob("v1", failedConditions))
		start := time.Now()

		err := waitForHealthy(context.Background(), req, objects, req.Options.Timeout, req.Log)

		requireExitCode(t, err, opmexit.ExitGeneralError)
		assert.Less(t, time.Since(start), 10*time.Second)
		for _, want := range []string{
			`Deployment/api in demo.*ProgressDeadlineExceeded`, `Job/migrate in default.*JobFailed`, `opm instance status podinfo -n demo`,
			`\n  kubectl delete job migrate -n default$`,
		} {
			assert.Regexp(t, want, err.Error())
		}
		assert.NotContains(t, err.Error(), "Deployment/web")
	})
}

// The apply leaves a task alone that did not change. It is an object of the
// applied version all the same, so its end decides too.
func TestExecute_WaitCoversATaskLeftUnchanged(t *testing.T) {
	withReleasedCLIVersion(t)
	tests := map[string]struct {
		live, later []any
		configMaps  []string
		fails       bool
	}{
		"it has failed":                             {live: failedConditions, fails: true},
		"it has failed, and the rest is healthy":    {live: failedConditions, configMaps: []string{"one"}, fails: true},
		"it still runs, and fails then":             {later: failedConditions, fails: true},
		"it has succeeded":                          {live: finishedConditions},
		"it has succeeded, and the rest is healthy": {live: finishedConditions, configMaps: []string{"one"}},
		"it still runs, and succeeds then":          {later: finishedConditions},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			withItsOwnClock(t, func(t *testing.T) {
				captureLog(t)
				cluster := jobCluster(t, migrationJob("mirrored/v2", tt.live))
				recordingTasks(t, cluster, migrationJob("v2", nil))
				if tt.later != nil {
					changesAfterTheApply(t, cluster, tt.later)
				}
				req := jobRequest(cluster, Options{})
				for _, cm := range tt.configMaps {
					require.NoError(t, cluster.dyn.Tracker().Add(renderedConfigMap(cm)))
					req.Result.Resources = append(req.Result.Resources, renderedConfigMap(cm))
				}

				stdout, took, err := executeWaiting(t, req)

				assert.Less(t, took, 10*time.Second)
				assert.NotContains(t, cluster.stored(), "patch jobs migrate", "the task is left alone")
				assert.Empty(t, cluster.deletes())
				if tt.fails {
					requireExitCode(t, err, opmexit.ExitGeneralError)
					assert.Equal(t, taskHasFailed, err.Error())
					assert.NotContains(t, stdout, "Instance healthy")
					return
				}
				require.NoError(t, err)
				assert.Contains(t, stdout, "Instance healthy")
			})
		})
	}
}

// A task that is gone because its time to live is over ran to its end. To wait
// for it would report it as disappeared.
func TestExecute_WaitLeavesOutATaskThatWasCleanedUp(t *testing.T) {
	withReleasedCLIVersion(t)
	for name, configMaps := range map[string][]string{"nothing else": nil, "beside another object": {"one"}} {
		t.Run(name, func(t *testing.T) {
			withItsOwnClock(t, func(t *testing.T) {
				captureLog(t)
				job := migrationJob("v2", nil)
				require.NoError(t, unstructured.SetNestedField(job.Object, int64(100), "spec", "ttlSecondsAfterFinished"))
				cluster := newApplyCluster(cliOwnedInstance("demo", "default"))
				recordingTasks(t, cluster, job)
				req := cluster.request(Options{}, configMaps...)
				req.Result.Resources = append(req.Result.Resources, job)
				for _, cm := range configMaps {
					require.NoError(t, cluster.dyn.Tracker().Add(renderedConfigMap(cm)))
				}

				_, took, err := executeWaiting(t, req)

				require.NoError(t, err)
				assert.Zero(t, took)
				assert.NotContains(t, cluster.stored(), "patch jobs migrate", "the task does not run again")
			})
		})
	}
}

// Without --wait nobody asks for the health, and a dry run has none to wait for.
func TestExecute_AFailedUnchangedTaskStopsNothingWithoutAWait(t *testing.T) {
	withReleasedCLIVersion(t)
	for name, opts := range map[string]Options{
		"without --wait": {Timeout: time.Second},
		"dry run":        {Wait: true, DryRun: true, Timeout: time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			captureLog(t)
			cluster := jobCluster(t, migrationJob("mirrored/v2", failedConditions))
			recordingTasks(t, cluster, migrationJob("v2", nil))

			require.NoError(t, Execute(context.Background(), jobRequest(cluster, opts)))
		})
	}
}

// Another command can apply the instance while this one waits. What runs then
// says nothing about the version of this one.
func TestExecute_WaitEndsWhenAnotherVersionIsApplied(t *testing.T) {
	withReleasedCLIVersion(t)
	const digest = "sha256:mine"
	record := func(change func(rec *unstructured.Unstructured)) *unstructured.Unstructured {
		rec := cliOwnedInstance("demo", "default", "one")
		require.NoError(t, unstructured.SetNestedField(rec.Object, digest, "status", "lastAppliedRenderDigest"))
		if change != nil {
			change(rec)
		}
		return rec
	}
	for name, tt := range map[string]struct {
		change func(rec *unstructured.Unstructured)
		gone   bool
		want   string
	}{
		"another render": {
			change: func(rec *unstructured.Unstructured) {
				require.NoError(t, unstructured.SetNestedField(rec.Object, "sha256:other", "status", "lastAppliedRenderDigest"))
			},
			want: "its spec was changed again",
		},
		"it went to the controller": {
			change: func(rec *unstructured.Unstructured) {
				require.NoError(t, unstructured.SetNestedField(rec.Object, inventory.OwnerController, "spec", "owner"))
			},
			want: "its spec was changed again",
		},
		"it is being deleted": {
			change: func(rec *unstructured.Unstructured) {
				now := metav1.Now()
				rec.SetDeletionTimestamp(&now)
			},
			want: "being deleted",
		},
		"it is gone":                          {gone: true, want: "was deleted"},
		"the same render once more":           {},
		"the instance cannot be read for now": {},
	} {
		t.Run(name, func(t *testing.T) {
			withItsOwnClock(t, func(t *testing.T) {
				captureLog(t)
				cluster := newApplyCluster(cliOwnedInstance("demo", "default"), waitDeployment("api", 1, 1, 1))
				recorded, looks := false, 0
				cluster.dyn.PrependReactor("patch", "moduleinstances", func(action k8stesting.Action) (bool, runtime.Object, error) {
					recorded = recorded || action.GetSubresource() == "status"
					return false, nil, nil
				})
				cluster.dyn.PrependReactor("get", "moduleinstances", func(k8stesting.Action) (bool, runtime.Object, error) {
					if !recorded {
						return false, nil, nil
					}
					looks++
					switch {
					case name == "the instance cannot be read for now" && looks < 4:
						return true, nil, errors.New("no answer")
					case looks < 2:
						return true, record(nil), nil
					case tt.gone:
						return true, nil, apierrors.NewNotFound(moduleInstanceGR, "demo")
					}
					return true, record(tt.change), nil
				})
				// The task ends at the fourth look, and the version that runs then
				// is healthy.
				tasks := 0
				cluster.dyn.PrependReactor("get", "jobs", func(k8stesting.Action) (bool, runtime.Object, error) {
					if !recorded {
						return false, nil, nil
					}
					tasks++
					if tasks < 4 {
						return true, migrationJob("v2", nil), nil
					}
					return true, migrationJob("v2", finishedConditions), nil
				})
				cluster.dyn.PrependReactor("patch", "jobs", func(k8stesting.Action) (bool, runtime.Object, error) {
					return true, migrationJob("v2", nil), nil
				})
				req := jobRequest(cluster, Options{})
				req.Result.RenderDigest = digest

				stdout, took, err := executeWaiting(t, req)

				assert.Less(t, took, 15*time.Second)
				if tt.want == "" {
					require.NoError(t, err)
					assert.Contains(t, stdout, "Instance healthy")
					return
				}
				requireExitCode(t, err, opmexit.ExitGeneralError)
				assert.Contains(t, err.Error(), tt.want)
				assert.Contains(t, err.Error(), "the health of this version is not known")
				assert.Contains(t, err.Error(), "opm instance status demo -n default")
				assert.NotContains(t, stdout, "healthy")
			})
		})
	}
}

// The next apply takes a task that the cluster cleans up as finished when it
// is gone. So the advice is to change it, and that runs it again.
func TestExecute_AFailedTaskThatIsCleanedUpRunsAgainWhenItChanges(t *testing.T) {
	withReleasedCLIVersion(t)
	withItsOwnClock(t, func(t *testing.T) {
		captureLog(t)
		expiring := func(image string, conditions []any) *unstructured.Unstructured {
			job := migrationJob(image, conditions)
			specOf(job)["ttlSecondsAfterFinished"] = int64(600)
			return job
		}
		cluster := acceptedJobCluster(expiring("v2", failedConditions))
		req := jobRequest(cluster, Options{})
		req.Result.Resources = []*unstructured.Unstructured{expiring("v2", nil)}

		_, _, err := executeWaiting(t, req)

		requireExitCode(t, err, opmexit.ExitGeneralError)
		assert.NotContains(t, err.Error(), "kubectl delete")
		assert.Contains(t, err.Error(), "change the spec of the task")
		assert.Contains(t, err.Error(), "(Job/migrate)")

		for image, runs := range map[string]bool{"v2": false, "v3": true} {
			cluster := jobCluster(t, expiring("v2", failedConditions))
			recordingTasks(t, cluster, expiring("v2", nil))
			if !runs { // deleted by hand, and not changed
				require.NoError(t, cluster.dyn.Tracker().Delete(jobGVR, "default", "migrate"))
			}
			req := jobRequest(cluster, Options{Timeout: time.Minute})
			req.Result.Resources = []*unstructured.Unstructured{expiring(image, nil)}

			require.NoError(t, Execute(t.Context(), req))

			assert.Equal(t, runs, slices.Contains(cluster.stored(), "patch jobs migrate"), image)
		}
	})
}

func TestWaitForHealthy_AnUnreadableInstanceIsNotCalledUnhealthy(t *testing.T) {
	withItsOwnClock(t, func(t *testing.T) {
		captureLog(t)
		objects := []*unstructured.Unstructured{waitDeployment("web", 1, 1, 1)}
		req := waitRequest(t, objects, objects, time.Minute)
		req.Result.RenderDigest, req.Result.Instance.UUID = "sha256:mine", "uuid-1"
		req.K8sClient.Dynamic.(*dynamicfake.FakeDynamicClient).PrependReactor("get", "moduleinstances", func(k8stesting.Action) (bool, runtime.Object, error) {
			return true, nil, errors.New("no answer")
		})

		err := waitForHealthy(t.Context(), req, objects, req.Options.Timeout, req.Log)

		requireExitCode(t, err, opmexit.ExitGeneralError)
		assert.Contains(t, err.Error(), "the health of this version is not known: timed out after 1m0s: the ModuleInstance could not be read")
		assert.NotContains(t, err.Error(), "is not healthy")
	})
}
