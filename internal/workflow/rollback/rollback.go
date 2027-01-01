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
	"github.com/open-platform-model/cli/internal/workflow/apply"
	"github.com/open-platform-model/cli/internal/workflow/render"
)

// BuildRecord is render.FromRecord; tests replace it, because it needs a
// registry.
var BuildRecord = render.FromRecord

// Target is where a way back goes.
type Target struct {
	// From is the revision that runs, and To the one that comes back.
	From, To revisions.Revision
}

// Plan chooses the revision of rec with the number to. It refuses an instance
// of the controller and a number that the record does not have.
func Plan(rec *inventory.Record, to int64) (*Target, error) {
	if inventory.ResolveOwnership(rec) == inventory.ModeControllerOwned {
		return nil, &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: fmt.Errorf(
			"the controller looks after instance %q, and this command brings back only what the CLI looks after\nNothing was changed", rec.Name)}
	}
	found, err := Find(rec, to)
	if err != nil {
		return nil, err
	}
	return &Target{From: *rec.NewestRevision(), To: *found}, nil
}

// Find is the revision of rec with a number. Its error names those that there
// are.
func Find(rec *inventory.Record, number int64) (*revisions.Revision, error) {
	if len(rec.Revisions) == 0 {
		return nil, &opmexit.ExitError{Code: opmexit.ExitNotFound, Err: fmt.Errorf(
			"no version of instance %q is remembered yet; the next apply adds the first", rec.Name)}
	}
	at := slices.IndexFunc(rec.Revisions, func(r revisions.Revision) bool { return r.Number == number })
	if at < 0 {
		numbers := make([]string, 0, len(rec.Revisions))
		for i := range rec.Revisions {
			numbers = append(numbers, strconv.FormatInt(rec.Revisions[i].Number, 10))
		}
		return nil, &opmexit.ExitError{Code: opmexit.ExitNotFound, Err: fmt.Errorf(
			"instance %q has no revision %d; it has %s", rec.Name, number, strings.Join(numbers, ", "))}
	}
	return &rec.Revisions[at], nil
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
	result, err := BuildRecord(ctx, build)
	if err != nil {
		return nil, err
	}
	render.ShowOutput(result, render.ShowOutputOpts{Verbose: build.Config != nil && build.Config.Flags.Verbose})

	to := &req.Target.To
	asThen := result.RenderDigest == to.RenderDigest
	if len(result.Resources) == 0 && !asThen {
		return nil, &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: fmt.Errorf(
			"revision %d gives no object now, and gave some when it was applied\nNothing was changed", to.Number)}
	}

	var done *Outcome
	err = apply.Execute(ctx, apply.Request{
		Result: result, K8sClient: req.Client, Log: req.Log,
		Options: apply.Options{
			DryRun: req.DryRun, Wait: true, Timeout: req.Timeout, Platform: req.Build.PlatformFlag, SkipUnprovided: req.Build.SkipUnprovided,
			// A version that had no objects may take all of them away.
			Force: asThen,
		},
		Restore: &apply.Restore{
			To: to.Number, From: req.Target.From.Number, Command: req.command(),
			Done: func(did apply.Outcome) { done = &Outcome{Outcome: did} },
		},
	})
	switch {
	case done != nil:
		done.Revision = req.newest(ctx)
	case err == nil && !req.DryRun:
		// The apply has nothing to do and leaves the record as it is.
		return nil, &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: fmt.Errorf(
			"neither revision %d nor %d has an object\nNothing was changed", req.Target.From.Number, to.Number)}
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
// came back, else 0.
func (req *Request) newest(ctx context.Context) int64 {
	ctx, cancel := kubernetes.Detached(ctx, 10*time.Second)
	defer cancel()
	rec, err := inventory.GetRecord(ctx, req.Client, req.Record.Name, req.Record.Namespace)
	if err != nil || rec == nil || rec.NewestRevision() == nil || !revisions.SameVersion(*rec.NewestRevision(), req.Target.To) {
		return 0
	}
	return rec.NewestRevision().Number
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
