// Package rollback brings an earlier version of an instance back. It chooses
// the revision, builds it from the record alone and applies it as
// `opm instance apply` does.
package rollback

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/log"
	utiljson "k8s.io/apimachinery/pkg/util/json"

	"github.com/open-platform-model/library/opm/k8s/revisions"

	"github.com/open-platform-model/cli/internal/cmdutil"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/platform"
	"github.com/open-platform-model/cli/internal/workflow/apply"
	"github.com/open-platform-model/cli/internal/workflow/render"
)

// BuildRecord is render.FromRecord; tests replace it, because it needs a
// registry.
var BuildRecord = render.FromRecord

// Target is where a way back goes.
type Target struct {
	// From is the revision that runs, and To the one that comes back. From has
	// no number when an apply that did not finish left another version, which
	// no list has.
	From, To revisions.Revision
	// Skipped are the revisions that a way back without a number passes over,
	// the newest first.
	Skipped []revisions.Revision
}

// Plan chooses the revision of rec with the number to, or the last healthy
// version when to is 0. Then a way back that was never seen healthy comes first:
// it is applied again. It refuses what another program writes, a number that the
// record does not have, and a version that the record alone cannot build.
func Plan(rec *inventory.Record, to int64) (*Target, error) {
	if err := refuseWriter(rec); err != nil {
		return nil, err
	}
	if inventory.ResolveOwnership(rec) == inventory.ModeControllerOwned {
		return nil, &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: fmt.Errorf(
			"the controller looks after instance %q, and this command brings back only what the CLI looks after\nNothing was changed", rec.Name)}
	}
	all := rec.Versions()
	if len(all) == 0 {
		return nil, noList(rec)
	}
	way := &Target{From: all[len(all)-1]}
	if rec.ApplyUnfinished() && !rec.Holds(way.From) {
		running, err := rec.RunningVersion()
		if err != nil {
			return nil, err
		}
		way.From = running
		all = append(slices.Clone(all), running)
	}
	switch {
	case to != 0:
		found, err := Find(rec, to)
		if err != nil {
			return nil, err
		}
		way.To = *found
	case way.From.RestoredFrom != 0 && way.From.HealthyAt.IsZero():
		// A way back that was cut short, also while it waited. The same command
		// again finishes it. Nobody asked for an even earlier version.
		way.To = way.From
	default:
		var ok bool
		if way.To, way.Skipped, ok = revisions.LastHealthy(all); !ok {
			return nil, way.noneHealthy(rec)
		}
	}
	if err := HasValues(rec, &way.To); err != nil {
		return nil, &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: fmt.Errorf(
			"%w\nApply that version from its files, or name another revision. Nothing was changed", err)}
	}
	if err := refuseFiles(rec, &way.To); err != nil {
		return nil, err
	}
	return way, nil
}

// PassedOver says in lines which revisions were skipped and why.
func (t *Target) PassedOver() []string {
	var lines []string
	numbers := make([]string, 0, len(t.Skipped))
	reason := ""
	say := func() {
		if len(numbers) > 0 {
			they := "it was"
			if len(numbers) > 1 {
				they = "they were"
			}
			lines = append(lines, strings.Join(numbers, ", ")+": "+strings.ReplaceAll(reason, "it was", they))
		}
		numbers = numbers[:0]
	}
	for i := range t.Skipped {
		if why := t.why(&t.Skipped[i]); why != reason {
			say()
			reason = why
		}
		numbers = append(numbers, strconv.FormatInt(t.Skipped[i].Number, 10))
	}
	say()
	return lines
}

// why is the reason for which a revision is passed over.
func (t *Target) why(r *revisions.Revision) string {
	switch {
	case r.HealthyAt.IsZero():
		return "it was never seen healthy"
	case revisions.SameVersion(*r, t.From):
		return "the same version runs now"
	default:
		return "somebody went back from that version"
	}
}

// noneHealthy is the refusal of a way back without a number.
func (t *Target) noneHealthy(rec *inventory.Record) error {
	refuse := func(format string, args ...any) error {
		return &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: fmt.Errorf(format+"\nNothing was changed", args...)}
	}
	if len(t.Skipped) == 0 {
		return refuse("instance %q has no earlier version: only the one that runs is remembered", rec.Name)
	}
	return refuse("instance %q has no earlier version to go back to without a number\n  %s\n"+
		"Look at them with 'opm instance history %s -n %s', and name one: opm instance rollback %s <revision> -n %s",
		rec.Name, strings.Join(t.PassedOver(), "\n  "), rec.Name, rec.Namespace, rec.Name, rec.Namespace)
}

