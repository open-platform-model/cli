package inventory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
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
)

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
// The error is ErrInstanceChanged when the instance changed, and NotFound when
// it is gone.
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
	return patchRecord(ctx, client, rec, sameInventory,
		func(*Record) map[string]any { return map[string]any{"spec": spec} },
		func(now *Record) bool {
			return now.Generation == rec.Generation+1 && now.Owner == to.Owner &&
				(to.ServiceAccount == "" || now.ServiceAccountName == to.ServiceAccount) &&
				(!to.TurnPruneOn || now.Prune)
		})
}

// ReleaseFinalizer removes the controller's cleanup finalizer, and no other,
// from the instance that rec was read from. It does so only while the spec is
// the one of rec, whose owner is the CLI: as soon as the controller has the
// instance again, the finalizer is the controller's.
func ReleaseFinalizer(ctx context.Context, client *kubernetes.Client, rec *Record) error {
	if !rec.ControllerHolds() {
		return nil
	}
	if ResolveOwnership(rec) != ModeCLIExecutor {
		return fmt.Errorf("removing the finalizer of the controller from instance %q: it is the controller's: %w", rec.Name, ErrInstanceChanged)
	}
	_, err := patchRecord(ctx, client, rec, false,
		func(now *Record) map[string]any {
			left := slices.DeleteFunc(slices.Clone(now.Finalizers), func(f string) bool { return f == CleanupFinalizer })
			return map[string]any{"metadata": map[string]any{"finalizers": left}}
		},
		func(now *Record) bool { return now.Generation == rec.Generation && !now.ControllerHolds() })
	return err
}

// patchRecord sends a merge patch to the instance that rec was read from, for
// as long as the instance is unchanged. document gives the patch for the
// record as last read, and landed says that a record shows its effect.
func patchRecord(ctx context.Context, client *kubernetes.Client, rec *Record, sameInventory bool,
	document func(now *Record) map[string]any, landed func(now *Record) bool,
) (*Record, error) {
	now, lostAnswer := rec, false
	for attempt := 1; ; attempt++ {
		patched, err := sendRecordPatch(ctx, client, now, document(now))
		if err == nil {
			return patched, nil
		}
		unanswered := kubernetes.Unanswered(err) && !apierrors.IsUnauthorized(err)
		if attempt == moveAttempts || !unanswered && !apierrors.IsConflict(err) {
			return nil, err
		}
		if unanswered {
			lostAnswer = true
			pause(ctx, movePause)
		}
		read, readErr := GetRecord(ctx, client, rec.Name, rec.Namespace)
		if readErr != nil {
			return nil, errors.Join(err, readErr)
		}
		if lostAnswer && read != nil && read.UID == rec.UID && landed(read) {
			return read, nil
		}
		if err := unchanged(rec, read, sameInventory); err != nil {
			return nil, err
		}
		now = read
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
	obj, err := client.ResourceClient(ModuleInstanceGVR, rec.Namespace).Patch(ctx, rec.Name,
		types.MergePatchType, data, metav1.PatchOptions{FieldManager: fieldManager})
	if err != nil {
		return nil, fmt.Errorf("changing ModuleInstance %q: %w", rec.Name, err)
	}
	return recordFromUnstructured(obj), nil
}

// unchanged is an error unless now is the instance was with the same spec,
// and, when sameInventory is set, with the same recorded objects.
func unchanged(was, now *Record, sameInventory bool) error {
	switch {
	case now == nil:
		return apierrors.NewNotFound(ModuleInstanceGVR.GroupResource(), was.Name)
	case now.UID != was.UID:
		return fmt.Errorf("instance %q was deleted and created again: %w", was.Name, ErrInstanceChanged)
	case now.Terminating && !was.Terminating:
		return fmt.Errorf("instance %q is being deleted: %w", was.Name, ErrInstanceChanged)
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
// the CLI owns, for as long as AwaitHandover does. The error is ErrNotLetGo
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
	w, err := awaitAcknowledgement(ctx, client, read, timeout, waiting)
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
	case !w.tookOver() || w.acknowledgedBefore():
		warning = fmt.Sprintf("the controller did not answer within %s; it was not applying the instance before", w.limit())
		return w.last, warning, nil
	case w.runsErr != nil:
		return nil, "", fmt.Errorf("%w within %s, and whether one runs is not known: %w", ErrNotLetGo, w.limit(), w.runsErr)
	}
	return nil, "", fmt.Errorf("%w within %s", ErrNotLetGo, w.limit())
}
