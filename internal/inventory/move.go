package inventory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	"github.com/open-platform-model/cli/internal/kubernetes"
)

// Handover is what a move of an instance writes. An empty ServiceAccount and a
// false TurnPruneOn leave their field as it is.
type Handover struct {
	// Owner is the new spec.owner.
	Owner string
	// ServiceAccount is the new spec.serviceAccountName.
	ServiceAccount string
	// TurnPruneOn sets spec.prune to true.
	TurnPruneOn bool
}

// ErrInstanceChanged is wrapped by the error of a write that stopped because
// the instance is no longer the one that was read. Nothing was written then.
var ErrInstanceChanged = errors.New("the instance changed while this command ran")

const (
	// moveAttempts bounds how often a write of a move is tried.
	moveAttempts = 5
	// movePause is the pause before a write that got no answer is tried again.
	movePause = 200 * time.Millisecond
	// moveReadTimeout and moveWriteTimeout bound one request of a move, so
	// that a connection that hangs is not the only try. Webhooks may take 10
	// seconds each by default.
	moveReadTimeout  = 5 * time.Second
	moveWriteTimeout = 15 * time.Second
)

// ErrUnclear is wrapped by the error of a write that got no answer, when the
// instance could not be read since: nobody can tell whether it arrived.
var ErrUnclear = errors.New("the cluster gave no clear answer")

// PatchHandover gives the instance that rec was read from to another owner. It
// is one merge patch, so that nobody sees a half done move, and it carries the
// resourceVersion of rec: a change made since is not written over. A change of
// the status alone is no reason to stop, and the patch is sent again then. It
// is also sent again when the answer is lost, which is safe: when the first one
// arrived the second cannot, and the record shows it.
//
// An apply document would not do: the next apply of the CLI leaves the account
// and spec.prune out of its document, which removes them.
//
// The error is ErrInstanceChanged when the instance changed, NotFound when it
// is gone, and ErrUnclear when the write may have arrived. It reads the
// instance for as long as ctx allows before it says the last.
func PatchHandover(ctx context.Context, client *kubernetes.Client, rec *Record, to Handover) (*Record, error) {
	spec := map[string]any{"owner": to.Owner}
	if to.ServiceAccount != "" {
		spec["serviceAccountName"] = to.ServiceAccount
	}
	if to.TurnPruneOn {
		spec["prune"] = true
	}
	// What a move to the controller checks rests on the recorded objects. The
	// controller writes them itself until the CLI takes the instance back.
	sameInventory := to.Owner == OwnerController
	wanted := to.Of(rec)
	return patchRecord(ctx, client, rec, recordChange{
		document: func(*Record) map[string]any { return map[string]any{"spec": spec} },
		check:    func(now *Record) error { return unchanged(rec, now, sameInventory) },
		landed: func(now *Record) bool {
			return now.Generation > rec.Generation && differentHandover(wanted, now) == nil
		},
	})
}

// Of is rec as it is once the move has been written.
func (to Handover) Of(rec *Record) *Record {
	moved := *rec
	moved.Generation++
	moved.Owner = to.Owner
	if to.ServiceAccount != "" {
		moved.ServiceAccountName = to.ServiceAccount
	}
	if to.TurnPruneOn {
		on := true
		moved.SpecPrune, moved.Prune = &on, true
	}
	return &moved
}

// RestoreHandover gives the owner, the account and spec.prune of moved the
// values of before, absent ones included, for as long as the instance still
// has those of moved. Any other change made since stays. It tries again until
// ctx ends while the cluster gives no answer.
//
// It writes nothing when the instance is still the generation of before: the
// move never arrived, and the record returned is that one. The error is
// ErrInstanceChanged when somebody else has changed one of the three or the
// instance is being deleted or another one, and NotFound when it is gone.
func RestoreHandover(ctx context.Context, client *kubernetes.Client, moved, before *Record) (*Record, error) {
	spec := map[string]any{"owner": before.Owner, "serviceAccountName": nil, "prune": nil}
	if before.ServiceAccountName != "" {
		spec["serviceAccountName"] = before.ServiceAccountName
	}
	if before.SpecPrune != nil {
		spec["prune"] = *before.SpecPrune
	}
	now, err := readAgain(ctx, client, moved)
	if err != nil {
		return nil, err
	}
	if err := sameInstance(moved, now); err != nil {
		return nil, err
	}
	if now.Generation == before.Generation {
		return now, nil
	}
	if err := differentHandover(moved, now); err != nil {
		return nil, err
	}
	return patchRecord(ctx, client, now, recordChange{
		document: func(*Record) map[string]any { return map[string]any{"spec": spec} },
		check:    func(now *Record) error { return differentHandover(moved, now) },
		landed:   func(now *Record) bool { return differentHandover(before, now) == nil },
		patient:  true,
	})
}

