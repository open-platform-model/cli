// Package handoff moves an instance between the CLI and the controller. It
// writes only the ModuleInstance, never an object of the instance, and prints
// nothing.
package handoff

import (
	"context"
	"errors"
	"fmt"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"

	"github.com/open-platform-model/cli/internal/cmdutil"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/version"
	"github.com/open-platform-model/cli/internal/workflow/render"
)

// writeTimeout bounds a write with its tries, which an interrupt does not cut
// off: after it the command knows who has the instance.
const writeTimeout = 20 * time.Second

// Request is one move.
type Request struct {
	Client *kubernetes.Client
	// Record is the instance as read, and Before the objects it tracks.
	Record *inventory.Record
	Before Objects
	// ServiceAccount is the account for the controller. Empty leaves the one
	// in the record. ToCLI ignores it.
	ServiceAccount string
	// Timeout bounds the wait for the controller. Zero or less is
	// inventory.DefaultReconcileTimeout.
	Timeout time.Duration
	// Say gets what the move waits for, for the user.
	Say func(msg string)
	// Build builds the app from the record alone. Only ToController needs it.
	Build func(context.Context) (*render.Result, error)
	// Force accepts what was changed by hand in the running app.
	Force bool
	// DryRun ends the move after its checks.
	DryRun bool
	// Checked is called once for each check.
	Checked func(Check)
	// Rights gets the YAML that gives the account of the controller what it
	// lacks, when it lacks something. Only ToController calls it, and once.
	Rights func(yaml string)
}

// Outcome is a move that ended well, or one that failed and was taken back.
type Outcome struct {
	// Record is the instance as last read.
	Record *inventory.Record
	// Already says that the instance had the wanted owner before.
	Already bool
	// DryRun says that the checks passed and nothing was written.
	DryRun bool
	// Changes is what happened to the objects; ToCLI leaves it empty.
	Changes Changes
	// Warning is what is not certain, empty when nothing is.
	Warning string
}

// ToController checks the move, gives the instance to the controller and waits
// until the controller has applied it. When that does not happen, or ctx is canceled, it
// takes the instance back, and returns with the error an Outcome that says what
// the controller did to the objects. For an instance that the controller has
// already it checks nothing, only waits, and takes nothing back.
func ToController(ctx context.Context, req Request) (*Outcome, error) {
	rec := req.Record
	already := inventory.ResolveOwnership(rec) == inventory.ModeControllerOwned
	if err := gate(ctx, req); err != nil {
		return nil, err
	}
	if already && req.ServiceAccount != "" && req.ServiceAccount != rec.ServiceAccountName {
		return nil, refused(fmt.Errorf("the controller looks after %s already, %s, and not as %q: nothing was changed\n"+
			"To change the account:\n  kubectl patch moduleinstance %s -n %s --type=merge -p '{\"spec\":{\"serviceAccountName\":%q}}'",
			rec.Name, accountOf(rec), req.ServiceAccount, rec.Name, rec.Namespace, req.ServiceAccount))
	}
	var registers []string
	var marks inventory.NamespaceMarks
	if !already {
		var err error
		if registers, marks, err = checkToController(ctx, req); err != nil {
			return nil, err
		}
	}
	if req.DryRun {
		return &Outcome{Record: rec, Already: already, DryRun: true}, nil
	}
	if !already {
		to := inventory.Handover{
			Owner:          inventory.OwnerController,
			ServiceAccount: req.ServiceAccount,
			TurnPruneOn:    rec.SpecPrune == nil && !marks.Prune.Set,
		}
		var err error
		rec, err = write(ctx, req, to)
		if errors.Is(err, inventory.ErrUnclear) {
			done, err := goBack(ctx, req, to.Of(req.Record), err)
			return done, withRegistrations(ctx, req, registers, err)
		}
		if err != nil {
			return nil, notWritten(req.Record, err)
		}
	}

	now, err := awaitApplied(ctx, req, rec)
	var elsewhere *notOursError
	switch {
	case err == nil:
		return &Outcome{Record: now, Already: already, Changes: req.Before.compare(ctx, req.Client, now)}, nil
	case errors.As(err, &elsewhere):
		return nil, failed(err)
	case already:
		return nil, failed(fmt.Errorf("%w\nThe controller had %s before this command, so it stays there.\n%s", err, rec.Name, whatNext(rec)))
	}
	done, err := goBack(ctx, req, rec, err)
	return done, withRegistrations(ctx, req, registers, err)
}

