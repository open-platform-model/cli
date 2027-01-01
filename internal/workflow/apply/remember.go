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

// appliedRevision is the version that result is, as a new entry of the list.
func appliedRevision(result *workflowrender.Result, restore *Restore) (revisions.Revision, error) {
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
	if restore != nil {
		next.RestoredFrom = restore.To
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
	next, err := appliedRevision(req.Result, req.Restore)
	if err == nil {
		err = inventory.ReviseRecord(ctx, req.K8sClient, req.Result.Instance.Name, req.Result.Instance.Namespace,
			func(now *inventory.Record) []revisions.Revision {
				if !oursStill(now, next) {
					return now.Revisions
				}
				list := now.Revisions
				if newest := now.NewestRevision(); newest != nil && newest.Number == req.seenHealthy {
					list = revisions.MarkHealthy(list, req.seenHealthyAt)
				}
				return revisions.Add(list, next, inventory.RevisionLimit)
			})
	}
	if err != nil {
		instanceLog.Warn("this version is not remembered, so 'opm instance rollback' cannot bring it back", "error", err)
	}
}

// rememberHealthy notes that the version that was applied was seen healthy.
func rememberHealthy(ctx context.Context, req *Request, instanceLog *log.Logger) {
	if !req.remembers() {
		return
	}
	next, err := appliedRevision(req.Result, req.Restore)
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

// lookBefore looks at the running objects before an apply that changes the
// instance, and keeps the number of the version that they are when all of them
// are healthy. Most applies do not wait, and this is the last moment at which
// anybody can tell.
func (req *Request) lookBefore(ctx context.Context, rec *inventory.Record) {
	if rec == nil || !req.remembers() || rec.LastApplied(req.Result.RenderDigest) {
		return
	}
	// An apply that did not finish left objects out that nobody can look at.
	newest := rec.NewestRevision()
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
	switch {
	case rec == nil:
		return refuse(opmexit.ExitGeneralError, "instance %q was deleted while its version was built", name)
	case inventory.ResolveOwnership(rec) == inventory.ModeControllerOwned:
		return refuse(opmexit.ExitValidationError, "instance %q was given to the controller while its version was built", name)
	case rec.NewestRevision() == nil:
		return refuse(opmexit.ExitGeneralError, "the record of instance %q has no revisions any more", name)
	case rec.NewestRevision().Number != from:
		return refuse(opmexit.ExitGeneralError, "somebody applied instance %q while its version was built: it is revision %d now, and was %d.\n"+
			"Look at it with 'opm instance history %s -n %s', and run the command again",
			name, rec.NewestRevision().Number, from, name, req.Result.Instance.Namespace)
	}
	return nil
}