// differentHandover is an error that names the first of owner, account and
// spec.prune that now says otherwise than want.
func differentHandover(want, now *Record) error {
	prune := func(r *Record) string {
		if r.SpecPrune == nil {
			return "absent"
		}
		return strconv.FormatBool(*r.SpecPrune)
	}
	for _, field := range []struct{ name, want, now string }{
		{"owner", want.Owner, now.Owner},
		{"ServiceAccount", want.ServiceAccountName, now.ServiceAccountName},
		{"spec.prune", prune(want), prune(now)},
	} {
		if field.want != field.now {
			return fmt.Errorf("somebody else changed the %s of %s to %q: %w", field.name, want.Name, field.now, ErrInstanceChanged)
		}
	}
	return nil
}

// ReleaseFinalizer removes the controller's cleanup finalizer, and no other,
// from the instance that rec was read from. It does so only while the spec is
// the one of rec, whose owner is the CLI: as soon as the controller has the
// instance again, the finalizer is the controller's. It tries again until ctx
// ends while the cluster gives no answer.
func ReleaseFinalizer(ctx context.Context, client *kubernetes.Client, rec *Record) error {
	if !rec.ControllerHolds() {
		return nil
	}
	if ResolveOwnership(rec) != ModeCLIExecutor {
		return fmt.Errorf("removing the finalizer of the controller from instance %q: it is the controller's: %w", rec.Name, ErrInstanceChanged)
	}
	_, err := patchRecord(ctx, client, rec, recordChange{
		document: func(now *Record) map[string]any {
			left := slices.DeleteFunc(slices.Clone(now.Finalizers), func(f string) bool { return f == CleanupFinalizer })
			return map[string]any{"metadata": map[string]any{"finalizers": left}}
		},
		check:   func(now *Record) error { return unchanged(rec, now, false) },
		landed:  func(now *Record) bool { return now.Generation == rec.Generation && !now.ControllerHolds() },
		patient: true,
	})
	return err
}

// recordChange is a write to an instance that others may change as well.
type recordChange struct {
	// document is the merge patch for the record as last read.
	document func(now *Record) map[string]any
	// check is an error when the change must not be made to now, which is the
	// same instance.
	check func(now *Record) error
	// landed says that now shows the effect of the change.
	landed func(now *Record) bool
	// patient says to go on until the context ends while there is no answer,
	// and not only for a few tries.
	patient bool
}

// patchRecord makes the change to rec, and to what it has become since for as
// long as change.check allows it.
func patchRecord(ctx context.Context, client *kubernetes.Client, rec *Record, change recordChange) (*Record, error) {
	now, lostAnswer := rec, false
	for tries := 1; ; tries++ {
		patched, err := sendRecordPatch(ctx, client, now, change.document(now))
		if err == nil {
			return patched, nil
		}
		unanswered := noAnswer(err)
		if !unanswered && !apierrors.IsConflict(err) {
			return nil, err
		}
		if unanswered {
			lostAnswer = true
			pause(ctx, movePause)
		}
		read, readErr := readAgain(ctx, client, rec)
		if readErr != nil {
			return nil, notReadSince(err, readErr, lostAnswer)
		}
		if err := sameInstance(rec, read); err != nil {
			return nil, err
		}
		if lostAnswer && change.landed(read) {
			return read, nil
		}
		if err := change.check(read); err != nil {
			return nil, err
		}
		if tries >= moveAttempts && (!unanswered || !change.patient) || ctx.Err() != nil {
			return nil, err
		}
		now = read
	}
}

// notReadSince is the error of a write that failed with err, after which the
// instance could not be read.
func notReadSince(err, readErr error, lostAnswer bool) error {
	if lostAnswer {
		return fmt.Errorf("%w: %w", ErrUnclear, errors.Join(err, readErr))
	}
	return errors.Join(err, readErr)
}

// noAnswer reports a request that may have been lost on the way.
func noAnswer(err error) bool {
	return kubernetes.Unanswered(err) && !apierrors.IsUnauthorized(err)
}

// readAgain reads the instance of rec, and tries again until ctx ends while
// there is no answer. The record is nil when the instance is gone.
func readAgain(ctx context.Context, client *kubernetes.Client, rec *Record) (*Record, error) {
	for {
		// client-go tries a read again by itself, for longer than is left here.
		once, cancel := context.WithTimeout(ctx, moveReadTimeout)
		now, err := GetRecord(once, client, rec.Name, rec.Namespace)
		cancel()
		if err == nil || !noAnswer(err) {
			return now, err
		}
		pause(ctx, movePause)
		if ctx.Err() != nil {
			return nil, err
		}
	}
}

