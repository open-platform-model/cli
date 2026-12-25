package apply

import (
	"context"
	"fmt"
	"strings"

	"github.com/open-platform-model/cli/internal/cmdutil"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
)

// refuseSecondOwner refuses the apply of an instance that a ModulePackage in
// its namespace installs already. Both would hold the same objects, and a
// delete of either would remove the objects of the other.
func refuseSecondOwner(ctx context.Context, req Request, nothingChanged bool) error {
	name := req.Result.Instance.Name
	namespace := req.Result.Instance.Namespace
	stopped := stoppedLine(nothingChanged)

	packages, err := inventory.PackagesOfInstance(ctx, req.K8sClient, namespace, req.Result.Instance.UUID)
	if err != nil {
		return &opmexit.ExitError{Code: cmdutil.ExitCodeFromK8sError(err), Err: fmt.Errorf("%w\n%s", err, stopped)}
	}
	if len(packages) == 0 {
		return nil
	}
	return &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: fmt.Errorf(
		"instance %q in namespace %q is installed by ModulePackage %s already: a second owner would hold the same objects, and a delete of either would remove them for both\n"+
			"%s. Change the instance at the source of the package. To move it away from the package without downtime, set spec.prune to false on the ModulePackage, delete it, then apply",
		name, namespace, strings.Join(quoted(packages), ", "), stopped)}
}

func quoted(names []string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = fmt.Sprintf("%q", n)
	}
	return out
}
