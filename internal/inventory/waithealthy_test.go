package inventory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	"github.com/open-platform-model/cli/internal/kubernetes"
)

const (
	requestAnnotation = "opmodel.dev/reconcile-requested-at"
	notRolledOut      = "1/3 objects ready: Deployment shop/shop (NotReady)"
	taskFailed        = "1/2 objects ready: Job shop/shop-migrate (NotReady)"
	writtenGeneration = int64(2)
)

// instanceSim is a ModuleInstance in a cluster, and the controller that
// reports on it. The tests run it in a synctest bubble: the time of a wait
// passes at once, and the poll interval is the real one.
type instanceSim struct {
	t      *testing.T
	client *kubernetes.Client
	start  time.Time

	// obj is the instance, nil when it is gone.
	obj *unstructured.Unstructured
	// looks counts the reads of the instance, the failed ones too.
	looks int
	// onLook runs before a read is answered. An error is the answer.
	onLook func(look int) error

	// requests are the values of the requests to look again, and requestAt
	// the time since the start at which each came.
	requests  []string
	requestAt []time.Duration
	// refuse runs before a request takes effect. An error stops it.
	refuse func(request int) error
	// onRequest runs after a request took effect. An error is what the client
	// gets in place of the answer.
	onRequest func(request int) error

	said []string

	// namespace is the annotations of the namespace, nil when they cannot be
	// read.
	namespace map[string]string
}

// newInstanceSim holds an instance whose spec was written as
// writtenGeneration, that owns one Deployment and is not healthy yet.
func newInstanceSim(t *testing.T) *instanceSim {
	t.Helper()
	s := &instanceSim{t: t, start: time.Now()}
	s.obj = &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": APIVersionModuleInstance,
		"kind":       KindModuleInstance,
		"metadata":   map[string]any{"name": "shop", "namespace": "shop", "generation": writtenGeneration},
		"spec":       map[string]any{"owner": OwnerController},
		"status": map[string]any{
			"observedGeneration": writtenGeneration,
			"inventory": map[string]any{"revision": int64(1), "count": int64(1), "entries": []any{
				map[string]any{"group": "apps", "v": "v1", "kind": "Deployment", "namespace": "shop", "name": "shop"},
			}},
		},
	}}
	s.report(ready(ConditionTrue, "ReconciliationSucceeded"), healthy(ConditionFalse, "NotRolledOut", notRolledOut))

	dyn := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())
	dyn.PrependReactor("*", "*", s.react)
	s.client = &kubernetes.Client{Dynamic: dyn}
	return s
}

func (s *instanceSim) react(action k8stesting.Action) (bool, runtime.Object, error) {
	gone := apierrors.NewNotFound(ModuleInstanceGVR.GroupResource(), "shop")
	if action.GetResource() == namespaceGVR {
		return s.readNamespace(action)
	}
	if action.GetResource() != ModuleInstanceGVR {
		s.t.Errorf("the wait touches more than the instance: %s %s", action.GetVerb(), action.GetResource().Resource)
		return true, nil, gone
	}
	switch a := action.(type) {
	case k8stesting.PatchAction:
		n := len(s.requests) + 1
		s.requests = append(s.requests, s.requestedValue(a))
		s.requestAt = append(s.requestAt, time.Since(s.start))
		if s.refuse != nil {
			if err := s.refuse(n); err != nil {
				return true, nil, err
			}
		}
		if s.obj == nil {
			return true, nil, gone
		}
		s.obj.SetAnnotations(map[string]string{requestAnnotation: s.requests[n-1]})
		answer := s.obj.DeepCopy()
		if s.onRequest != nil {
			if err := s.onRequest(n); err != nil {
				return true, nil, err
			}
		}
		return true, answer, nil
	case k8stesting.GetAction:
		s.looks++
		if s.onLook != nil {
			if err := s.onLook(s.looks); err != nil {
				return true, nil, err
			}
		}
		if s.obj == nil {
			return true, nil, gone
		}
		return true, s.obj.DeepCopy(), nil
	default:
		s.t.Errorf("unexpected request: %s %s", action.GetVerb(), action.GetResource().Resource)
		return true, nil, gone
	}
}

// readNamespace answers the read of the namespace, which only a suspended
// instance leads to.
func (s *instanceSim) readNamespace(action k8stesting.Action) (bool, runtime.Object, error) {
	assert.Equal(s.t, "get", action.GetVerb())
	assert.True(s.t, suspendedFor(recordFromUnstructured(s.obj), writtenGeneration), "the namespace is read without need")
	if s.namespace == nil {
		return true, nil, apierrors.NewForbidden(namespaceGVR.GroupResource(), "shop", errors.New("no right"))
	}
	ns := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "v1", "kind": "Namespace", "metadata": map[string]any{"name": "shop"}}}
	ns.SetAnnotations(s.namespace)
	return true, ns, nil
}

// requestedValue is the value that a request to look again sets. Such a
// request changes that one annotation and nothing else.
func (s *instanceSim) requestedValue(a k8stesting.PatchAction) string {
	s.t.Helper()
	assert.Equal(s.t, types.MergePatchType, a.GetPatchType())
	assert.Empty(s.t, a.GetSubresource())
	var doc struct {
		Metadata struct {
			Annotations map[string]string `json:"annotations"`
		} `json:"metadata"`
	}
	require.NoError(s.t, json.Unmarshal(a.GetPatch(), &doc))
	value := doc.Metadata.Annotations[requestAnnotation]
	assert.NotEmpty(s.t, value, "the request sets the annotation: %s", a.GetPatch())
	only, err := json.Marshal(map[string]any{"metadata": map[string]any{"annotations": map[string]any{requestAnnotation: value}}})
	require.NoError(s.t, err)
	assert.JSONEq(s.t, string(only), string(a.GetPatch()))
	return value
}

