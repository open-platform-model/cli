package apply

import (
	"fmt"

	"github.com/open-platform-model/cli/internal/kubernetes"
)

// Restore is what an apply has to know when it brings an earlier version back.
type Restore struct {
	// To is the revision that comes back, and From the last one of
	// Record.Versions when the command read the record. The apply changes nothing when it is another one
	// by then.
	To, From int64
	// Command is what finishes the way back when it was cut short. An apply of
	// the files would bring the other version.
	Command string
	// Done gets what the apply did, in place of its closing line.
	Done func(Outcome)
}

// Outcome counts what an apply did to the objects.
type Outcome struct {
	Changed, Created, Deleted int
}

// again is what the user runs to go on with this apply, for the middle of a
// sentence.
func (req *Request) again() string {
	if req.Restore != nil {
		return fmt.Sprintf("run '%s' again", req.Restore.Command)
	}
	return "run apply again"
}

// finish is the advice at the end of a message that gives none for an apply of
// files; empty for that one.
func (req *Request) finish() string {
	if req.Restore != nil {
		return "; " + req.again() + " to finish"
	}
	return ""
}

func outcomeOf(result *kubernetes.ApplyResult, pruned int) Outcome {
	out := Outcome{Deleted: pruned}
	if result != nil {
		out.Changed, out.Created = result.Configured, result.Created
	}
	return out
}
