package kubernetes

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/library/opm/k8s/health"
)

// WaitPollInterval is how often the wait loops re-check the cluster. A
// variable so tests can poll faster; only tests may change it.
var WaitPollInterval = 2 * time.Second

// conditionEstablished is the CustomResourceDefinition condition type that
// reports the API server serves the new kind.
const conditionEstablished = "Established"

// conditionStatusTrue is the Kubernetes condition status value representing "true".
const conditionStatusTrue = "True"

// ReadyPredicate reports whether a live object (as currently observed on the
// cluster) is ready.
type ReadyPredicate func(obj *unstructured.Unstructured) bool

// CRDEstablishedPredicate reports whether a CustomResourceDefinition has
// reached the Established=True condition.
func CRDEstablishedPredicate(obj *unstructured.Unstructured) bool {
	conditions, found, err := unstructured.NestedSlice(obj.Object, "status", "conditions")
	if err != nil || !found {
		return false
	}
	for _, raw := range conditions {
		c, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		condType, _, _ := unstructured.NestedString(c, "type")     //nolint:errcheck // best-effort condition parsing
		condStatus, _, _ := unstructured.NestedString(c, "status") //nolint:errcheck // best-effort condition parsing
		if condType == conditionEstablished && condStatus == conditionStatusTrue {
			return true
		}
	}
	return false
}

// HealthyPredicate reports whether a live object is healthy by the same rule
// `opm instance status` applies: health.Evaluate judged by health.IsHealthy,
// from the library's opm/k8s/health.
// Workloads must have finished their rollout, Jobs completed and PVCs bound;
// kinds with no readiness concept are healthy once they exist.
func HealthyPredicate(obj *unstructured.Unstructured) bool {
	return health.IsHealthy(health.Evaluate(obj))
}

// AbsentPredicate is the readiness predicate of absence mode: no live object
// ever satisfies it, so the wait ends only when every object reads NotFound.
func AbsentPredicate(*unstructured.Unstructured) bool { return false }

// waitMode selects how the poll loop treats a NotFound read.
type waitMode int

const (
	// modeReady waits for live objects to satisfy the predicate. A NotFound
	// read is a definitive failure: the caller applied the object and it has
	// since disappeared, so polling until the deadline would only hide it.
	modeReady waitMode = iota

	// modeAbsent waits for objects to disappear. A NotFound read satisfies
	// the predicate; a live object is checked against it (AbsentPredicate
	// keeps it pending).
	modeAbsent
)

// Wait polls the live state of each object on the cluster until predicate
// reports every one ready, or ctx is done. It carries no timeout of its own:
// the caller's ctx deadline is the budget, and since marks when that budget
// started so the timeout error reports the time actually consumed. An object
// that reads NotFound fails the wait at once, naming it: the caller applied it
// and it has since disappeared. Any other Get error counts as not yet ready.
func Wait(ctx context.Context, client *Client, objs []*unstructured.Unstructured, predicate ReadyPredicate, since time.Time) error {
	return waitUntil(ctx, client, objs, predicate, modeReady, since, WaitPollInterval)
}

// FailedError names the objects that Kubernetes reports as failed for good.
type FailedError struct{ Failed []FailedObject }

// FailedObject is one of them, with its reason from the library's opm/k8s/health.
type FailedObject struct {
	Object *unstructured.Unstructured
	Reason string
}

func (e *FailedError) Error() string {
	lines := make([]string, len(e.Failed))
	for i, f := range e.Failed {
		lines[i] = fmt.Sprintf("%s has failed (%s)", describeObjects([]*unstructured.Unstructured{f.Object}), f.Reason)
	}
	return strings.Join(lines, ", ")
}