// report sets the conditions, the others than those given are gone.
func (s *instanceSim) report(conditions ...Condition) {
	list := make([]any, 0, len(conditions))
	for _, c := range conditions {
		m := map[string]any{"type": c.Type, "status": c.Status, "reason": c.Reason, "message": c.Message}
		if c.ObservedGeneration > 0 {
			m["observedGeneration"] = c.ObservedGeneration
		}
		list = append(list, m)
	}
	s.setStatus("conditions", list)
}

func (s *instanceSim) setStatus(field string, value any) {
	require.NoError(s.t, unstructured.SetNestedField(s.obj.Object, value, "status", field))
}

// answer is a look of the controller that a request asked for.
func (s *instanceSim) answer(conditions ...Condition) {
	s.setStatus("lastHandledReconcileAt", s.obj.GetAnnotations()[requestAnnotation])
	s.report(conditions...)
}

// wait runs the wait and returns how long it took.
func (s *instanceSim) wait(ctx context.Context, unchanged bool, timeout time.Duration) (time.Duration, error) {
	s.start = time.Now()
	err := WaitForHealthy(ctx, s.client, HealthyWait{
		Name: "shop", Namespace: "shop", Generation: writtenGeneration,
		Unchanged: unchanged, Timeout: timeout,
		Say: func(msg string) { s.said = append(s.said, msg) },
	})
	took := time.Since(s.start)

	seen := map[string]bool{}
	for _, msg := range s.said {
		assert.False(s.t, seen[msg], "said twice: %s", msg)
		seen[msg] = true
	}
	return took, err
}

func ready(status, reason string) Condition {
	return Condition{Type: ConditionTypeReady, Status: status, Reason: reason, Message: "ready says " + reason, ObservedGeneration: writtenGeneration}
}

func healthy(status, reason, message string) Condition {
	return Condition{Type: "Healthy", Status: status, Reason: reason, Message: message, ObservedGeneration: writtenGeneration}
}

func rolledOut() []Condition {
	return []Condition{ready(ConditionTrue, "ReconciliationSucceeded"), healthy(ConditionTrue, "RolledOut", "3/3 objects ready")}
}

func stuck() []Condition {
	return []Condition{ready(ConditionTrue, "ReconciliationSucceeded"), healthy(ConditionFalse, "NotRolledOut", notRolledOut)}
}

// about returns c as a report about another generation; 0 states none.
func about(generation int64, c Condition) Condition {
	c.ObservedGeneration = generation
	return c
}

func requireUnhealthy(t *testing.T, err error, end WaitEnd) *UnhealthyError {
	t.Helper()
	var unhealthy *UnhealthyError
	require.ErrorAs(t, err, &unhealthy)
	assert.Equal(t, end, unhealthy.End, "%v", err)
	assert.NotEmpty(t, unhealthy.Message)
	return unhealthy
}

// inBubble runs test with a clock of its own.
func inBubble(t *testing.T, test func(t *testing.T, s *instanceSim)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) { test(t, newInstanceSim(t)) })
}

func TestWaitForHealthy_WaitsUntilTheAppIsHealthy(t *testing.T) {
	inBubble(t, func(t *testing.T, s *instanceSim) {
		s.onLook = func(int) error {
			if time.Since(s.start) >= time.Minute {
				s.report(rolledOut()...)
			}
			return nil
		}

		took, err := s.wait(t.Context(), false, 5*time.Minute)

		require.NoError(t, err)
		assert.GreaterOrEqual(t, took, time.Minute)
		assert.Less(t, took, time.Minute+10*time.Second)
		assert.Empty(t, s.requests, "a changed spec makes the controller look by itself")
		assert.Contains(t, strings.Join(s.said, "\n"), "healthy", "the wait says what it waits for")
	})
}

