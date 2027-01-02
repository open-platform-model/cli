package apply

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/charmbracelet/log"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"
	"github.com/open-platform-model/library/opm/k8s/revisions"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
	"github.com/open-platform-model/cli/internal/platform"
	workflowrender "github.com/open-platform-model/cli/internal/workflow/render"
)

// remembers reports whether the apply keeps the list of versions. The
// controller's own instance has none: an earlier controller comes back with
// `opm controller install --version`.
func (req *Request) remembers() bool {
	return !req.Options.SkipControllerCeiling && !req.omitRevisions && !req.Options.DryRun
}

// warnNotRemembered says once that the definition in the cluster has no list.
func warnNotRemembered(req *Request, instanceLog *log.Logger) {
	if req.omitRevisions && !req.Options.SkipControllerCeiling {
		instanceLog.Warn("this version is not remembered, so 'opm instance rollback' cannot bring it back: " +
			"the ModuleInstance CRD has no status.revisions; run 'opm controller install --crds-only'")
	}
}

// version is what the apply applies, as a new entry of the list.
func (req *Request) version() (revisions.Revision, error) {
	result := req.Result
	path, version := workflowrender.CanonicalModuleRef(result.Module)
	values, err := json.Marshal(result.Values)
	if err != nil {
		return revisions.Revision{}, errors.New("the values cannot be read")
	}
	next := revisions.Revision{
		ModulePath: path, ModuleVersion: version, Values: values,
		AppliedAt:    time.Now().UTC().Truncate(time.Second),
		RenderDigest: result.RenderDigest,
	}
	if len(result.Values) == 0 {
		next.Values = nil
	}
	if result.Platform.Source == platform.SourceModuleDeps {
		next.Catalogs = result.Platform.Pins
	}
	switch {
	case req.Restore != nil:
		next.RestoredFrom, next.Restore = req.Restore.To, revisions.Exact // built from the record alone
	case req.checked != nil:
		next.Restore, next.PackageFields = req.checked.restore, req.checked.fields
	}
	return next, nil
}

// remember brings the list of versions up to date after the record was written.
// The list is worked out from the record as the cluster holds it. When that
// holds another version by then, whoever wrote it remembers its own.
//
// The app runs and its inventory is recorded, so a list that cannot be written
// is a warning and not a failure.
func remember(ctx context.Context, req *Request, instanceLog *log.Logger) {
	if !req.remembers() {
		return
	}
	tooLarge := false
	next, err := req.version()
	if err == nil {
		err = inventory.ReviseRecord(ctx, req.K8sClient, req.Result.Instance.Name, req.Result.Instance.Namespace,
			func(now *inventory.Record) []revisions.Revision {
				if !oursStill(now, next) {
					return now.Revisions
				}
				list, newest := now.Revisions, int64(0)
				if r := now.NewestRevision(); r != nil {
					newest = r.Number
				}
				switch {
				case newest != req.newest:
					// An earlier try that got no answer, or another command.
				case req.before != nil:
					list = revisions.Add(list, *req.before, now.RevisionLimit())
				case newest == req.seenHealthy:
					list = revisions.MarkHealthy(list, req.seenHealthyAt)
				}
				list = revisions.Add(list, next, now.RevisionLimit())
				tooLarge = len(list) > 0 && list[len(list)-1].Restore == revisions.TooLarge
				return list
			})
	}
	if err != nil {
		instanceLog.Warn("this version is not remembered, so 'opm instance rollback' cannot bring it back", "error", err)
		return
	}
	if tooLarge {
		instanceLog.Warn("the values of this version are too large to keep, so 'opm instance rollback' cannot bring it back")
		return
	}
	req.sayCheck(instanceLog)
}

// rememberHealthy notes that the version that was applied was seen healthy.
func rememberHealthy(ctx context.Context, req *Request, instanceLog *log.Logger) {
	if !req.remembers() {
		return
	}
	next, err := req.version()
	if err != nil {
		return // remember said so
	}
	ctx, cancel := recordContext(ctx)
	defer cancel()
	err = inventory.ReviseRecord(ctx, req.K8sClient, req.Result.Instance.Name, req.Result.Instance.Namespace,
		func(now *inventory.Record) []revisions.Revision {
			if newest := now.NewestRevision(); !oursStill(now, next) || newest == nil || !revisions.SameVersion(*newest, next) {
				return now.Revisions
			}
			return revisions.MarkHealthy(now.Revisions, time.Now().UTC().Truncate(time.Second))
		})
	if err != nil {
		instanceLog.Warn("the record does not say that this version was healthy", "error", err)
	}
}

// oursStill reports whether the CLI looks after the instance and its record
// holds the version.
func oursStill(now *inventory.Record, version revisions.Revision) bool {
	return inventory.ResolveOwnership(now) == inventory.ModeCLIExecutor && now.Holds(version)
}