// noList is the refusal for an instance without a list.
func noList(rec *inventory.Record) error {
	err := fmt.Errorf("no version of instance %q is remembered yet; the next apply adds the first", rec.Name)
	if rec.RevisionLimit() == 0 {
		err = fmt.Errorf("no version of instance %q is remembered: %s", rec.Name, TurnedOff)
	}
	return &opmexit.ExitError{Code: opmexit.ExitNotFound, Err: err}
}

// TurnedOff says why an instance has no list.
const TurnedOff = "remembering is turned off for it, spec.revisionHistoryLimit of the ModuleInstance is 0"

// HasValues refuses a revision whose values were not kept.
func HasValues(rec *inventory.Record, r *revisions.Revision) error {
	if r.Restore != revisions.TooLarge {
		return nil
	}
	return &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: fmt.Errorf(
		"revision %d of instance %q has no values: they were too large to keep", r.Number, rec.Name)}
}

// Find is the revision of rec with a number. Its error names those that there
// are.
func Find(rec *inventory.Record, number int64) (*revisions.Revision, error) {
	all := rec.Versions()
	if len(all) == 0 {
		return nil, noList(rec)
	}
	at := slices.IndexFunc(all, func(r revisions.Revision) bool { return r.Number == number })
	if at < 0 {
		numbers := make([]string, 0, len(all))
		for i := range all {
			numbers = append(numbers, strconv.FormatInt(all[i].Number, 10))
		}
		return nil, &opmexit.ExitError{Code: opmexit.ExitNotFound, Err: fmt.Errorf(
			"instance %q has no revision %d; it has %s", rec.Name, number, strings.Join(numbers, ", "))}
	}
	return &all[at], nil
}

// Request is one way back.
type Request struct {
	Client *kubernetes.Client
	Record *inventory.Record
	Target *Target
	// Build is what the version is built with. Execute sets the record, the
	// version, the values and the catalogs in it.
	Build   render.RecordOpts
	Log     *log.Logger
	Timeout time.Duration
	DryRun  bool
}

// Outcome is what a way back did.
type Outcome struct {
	apply.Outcome
	// Revision is the newest revision afterwards; 0 when the record does not
	// say that it is the version that came back.
	Revision int64
	// Left is the revision that this way back left, which an apply of its files
	// refuses from now on; 0 when it left none.
	Left int64
}

// Execute builds the version and applies it, and waits until it is healthy.
//
// The outcome is there also with an error when the version was applied, such as
// one that is not healthy in time. It is nil when the apply was refused or did
// not finish, and for a dry run.
func Execute(ctx context.Context, req Request) (*Outcome, error) {
	build, err := req.build()
	if err != nil {
		return nil, err
	}
	result, err := req.buildVersion(ctx, build)
	if err != nil {
		return nil, req.notBuilt(err)
	}
	render.ShowOutput(result, render.ShowOutputOpts{Verbose: build.Config != nil && build.Config.Flags.Verbose})

	to := &req.Target.To
	asThen := result.RenderDigest == to.RenderDigest
	if len(result.Resources) == 0 && !asThen {
		return nil, &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: fmt.Errorf(
			"revision %d gives no object now, and gave some when it was applied\nNothing was changed", to.Number)}
	}

	if err := req.compare(asThen); err != nil {
		return nil, err
	}
	if err := req.guardMarks(ctx, result); err != nil {
		return nil, err
	}

	all := req.Record.Versions()
	var done *Outcome
	err = apply.Execute(ctx, apply.Request{
		Result: result, K8sClient: req.Client, Log: req.Log,
		Options: apply.Options{
			DryRun: req.DryRun, Wait: true, Timeout: req.Timeout, Platform: req.Build.PlatformFlag, SkipUnprovided: req.Build.SkipUnprovided,
			// A version that had no objects may take all of them away.
			Force: asThen,
		},
		Restore: &apply.Restore{
			To: to.Number, From: all[len(all)-1].Number, Command: req.command(),
			Done: func(did apply.Outcome) { done = &Outcome{Outcome: did} },
		},
	})
	switch {
	case done != nil:
		done.Revision, done.Left = req.newest(ctx)
	case err == nil && !req.DryRun:
		// The apply has nothing to do and leaves the record as it is.
		return nil, &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: fmt.Errorf(
			"neither the version that runs nor revision %d has an object\nNothing was changed", to.Number)}
	}
	return done, err
}