// None of these reports says that the written version is healthy, and none says
// that it can not become so.
func TestWaitForHealthy_GoesOnUntilTheWrittenVersionIsReported(t *testing.T) {
	const reconciled, earlier = "ReconciliationSucceeded", writtenGeneration - 1
	tests := map[string]func(s *instanceSim){
		"healthy is about an earlier version": func(s *instanceSim) {
			s.report(ready(ConditionTrue, reconciled), about(earlier, healthy(ConditionTrue, "RolledOut", "all")))
		},
		"the conditions state no generation, and the status is about an earlier version": func(s *instanceSim) {
			s.setStatus("observedGeneration", earlier)
			s.report(about(0, ready(ConditionTrue, reconciled)), about(0, healthy(ConditionTrue, "RolledOut", "all")))
		},
		"both are about an earlier version": func(s *instanceSim) {
			s.report(about(earlier, ready(ConditionTrue, reconciled)), about(earlier, healthy(ConditionTrue, "RolledOut", "all")))
		},
		"an earlier version failed": func(s *instanceSim) {
			s.report(about(earlier, ready(ConditionFalse, "ApplyFailed")), about(earlier, healthy(ConditionTrue, "RolledOut", "all")))
		},
		"a task of an earlier version failed": func(s *instanceSim) {
			s.report(ready(ConditionTrue, reconciled), about(earlier, healthy(ConditionFalse, "JobFailed", taskFailed)))
		},
		"an earlier version was stuck": func(s *instanceSim) {
			s.report(ready(ConditionTrue, reconciled), about(earlier, healthy(ConditionFalse, "ProgressDeadlineExceeded", notRolledOut)))
		},
		"a failure states no generation, and the status is about an earlier version": func(s *instanceSim) {
			s.setStatus("observedGeneration", earlier)
			s.report(about(0, ready(ConditionTrue, reconciled)), about(0, healthy(ConditionFalse, "JobFailed", taskFailed)))
		},
		"the reconcile waits for its turn": func(s *instanceSim) {
			s.report(ready(ConditionUnknown, "Progressing"), healthy(ConditionTrue, "RolledOut", "all"))
		},
		"nothing is reported": func(s *instanceSim) { s.report() },
		"ready without a word about the health": func(s *instanceSim) {
			s.report(ready(ConditionTrue, reconciled))
		},
		"the health is unknown and the app has objects": func(s *instanceSim) {
			s.report(ready(ConditionTrue, reconciled), healthy(ConditionUnknown, "HealthUnknown", "0/1 objects ready"))
		},
		"no objects yet and not ready yet": func(s *instanceSim) {
			s.setStatus("inventory", map[string]any{"revision": int64(0), "count": int64(0), "entries": []any{}})
			s.report(ready(ConditionUnknown, "Progressing"), healthy(ConditionUnknown, "HealthUnknown", "the inventory is empty"))
		},
	}
	for name, before := range tests {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *instanceSim) {
				before(s)
				s.onLook = func(look int) error {
					if look == 4 {
						s.setStatus("observedGeneration", writtenGeneration)
						s.report(rolledOut()...)
					}
					return nil
				}

				_, err := s.wait(t.Context(), false, 5*time.Minute)

				require.NoError(t, err)
				assert.Equal(t, 4, s.looks, "the wait ends at the report that counts")
			})
		})
	}
}

// The controller says so only of what Kubernetes calls failed: a Job that ended
// in failure, or a Deployment past its deadline. The second is news only when
// the app was reported without it for a while.
func TestWaitForHealthy_EndsAtOnceAtAReportedFailure(t *testing.T) {
	for reason, tt := range map[string]struct {
		message string
		after   time.Duration
	}{
		"JobFailed":                {taskFailed, 4 * time.Second},
		"ProgressDeadlineExceeded": {notRolledOut, time.Minute},
	} {
		reported := healthy(ConditionFalse, reason, tt.message)
		for name, how := range map[string]struct {
			unchanged bool
			ready     Condition
		}{
			"after a changed spec":          {ready: ready(ConditionTrue, "ReconciliationSucceeded")},
			"after the answer to a request": {unchanged: true, ready: ready(ConditionTrue, "ReconciliationSucceeded")},
			"while a later reconcile fails": {ready: ready(ConditionFalse, "ApplyFailed")},
		} {
			t.Run(reason+" "+name, func(t *testing.T) {
				inBubble(t, func(t *testing.T, s *instanceSim) {
					s.onRequest = func(int) error { s.answer(stuck()...); return nil }
					s.onLook = func(int) error {
						if time.Since(s.start) >= tt.after {
							s.report(how.ready, reported)
						}
						return nil
					}

					took, err := s.wait(t.Context(), how.unchanged, 5*time.Minute)

					unhealthy := requireUnhealthy(t, err, WaitFailed)
					assert.Equal(t, reason+": "+tt.message, unhealthy.Message)
					assert.NoError(t, unhealthy.Err, "no read and no request failed")
					assert.Equal(t, tt.after, took, "it ends at the look that shows it")
				})
			})
		}
	}
}

// A task does not recover, so its failure counts from the first look on, also
// when that is the answer to the request.
func TestWaitForHealthy_ATaskThatHadFailedBeforeEndsItAtOnce(t *testing.T) {
	for name, unchanged := range map[string]bool{"changed spec": false, "unchanged spec": true} {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *instanceSim) {
				reported := []Condition{ready(ConditionTrue, "ReconciliationSucceeded"), healthy(ConditionFalse, "JobFailed", taskFailed)}
				s.report(reported...)
				s.onRequest = func(int) error { s.answer(reported...); return nil }

				took, err := s.wait(t.Context(), unchanged, 5*time.Minute)

				requireUnhealthy(t, err, WaitFailed)
				assert.Less(t, took, 5*time.Second)
			})
		})
	}
}

func stuckForLong() []Condition {
	return []Condition{ready(ConditionTrue, "ReconciliationSucceeded"), healthy(ConditionFalse, "ProgressDeadlineExceeded", notRolledOut)}
}

// A phase is what the controller reports from a time after the start on.
type phase struct {
	from   time.Duration
	report []Condition
}

// goThrough makes the controller report the phases, which are in order of time.
func (s *instanceSim) goThrough(phases []phase) {
	s.onLook = func(int) error {
		for _, p := range phases {
			if time.Since(s.start) >= p.from {
				s.report(p.report...)
			}
		}
		return nil
	}
}

