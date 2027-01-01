package apply

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
)

const (
	notRolledOutMessage = "1/3 objects ready: Deployment demo/hello (NotReady)"
	askedToLook         = "asked the controller to look"
)

// managedInstance is a cluster with a controller and one instance that it
// manages. The instance has generation 1 before the apply.
type managedInstance struct {
	t   *testing.T
	obj *unstructured.Unstructured
	// sameSpec says that the apply leaves the generation as it is.
	sameSpec bool
	// written is called after the spec write, onLook before each read of the
	// instance after it, and onRequest after a request to look again.
	written   func()
	onLook    func(look int) error
	onRequest func() error

	// namespace is the annotations of the namespace, nil when they cannot be
	// read.
	namespace map[string]string

	// rendered are the objects of the version.
	rendered []*unstructured.Unstructured

	looks, requests int
	// sent are the requests about the instance, in order.
	sent []string
}

func newManagedInstance(t *testing.T) *managedInstance {
	t.Helper()
	m := &managedInstance{t: t}
	m.obj = &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": inventory.APIVersionModuleInstance, "kind": inventory.KindModuleInstance,
		"metadata": map[string]any{"name": "hello", "namespace": "demo", "generation": int64(1)},
		"spec":     map[string]any{"owner": inventory.OwnerController},
		"status": map[string]any{
			"lastHandledReconcileAt": "an earlier request",
			"inventory": map[string]any{"revision": int64(1), "count": int64(1), "entries": []any{
				map[string]any{"group": "apps", "v": "v1", "kind": "Deployment", "namespace": "demo", "name": "hello"},
			}},
		},
	}}
	return m
}

func (m *managedInstance) react(action k8stesting.Action) (bool, runtime.Object, error) {
	if patch, ok := action.(k8stesting.PatchAction); ok {
		m.sent = append(m.sent, "patch "+string(patch.GetPatchType()))
		if patch.GetPatchType() == types.ApplyPatchType {
			assert.NotContains(m.t, string(patch.GetPatch()), "reconcile-requested-at",
				"in the applied spec, the next apply would take the annotation away")
			if !m.sameSpec {
				m.obj.SetGeneration(m.obj.GetGeneration() + 1)
			}
			if m.written != nil {
				m.written()
			}
			return true, m.obj.DeepCopy(), nil
		}
		m.requests++
		var doc struct {
			Metadata struct {
				Annotations map[string]string `json:"annotations"`
			} `json:"metadata"`
		}
		require.NoError(m.t, json.Unmarshal(patch.GetPatch(), &doc))
		m.obj.SetAnnotations(doc.Metadata.Annotations)
		if m.onRequest != nil {
			if err := m.onRequest(); err != nil {
				return true, nil, err
			}
		}
		return true, m.obj.DeepCopy(), nil
	}
	if action.GetVerb() != "get" {
		m.t.Errorf("unexpected request: %s", action.GetVerb())
		return true, nil, errors.New("unexpected request")
	}
	m.sent = append(m.sent, "get")
	m.looks++
	if m.onLook != nil {
		if err := m.onLook(m.looks); err != nil {
			return true, nil, err
		}
	}
	if m.obj == nil {
		return true, nil, apierrors.NewNotFound(moduleInstanceGR, "hello")
	}
	return true, m.obj.DeepCopy(), nil
}

// report is what the controller says about the generation the instance has.
func (m *managedInstance) report(readyStatus, readyReason, healthyStatus, healthyMessage string) {
	generation := m.obj.GetGeneration()
	require.NoError(m.t, unstructured.SetNestedField(m.obj.Object, generation, "status", "observedGeneration"))
	require.NoError(m.t, unstructured.SetNestedSlice(m.obj.Object, []any{
		map[string]any{"type": "Ready", "status": readyStatus, "reason": readyReason, "message": "as it went", "observedGeneration": generation},
		map[string]any{"type": "Healthy", "status": healthyStatus, "reason": "Judged", "message": healthyMessage, "observedGeneration": generation},
	}, "status", "conditions"))
}

// failed is a report that an object has failed for good.
func (m *managedInstance) failed(reason, message string) {
	m.report("True", "ReconciliationSucceeded", "False", message)
	conditions, _, err := unstructured.NestedSlice(m.obj.Object, "status", "conditions")
	require.NoError(m.t, err)
	conditions[1].(map[string]any)["reason"] = reason
	require.NoError(m.t, unstructured.SetNestedSlice(m.obj.Object, conditions, "status", "conditions"))
}