// WaitHealthy is Wait for HealthyPredicate that ends with a *FailedError as
// soon as Kubernetes reports an object as failed. The error names every object
// that had failed at that look. A Deployment that is stuck from the first look
// on is waited for: its cause may be repaired, and Kubernetes takes the report
// back only when the app is available.
//
// Every look reads all objects, so that it ends well only when all of them are
// healthy at once. Only a Job that was seen complete is not read again. stands,
// when set, runs after each look: a *HealthUnknownError ends the wait, and any
// other error says that it is not known whether the objects are still those of
// the caller, so that the look cannot end well.
func WaitHealthy(ctx context.Context, client *Client, objs []*unstructured.Unstructured, since time.Time, stands func(context.Context) error) error {
	if len(objs) == 0 {
		return nil
	}
	ticker := time.NewTicker(WaitPollInterval)
	defer ticker.Stop()

	looks := healthLooks{moving: map[*unstructured.Unstructured]bool{}, finished: map[*unstructured.Unstructured]bool{}}
	var last []*unstructured.Unstructured
	for first := true; ; first = false {
		pending, err := looks.look(ctx, client, objs)
		var unknown error
		if stands != nil {
			unknown = stands(ctx)
		}
		// A look that the end of the time cut off says nothing about the
		// objects that it did not reach.
		if ctx.Err() != nil && len(pending) > 0 && !first {
			pending = last
		}
		last = pending
		var replaced *HealthUnknownError
		switch {
		case errors.As(unknown, &replaced):
			return replaced
		case err != nil:
			return err
		case len(pending) == 0 && unknown == nil:
			return nil
		}

		select {
		case <-ctx.Done():
			elapsed := time.Since(since).Round(time.Second)
			switch {
			case !errors.Is(ctx.Err(), context.DeadlineExceeded):
				return ctx.Err()
			case len(pending) == 0:
				return &HealthUnknownError{Message: fmt.Sprintf("timed out after %s: %v", elapsed, unknown)}
			}
			return fmt.Errorf("timed out after %s waiting for %s to become ready", elapsed, describeObjects(pending))
		case <-ticker.C:
		}
	}
}

// HealthUnknownError ends a health wait that cannot tell the health of what the
// caller applied: the objects are no longer its own, or that is not known.
type HealthUnknownError struct{ Message string }

func (e *HealthUnknownError) Error() string { return e.Message }

// healthLooks is what a health wait keeps from look to look: which objects it
// saw without the report of a stuck rollout, and which Jobs it saw complete.
type healthLooks struct {
	moving, finished map[*unstructured.Unstructured]bool
}

// look reads the objects and returns those that are not healthy. Those that
// have failed come back as a *FailedError once all were read.
func (l healthLooks) look(ctx context.Context, client *Client, objs []*unstructured.Unstructured) (pending []*unstructured.Unstructured, err error) {
	var failed []FailedObject
	for _, obj := range objs {
		if l.finished[obj] {
			continue
		}
		live, err := readWaited(ctx, client, obj)
		switch {
		case apierrors.IsNotFound(err):
			return nil, disappeared(obj)
		case isUnresolved(err):
			return nil, err
		case err != nil:
			pending = append(pending, obj)
			continue
		}
		reason, isFailed := health.Failed(live)
		if isFailed && (reason != health.ReasonProgressDeadlineExceeded || l.moving[obj]) {
			failed = append(failed, FailedObject{Object: obj, Reason: reason})
		}
		l.moving[obj] = l.moving[obj] || !reportsStuck(live)
		l.finished[obj] = health.Evaluate(live) == health.Complete
		if !HealthyPredicate(live) {
			pending = append(pending, obj)
		}
	}
	if len(failed) > 0 {
		return nil, &FailedError{Failed: failed}
	}
	return pending, nil
}

// WaitAbsent polls each object until every one reads NotFound, or ctx is
// done. It carries no timeout of its own: the caller's ctx deadline is the
// budget, and since marks when that budget started so the timeout error
// reports the time actually consumed. Any Get error other than NotFound
// counts as still present.
func WaitAbsent(ctx context.Context, client *Client, objs []*unstructured.Unstructured, since time.Time) error {
	return waitUntil(ctx, client, objs, AbsentPredicate, modeAbsent, since, WaitPollInterval)
}