// The controller can judge before Kubernetes observed the change, so a report
// that was away for less than 20 seconds can be the one from before the apply.
func TestWaitForHealthy_AnOldReportOfAStuckRolloutIsWaitedOut(t *testing.T) {
	const reconciled, second = "ReconciliationSucceeded", time.Second
	unknown := []Condition{ready(ConditionTrue, reconciled), healthy(ConditionUnknown, "HealthUnknown", "not judged")}
	earlier := []Condition{ready(ConditionTrue, reconciled), about(writtenGeneration-1, healthy(ConditionFalse, "NotRolledOut", notRolledOut))}
	for name, phases := range map[string][]phase{
		"it is there from the first look on":  {{0, stuckForLong()}},
		"it was away for 10 seconds":          {{0, stuck()}, {10 * second, stuckForLong()}},
		"it was away for 18 seconds":          {{0, stuck()}, {18 * second, stuckForLong()}},
		"it was away twice for 12 seconds":    {{0, stuck()}, {12 * second, stuckForLong()}, {24 * second, stuck()}, {36 * second, stuckForLong()}},
		"the health was unknown for a minute": {{0, unknown}, {60 * second, stuckForLong()}},
		"the health was unknown in between":   {{0, stuck()}, {12 * second, unknown}, {24 * second, stuck()}, {36 * second, stuckForLong()}},
		"only an earlier version was reported without it": {
			{0, earlier}, {60 * second, stuckForLong()},
		},
		"nothing was reported about the health": {
			{0, []Condition{ready(ConditionTrue, reconciled)}}, {60 * second, stuckForLong()},
		},
	} {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *instanceSim) {
				s.goThrough(append(phases, phase{2 * time.Minute, rolledOut()}))

				took, err := s.wait(t.Context(), false, 5*time.Minute)

				require.NoError(t, err)
				assert.Equal(t, 2*time.Minute, took)
			})
		})
	}
}

func TestWaitForHealthy_ARolloutThatGetsStuckEndsIt(t *testing.T) {
	const second = time.Second
	for name, tt := range map[string]struct {
		phases []phase
		ends   time.Duration
	}{
		"the report was away for 24 seconds": {[]phase{{0, stuck()}, {24 * second, stuckForLong()}}, 24 * second},
		"an old report was away for 24 seconds": {
			[]phase{{0, stuckForLong()}, {30 * second, stuck()}, {54 * second, stuckForLong()}}, 54 * second,
		},
		"the app was healthy, and the reconcile was not done": {
			[]phase{
				{0, []Condition{ready(ConditionTrue, "ReconciliationSucceeded"), healthy(ConditionFalse, "NotRolledOut", notRolledOut)}},
				{4 * second, []Condition{ready(ConditionUnknown, "Progressing"), healthy(ConditionTrue, "RolledOut", "3/3 objects ready")}},
				{40 * second, stuckForLong()},
			}, 40 * second,
		},
	} {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *instanceSim) {
				s.goThrough(tt.phases)

				took, err := s.wait(t.Context(), false, 5*time.Minute)

				unhealthy := requireUnhealthy(t, err, WaitFailed)
				assert.Equal(t, "ProgressDeadlineExceeded: "+notRolledOut, unhealthy.Message)
				assert.Equal(t, tt.ends, took)
			})
		})
	}
}

// What the instance said before it answered the request does not count as a
// time without the report.
func TestWaitForHealthy_UnchangedCountsTheTimeWithoutTheReportFromTheAnswerOn(t *testing.T) {
	inBubble(t, func(t *testing.T, s *instanceSim) {
		s.report(stuck()...)
		s.onLook = func(int) error {
			switch since := time.Since(s.start); {
			case since >= 2*time.Minute:
				s.answer(rolledOut()...)
			case since >= time.Minute:
				s.answer(stuckForLong()...)
			}
			return nil
		}

		took, err := s.wait(t.Context(), true, 5*time.Minute)

		require.NoError(t, err)
		assert.Equal(t, 2*time.Minute, took)
	})
}

// A reconcile that fails after one that worked is tried again by the
// controller, so it does not end the wait.
func TestWaitForHealthy_AFailureAfterReadyDoesNotEndIt(t *testing.T) {
	inBubble(t, func(t *testing.T, s *instanceSim) {
		s.onLook = func(look int) error {
			switch look {
			case 2:
				s.report(ready(ConditionFalse, "ApplyFailed"), healthy(ConditionFalse, "NotRolledOut", notRolledOut))
			case 4:
				s.report(rolledOut()...)
			}
			return nil
		}

		_, err := s.wait(t.Context(), false, 5*time.Minute)

		require.NoError(t, err)
		assert.Equal(t, 4, s.looks)
	})
}

func TestWaitForHealthy_AnInstanceWithoutObjectsIsHealthyWhenReady(t *testing.T) {
	inBubble(t, func(t *testing.T, s *instanceSim) {
		s.setStatus("inventory", map[string]any{"revision": int64(1), "count": int64(0), "entries": []any{}})
		unknown := healthy(ConditionUnknown, "HealthUnknown", "0/0 objects ready: the inventory is empty")
		s.report(ready(ConditionUnknown, "Progressing"), unknown)
		s.onLook = func(look int) error {
			if look == 2 {
				s.report(ready(ConditionTrue, "ReconciliationSucceeded"), unknown)
			}
			return nil
		}

		_, err := s.wait(t.Context(), false, 5*time.Minute)

		require.NoError(t, err)
		assert.Equal(t, 2, s.looks)
	})
}

