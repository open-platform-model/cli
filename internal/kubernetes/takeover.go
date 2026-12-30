package kubernetes

import (
	"context"
	"fmt"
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
}

// TookLines words what the apply took back, a line for each field.
func (t TakenOver) TookLines() []string {
	return t.lines("%s/%s: took %s back from %s")
}

// OwnershipLines words a takeover after which the object is not applied.
func (t TakenOver) OwnershipLines() []string {
	return t.lines("%s/%s: only the ownership of %s changed, it was that of %s; no value changed")
}

func (t TakenOver) lines(format string) []string {
	lines := make([]string, 0, len(t.Fields))
	for _, f := range t.Fields {
		lines = append(lines, fmt.Sprintf(format, t.Kind, t.Name, f.Field, f.Manager))
	}
	return lines
}

// TakeOverRefused answers the refusals of a preflight that come from fields
// kubectl or the other OPM runtime owns: it takes these fields over and asks
// the API server again. Each answered refusal leaves refused.Errors. When it
// cannot answer all of them it changes nothing, and names in HeldBy the other
// programs that stand in the way. A refusal after a takeover is final: it has
// another cause, and it ends the work on the objects after it.
func TakeOverRefused(ctx context.Context, client *Client, refused *ApplyResult) []TakenOver {
	moves := make([]fieldowner.Takeover, len(refused.Errors))
	all := true
	for i := range refused.Errors {
		e := &refused.Errors[i]
		var ok bool
		moves[i], e.HeldBy, ok = planTakeover(ctx, client, e.Object, e.Err)
		all = all && ok
	}
	if !all {
		return nil
	}

	var taken []TakenOver
	for i := range refused.Errors {
		e := &refused.Errors[i]
		fields, outcome := takeOver(ctx, client, e.Object, moves[i])
		if len(fields) > 0 {
			taken = append(taken, TakenOver{Kind: e.Kind, Name: e.Name, Fields: fields})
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

// planTakeover asks the library what has to be taken over for the apply of
// rendered to be accepted. When that is not allowed, heldBy names the other
// programs that hold it. The library reads every kind of answer: a node port
// used twice comes as an internal error.
func planTakeover(ctx context.Context, client *Client, rendered *unstructured.Unstructured, refusal error) (move fieldowner.Takeover, heldBy []fieldowner.TakenField, ok bool) {
	if rendered == nil {
		return move, nil, false
	}
	live, err := fetchLiveState(ctx, client, rendered)
	if err != nil {
		return move, nil, false
	}
	in := fieldowner.TakeoverInput{
		Input:   fieldowner.Input{Live: live, Rendered: rendered, Managers: runtimeManagers},
		Owner:   fieldManagerName,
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
// write of somebody else in between it starts from the new state. It returns
// the fields it took and what the last answer says.
func takeOver(ctx context.Context, client *Client, rendered *unstructured.Unstructured, move fieldowner.Takeover) ([]fieldowner.TakenField, preflightOutcome) {
	for attempt := 1; ; attempt++ {
		resources, err := client.ResourceClientFor(ctx, rendered.GroupVersionKind(), rendered.GetNamespace())
		if err != nil {
			return nil, preflightOutcome{err: err}
		}
		_, err = resources.Patch(ctx, rendered.GetName(), types.MergePatchType, move.Patch, metav1.PatchOptions{FieldManager: fieldManagerName})
		if err == nil {
			return move.Fields, checkAgain(ctx, client, rendered)
		}
		if !apierrors.IsConflict(err) || attempt == transitionAttempts {
			return nil, preflightOutcome{err: fmt.Errorf("taking over the ownership of a field that is in the way: %w", err)}
		}
		outcome := checkAgain(ctx, client, rendered)
		if outcome.err == nil {
			return nil, outcome
		}
		var ok bool
		if move, _, ok = planTakeover(ctx, client, rendered, outcome.err); !ok {
			return nil, outcome
		}
	}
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
	taken = TakenOver{Kind: rendered.GetKind(), Name: rendered.GetName()}
	move, heldBy, ok := planTakeover(ctx, client, rendered, refusal)
	if !ok {
		return taken, heldBy, refusal
	}
	var outcome preflightOutcome
	taken.Fields, outcome = takeOver(ctx, client, rendered, move)
	return taken, nil, outcome.err
}
