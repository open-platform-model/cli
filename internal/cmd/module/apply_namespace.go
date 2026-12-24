package modulecmd

import (
	"context"
	"fmt"

	apierrors "k8s.io/apimachinery/pkg/api/errors"

	"github.com/open-platform-model/cli/internal/cmdutil"
	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
)

// fallbackNamespace is where an instance goes when nothing names a namespace.
const fallbackNamespace = "default"

// refuseSecondCopy refuses an apply that the config file's namespace would
// turn into a second copy of an app: the instance is not recorded in that
// namespace and is recorded in "default", where an apply without -n went
// before the config namespace counted. A namespace named by -n or
// OPM_NAMESPACE is the user's own choice and is not checked.
func refuseSecondCopy(ctx context.Context, client *kubernetes.Client, k *config.ResolvedKubernetesConfig, name string) error {
	namespace := k.Namespace.Value
	if k.Namespace.Source != config.SourceConfig || namespace == fallbackNamespace {
		return nil
	}
	// A record that cannot be read where the apply goes is the apply's to
	// report.
	if here, err := inventory.GetRecord(ctx, client, name, namespace); err != nil || here != nil {
		return nil //nolint:nilerr // the apply reads the same record and reports the failure
	}
	there, err := inventory.GetRecord(ctx, client, name, fallbackNamespace)
	switch {
	case apierrors.IsForbidden(err):
		output.Info(fmt.Sprintf("not allowed to read namespace %q, so no earlier copy of %q was looked for there", fallbackNamespace, name))
		return nil
	case err != nil:
		return fmt.Errorf("looking for an earlier copy in namespace %q: %w", fallbackNamespace, err)
	case there == nil:
		return nil
	}
	return cmdutil.ValidationError(
		fmt.Sprintf("instance %q runs in namespace %q, and the config file now names namespace %q: this apply would install a second copy",
			name, fallbackNamespace, namespace),
		fmt.Sprintf("To update the one that runs:  -n %s\n  To install a new one in %s:  -n %s", fallbackNamespace, namespace, namespace))
}