func TestWaitForHealthy_TheTimeIsOver(t *testing.T) {
	tests := map[string]struct {
		report  []Condition
		timeout time.Duration
		lasts   time.Duration
		want    string
	}{
		"not healthy": {stuck(), 2 * time.Minute, 2 * time.Minute, notRolledOut},
		"a task failed, and the controller does not know the reason": {
			[]Condition{ready(ConditionTrue, "ReconciliationSucceeded"), healthy(ConditionFalse, "NotRolledOut", taskFailed)},
			2 * time.Minute, 2 * time.Minute, taskFailed,
		},
		"stuck from the first look on":    {stuckForLong(), 2 * time.Minute, 2 * time.Minute, notRolledOut},
		"not healthy, in the default":     {stuck(), 0, DefaultReconcileTimeout, notRolledOut},
		"never reconciled: says the last": {[]Condition{ready(ConditionUnknown, "RenderQueued")}, time.Minute, time.Minute, "RenderQueued"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *instanceSim) {
				s.report(tt.report...)

				took, err := s.wait(t.Context(), false, tt.timeout)

				unhealthy := requireUnhealthy(t, err, WaitTimedOut)
				assert.Contains(t, unhealthy.Message, tt.want)
				assert.NoError(t, unhealthy.Err, "no read and no request failed")
				assert.GreaterOrEqual(t, took, tt.lasts)
				assert.Less(t, took, tt.lasts+5*time.Second)
			})
		})
	}
}

// These end the wait at the look that shows them, also while the answer to a
// request is still missing: no report about the written version can follow.
func TestWaitForHealthy_EndsAtOnceWhenNoAnswerCanCome(t *testing.T) {
	deleted := func(s *instanceSim) {
		now := metav1.Now()
		s.obj.SetDeletionTimestamp(&now)
	}
	tests := map[string]struct {
		unchanged bool
		change    func(s *instanceSim)
		end       WaitEnd
		want      string
	}{
		"the instance is gone": {
			change: func(s *instanceSim) { s.obj = nil }, end: WaitGone, want: `gone|deleted|no longer`,
		},
		"the instance is gone before the answer": {
			unchanged: true, change: func(s *instanceSim) { s.obj = nil }, end: WaitGone, want: `gone|deleted|no longer`,
		},
		"the instance is being deleted, and healthy": {
			change: func(s *instanceSim) { deleted(s); s.report(rolledOut()...) }, end: WaitGone, want: `delet`,
		},
		// A delete makes the generation higher too.
		"the instance is being deleted, with a newer generation": {
			change: func(s *instanceSim) { deleted(s); s.obj.SetGeneration(writtenGeneration + 1) }, end: WaitGone, want: `delet`,
		},
		"somebody changed the instance": {
			change: func(s *instanceSim) { s.obj.SetGeneration(writtenGeneration + 1) }, end: WaitChanged, want: `changed`,
		},
		"somebody changed the instance before the answer": {
			unchanged: true, change: func(s *instanceSim) { s.obj.SetGeneration(writtenGeneration + 1) }, end: WaitChanged, want: `changed`,
		},
		"somebody changed the instance, and that version is healthy": {
			change: func(s *instanceSim) {
				s.obj.SetGeneration(writtenGeneration + 1)
				s.setStatus("observedGeneration", writtenGeneration+1)
				s.report(about(writtenGeneration+1, ready(ConditionTrue, "ReconciliationSucceeded")),
					about(writtenGeneration+1, healthy(ConditionTrue, "RolledOut", "all of it")))
			}, end: WaitChanged, want: `changed`,
		},
		"somebody changed the instance, and that version failed": {
			change: func(s *instanceSim) {
				s.obj.SetGeneration(writtenGeneration + 1)
				s.report(about(writtenGeneration+1, ready(ConditionFalse, "ApplyFailed")))
			}, end: WaitChanged, want: `changed`,
		},
		"the reconcile failed": {
			change: func(s *instanceSim) { s.report(ready(ConditionFalse, "ApplyFailed")) }, end: WaitNotReconciled, want: `ApplyFailed`,
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *instanceSim) {
				s.report(ready(ConditionUnknown, "Progressing"))
				s.onLook = func(look int) error {
					if look == 3 {
						tt.change(s)
					}
					return nil
				}

				took, err := s.wait(t.Context(), tt.unchanged, 5*time.Minute)

				unhealthy := requireUnhealthy(t, err, tt.end)
				assert.Regexp(t, tt.want, unhealthy.Message)
				assert.NotContains(t, unhealthy.Message, "all of it", "the health of another version is not reported")
				assert.Equal(t, 3, s.looks)
				assert.Less(t, took, 30*time.Second)
			})
		})
	}
}

func TestWaitForHealthy_AFailedReadDoesNotDecide(t *testing.T) {
	for name, unchanged := range map[string]bool{"changed spec": false, "unchanged spec": true} {
		for failing, at := range map[string]int{"the first read": 1, "a later read": 2} {
			t.Run(name+", "+failing, func(t *testing.T) {
				inBubble(t, func(t *testing.T, s *instanceSim) {
					s.onRequest = func(int) error { s.answer(stuck()...); return nil }
					s.onLook = func(look int) error {
						if look == at {
							return apierrors.NewServiceUnavailable("the API server restarts")
						}
						if look == 5 {
							s.report(rolledOut()...)
						}
						return nil
					}

					_, err := s.wait(t.Context(), unchanged, 5*time.Minute)

					require.NoError(t, err)
					assert.Equal(t, 5, s.looks)
				})
			})
		}
	}
}