// pause waits for d, or until ctx ends.
func pause(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

func sendRecordPatch(ctx context.Context, client *kubernetes.Client, rec *Record, document map[string]any) (*Record, error) {
	metadata, ok := document["metadata"].(map[string]any)
	if !ok {
		metadata = map[string]any{}
		document["metadata"] = metadata
	}
	metadata["resourceVersion"] = rec.ResourceVersion
	data, err := json.Marshal(document)
	if err != nil {
		return nil, fmt.Errorf("encoding the change of ModuleInstance %q: %w", rec.Name, err)
	}
	ctx, cancel := context.WithTimeout(ctx, moveWriteTimeout)
	defer cancel()
	obj, err := client.ResourceClient(ModuleInstanceGVR, rec.Namespace).Patch(ctx, rec.Name,
		types.MergePatchType, data, metav1.PatchOptions{FieldManager: fieldManager})
	if err != nil {
		return nil, fmt.Errorf("changing ModuleInstance %q: %w", rec.Name, err)
	}
	return recordFromUnstructured(obj), nil
}

// sameInstance is an error unless now is the instance was and is not being
// deleted since.
func sameInstance(was, now *Record) error {
	switch {
	case now == nil:
		return apierrors.NewNotFound(ModuleInstanceGVR.GroupResource(), was.Name)
	case now.UID != was.UID:
		return fmt.Errorf("instance %q was deleted and created again: %w", was.Name, ErrInstanceChanged)
	case now.Terminating && !was.Terminating:
		return fmt.Errorf("instance %q is being deleted: %w", was.Name, ErrInstanceChanged)
	}
	return nil
}

// unchanged is an error unless now is the instance was with the same spec,
// and, when sameInventory is set, with the same recorded objects.
func unchanged(was, now *Record, sameInventory bool) error {
	if err := sameInstance(was, now); err != nil {
		return err
	}
	switch {
	case now.Generation != was.Generation:
		return fmt.Errorf("the spec of instance %q is another one now: %w", was.Name, ErrInstanceChanged)
	case sameInventory && now.ChangedSince(was):
		return fmt.Errorf("the recorded objects of instance %q are others now: %w", was.Name, ErrInstanceChanged)
	}
	return nil
}

// ErrNotLetGo says that a controller runs, had taken the instance over and has
// not acknowledged that it is the CLI's now: it may still be applying it.
var ErrNotLetGo = errors.New("the controller has not acknowledged it")

// AwaitLetGo waits until the controller has let go of rec, an instance that
// the CLI owns, for as long as AwaitHandover does, and for HandoverBlindWait
// at most while no pod of the controller is ready. The error is ErrNotLetGo
// when a controller runs and does not answer, ErrInstanceChanged when the
// instance is no longer the CLI's or is another one, and NotFound when it is
// gone. The warning is what is not certain, empty when the controller
// acknowledged or none runs.
func AwaitLetGo(ctx context.Context, client *kubernetes.Client, rec *Record, timeout time.Duration, waiting func()) (last *Record, warning string, err error) {
	first := true
	read := func(ctx context.Context) (*Record, error) {
		if first {
			first = false
			return rec, nil
		}
		return GetRecord(ctx, client, rec.Name, rec.Namespace)
	}
	w, err := awaitAcknowledgement(ctx, client, read, timeout, true, waiting)
	if err != nil {
		return nil, "", err
	}
	if err := unchanged(rec, w.last, false); err != nil {
		return nil, "", err
	}
	switch {
	case w.answered:
		return w.last, warning, nil
	case w.found.runs == runsNone && !w.found.unseen:
		return w.last, warning, nil
	case w.found.runs == runsNone:
		warning = fmt.Sprintf("no right to read Deployment %s/%s, so a controller of the earlier install would not be seen",
			EarlierControllerNamespace, EarlierControllerDeployment)
		return w.last, warning, nil
	case w.readErr != nil && w.tookOver():
		return nil, "", fmt.Errorf("the instance could not be read again: %w", w.readErr)
	case w.found.runs == runsUnseen:
		warning = fmt.Sprintf("could not see whether a controller runs (no right to read its Deployment), and none answered within %s: "+
			"one that was still applying the instance may have added objects to it", w.limit())
		return w.last, warning, nil
	case w.doesNotStart():
		warning = fmt.Sprintf("no pod of the controller (Deployment %s/%s) is ready, and it did not answer within %s: "+
			"one that was still applying the instance may have added objects to it", w.found.namespace, w.found.name, w.limit())
		return w.last, warning, nil
	case !w.tookOver() || w.acknowledgedBefore():
		warning = fmt.Sprintf("the controller did not answer within %s; it was not applying the instance before", w.limit())
		return w.last, warning, nil
	case w.runsErr != nil:
		return nil, "", fmt.Errorf("%w within %s, and whether one runs is not known: %w", ErrNotLetGo, w.limit(), w.runsErr)
	}
	return nil, "", fmt.Errorf("%w within %s", ErrNotLetGo, w.limit())
}