func (m *managedInstance) healthy() {
	m.report("True", "ReconciliationSucceeded", "True", "3/3 objects ready")
}

func (m *managedInstance) unhealthy() {
	m.report("True", "ReconciliationSucceeded", "False", notRolledOutMessage)
}

// answered marks the last request as handled.
func (m *managedInstance) answered() {
	require.NoError(m.t, unstructured.SetNestedField(m.obj.Object,
		m.obj.GetAnnotations()["opmodel.dev/reconcile-requested-at"], "status", "lastHandledReconcileAt"))
}

// apply applies to the instance. The result goes to stdout, the steps to the
// log, and the caller of the workflow prints the error.
func (m *managedInstance) apply(opts Options) (stdout, logged string, err error) {
	m.t.Helper()
	controller := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "apps/v1", "kind": "Deployment",
		"metadata": map[string]any{"name": inventory.ControllerDeploymentName, "namespace": inventory.ControllerNamespace},
	}}
	dyn := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(), controller)
	dyn.PrependReactor("*", "moduleinstances", m.react)
	dyn.PrependReactor("get", "namespaces", func(k8stesting.Action) (bool, runtime.Object, error) {
		if m.namespace == nil {
			return true, nil, apierrors.NewForbidden(schema.GroupResource{Resource: "namespaces"}, "demo", errors.New("no right"))
		}
		ns := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "v1", "kind": "Namespace", "metadata": map[string]any{"name": "demo"}}}
		ns.SetAnnotations(m.namespace)
		return true, ns, nil
	})

	logs := captureLog(m.t)
	req := controllerOwnedRequest(guardedResult())
	req.Log = output.InstanceLogger("hello")
	req.K8sClient = &kubernetes.Client{Dynamic: dyn}
	req.Options = opts
	req.Result.Resources = m.rendered
	record := &inventory.Record{
		Owner: inventory.OwnerController, Name: "hello", Namespace: "demo", Generation: m.obj.GetGeneration(),
	}

	stdout = captureStdout(m.t, func() { err = executeThinEditor(context.Background(), req, record) })
	return stdout, logs.String(), err
}

// withItsOwnClock runs test in a synctest bubble, where the time of a wait
// passes at once.
func withItsOwnClock(t *testing.T, test func(t *testing.T)) {
	t.Helper()
	// os/signal starts its one goroutine at the first Notify and never ends
	// it. Started inside the bubble it would keep the bubble from ending.
	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt)
	signal.Stop(c)
	synctest.Test(t, test)
}

func TestThinEditor_WaitEndsWellWhenTheAppIsHealthy(t *testing.T) {
	withItsOwnClock(t, func(t *testing.T) {
		m := newManagedInstance(t)
		m.healthy()
		m.onLook = func(look int) error {
			switch look {
			case 2:
				m.unhealthy()
			case 4:
				m.healthy()
			}
			return nil
		}

		stdout, logged, err := m.apply(Options{Wait: true})

		require.NoError(t, err)
		assert.Equal(t, 4, m.looks)
		assert.Contains(t, stdout, "healthy")
		assert.NotContains(t, stdout+logged, askedToLook)
		assert.Zero(t, m.requests, "the controller looks at a changed spec by itself")
	})
}