func TestWaitForHealthy_TheErrorHoldsTheLastReadWhenItFailed(t *testing.T) {
	forbidden := apierrors.NewForbidden(ModuleInstanceGVR.GroupResource(), "shop", errors.New("the role is gone"))
	tests := map[string]struct {
		fails func(look int) bool
		held  bool
	}{
		"every read":                  {func(int) bool { return true }, true},
		"every read after the first":  {func(look int) bool { return look > 1 }, true},
		"one read, and later ones do": {func(look int) bool { return look == 3 }, false},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *instanceSim) {
				s.onLook = func(look int) error {
					if tt.fails(look) {
						return forbidden
					}
					return nil
				}

				took, err := s.wait(t.Context(), false, time.Minute)

				unhealthy := requireUnhealthy(t, err, WaitTimedOut)
				assert.GreaterOrEqual(t, took, time.Minute, "a refusal can be taken back")
				assert.Equal(t, tt.held, apierrors.IsForbidden(err), "%v", err)
				if tt.held {
					assert.Contains(t, unhealthy.Message, "the role is gone")
				} else {
					assert.Contains(t, unhealthy.Message, notRolledOut)
				}
			})
		})
	}
}

func TestWaitForHealthy_ReturnsTheErrorOfACanceledContext(t *testing.T) {
	inBubble(t, func(t *testing.T, s *instanceSim) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		s.onLook = func(look int) error {
			if look == 2 {
				cancel()
			}
			return nil
		}

		took, err := s.wait(ctx, false, 5*time.Minute)

		require.ErrorIs(t, err, context.Canceled)
		var unhealthy *UnhealthyError
		assert.False(t, errors.As(err, &unhealthy), "an interrupt says nothing about the health")
		assert.Less(t, took, 10*time.Second)
	})
}

// A report from before the request can be half an hour old. Whatever it says,
// it does not end the wait, and the answer does.
func TestWaitForHealthy_UnchangedCountsOnlyTheAnswer(t *testing.T) {
	old := map[string][]Condition{
		"healthy": rolledOut(),
		"failed":  {ready(ConditionFalse, "ApplyFailed")},
		"a task failed": {
			ready(ConditionTrue, "ReconciliationSucceeded"), healthy(ConditionFalse, "JobFailed", taskFailed),
		},
		"stuck": {
			ready(ConditionTrue, "ReconciliationSucceeded"), healthy(ConditionFalse, "ProgressDeadlineExceeded", notRolledOut),
		},
	}
	for name, before := range old {
		t.Run("the old report says "+name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *instanceSim) {
				s.setStatus("lastHandledReconcileAt", "an earlier request")
				s.report(before...)
				s.onLook = func(int) error {
					switch since := time.Since(s.start); {
					case since >= time.Minute:
						s.answer(rolledOut()...)
					case since >= 20*time.Second:
						s.answer(stuck()...)
					}
					return nil
				}

				took, err := s.wait(t.Context(), true, 5*time.Minute)

				require.NoError(t, err)
				assert.GreaterOrEqual(t, took, time.Minute)
				require.Len(t, s.requests, 1)
				assert.Less(t, s.requestAt[0], 5*time.Second, "the request comes first")
				assert.Contains(t, strings.Join(s.said, "\n"), "asked the controller to look")
			})
		})
	}
}

func TestWaitForHealthy_UnchangedAndBrokenSinceTheLastLook(t *testing.T) {
	tests := map[string]struct {
		answer []Condition
		end    WaitEnd
		want   string
	}{
		"not healthy":    {stuck(), WaitTimedOut, notRolledOut},
		"does not apply": {[]Condition{ready(ConditionFalse, "ApplyFailed")}, WaitNotReconciled, "ApplyFailed"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *instanceSim) {
				s.report(rolledOut()...)
				s.onRequest = func(int) error { s.answer(tt.answer...); return nil }

				_, err := s.wait(t.Context(), true, 5*time.Minute)

				unhealthy := requireUnhealthy(t, err, tt.end)
				assert.Contains(t, unhealthy.Message, tt.want)
			})
		})
	}
}

// The controller answers a value once. One that it has answered already, such
// as the time in seconds of a request a moment ago, would never be answered.
func TestWaitForHealthy_UnchangedSetsAValueThatIsNew(t *testing.T) {
	inBubble(t, func(t *testing.T, s *instanceSim) {
		before := time.Now().UTC().Format(time.RFC3339)
		s.obj.SetAnnotations(map[string]string{requestAnnotation: before})
		s.answer(stuck()...)
		s.onRequest = func(request int) error {
			if s.requests[request-1] != before {
				s.answer(rolledOut()...)
			}
			return nil
		}

		_, err := s.wait(t.Context(), true, 5*time.Minute)

		require.NoError(t, err)
		require.Len(t, s.requests, 1)
		assert.NotEqual(t, before, s.requests[0])
	})
}

// When two commands ask at once, the controller sees the later value only.
func TestWaitForHealthy_UnchangedCountsTheAnswerToAnotherCommand(t *testing.T) {
	inBubble(t, func(t *testing.T, s *instanceSim) {
		s.report(stuck()...)
		s.onLook = func(look int) error {
			if look == 3 {
				s.obj.SetAnnotations(map[string]string{requestAnnotation: "the other command"})
				s.answer(rolledOut()...)
			}
			return nil
		}

		_, err := s.wait(t.Context(), true, 5*time.Minute)

		require.NoError(t, err)
		assert.Equal(t, 3, s.looks)
		assert.Len(t, s.requests, 1)
	})
}

func TestWaitForHealthy_AControllerThatDoesNotAnswerIsNamed(t *testing.T) {
	inBubble(t, func(t *testing.T, s *instanceSim) {
		s.report(rolledOut()...)

		took, err := s.wait(t.Context(), true, 2*time.Minute)

		unhealthy := requireUnhealthy(t, err, WaitTimedOut)
		assert.Contains(t, unhealthy.Message, "1.1.0")
		assert.GreaterOrEqual(t, took, 2*time.Minute)
	})
}