// waitUntil is the shared poll loop behind Wait and WaitAbsent. since is when
// the budget in force (ctx's deadline) started; the timeout error reports the
// elapsed time from it rather than any nominal --timeout value, so a deadline
// shared across several waits is reported honestly.
func waitUntil(ctx context.Context, client *Client, objs []*unstructured.Unstructured, predicate ReadyPredicate, mode waitMode, since time.Time, pollInterval time.Duration) error {
	if len(objs) == 0 {
		return nil
	}

	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	remaining := objs
	for {
		var err error
		remaining, err = pollObjects(ctx, client, remaining, predicate, mode)
		if err != nil {
			return err
		}
		if len(remaining) == 0 {
			return nil
		}

		select {
		case <-ctx.Done():
			if !errors.Is(ctx.Err(), context.DeadlineExceeded) {
				// Canceled by the caller (e.g. Ctrl-C), not by the budget.
				return ctx.Err()
			}
			elapsed := time.Since(since).Round(time.Second)
			if mode == modeAbsent {
				return fmt.Errorf("timed out after %s waiting for %s to finish terminating", elapsed, describeObjects(remaining))
			}
			return fmt.Errorf("timed out after %s waiting for %s to become ready", elapsed, describeObjects(remaining))
		case <-ticker.C:
		}
	}
}

// pollObjects fetches the live state of each object and returns those that
// don't yet satisfy predicate. A NotFound read satisfies absence mode and
// fails readiness mode with an error naming the object; any other Get error
// leaves the object pending in both modes. A kind that cannot be resolved
// (not served, or a failed discovery request) is returned as an error in both
// modes: it is never read as an object that is gone.
func pollObjects(ctx context.Context, client *Client, objs []*unstructured.Unstructured, predicate ReadyPredicate, mode waitMode) ([]*unstructured.Unstructured, error) {
	var pending []*unstructured.Unstructured
	for _, obj := range objs {
		live, err := readWaited(ctx, client, obj)
		switch {
		case isUnresolved(err):
			return nil, err
		case apierrors.IsNotFound(err):
			if mode != modeAbsent {
				return nil, disappeared(obj)
			}
		case err != nil || !predicate(live):
			pending = append(pending, obj)
		}
	}
	return pending, nil
}

// unresolvedError is an object whose kind the cluster could not place.
type unresolvedError struct{ err error }

func (e *unresolvedError) Error() string { return e.err.Error() }

func (e *unresolvedError) Unwrap() error { return e.err }

func isUnresolved(err error) bool {
	var unresolved *unresolvedError
	return errors.As(err, &unresolved)
}

// readWaited reads the live state of an object that is waited for.
func readWaited(ctx context.Context, client *Client, obj *unstructured.Unstructured) (*unstructured.Unstructured, error) {
	resource, err := client.ResourceClientFor(ctx, obj.GroupVersionKind(), obj.GetNamespace())
	if err != nil {
		return nil, &unresolvedError{fmt.Errorf("%s: %w", describeObjects([]*unstructured.Unstructured{obj}), err)}
	}
	return resource.Get(ctx, obj.GetName(), metav1.GetOptions{})
}

// disappeared is the error for an applied object that is gone.
func disappeared(obj *unstructured.Unstructured) error {
	return fmt.Errorf("%s was applied and has since disappeared", describeObjects([]*unstructured.Unstructured{obj}))
}

// reportsStuck reports that live holds the report of a stuck rollout, whatever
// generation it is about: after a change of only the replicas, Kubernetes
// shows the old report first for the earlier and then for the new generation.
func reportsStuck(live *unstructured.Unstructured) bool {
	observed := live.DeepCopy()
	if err := unstructured.SetNestedField(observed.Object, observed.GetGeneration(), "status", "observedGeneration"); err != nil {
		return false
	}
	return health.ProgressDeadlineExceeded(observed)
}

func describeObjects(objs []*unstructured.Unstructured) string {
	return strings.Join(DescribeObjectList(objs), ", ")
}

// DescribeObjectList names each object as Kind/name, adding "in <namespace>"
// for a namespaced one.
func DescribeObjectList(objs []*unstructured.Unstructured) []string {
	names := make([]string, len(objs))
	for i, obj := range objs {
		if ns := obj.GetNamespace(); ns != "" {
			names[i] = fmt.Sprintf("%s/%s in %s", obj.GetKind(), obj.GetName(), ns)
		} else {
			names[i] = fmt.Sprintf("%s/%s", obj.GetKind(), obj.GetName())
		}
	}
	return names
}
