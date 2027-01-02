package kubernetes

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"

	"github.com/open-platform-model/library/opm/k8s/fieldowner"
)

// TakenOver is what the apply took over on one object, so that the API server
// no longer refuses it.
type TakenOver struct {
	Kind, Name string
	Fields     []fieldowner.TakenField
	// Unsure reports that the answer to the takeover was lost, and that the
	// object did not say whether it was stored.
	Unsure bool
}

// TookLines words what the apply took back, a line for each field.
func (t TakenOver) TookLines() []string {
	return t.lines("%s/%s: took %s back from %s")
}

// notChecked ends each line about a takeover that did not happen: the API
// server stops at the first refusal, and only a write would get past it.
const notChecked = "; the rest of this object is not checked"

// WouldTakeLines words what a real apply takes back, for a dry run.
func (t TakenOver) WouldTakeLines() []string {
	return t.lines("%s/%s: would take %s back from %s" + notChecked)
}

// DiffLines words what the apply takes back, for a diff. An older controller
// is refused where that of controllerVersion takes the field back.
func (t TakenOver) DiffLines(byController bool) []string {
	who, since := "the apply", ""
	if byController {
		who, since = "the controller", " (from "+controllerVersion+" on)"
	}
	lines := make([]string, 0, len(t.Fields))
	for _, f := range t.Fields {
		lines = append(lines, fmt.Sprintf("%s takes %s back from %s%s%s", who, printedField(f.Field), f.Manager, since, notChecked))
	}
	return lines
}

// controllerVersion is the first controller that takes such a field back.
const controllerVersion = "1.6.1"

// HeldByText says why a field stays with a program other than kubectl.
func HeldByText(f fieldowner.TakenField) string {
	return fmt.Sprintf("%s holds %s, and OPM takes back only what kubectl changed", f.Manager, printedField(f.Field))
}

// OwnershipLines words a takeover after which the object is not applied.
func (t TakenOver) OwnershipLines() []string {
	if t.Unsure {
		return t.lines("%s/%s: the cluster gave no answer, so the ownership of %s may have changed, it was that of %s; no value changed")
	}
	return t.lines("%s/%s: only the ownership of %s changed, it was that of %s; no value changed")
}

// LostApplyLines words a takeover after which the answer to the apply of the
// object was lost.
func (t TakenOver) LostApplyLines() []string {
	return t.lines("%s/%s: took %s back from %s; the cluster gave no answer to the apply after it, so the value may have changed")
}

func (t TakenOver) lines(format string) []string {
	lines := make([]string, 0, len(t.Fields))
	for _, f := range t.Fields {
		lines = append(lines, fmt.Sprintf(format, t.Kind, t.Name, printedField(f.Field), f.Manager))
	}
	return lines
}

// AddRefusal adds the refusal of a dry run of obj to r.
func (r *ApplyResult) AddRefusal(obj *unstructured.Unstructured, err error) {
	r.Errors = append(r.Errors, resourceError{
		Kind: obj.GetKind(), Name: obj.GetName(), Namespace: obj.GetNamespace(), Object: obj, Err: err, Unanswered: Unanswered(err),
	})
}

// PlanTakeOver says what the apply by manager takes over to answer the
// refusals in refused, one entry for each of them. ok is false when it cannot
// answer all of them, and then the apply takes over nothing; HeldBy names the
// other programs that stand in the way. It writes nothing.
func PlanTakeOver(ctx context.Context, client *Client, refused *ApplyResult, manager string) (plan []TakenOver, ok bool) {
	moves, ok := planAll(ctx, client, refused, manager)
	if !ok {
		return nil, false
	}
	for i := range refused.Errors {
		e := &refused.Errors[i]
		plan = append(plan, TakenOver{Kind: e.Kind, Name: e.Name, Fields: moves[i].Fields})
	}
	return plan, true
}

func planAll(ctx context.Context, client *Client, refused *ApplyResult, manager string) (moves []fieldowner.Takeover, ok bool) {
	moves, ok = make([]fieldowner.Takeover, len(refused.Errors)), true
	for i := range refused.Errors {
		e := &refused.Errors[i]
		var planned bool
		moves[i], e.HeldBy, planned = planTakeover(ctx, client, e.Object, e.Err, manager)
		// A node port used twice comes as an internal error, which reads like no
		// answer until the library finds what stands in the way.
		e.Unanswered = e.Unanswered && len(e.HeldBy) == 0
		ok = ok && planned
	}
	return moves, ok
}