func TestThinEditor_WaitFailsWithTheReason(t *testing.T) {
	forbidden := apierrors.NewForbidden(moduleInstanceGR, "hello", errors.New("the role is gone"))
	tests := map[string]struct {
		sameSpec  bool
		written   func(m *managedInstance)
		onLook    func(m *managedInstance, look int) error
		onRequest func(m *managedInstance) error
		code      int
		// want are regular expressions that the error matches.
		want []string
	}{
		"not healthy in time": {
			written: (*managedInstance).unhealthy,
			code:    opmexit.ExitGeneralError,
			want: []string{
				`1/3 objects ready: Deployment demo/hello \(NotReady\)`, `1m0s`, `written`,
				`opm instance status hello -n demo`,
			},
		},
		"the reconcile failed": {
			written: func(m *managedInstance) { m.report("False", "ApplyFailed", "Unknown", "") },
			code:    opmexit.ExitGeneralError,
			want:    []string{`ApplyFailed`, `written`},
		},
		"it is suspended": {
			sameSpec: true,
			written: func(m *managedInstance) {
				m.report("False", "Suspended", "Unknown", "")
				require.NoError(m.t, unstructured.SetNestedField(m.obj.Object, true, "spec", "suspend"))
			},
			code: opmexit.ExitGeneralError,
			want: []string{
				`its health is not known`, `suspended`,
				`kubectl patch moduleinstance hello -n demo --type=merge -p '\{"spec":\{"suspend":false\}\}'`,
			},
		},
		"somebody changed the instance": {
			written: (*managedInstance).unhealthy,
			onLook: func(m *managedInstance, look int) error {
				if look == 2 {
					m.obj.SetGeneration(m.obj.GetGeneration() + 1)
					m.healthy()
				}
				return nil
			},
			code: opmexit.ExitGeneralError,
			want: []string{`changed`},
		},
		"the instance was deleted": {
			written: (*managedInstance).unhealthy,
			onLook: func(m *managedInstance, look int) error {
				if look == 2 {
					m.obj = nil
				}
				return nil
			},
			code: opmexit.ExitGeneralError,
			want: []string{`gone|deleted|no longer`},
		},
		"broken since the last look": {
			sameSpec:  true,
			written:   (*managedInstance).healthy,
			onRequest: func(m *managedInstance) error { m.answered(); m.unhealthy(); return nil },
			code:      opmexit.ExitGeneralError,
			want:      []string{`Deployment demo/hello \(NotReady\)`},
		},
		"the request is refused": {
			sameSpec:  true,
			written:   (*managedInstance).healthy,
			onRequest: func(*managedInstance) error { return forbidden },
			code:      opmexit.ExitGeneralError,
			want:      []string{`the role is gone`, `written`, `health.*not known`},
		},
		"the controller does not know the request": {
			sameSpec: true,
			written:  (*managedInstance).healthy,
			code:     opmexit.ExitGeneralError,
			want:     []string{`1\.1\.0`},
		},
		"the right to read is taken away": {
			written: (*managedInstance).unhealthy,
			onLook: func(_ *managedInstance, look int) error {
				if look > 1 {
					return forbidden
				}
				return nil
			},
			code: opmexit.ExitGeneralError,
			want: []string{`the role is gone`},
		},
		"never readable, no right": {
			onLook: func(*managedInstance, int) error { return forbidden },
			code:   opmexit.ExitPermissionDenied,
			want:   []string{`the role is gone`},
		},
		"never readable, no cluster": {
			onLook: func(*managedInstance, int) error { return apierrors.NewServiceUnavailable("it restarts") },
			code:   opmexit.ExitConnectivityError,
			want:   []string{`it restarts`},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			withItsOwnClock(t, func(t *testing.T) {
				m := newManagedInstance(t)
				m.sameSpec = tt.sameSpec
				if tt.written != nil {
					m.written = func() { tt.written(m) }
				}
				if tt.onLook != nil {
					m.onLook = func(look int) error { return tt.onLook(m, look) }
				}
				m.onRequest = func() error { return nil }
				if tt.onRequest != nil {
					m.onRequest = func() error { return tt.onRequest(m) }
				}

				stdout, logged, err := m.apply(Options{Wait: true, Timeout: time.Minute})

				requireExitCode(t, err, tt.code)
				for _, want := range tt.want {
					assert.Regexp(t, `(?is)`+want, err.Error())
				}
				assert.NotContains(t, logged+err.Error(), "3/3 objects ready", "a report that does not count is not shown")
				assert.Empty(t, stdout, "no success is printed")
			})
		})
	}
}