// lookBefore keeps what the record says of the version that runs, before the
// apply writes over it. Before an apply that changes the instance it also looks
// whether all running objects are healthy. Most applies do not wait, and this is
// the last moment at which anybody can tell.
func (req *Request) lookBefore(ctx context.Context, rec *inventory.Record) {
	if rec == nil || !req.remembers() {
		return
	}
	newest := rec.NewestRevision()
	if newest != nil {
		req.newest = newest.Number
	}
	req.before = rec.Unremembered()
	if rec.LastApplied(req.Result.RenderDigest) || rec.RevisionLimit() == 0 {
		return
	}
	if req.before != nil {
		if everyObjectHealthy(ctx, req.K8sClient, rec) {
			req.before.HealthyAt = time.Now().UTC().Truncate(time.Second)
		}
		return
	}
	// An apply that did not finish left objects out that nobody can look at.
	if newest == nil || !newest.HealthyAt.IsZero() || !rec.LastApplied(newest.RenderDigest) || !rec.Holds(*newest) {
		return
	}
	if everyObjectHealthy(ctx, req.K8sClient, rec) {
		req.seenHealthy, req.seenHealthyAt = newest.Number, time.Now().UTC().Truncate(time.Second)
	}
}

// everyObjectHealthy judges the objects of the record as `opm instance status`
// does. An object that is missing or cannot be read is not healthy, but a task
// that the cluster deleted after it finished is.
func everyObjectHealthy(ctx context.Context, client *kubernetes.Client, rec *inventory.Record) bool {
	live, missing, unreadable, err := inventory.DiscoverResourcesFromInventory(ctx, client, rec)
	if err != nil || len(unreadable) > 0 {
		output.Debug("not every object could be read, so the version before is not seen healthy", "error", err, "unreadable", len(unreadable))
		return false
	}
	return !slices.ContainsFunc(missing, func(e k8sinventory.Entry) bool { return !rec.CleanedUp(e) }) &&
		!slices.ContainsFunc(live, func(obj *unstructured.Unstructured) bool { return !kubernetes.HealthyPredicate(obj) })
}

// refuseRestore refuses a way back when the record is not the one that the
// command chose the version from. rec is nil when there is none.
func refuseRestore(req *Request, rec *inventory.Record) error {
	if req.Restore == nil {
		return nil
	}
	refuse := func(code int, format string, args ...any) error {
		return &opmexit.ExitError{Code: code, Err: fmt.Errorf(format+"\nNothing was changed", args...)}
	}
	name, from := req.Result.Instance.Name, req.Restore.From
	newest := int64(0)
	if rec != nil {
		if all := rec.Versions(); len(all) > 0 {
			newest = all[len(all)-1].Number
		}
	}
	switch {
	case rec == nil:
		return refuse(opmexit.ExitGeneralError, "instance %q was deleted while its version was built", name)
	case inventory.ResolveOwnership(rec) == inventory.ModeControllerOwned:
		return refuse(opmexit.ExitValidationError, "instance %q was given to the controller while its version was built", name)
	case newest == 0:
		return refuse(opmexit.ExitGeneralError, "the record of instance %q has no revisions any more", name)
	case newest != from:
		return refuse(opmexit.ExitGeneralError, "somebody applied instance %q while its version was built: it is revision %d now, and was %d.\n"+
			"Look at it with 'opm instance history %s -n %s', and run the command again",
			name, newest, from, name, req.Result.Instance.Namespace)
	}
	return nil
}

// refuseLeftBehind refuses to apply a version again that somebody went back
// from, each time until the files change or the caller allows it: a job applies
// the same files every night, and nobody reads what it says. rec is nil when
// there is none.
func refuseLeftBehind(ctx context.Context, req *Request, rec *inventory.Record) error {
	if rec == nil || req.Restore != nil || req.Options.AllowRolledBack {
		return nil
	}
	all := rec.Versions()
	behind, ok, err := req.leftBehind(ctx, rec, all)
	if err != nil || !ok {
		return err
	}
	when := ""
	for i := range all {
		if all[i].Number == behind.Number+1 {
			when = " on " + all[i].AppliedAt.Format("2006-01-02 15:04")
		}
	}
	name, namespace := req.Result.Instance.Name, req.Result.Instance.Namespace
	return &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: fmt.Errorf(
		"this is revision %d of instance %q, and somebody went back from it%s\n"+
			"Change the files, or repeat the command with --allow-rolled-back\n"+
			"The values that run now: opm instance history %s -n %s --revision %d -o yaml\nNothing was changed",
		behind.Number, name, when, name, namespace, all[len(all)-1].Number)}
}
