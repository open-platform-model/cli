package handoff

import "github.com/open-platform-model/cli/internal/workflow/render"

// BuildRecord is render.FromRecord. A variable so that tests need no registry.
var BuildRecord = render.FromRecord

// CheckState is what a check found.
type CheckState int

const (
	// CheckPassed: nothing is in the way.
	CheckPassed CheckState = iota
	// CheckAccepted: something is, and --force accepts it.
	CheckAccepted
	// CheckWarned: nobody can tell, and the move goes on.
	CheckWarned
	// CheckRefused: the move stops.
	CheckRefused
)

// Check is the result of one check before a move.
type Check struct {
	State CheckState
	Text  string
	Lines []string
}