func TestThinEditor_WaitEndsAtOnceAtAFailure(t *testing.T) {
	const taskFailed = "1/2 objects ready: Job demo/hello-migrate (NotReady)"
	for reason, tt := range map[string]struct {
		message string
		after   time.Duration
	}{
		"JobFailed":                {taskFailed, 4 * time.Second},
		"ProgressDeadlineExceeded": {notRolledOutMessage, time.Minute},
	} {
		for _, sameSpec := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, same spec %t", reason, sameSpec), func(t *testing.T) {
				withItsOwnClock(t, func(t *testing.T) {
					m := newManagedInstance(t)
					m.sameSpec = sameSpec
					m.rendered = []*unstructured.Unstructured{waitDeployment("hello", 1, 1, 1), managedTask("hello-migrate", false)}
					m.written = m.unhealthy
					m.onRequest = func() error { m.answered(); return nil }
					start := time.Now()
					m.onLook = func(int) error {
						if time.Since(start) >= tt.after {
							m.failed(reason, tt.message)
						}
						return nil
					}

					stdout, _, err := m.apply(Options{Wait: true, Timeout: 5 * time.Minute})

					requireExitCode(t, err, opmexit.ExitGeneralError)
					assert.Equal(t, tt.after, time.Since(start), "it does not wait until the time is over")
					assert.Contains(t, err.Error(), `instance "hello" was applied but is not healthy: `+reason+": "+tt.message+"\n")
					assert.Contains(t, err.Error(), "opm instance status hello -n demo")
					assert.NotContains(t, err.Error(), "timed out")
					assert.Equal(t, reason == "JobFailed", strings.Contains(err.Error(), "delete the task and apply again"), err)
					assert.Equal(t, reason == "JobFailed", strings.Contains(err.Error(), "\n  kubectl delete job hello-migrate -n demo"), err)
					assert.Empty(t, stdout, "no success is printed")
				})
			})
		}
	}
}

// A rollout that was stuck before the apply is waited for, also when the
// controller reports it anew in its answer.
func TestThinEditor_WaitGoesOnAtAnOldReportOfAStuckRollout(t *testing.T) {
	for name, healthy := range map[string]bool{"gets healthy": true, "stays": false} {
		for _, sameSpec := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, same spec %t", name, sameSpec), func(t *testing.T) {
				withItsOwnClock(t, func(t *testing.T) {
					m := newManagedInstance(t)
					m.sameSpec = sameSpec
					stuck := func() { m.failed("ProgressDeadlineExceeded", notRolledOutMessage) }
					m.written = stuck
					m.onRequest = func() error { m.answered(); stuck(); return nil }
					start := time.Now()
					m.onLook = func(int) error {
						if healthy && time.Since(start) >= time.Minute {
							m.healthy()
						}
						return nil
					}

					stdout, _, err := m.apply(Options{Wait: true, Timeout: 5 * time.Minute})

					if healthy {
						require.NoError(t, err)
						assert.Contains(t, stdout, "healthy")
						return
					}
					requireExitCode(t, err, opmexit.ExitGeneralError)
					assert.Equal(t, 5*time.Minute, time.Since(start))
					assert.Contains(t, err.Error(), notRolledOutMessage)
					assert.Empty(t, stdout, "no success is printed")
				})
			})
		}
	}
}

func TestThinEditor_WaitOnAnUnchangedSpecAsksAndSaysSo(t *testing.T) {
	withItsOwnClock(t, func(t *testing.T) {
		m := newManagedInstance(t)
		m.sameSpec = true
		m.healthy()
		m.onRequest = func() error { m.answered(); m.unhealthy(); return nil }
		m.onLook = func(look int) error {
			if look == 5 {
				m.healthy()
			}
			return nil
		}

		stdout, logged, err := m.apply(Options{Wait: true})

		require.NoError(t, err)
		assert.Equal(t, 5, m.looks, "the earlier report does not count")
		assert.Equal(t, 1, m.requests)
		assert.Contains(t, stdout+logged, askedToLook)
	})
}

// Without --wait the command says, sends and returns what it did before the
// flag worked here, whether the apply changes the spec or not.
func TestThinEditor_WithoutWaitNothingIsDifferent(t *testing.T) {
	for _, sameSpec := range []bool{false, true} {
		t.Run(fmt.Sprintf("same spec %t", sameSpec), func(t *testing.T) {
			m := newManagedInstance(t)
			m.sameSpec = sameSpec
			m.written = m.unhealthy

			stdout, logged, err := m.apply(Options{Timeout: time.Minute})

			require.NoError(t, err)
			assert.Equal(t, []string{"patch " + string(types.ApplyPatchType), "get"}, m.sent)
			assert.Equal(t, "✔ Instance updated — controller reconciled True (ReconciliationSucceeded): as it went\n", stdout)
			assert.Contains(t, logged, "waiting for the controller to reconcile")
			assert.NotContains(t, logged, "health")
			assert.NotContains(t, logged, askedToLook)
		})
	}

	t.Run("the reconcile failed", func(t *testing.T) {
		m := newManagedInstance(t)
		m.written = func() { m.report("False", "ApplyFailed", "Unknown", "") }

		_, _, err := m.apply(Options{Timeout: time.Minute})

		requireExitCode(t, err, opmexit.ExitGeneralError)
		assert.Equal(t, "the controller did not reconcile the updated spec: Ready: False (ApplyFailed): as it went\n"+
			"The spec change is written — the controller will retry. Investigate with:\n"+
			"  kubectl describe moduleinstance hello -n demo", err.Error())
	})
}

