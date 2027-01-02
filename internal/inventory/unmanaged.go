package inventory

import (
	"context"

	"golang.org/x/mod/semver"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
)

// UnmanagedFieldsSince is the first controller version that leaves the fields
// of opmodel.dev/unmanaged-fields alone.
const UnmanagedFieldsSince = "1.9.0"

// ControllerLeavesFieldsAlone reports that the Platform names a controller
// that leaves the fields of opmodel.dev/unmanaged-fields alone, compared by
// MAJOR.MINOR. A Platform that is absent, cannot be read or reports no version
// names none.
func ControllerLeavesFieldsAlone(ctx context.Context, client *kubernetes.Client) bool {
	platform, err := client.Dynamic.Resource(PlatformGVR).Get(ctx, PlatformSingletonName, metav1.GetOptions{})
	if err != nil {
		output.Debug("cannot read which controller runs", "error", err)
		return false
	}
	//nolint:errcheck // best-effort read; wrong-typed status.controllerVersion treated as absent
	version, _, _ := unstructured.NestedString(platform.Object, "status", "controllerVersion")
	version = ensureVPrefix(version)
	return semver.IsValid(version) &&
		semver.Compare(semver.MajorMinor(version), semver.MajorMinor(ensureVPrefix(UnmanagedFieldsSince))) >= 0
}
