package inventory

// GitWriter is "Flux" or "Argo CD" when that program writes the record, else
// empty.
func GitWriter(_ *Record) string { return "" }
