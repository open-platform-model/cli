package apply

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"

	"github.com/charmbracelet/log"

	"github.com/open-platform-model/library/opm/k8s/revisions"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	workflowrender "github.com/open-platform-model/cli/internal/workflow/render"
)

// maxFields is how many names an entry of status.revisions can have.
const maxFields = 20

// checked is whether the record alone can build the version of the files again.
type checked struct {
	restore revisions.Restore
	fields  []string
	// unknown is why nobody can tell, and nil else.
	unknown error
}

// check builds the version a second time, from what its revision holds alone,
// and compares the two. It does so once for an apply. The error is an
// interrupt.
func (req *Request) check(ctx context.Context) error {
	if req.checked != nil {
		return nil
	}
	if req.Result.SourceLocal {
		req.checked = &checked{restore: revisions.LocalModule}
		return nil
	}
	if req.FromRevision == nil {
		return nil
	}
	version, err := req.version()
	if err != nil {
		return nil // remember says that the values cannot be read
	}
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	context.AfterFunc(ctx, stop) // a second signal kills the command
	built, err := req.FromRevision(ctx, version)
	switch {
	case ctx.Err() != nil:
		return &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: errors.New("interrupted; nothing was changed")}
	case err != nil && exitCodeOf(err) == opmexit.ExitNotFound:
		req.checked = &checked{restore: revisions.LocalModule}
	case err != nil:
		req.checked = &checked{unknown: err}
	case built.RenderDigest == req.Result.RenderDigest:
		req.checked = &checked{restore: revisions.Exact}
	default:
		req.checked = &checked{restore: revisions.PackageFields, fields: fieldNames(req.Result, built)}
	}
	return nil
}

// fieldNames are the fields that only files has, as an entry of the list names
// them. It is empty when files only takes something away.
func fieldNames(files, built *workflowrender.Result) []string {
	all := workflowrender.FileOnlyFields(files, built)
	names := make([]string, 0, min(len(all), maxFields))
	for _, field := range all[:min(len(all), maxFields)] {
		names = append(names, field.Short(files.Instance.Namespace))
	}
	return names
}

// needsCheck reports whether the apply writes an entry that no check stands in
// yet. rec is nil when there is none.
func (req *Request) needsCheck(rec *inventory.Record) bool {
	if !req.remembers() || req.Restore != nil {
		return false
	}
	if rec == nil {
		return true
	}
	newest := rec.NewestRevision()
	return rec.RevisionLimit() > 0 &&
		(newest == nil || newest.Restore == "" || newest.RenderDigest != req.Result.RenderDigest || !rec.Holds(*newest))
}

// sayCheck says when the version cannot come back later, and why.
func (req *Request) sayCheck(instanceLog *log.Logger) {
	if req.checked == nil {
		return
	}
	const cannot = "'opm instance rollback' cannot bring this version back: "
	switch {
	case req.checked.unknown != nil:
		instanceLog.Warn(Dropped{Unknown: req.checked.unknown}.because("nobody can tell whether 'opm instance rollback' can bring this version back").Error())
	case req.checked.restore == revisions.LocalModule:
		instanceLog.Info(cannot + "its module came from files and not from a registry")
	case req.checked.restore != revisions.PackageFields:
	case len(req.checked.fields) == 0:
		instanceLog.Info(cannot + "its files change what the module and its values give")
	default:
		const shown = 3
		names, more := req.checked.fields, ""
		if n := len(names) - shown; n > 0 {
			names, more = names[:shown], fmt.Sprintf(" and %d more", n)
			if len(req.checked.fields) == maxFields {
				more = " and more"
			}
		}
		instanceLog.Info(cannot + "only its files set " + strings.Join(names, ", ") + more)
	}
}

// leftBehind is LeftBehind for the version of the files, which is checked first
// when that can change the answer: whoever repairs the app with a field beside
// the values changes neither the module nor a value. The error is an interrupt.
func (req *Request) leftBehind(ctx context.Context, rec *inventory.Record, all []revisions.Revision) (behind revisions.Revision, ok bool, err error) {
	next, err := req.version()
	if err != nil || !slices.ContainsFunc(all, func(r revisions.Revision) bool { return r.RestoredFrom != 0 }) {
		return revisions.Revision{}, false, nil //nolint:nilerr // remember says that the values cannot be read
	}
	// The controller applies the module and the values alone, whatever else the
	// files set.
	if inventory.ResolveOwnership(rec) != inventory.ModeControllerOwned &&
		next.RenderDigest != all[len(all)-1].RenderDigest &&
		slices.ContainsFunc(all, func(r revisions.Revision) bool { return revisions.SameVersion(inventory.Unchecked(r), next) }) {
		if err := req.check(ctx); err != nil {
			return revisions.Revision{}, false, err
		}
		if next, err = req.version(); err != nil {
			return revisions.Revision{}, false, nil //nolint:nilerr // as above
		}
	}
	if behind, ok = revisions.LeftBehind(all, next); !ok && next.Restore == "" {
		// Nobody can tell, but the same objects are the same version.
		next.Restore = revisions.PackageFields
		behind, ok = revisions.LeftBehind(all, next)
	}
	return behind, ok, nil
}
