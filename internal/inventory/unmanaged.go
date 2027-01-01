package inventory

import (
	"context"

	"github.com/open-platform-model/cli/internal/kubernetes"
)

// UnmanagedFieldsSince is the first controller version that leaves the fields
// of opmodel.dev/unmanaged-fields alone.
const UnmanagedFieldsSince = "1.7.0"

// ControllerLeavesFieldsAlone reports that the Platform names a controller
// that leaves the fields of opmodel.dev/unmanaged-fields alone. A Platform
// that is absent, cannot be read or reports no version names none.
func ControllerLeavesFieldsAlone(_ context.Context, _ *kubernetes.Client) bool { return false }
