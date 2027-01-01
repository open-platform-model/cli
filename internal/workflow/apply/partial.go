package apply

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/charmbracelet/log"

	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
)

// recordGrace is how long the write of the record may still run after the
// apply was canceled.
const recordGrace = 30 * time.Second

// recordContext is the context of the record write: it outlives the cancel of
// ctx by recordGrace.
func recordContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return kubernetes.Detached(ctx, recordGrace)
}

// partialApply is an apply that did not finish. It prunes nothing and records
// the union of what the record held and what was applied, so that status,
// list and delete see every object, and a later apply prunes what is stale.
type partialApply struct {
	req         Request
	prevRecord  *inventory.Record
	prevEntries []k8sinventory.Entry
	result      *kubernetes.ApplyResult
	digest      string
	log         *log.Logger
}

// recordState is what record did.
type recordState int

const (
	// recordUntouched: nothing was applied that the record does not say
	// already, so it was not written.
	recordUntouched recordState = iota
	recordWritten
	recordFailed
)

func (p partialApply) record(ctx context.Context) recordState {
	if p.result == nil || p.req.Result.Instance.UUID == "" || len(p.result.Objects) == 0 {
		return recordUntouched
	}
	entries, added := mergeEntries(p.prevEntries, CurrentInventoryEntries(p.result.Objects))
	if !added && p.result.Created+p.result.Configured == 0 {
		return recordUntouched
	}

	writeCtx, cancel := recordContext(ctx)
	defer cancel()
	// Whether another command wrote the record too makes no difference to the
	// caller: this apply fails and asks for another run already.
	if _, err := writeRecord(writeCtx, p.req, p.prevRecord, entries, p.digest, true, p.log); err != nil {
		p.log.Error(notRecorded, "error", err)
		return recordFailed
	}
	return recordWritten
}

// mergeEntries is the union of recorded and applied, each object once, in the
// form applied gives it. added reports an object that recorded does not hold.
func mergeEntries(recorded, applied []k8sinventory.Entry) (merged []k8sinventory.Entry, added bool) {
	merged = append([]k8sinventory.Entry{}, recorded...)
	for _, a := range applied {
		i := slices.IndexFunc(merged, func(e k8sinventory.Entry) bool { return k8sinventory.SameObject(e, a) })
		if i < 0 {
			merged = append(merged, a)
			added = true
			continue
		}
		merged[i] = a
	}
	return merged, added
}

// outcome words what was applied and recorded.
func (p partialApply) outcome(state recordState) string {
	applied := 0
	if p.result != nil {
		applied = p.result.Applied
	}
	switch state {
	case recordWritten:
		return fmt.Sprintf("%d applied and recorded; nothing was pruned", applied)
	case recordFailed:
		return fmt.Sprintf("%d applied but NOT recorded; nothing was pruned", applied)
	case recordUntouched:
	}
	return fmt.Sprintf("%d applied; nothing was pruned", applied)
}

// refused ends an apply in which the cluster refused objects, of total sent.
func (p partialApply) refused(ctx context.Context, total int) error {
	state := p.record(ctx)
	p.log.Error(fmt.Sprintf("apply failed: %d of %d resource(s) refused, %s", len(p.result.Errors), total, p.outcome(state)))
	return &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: fmt.Errorf("%d resource(s) failed to apply", len(p.result.Errors)), Printed: true}
}

// interrupted ends an apply that a signal, a cancellation or a deadline
// stopped; cause is the error it stopped with, if any.
func (p partialApply) interrupted(ctx context.Context, total int, cause error) error {
	if p.result != nil {
		logApplyErrors(p.result, p.req.Result.Instance.Namespace, p.log)
	}
	what := "interrupted"
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		what = "timed out"
		if cause == nil {
			cause = ctx.Err()
		}
	}
	state := p.record(ctx)
	err := fmt.Errorf("apply %s: of %d resource(s), %s; run apply again to finish", what, total, p.outcome(state))
	if cause != nil && !errors.Is(cause, context.Canceled) {
		err = fmt.Errorf("%w: %w", err, cause)
	}
	p.log.Error(err.Error())
	return &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: err, Printed: true}
}

// canceled reports whether a signal, or the caller, canceled the apply. A
// deadline that ran out is not a cancel.
func canceled(ctx context.Context) bool { return errors.Is(ctx.Err(), context.Canceled) }

// interrupted ends an apply that was canceled after its objects were sent;
// what says how far it got.
func interrupted(instanceLog *log.Logger, what string) error {
	err := fmt.Errorf("apply interrupted: %s", what)
	instanceLog.Error(err.Error())
	return &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: err, Printed: true}
}

// entriesWithout is entries without the objects the guard let go: they are
// another instance's now.
func entriesWithout(entries []k8sinventory.Entry, letGo []inventory.LetGo) []k8sinventory.Entry {
	return slices.DeleteFunc(slices.Clone(entries), func(e k8sinventory.Entry) bool {
		return slices.ContainsFunc(letGo, func(lg inventory.LetGo) bool { return k8sinventory.SameObject(lg.Entry, e) })
	})
}

// unionStrings is the values of a and b, sorted, each once; never nil, so
// that an empty union is still written.
func unionStrings(a, b []string) []string {
	out := append(append([]string{}, a...), b...)
	slices.Sort(out)
	return slices.Compact(out)
}

// logSkippedByNoPrune reports the stale objects --no-prune leaves in the
// cluster and in the record.
func logSkippedByNoPrune(skipped []k8sinventory.Entry, instanceLog *log.Logger) {
	instanceLog.Info(fmt.Sprintf("--no-prune leaves %d stale resource(s) in the cluster; they stay recorded, so a later apply without the flag prunes those that nothing keeps", len(skipped)))
}

// closingLine is the success line of a real apply.
func closingLine(req Request, result *kubernetes.ApplyResult, pruned int) string {
	var msg string
	switch {
	case result == nil && len(req.Result.Resources) == 0:
		msg = req.Options.SuccessAppliedMessage + ": the instance has no resources"
	case result == nil:
		msg = req.Options.SuccessAppliedMessage + ": nothing to apply"
	case result.Unchanged == result.Applied && pruned == 0:
		msg = req.Options.SuccessUpToDateMessage
	default:
		msg = req.Options.SuccessAppliedMessage
	}
	if pruned > 0 {
		msg += fmt.Sprintf(" (%d stale resource(s) pruned)", pruned)
	}
	return msg
}

// dryRunClosingLine is the closing line of a dry run that found no fault.
func dryRunClosingLine(result *kubernetes.ApplyResult, wouldPrune int) string {
	if result == nil {
		result = &kubernetes.ApplyResult{}
	}
	line := FormatDryRunSummary(result)
	if wouldPrune > 0 {
		line += fmt.Sprintf(", %d would be pruned", wouldPrune)
	}
	return line
}
