package apply

// Restore is what an apply has to know when it brings an earlier version back.
type Restore struct {
	// To is the revision that comes back, and From the newest one when the
	// command read the record.
	To, From int64
	// Command is what finishes the way back when it was cut short.
	Command string
	// Done gets what the apply did, in place of its closing line.
	Done func(Outcome)
}

// Outcome counts what an apply did to the objects.
type Outcome struct {
	Changed, Created, Deleted int
}
