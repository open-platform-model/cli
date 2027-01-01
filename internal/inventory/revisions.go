package inventory

import (
	"context"

	"github.com/open-platform-model/library/opm/k8s/revisions"

	"github.com/open-platform-model/cli/internal/kubernetes"
)

// ReviseRecord replaces status.revisions of an instance by what change makes of
// the record as the cluster holds it.
func ReviseRecord(ctx context.Context, client *kubernetes.Client, name, namespace string,
	change func(now *Record) []revisions.Revision,
) error {
	return nil
}
