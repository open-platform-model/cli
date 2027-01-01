package handoff

import "time"

// Variables so that tests can be quick; only tests may change them.
var (
	// LetGoWait is how long the controller may take to let go of an instance
	// after a failed move, whatever the timeout of the move is.
	LetGoWait = time.Minute
	// ReturnWait is how long the write that takes an instance back is tried
	// again while the cluster gives no answer.
	ReturnWait = 20 * time.Second
)
