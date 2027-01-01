package render

import (
	"context"
	"errors"

	"github.com/open-platform-model/library/opm/k8s/revisions"
)

// FromRevision builds what version holds of the instance of files, as the CLI
// applies it.
func FromRevision(_ context.Context, _ *Result, _ revisions.Revision, _ RecordOpts) (*Result, error) {
	return nil, errors.New("a revision cannot be built yet")
}