func TestWaitForHealthy_ARefusedRequestEndsIt(t *testing.T) {
	refusals := map[string]error{
		"no right":      apierrors.NewForbidden(ModuleInstanceGVR.GroupResource(), "shop", errors.New("may not patch")),
		"a policy does": apierrors.NewInvalid(schema.GroupKind{Group: GroupOpmodel, Kind: KindModuleInstance}, "shop", nil),
	}
	for name, refusal := range refusals {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *instanceSim) {
				s.report(rolledOut()...)
				s.refuse = func(int) error { return refusal }

				took, err := s.wait(t.Context(), true, 5*time.Minute)

				unhealthy := requireUnhealthy(t, err, WaitRequestRefused)
				require.ErrorIs(t, unhealthy.Err, refusal)
				assert.Less(t, took, 10*time.Second)
				assert.Len(t, s.requests, 1)
				assert.NotContains(t, strings.Join(s.said, "\n"), "asked the controller to look", "nobody was asked")
			})
		})
	}
}

func TestWaitForHealthy_ALostRequestIsSentAgain(t *testing.T) {
	lost := &url.Error{Op: "Patch", URL: "https://cluster.invalid", Err: io.ErrUnexpectedEOF}
	tests := map[string]func(s *instanceSim){
		// The controller answers before the request can be sent again, so the
		// same value a second time would get no answer.
		"it arrived, and only its response is lost": func(s *instanceSim) {
			s.onRequest = func(request int) error {
				if handled := nestedString(s.obj.Object, "status", "lastHandledReconcileAt"); handled != s.requests[request-1] {
					s.answer(rolledOut()...)
				}
				if request == 1 {
					return lost
				}
				return nil
			}
		},
		"it did not arrive": func(s *instanceSim) {
			s.refuse = func(request int) error {
				if request == 1 {
					return apierrors.NewServiceUnavailable("the API server restarts")
				}
				return nil
			}
			s.onRequest = func(int) error { s.answer(rolledOut()...); return nil }
		},
	}
	for name, setUp := range tests {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *instanceSim) {
				s.report(stuck()...)
				setUp(s)

				took, err := s.wait(t.Context(), true, 5*time.Minute)

				require.NoError(t, err)
				assert.NotEmpty(t, s.requests)
				assert.LessOrEqual(t, len(s.requests), 2)
				assert.Less(t, took, 30*time.Second)
			})
		})
	}
}

func TestWaitForHealthy_ARequestThatNeverArrivesDoesNotEndWell(t *testing.T) {
	inBubble(t, func(t *testing.T, s *instanceSim) {
		s.report(rolledOut()...)
		s.refuse = func(int) error { return apierrors.NewServiceUnavailable("the API server restarts") }

		took, err := s.wait(t.Context(), true, time.Minute)

		unhealthy := requireUnhealthy(t, err, WaitTimedOut)
		assert.True(t, apierrors.IsServiceUnavailable(unhealthy.Err), "%v", unhealthy.Err)
		assert.GreaterOrEqual(t, took, time.Minute)
	})
}

// The controller looks less and less often. An app that got healthy after its
// last look is reported because of the request.
func TestWaitForHealthy_AsksForALastLook(t *testing.T) {
	tests := map[string]struct{ timeout, due time.Duration }{
		"30 seconds before the end":      {5 * time.Minute, 5*time.Minute - 30*time.Second},
		"a quarter when that is less":    {time.Minute, 45 * time.Second},
		"also between two looks":         {4 * time.Second, 3 * time.Second},
		"30 seconds of the default time": {0, DefaultReconcileTimeout - 30*time.Second},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *instanceSim) {
				s.onRequest = func(int) error { s.answer(rolledOut()...); return nil }

				_, err := s.wait(t.Context(), false, tt.timeout)

				require.NoError(t, err)
				require.Len(t, s.requestAt, 1)
				assert.GreaterOrEqual(t, s.requestAt[0], tt.due)
				assert.LessOrEqual(t, s.requestAt[0], tt.due+reconcilePollInterval)
			})
		})
	}
}

func TestWaitForHealthy_AsksForALastLookOnce(t *testing.T) {
	for name, tt := range map[string]struct {
		unchanged bool
		requests  int
	}{
		"changed spec": {false, 1}, "unchanged spec, beside the first request": {true, 2},
	} {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *instanceSim) {
				s.onRequest = func(int) error { s.answer(stuck()...); return nil }

				_, err := s.wait(t.Context(), tt.unchanged, 5*time.Minute)

				requireUnhealthy(t, err, WaitTimedOut)
				assert.Len(t, s.requests, tt.requests)
			})
		})
	}
}

func TestWaitForHealthy_ALastLookThatIsRefusedChangesNothing(t *testing.T) {
	for name, getsHealthy := range map[string]bool{"healthy by itself": true, "not healthy": false} {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *instanceSim) {
				s.refuse = func(int) error {
					return apierrors.NewForbidden(ModuleInstanceGVR.GroupResource(), "shop", errors.New("may not patch"))
				}
				s.onLook = func(int) error {
					if getsHealthy && time.Since(s.start) >= 4*time.Minute+50*time.Second {
						s.report(rolledOut()...)
					}
					return nil
				}

				_, err := s.wait(t.Context(), false, 5*time.Minute)

				assert.NotEmpty(t, s.requests)
				if getsHealthy {
					require.NoError(t, err)
					return
				}
				unhealthy := requireUnhealthy(t, err, WaitTimedOut)
				assert.Contains(t, unhealthy.Message, notRolledOut)
				assert.NotContains(t, unhealthy.Message, "may not patch")
				assert.NoError(t, unhealthy.Err)
			})
		})
	}
}