func TestPreviewThinEditor_WaitAsksNothingOfTheController(t *testing.T) {
	req := controllerOwnedRequest(guardedResult(liveManagedConfigMap("app-conf")))
	req.K8sClient = noWriteClient(t)
	req.Options.DryRun = true
	req.Options.Wait = true

	require.NoError(t, previewThinEditor(context.Background(), req, prunedRecord(false)))
}

// managedTask is a Job of the instance, which the cluster may clean up.
func managedTask(name string, expires bool) *unstructured.Unstructured {
	job := migrationJob("v1", nil)
	job.SetName(name)
	job.SetNamespace("demo")
	if expires {
		specOf(job)["ttlSecondsAfterFinished"] = int64(600)
	}
	return job
}

// The report does not say in fields which task failed, and deleting a task
// that the cluster cleans up does not run it again.
func TestThinEditor_SaysHowAFailedTaskRunsAgain(t *testing.T) {
	const deletes, changes = "delete the task and apply again", "change the spec of the task"
	for name, tt := range map[string]struct {
		tasks          []*unstructured.Unstructured
		want, wantNone []string
	}{
		"two tasks": {
			tasks: []*unstructured.Unstructured{managedTask("seed", false), managedTask("hello-migrate", false)},
			want:  []string{deletes, "\n  kubectl delete job <name> -n demo"}, wantNone: []string{changes, "delete job seed"},
		},
		"one that is cleaned up": {
			tasks: []*unstructured.Unstructured{managedTask("hello-migrate", true)},
			want:  []string{changes, "(Job/hello-migrate)"}, wantNone: []string{deletes, "kubectl delete"},
		},
		"one of each": {
			tasks: []*unstructured.Unstructured{managedTask("seed", true), managedTask("hello-migrate", false)},
			want:  []string{deletes, "\n  kubectl delete job <name> -n demo", changes, "(Job/seed)"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			withItsOwnClock(t, func(t *testing.T) {
				m := newManagedInstance(t)
				m.rendered = tt.tasks
				m.written = func() { m.failed("JobFailed", "1/2 objects ready: Job demo/hello-migrate (NotReady)") }

				_, _, err := m.apply(Options{Wait: true, Timeout: time.Minute})

				requireExitCode(t, err, opmexit.ExitGeneralError)
				for _, want := range tt.want {
					assert.Contains(t, err.Error(), want)
				}
				for _, not := range tt.wantNone {
					assert.NotContains(t, err.Error(), not)
				}
			})
		})
	}
}

// The namespace may be what suspends it, and cannot be read here, so the
// message of the controller stands there and no command that would not help.
func TestThinEditor_SuspendedByAnUnknownCause(t *testing.T) {
	withItsOwnClock(t, func(t *testing.T) {
		m := newManagedInstance(t)
		m.written = func() { m.report("False", "Suspended", "Unknown", "") }

		_, _, err := m.apply(Options{Wait: true, Timeout: time.Minute})

		requireExitCode(t, err, opmexit.ExitGeneralError)
		assert.Contains(t, err.Error(), "as it went")
		assert.Contains(t, err.Error(), "opm instance status hello -n demo")
		assert.NotContains(t, err.Error(), "kubectl patch")
		assert.NotContains(t, err.Error(), "kubectl annotate")
	})
}