// TakeOverRefused answers the refusals of a preflight that come from fields
// kubectl or the other OPM runtime owns: it takes these fields over, as
// PlanTakeOver says, and asks the API server again. Each answered refusal
// leaves refused.Errors. A refusal after a takeover is final: it has another
// cause, and it ends the work on the objects after it. An object that the
// caller may not write counts as refused, and so does one the check could not
// judge: the apply may stop at it, with the others changed. When ctx ends, the
// object in hand is finished.
func TakeOverRefused(ctx context.Context, client *Client, refused *ApplyResult) []TakenOver {
	if len(refused.Errors) == 0 {
		return nil
	}
	moves, ok := planAll(ctx, client, refused, fieldManagerName)
	if !ok {
		return nil
	}
	if len(refused.Denied)+len(refused.Unjudged) > 0 {
		refused.Errors = slices.Concat(refused.Errors, refused.Denied, refused.Unjudged)
		return nil
	}

	var taken []TakenOver
	for i := range refused.Errors {
		e := &refused.Errors[i]
		if ctx.Err() != nil {
			refused.Errors = refused.Errors[i:]
			return taken
		}
		// A canceled request may still be stored, and nobody would name it.
		reqCtx, cancel := Detached(ctx, cancelGrace)
		t, outcome := takeOver(reqCtx, client, e.Object, moves[i])
		cancel()
		if len(t.Fields) > 0 {
			taken = append(taken, t)
		}
		if outcome.err != nil && (!outcome.unanswered || !refused.NoVerdict(outcome.err)) {
			e.Err, e.Unanswered = outcome.err, outcome.unanswered
			refused.Errors = refused.Errors[i:]
			return taken
		}
	}
	refused.Errors = nil
	return taken
}

// planTakeover asks the library what manager has to take over for its apply of
// rendered to be accepted. When that is not allowed, heldBy names the other
// programs that hold it. The library reads every kind of answer: a node port
// used twice comes as an internal error.
func planTakeover(ctx context.Context, client *Client, rendered *unstructured.Unstructured, refusal error, manager string) (move fieldowner.Takeover, heldBy []fieldowner.TakenField, ok bool) {
	if rendered == nil {
		return move, nil, false
	}
	live, err := fetchLiveState(ctx, client, rendered)
	if err != nil {
		return move, nil, false
	}
	rendered, _, _ = asSent(rendered, live)
	in := fieldowner.TakeoverInput{
		Input:   fieldowner.Input{Live: live, Rendered: rendered, Managers: runtimeManagers},
		Owner:   manager,
		Refusal: refusal,
		From:    fieldowner.Kubectl,
	}
	if move, ok = fieldowner.TakeOverRefused(in); ok {
		return move, nil, true
	}
	in.From = func(string) bool { return true }
	if others, found := fieldowner.TakeOverRefused(in); found {
		for _, f := range others.Fields {
			if !fieldowner.Kubectl(f.Manager) && !slices.Contains(runtimeManagers, f.Manager) {
				heldBy = append(heldBy, f)
			}
		}
	}
	return fieldowner.Takeover{}, heldBy, false
}