// build is what the version is built from: the record as it was then.
func (req *Request) build() (render.RecordOpts, error) {
	to := &req.Target.To
	// Never nil: no values are no reason to take those of today.
	values := map[string]any{}
	if len(to.Values) > 0 {
		if err := utiljson.Unmarshal(to.Values, &values); err != nil || values == nil {
			return render.RecordOpts{}, &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: fmt.Errorf("the values of revision %d cannot be read", to.Number)}
		}
	}
	then := *req.Record
	then.ModulePath, then.ModuleVersion, then.SpecValues = to.ModulePath, to.ModuleVersion, values
	opts := req.Build
	opts.Record, opts.ModuleVersion, opts.Values, opts.Catalogs = &then, to.ModuleVersion, values, to.Catalogs
	return opts, nil
}

// buildVersion builds the version. One of an earlier release notes no catalogs,
// and the module names others than the files did. Those of the version next to it
// are tried first, and taken only when they give the objects of then.
func (req *Request) buildVersion(ctx context.Context, build render.RecordOpts) (*render.Result, error) {
	to := &req.Target.To
	if to.Restore != "" || len(to.Catalogs) > 0 {
		return BuildRecord(ctx, build)
	}
	if near := catalogsNear(req.Record.Versions(), to); len(near) > 0 {
		guess := build
		guess.Catalogs = near
		result, err := BuildRecord(ctx, guess)
		// The catalogs of the cluster or of --platform go before the guess, and the
		// second build would be the same.
		if err == nil && (result.RenderDigest == to.RenderDigest || result.Platform.Source != platform.SourceModuleDeps) {
			return result, nil
		}
	}
	return BuildRecord(ctx, build)
}

// catalogsNear are the catalogs of the next revision after to that notes any for
// the same module, else of the last one before it.
func catalogsNear(all []revisions.Revision, to *revisions.Revision) []revisions.Catalog {
	var before []revisions.Catalog
	for i := range all {
		r := &all[i]
		switch {
		case len(r.Catalogs) == 0 || r.ModulePath != to.ModulePath:
		case r.Number > to.Number:
			return r.Catalogs
		default:
			before = r.Catalogs
		}
	}
	return before
}

// command is the command that finishes this way back.
func (req *Request) command() string {
	command := fmt.Sprintf("opm instance rollback %s %d -n %s", req.Record.Name, req.Target.To.Number, req.Record.Namespace)
	if dir := req.Build.PlatformFlag; dir != "" {
		if strings.ContainsAny(dir, " \t") {
			dir = strconv.Quote(dir)
		}
		command += " --platform " + dir
	}
	if req.Build.SkipUnprovided {
		command += " --skip-unprovided"
	}
	return command
}

// newest is the number of the newest revision when that is the version that
// came back, else 0, and the number of the revision that was left for it.
func (req *Request) newest(ctx context.Context) (number, left int64) {
	ctx, cancel := kubernetes.Detached(ctx, 10*time.Second)
	defer cancel()
	rec, err := inventory.GetRecord(ctx, req.Client, req.Record.Name, req.Record.Namespace)
	if err != nil || rec == nil || rec.NewestRevision() == nil || !revisions.SameVersion(*rec.NewestRevision(), req.Target.To) {
		return 0, 0
	}
	now, from := rec.NewestRevision(), &req.Target.From
	// It ran before already, and was healthy: nothing was left now.
	if from.Number == 0 || now.Number == from.Number && !from.HealthyAt.IsZero() {
		return now.Number, 0
	}
	if n := len(rec.Revisions); n > 1 {
		if behind, ok := revisions.LeftBehind(rec.Revisions, rec.Revisions[n-2]); ok && behind.Number == now.Number-1 {
			left = behind.Number
		}
	}
	return now.Number, left
}

// RequireList refuses an instance without a list when the ModuleInstance CRD of
// the cluster cannot hold one.
func RequireList(ctx context.Context, client *kubernetes.Client, rec *inventory.Record) error {
	if len(rec.Revisions) > 0 {
		return nil
	}
	fields, err := inventory.ReadCRDFields(ctx, client)
	if err == nil && !fields.Revisions {
		err = inventory.ErrNoRevisions
	}
	if err == nil {
		return nil
	}
	exit := opmexit.ExitValidationError
	if c := cmdutil.ExitCodeFromK8sError(err); !errors.Is(err, inventory.ErrNoRevisions) && (c == opmexit.ExitConnectivityError || c == opmexit.ExitPermissionDenied) {
		exit = c
	}
	return &opmexit.ExitError{Code: exit, Err: fmt.Errorf("no version of instance %q is remembered: %w", rec.Name, err)}
}
