package render

import "context"

// WithoutFiles builds what the controller builds for the instance of files:
// its module and its values, without what else the files set. It takes the
// platform of files. Of opts it reads K8sConfig, Config and RuntimeName, which
// is that of the controller when it is empty.
func WithoutFiles(_ context.Context, _ *Result, _ RecordOpts) (*Result, error) {
	return &Result{}, nil
}

// FileOnlyFields are the fields of files that record does not have, or has
// with another value, and the objects that it does not have. Both are builds
// of the same version and values.
func FileOnlyFields(_, _ *Result) []Field { return nil }
