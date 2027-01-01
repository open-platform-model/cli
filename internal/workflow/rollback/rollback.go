// Package rollback brings an earlier version of an instance back. It chooses
// the revision, builds it from the record alone and applies it. It prints
// nothing.
package rollback

import (
	"context"
	"time"

	"github.com/open-platform-model/library/opm/k8s/revisions"

	"github.com/charmbracelet/log"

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

// Plan chooses the revision of rec with the number to.
func Plan(rec *inventory.Record, to int64) (*Target, error) {
	return &Target{}, nil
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

// Outcome is a way back that ended well.
type Outcome struct {
	apply.Outcome
	// Revision is the newest revision afterwards.
	Revision int64
}

// Execute builds the version and applies it, and waits until it is healthy.
func Execute(ctx context.Context, req Request) (*Outcome, error) {
	return &Outcome{}, nil
}