// ToCLI checks the move and takes the instance back: it waits until the controller has let go and
// removes the controller's finalizer, which would hold a later delete for
// ever once the controller is gone. For an instance that the CLI has already
// it finishes what an interrupted move left.
func ToCLI(ctx context.Context, req Request) (*Outcome, error) {
	rec := req.Record
	already := inventory.ResolveOwnership(rec) == inventory.ModeCLIExecutor
	if err := gate(ctx, req); err != nil {
		return nil, err
	}
	if !already {
		if err := checkToCLI(ctx, req); err != nil {
			return nil, err
		}
	}
	if req.DryRun {
		return &Outcome{Record: rec, Already: already, DryRun: true}, nil
	}
	if already && !rec.ControllerHolds() {
		return &Outcome{Record: rec, Already: true}, nil
	}
	if !already {
		var err error
		rec, err = write(ctx, req, inventory.Handover{Owner: inventory.OwnerCLI})
		if errors.Is(err, inventory.ErrUnclear) {
			return nil, &opmexit.ExitError{Code: unansweredCode(err), Err: fmt.Errorf(
				"%w\nThe owner of %s may have changed. Run the command again: it goes on from there", err, req.Record.Name)}
		}
		if err != nil {
			return nil, notWritten(req.Record, err)
		}
	}

	last, warning, err := inventory.AwaitLetGo(ctx, req.Client, rec, req.Timeout, func() {
		req.Say(fmt.Sprintf("waiting for the controller to let go of %s", rec.Name))
	})
	if err != nil {
		return nil, notFinished(ctx, rec, err)
	}
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer cancel()
	if err := inventory.ReleaseFinalizer(finish, req.Client, last); err != nil {
		return nil, notFinished(ctx, rec, err)
	}
	return &Outcome{Record: last, Already: already, Warning: warning}, nil
}

// gate refuses what no move can do, before anything is written.
func gate(ctx context.Context, req Request) error {
	if req.Record.Name == kubernetes.ControllerInstanceName && req.Record.Namespace == inventory.ControllerNamespace {
		return refused(fmt.Errorf("%s is the controller itself and cannot be moved: nothing was changed\n"+
			"'opm controller install' and 'opm controller uninstall' look after it", req.Record.Name))
	}
	if req.Record.Terminating {
		return refused(fmt.Errorf("instance %q is being deleted: nothing was changed", req.Record.Name))
	}
	if err := inventory.GateControllerVersionCeiling(ctx, req.Client, version.Version); err != nil {
		if code := cmdutil.ExitCodeFromK8sError(err); code != opmexit.ExitGeneralError {
			return &opmexit.ExitError{Code: code, Err: err}
		}
		return refused(err)
	}
	return nil
}

func refused(err error) error {
	return &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: err}
}

func accountOf(rec *inventory.Record) string {
	if rec.ServiceAccountName == "" {
		return "without an account of its own"
	}
	return fmt.Sprintf("as %q", rec.ServiceAccountName)
}

// errInterrupted is an interrupt before anything was written.
var errInterrupted = errors.New("interrupted: nothing was changed")

// write changes the owner. An interrupt before it ends the command, and one
// during it does not.
func write(ctx context.Context, req Request, to inventory.Handover) (*inventory.Record, error) {
	if ctx.Err() != nil {
		return nil, errInterrupted
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer cancel()
	return inventory.PatchHandover(ctx, req.Client, req.Record, to)
}

// notWritten is a move whose first write is known to have changed nothing.
func notWritten(rec *inventory.Record, err error) error {
	switch {
	case errors.Is(err, errInterrupted):
		return failed(err)
	case errors.Is(err, inventory.ErrInstanceChanged):
		return failed(fmt.Errorf("%w\nThis command did not move it. Look at the instance, then run the command again", err))
	}
	return &opmexit.ExitError{Code: cmdutil.ExitCodeFromK8sError(err), Err: fmt.Errorf("%w\nThe owner of %s is as before", err, rec.Name)}
}

// unansweredCode is the exit code for requests without an answer. A server that
// answers with a failure of its own keeps the code of that.
func unansweredCode(err error) int {
	var status apierrors.APIStatus
	if errors.As(err, &status) {
		return cmdutil.ExitCodeFromK8sError(err)
	}
	return opmexit.ExitConnectivityError
}

func failed(err error) error {
	return &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: err}
}

// notFinished is a way back that ended after the CLI became the owner.
func notFinished(ctx context.Context, rec *inventory.Record, err error) error {
	again := wayBack(rec)
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		return failed(fmt.Errorf("interrupted: the CLI looks after %s now, and the controller has not let go of it yet: it may still be applying it\n"+
			"To finish: %s", rec.Name, again))
	case apierrors.IsNotFound(err):
		return failed(fmt.Errorf("instance %q was deleted while this command ran", rec.Name))
	case errors.Is(err, inventory.ErrInstanceChanged):
		return failed(fmt.Errorf("%w\nThe finalizer of the controller stays on %s. Look at who owns it, then run the command again", err, rec.Name))
	case errors.Is(err, inventory.ErrNotLetGo):
		return failed(fmt.Errorf("the CLI looks after %s now, but %w: it may still be applying it, so its finalizer stays\n"+
			"Look at the controller. This command goes on from there: %s", rec.Name, err, again))
	}
	return &opmexit.ExitError{Code: cmdutil.ExitCodeFromK8sError(err), Err: fmt.Errorf(
		"the CLI looks after %s now, but the finalizer of the controller is not removed: %w\nTo finish: %s", rec.Name, err, again)}
}