// takeOver sends move and asks the API server about rendered again. After a
// write of somebody else in between it starts from the new state. After a lost
// answer it reads whether move was stored. It returns what it took and what the
// last answer says.
func takeOver(ctx context.Context, client *Client, rendered *unstructured.Unstructured, move fieldowner.Takeover) (TakenOver, preflightOutcome) {
	taken := TakenOver{Kind: rendered.GetKind(), Name: rendered.GetName()}
	for attempt := 1; ; attempt++ {
		resources, err := client.ResourceClientFor(ctx, rendered.GroupVersionKind(), rendered.GetNamespace())
		if err != nil {
			return taken, preflightOutcome{err: err}
		}
		_, err = resources.Patch(ctx, rendered.GetName(), types.MergePatchType, move.Patch, metav1.PatchOptions{FieldManager: fieldManagerName})
		stored := storedYes
		if err != nil {
			stored = storedNo
			// A repeated request conflicts with its own first write.
			if conflict := apierrors.IsConflict(err); conflict || Unanswered(err) {
				stored = takeoverStored(ctx, client, rendered, move)
				if conflict && stored == storedUnknown {
					stored = storedNo
				}
			}
		}
		if stored != storedNo {
			taken.Fields = move.Fields
		}
		if stored == storedYes {
			return taken, checkAgain(ctx, client, rendered)
		}
		taken.Unsure = stored == storedUnknown
		if !apierrors.IsConflict(err) || attempt == transitionAttempts {
			return taken, preflightOutcome{err: fmt.Errorf("taking over the ownership of a field that is in the way: %w", err)}
		}
		outcome := checkAgain(ctx, client, rendered)
		if outcome.err == nil {
			return taken, outcome
		}
		var ok bool
		if move, _, ok = planTakeover(ctx, client, rendered, outcome.err, fieldManagerName); !ok {
			return taken, outcome
		}
	}
}

// storedAnswer says whether a write whose answer was lost was stored.
type storedAnswer int

const (
	storedUnknown storedAnswer = iota
	storedNo
	storedYes
)

// takeoverStored reads whether the cluster stored move although its answer was
// lost: then the manager of the apply and those that move takes from hold what
// move leaves them. The first alone proves nothing: it may have shared the
// entry before.
func takeoverStored(ctx context.Context, client *Client, rendered *unstructured.Unstructured, move fieldowner.Takeover) storedAnswer {
	var sent metav1.PartialObjectMetadata
	if err := json.Unmarshal(move.Patch, &sent); err != nil {
		return storedUnknown
	}
	live, err := fetchLiveState(ctx, client, rendered)
	switch {
	case apierrors.IsNotFound(err):
		return storedNo
	case err != nil:
		return storedUnknown
	case live.GetResourceVersion() == sent.ResourceVersion:
		return storedNo
	}
	managers := []string{fieldManagerName}
	for _, f := range move.Fields {
		managers = append(managers, f.Manager)
	}
	for _, manager := range managers {
		want, sentOK := entriesOf(sent.ManagedFields, manager)
		have, liveOK := entriesOf(live.GetManagedFields(), manager)
		if !sentOK || !liveOK || !reflect.DeepEqual(want, have) {
			return storedUnknown
		}
	}
	return storedYes
}

// heldEntry is one entry of the managed fields of an object.
type heldEntry struct {
	operation   metav1.ManagedFieldsOperationType
	subresource string
	fields      map[string]any
}

// entriesOf is the entries of manager. ok is false when one cannot be read.
func entriesOf(managed []metav1.ManagedFieldsEntry, manager string) (held []heldEntry, ok bool) {
	for i := range managed {
		e := &managed[i]
		if e.Manager != manager {
			continue
		}
		h := heldEntry{operation: e.Operation, subresource: e.Subresource}
		if e.FieldsV1 == nil || json.Unmarshal(e.FieldsV1.GetRawBytes(), &h.fields) != nil {
			return nil, false
		}
		held = append(held, h)
	}
	return held, true
}

// checkAgain is preflightOne with a failed discovery as its error.
func checkAgain(ctx context.Context, client *Client, rendered *unstructured.Unstructured) preflightOutcome {
	outcome := preflightOne(ctx, client, rendered, false)
	if outcome.fatal != nil {
		outcome.err = outcome.fatal
	}
	return outcome
}

// takeOverInTurn repairs the refusal of one object that the preflight could
// not check. It returns the refusal that is left, nil when the object can be
// applied now.
func takeOverInTurn(ctx context.Context, client *Client, rendered *unstructured.Unstructured, refusal error) (taken TakenOver, heldBy []fieldowner.TakenField, left error) {
	move, heldBy, ok := planTakeover(ctx, client, rendered, refusal, fieldManagerName)
	if !ok {
		return taken, heldBy, refusal
	}
	taken, outcome := takeOver(ctx, client, rendered, move)
	return taken, nil, outcome.err
}