// A suspended app ends the wait with the command that lets the controller go
// on, also when its namespace was suspended while the command waited.
func TestThinEditor_SaysHowASuspendedAppGoesOn(t *testing.T) {
	const (
		annotate = "kubectl annotate namespace demo opmodel.dev/suspend-"
		patch    = `kubectl patch moduleinstance hello -n demo --type=merge -p '{"spec":{"suspend":false}}'`
	)
	for name, tc := range map[string]struct {
		spec      bool
		namespace map[string]string
		want, not []string
	}{
		"by its namespace": {false, suspended(), []string{annotate, "all apps of the namespace"}, []string{patch}},
		"by its spec":      {true, map[string]string{}, []string{patch}, []string{annotate}},
		"by both":          {true, suspended(), []string{annotate, patch}, nil},
	} {
		for _, meanwhile := range []bool{false, true} {
			for _, wait := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s, meanwhile %t, wait %t", name, meanwhile, wait), func(t *testing.T) {
					withItsOwnClock(t, func(t *testing.T) {
						m := newManagedInstance(t)
						m.namespace = map[string]string{}
						suspend := func() {
							m.namespace = tc.namespace
							require.NoError(t, unstructured.SetNestedField(m.obj.Object, tc.spec, "spec", "suspend"))
							m.report("False", "Suspended", "Unknown", "")
						}
						m.written = suspend
						if meanwhile {
							m.written = func() { m.report("Unknown", "Progressing", "Unknown", "") }
							if wait {
								m.written = m.unhealthy
							}
							m.onLook = func(look int) error {
								if look == 3 {
									suspend()
								}
								return nil
							}
						}
						start := time.Now()

						_, _, err := m.apply(Options{Wait: wait, Timeout: time.Minute})

						requireExitCode(t, err, opmexit.ExitGeneralError)
						assert.Less(t, time.Since(start), 10*time.Second)
						assert.Contains(t, err.Error(), "as it went", "the message of the controller")
						assert.NotContains(t, err.Error(), "will retry")
						for _, want := range tc.want {
							assert.Contains(t, err.Error(), want)
						}
						for _, not := range tc.not {
							assert.NotContains(t, err.Error(), not)
						}
					})
				})
			}
		}
	}
}

// A controller that is still at work has not failed, with and without --wait.
func TestThinEditor_GoesOnWhileTheControllerIsAtWork(t *testing.T) {
	for _, wait := range []bool{false, true} {
		t.Run(fmt.Sprintf("wait %t", wait), func(t *testing.T) {
			withItsOwnClock(t, func(t *testing.T) {
				m := newManagedInstance(t)
				m.written = func() { m.report("Unknown", "Progressing", "Unknown", "") }
				m.onLook = func(look int) error {
					if look == 4 {
						m.healthy()
					}
					return nil
				}

				_, _, err := m.apply(Options{Wait: wait, Timeout: time.Minute})

				require.NoError(t, err)
				assert.Equal(t, 4, m.looks)
			})
		})
	}
}

func TestThinEditor_StillAtWorkWhenTheTimeIsOver(t *testing.T) {
	for _, wait := range []bool{false, true} {
		t.Run(fmt.Sprintf("wait %t", wait), func(t *testing.T) {
			withItsOwnClock(t, func(t *testing.T) {
				m := newManagedInstance(t)
				m.written = func() { m.report("Unknown", "Progressing", "Unknown", "") }
				start := time.Now()

				_, _, err := m.apply(Options{Wait: wait, Timeout: time.Minute})

				requireExitCode(t, err, opmexit.ExitGeneralError)
				assert.Equal(t, time.Minute, time.Since(start))
				assert.Contains(t, err.Error(), "timed out")
				assert.Contains(t, err.Error(), "Progressing")
			})
		})
	}
}

func TestThinEditor_EndsWhenTheControllerLetGo(t *testing.T) {
	for wait, want := range map[bool]string{false: "ManagedExternally", true: "does not manage it any more"} {
		t.Run(fmt.Sprintf("wait %t", wait), func(t *testing.T) {
			withItsOwnClock(t, func(t *testing.T) {
				m := newManagedInstance(t)
				m.written = func() { m.report("Unknown", "ManagedExternally", "Unknown", "") }
				start := time.Now()

				_, _, err := m.apply(Options{Wait: wait, Timeout: time.Minute})

				requireExitCode(t, err, opmexit.ExitGeneralError)
				assert.Contains(t, err.Error(), want)
				assert.Less(t, time.Since(start), 5*time.Second)
			})
		})
	}
}