// The controller does nothing with a suspended instance and answers no
// request, so the first report of it ends the wait.
func TestWaitForHealthy_ASuspendedInstanceEndsItAtOnce(t *testing.T) {
	suspended := ready(ConditionFalse, "Suspended")
	t.Run("unchanged spec", func(t *testing.T) {
		inBubble(t, func(t *testing.T, s *instanceSim) {
			s.report(append([]Condition{suspended}, healthy(ConditionTrue, "RolledOut", "all of it"))...)

			took, err := s.wait(t.Context(), true, 5*time.Minute)

			assert.Contains(t, requireUnhealthy(t, err, WaitSuspended).Message, "suspended")
			assert.Empty(t, s.requests, "nobody answers a request")
			assert.Zero(t, took)
		})
	})
	t.Run("changed spec", func(t *testing.T) {
		inBubble(t, func(t *testing.T, s *instanceSim) {
			s.report(about(writtenGeneration-1, ready(ConditionFalse, "Suspended")))
			s.onLook = func(look int) error {
				if look == 3 {
					s.report(suspended)
				}
				return nil
			}

			took, err := s.wait(t.Context(), false, 5*time.Minute)

			requireUnhealthy(t, err, WaitSuspended)
			assert.Equal(t, 3, s.looks, "the report about the version before does not count")
			assert.Less(t, took, 10*time.Second)
		})
	})
}

// What suspends the instance decides which command helps. A namespace that
// cannot be read is not named.
func TestWaitForHealthy_SaysWhatSuspendsTheInstance(t *testing.T) {
	for name, tc := range map[string]struct {
		spec                bool
		namespace           map[string]string
		bySpec, byNamespace bool
	}{
		"its spec":                     {spec: true, namespace: map[string]string{}, bySpec: true},
		"its namespace":                {namespace: map[string]string{opmlabels.AnnotationSuspend: "true"}, byNamespace: true},
		"a value that is not allowed":  {namespace: map[string]string{opmlabels.AnnotationSuspend: "yes"}, byNamespace: true},
		"both":                         {spec: true, namespace: map[string]string{opmlabels.AnnotationSuspend: "true"}, bySpec: true, byNamespace: true},
		"a namespace that is not read": {},
		"its spec, and it is not read": {spec: true, bySpec: true},
	} {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *instanceSim) {
				s.report(ready(ConditionFalse, "Suspended"))
				s.namespace = tc.namespace
				require.NoError(t, unstructured.SetNestedField(s.obj.Object, tc.spec, "spec", "suspend"))

				took, err := s.wait(t.Context(), false, time.Minute)

				unhealthy := requireUnhealthy(t, err, WaitSuspended)
				assert.Equal(t, tc.bySpec, unhealthy.SuspendedBySpec)
				assert.Equal(t, tc.byNamespace, unhealthy.SuspendedByNamespace)
				assert.Contains(t, unhealthy.Message, "ready says Suspended")
				assert.Zero(t, took)
			})
		})
	}
}

// The annotation is gone and the controller has not looked since: its report
// still says suspended, for the same generation.
func TestWaitForHealthy_AnOldReportOfASuspendedNamespaceIsWaitedOut(t *testing.T) {
	for _, unchanged := range []bool{false, true} {
		t.Run(fmt.Sprintf("unchanged %t", unchanged), func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *instanceSim) {
				s.namespace = map[string]string{}
				s.report(ready(ConditionFalse, "Suspended"))
				s.onLook = func(look int) error {
					if look == 4 {
						s.answer(rolledOut()...)
					}
					return nil
				}

				_, err := s.wait(t.Context(), unchanged, time.Minute)

				require.NoError(t, err)
				assert.Equal(t, 4, s.looks)
				assert.Len(t, s.requests, map[bool]int{false: 0, true: 1}[unchanged])
			})
		})
	}
	t.Run("the controller never looks", func(t *testing.T) {
		inBubble(t, func(t *testing.T, s *instanceSim) {
			s.namespace = map[string]string{}
			s.report(ready(ConditionFalse, "Suspended"))

			took, err := s.wait(t.Context(), false, time.Minute)

			assert.Contains(t, requireUnhealthy(t, err, WaitTimedOut).Message, "Suspended")
			assert.Equal(t, time.Minute, took)
		})
	})
}

// The same for the wait without --wait.
func TestWaitForReconcile_AnOldReportOfASuspendedNamespaceIsWaitedOut(t *testing.T) {
	for name, tc := range map[string]struct {
		namespace map[string]string
		looks     int
	}{
		"the annotation is gone":    {map[string]string{}, 3},
		"the annotation stands":     {map[string]string{opmlabels.AnnotationSuspend: "true"}, 1},
		"the namespace is not read": {nil, 1},
	} {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, s *instanceSim) {
				s.namespace = tc.namespace
				s.report(ready(ConditionFalse, "Suspended"))
				s.onLook = func(look int) error {
					if look == 3 {
						s.report(rolledOut()...)
					}
					return nil
				}

				outcome, err := WaitForReconcile(t.Context(), s.client, "shop", "shop", writtenGeneration, time.Minute)

				require.NoError(t, err)
				assert.Equal(t, tc.looks, s.looks)
				assert.Equal(t, tc.looks == 3, outcome.Reconciled())
				assert.Equal(t, tc.looks != 3, outcome.Suspended())
			})
		})
	}
}
