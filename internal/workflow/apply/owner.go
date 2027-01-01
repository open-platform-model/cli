package apply

import (
	"context"
	"errors"
	"fmt"
	"strings"

	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"

	"github.com/open-platform-model/cli/internal/cmdutil"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
)

// whileItRan is why an apply that lost its instance stops.
const whileItRan = "it was moved while this apply ran"

// checkOwner asks before the first change whether the CLI still has the
// instance. An instance without an identity has no record.
func checkOwner(ctx context.Context, req Request, nothingChanged bool) error {
	instance := req.Result.Instance
	if instance.UUID == "" {
		return nil
	}
	err := inventory.CheckOwner(ctx, req.K8sClient, instance.Name, instance.Namespace, inventory.OwnerCLI)
	var moved *inventory.OwnerChangedError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &moved):
		stopped := "nothing was changed"
		if !nothingChanged {
			stopped = "this apply changed nothing more"
		}
		return &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: fmt.Errorf("%w: %s, and %s\n%s", err, whileItRan, stopped, again(moved.Now))}
	}
	return unreadableRecordError(instance.Name, instance.Namespace, err, nothingChanged)
}

// again says what another apply does for the owner that the instance has now.
func again(now *inventory.Record) string {
	if inventory.ResolveOwnership(now) == inventory.ModeCLIExecutor {
		return "Run 'opm instance apply' again: the CLI then applies this version"
	}
	return "Run 'opm instance apply' again: it gives this version to the controller"
}

// leftBehind is the error of an apply that changed objects of an instance that
// it then lost. before is the record that it began with.
func leftBehind(moved *inventory.OwnerChangedError, before *inventory.Record, result *kubernetes.ApplyResult, pruned int) error {
	var lines []string
	applied := 0
	if result != nil {
		applied = result.Applied
		listed := append(previousEntries(before), moved.Now.Inventory.Entries...)
		var unlisted []string
		for _, e := range CurrentInventoryEntries(result.New) {
			if _, missing := mergeEntries(listed, []k8sinventory.Entry{e}); missing {
				unlisted = append(unlisted, e.Kind+"/"+e.Name)
			}
		}
		if len(unlisted) > 0 {
			lines = append(lines, "This apply created what no record lists: "+strings.Join(unlisted, ", "))
		}
	}
	did := fmt.Sprintf("Applied: %d objects, pruned: %d", applied, pruned)
	return fmt.Errorf("%w: %s, so what it applied is not recorded\n%s", moved, whileItRan,
		strings.Join(append(append([]string{did}, lines...), again(moved.Now)), "\n"))
}

// movedExit is the end of a command whose error was printed.
func movedExit(err error) error {
	return &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: err, Printed: true}
}

// editError is the error of an edit of the spec that did not arrive, or that
// met a move to the CLI.
func editError(err error) error {
	var moved *inventory.OwnerChangedError
	if errors.As(err, &moved) {
		return &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: fmt.Errorf("%w: %s, and nothing was changed\n%s", err, whileItRan, again(moved.Now))}
	}
	return &opmexit.ExitError{Code: cmdutil.ExitCodeFromK8sError(err), Err: err}
}
