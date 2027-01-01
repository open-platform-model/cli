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
)

// writeTimeout bounds the write of the owner, which an interrupt does not cut
// off: after it the command knows who has the instance.
const writeTimeout = 30 * time.Second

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
}

// Outcome is a move that ended well.
type Outcome struct {
	// Record is the instance as last read.
	Record *inventory.Record
	// Already says that the instance had the wanted owner before.
	Already bool
	// Changes is what happened to the objects; ToCLI leaves it empty.
	Changes Changes
	// Warning is what is not certain, empty when nothing is.
	Warning string
}

// ToController gives the instance to the controller and waits until the
// controller has applied it. For an instance that the controller has already
// it only waits.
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
	if !already {
		var err error
		rec, err = write(ctx, req, inventory.Handover{
			Owner:          inventory.OwnerController,
			ServiceAccount: req.ServiceAccount,
			TurnPruneOn:    rec.SpecPrune == nil,
		})
		if err != nil {
			return nil, err
		}
	}

	rec, err := awaitApplied(ctx, req, rec)
	if err != nil {
		return nil, err
	}
	return &Outcome{Record: rec, Already: already, Changes: req.Before.compare(ctx, req.Client, rec)}, nil
}

// ToCLI takes the instance back: it waits until the controller has let go and
// removes the controller's finalizer, which would hold a later delete for
// ever once the controller is gone. For an instance that the CLI has already
// it finishes what an interrupted move left.
func ToCLI(ctx context.Context, req Request) (*Outcome, error) {
	rec := req.Record
	already := inventory.ResolveOwnership(rec) == inventory.ModeCLIExecutor
	if err := gate(ctx, req); err != nil {
		return nil, err
	}
	if already && !rec.ControllerHolds() {
		return &Outcome{Record: rec, Already: true}, nil
	}
	if !already {
		var err error
		if rec, err = write(ctx, req, inventory.Handover{Owner: inventory.OwnerCLI}); err != nil {
			return nil, err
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

// write changes the owner. An interrupt before it ends the command, and one
// during it does not.
func write(ctx context.Context, req Request, to inventory.Handover) (*inventory.Record, error) {
	rec := req.Record
	if ctx.Err() != nil {
		return nil, failed(errors.New("interrupted: nothing was changed"))
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer cancel()
	written, err := inventory.PatchHandover(ctx, req.Client, rec, to)
	switch {
	case err == nil:
		return written, nil
	case errors.Is(err, inventory.ErrInstanceChanged):
		return nil, failed(fmt.Errorf("%w\nNothing was changed by this command. Look at the instance, then run the command again", err))
	case apierrors.IsNotFound(err), apierrors.IsConflict(err), !kubernetes.Unanswered(err):
		return nil, &opmexit.ExitError{Code: cmdutil.ExitCodeFromK8sError(err), Err: fmt.Errorf("%w\nThe owner of %s is as before", err, rec.Name)}
	}
	return nil, &opmexit.ExitError{Code: cmdutil.ExitCodeFromK8sError(err), Err: fmt.Errorf(
		"%w\nThe cluster gave no clear answer, so the owner of %s may have changed. Run the command again: it goes on from there", err, rec.Name)}
}

func failed(err error) error {
	return &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: err}
}

// notFinished is a way back that ended after the CLI became the owner.
func notFinished(ctx context.Context, rec *inventory.Record, err error) error {
	again := fmt.Sprintf("opm instance handoff %s -n %s --to cli", rec.Name, rec.Namespace)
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
