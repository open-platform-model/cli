package instance

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
)

// An instance that a ModulePackage installs too is not deleted: the objects
// are the package's as well. A dry run refuses the same way.
func TestConfirmAndDelete_RefusesWhatAPackageInstallsToo(t *testing.T) {
	for name, dryRun := range map[string]bool{"delete": false, "dry run": true} {
		t.Run(name, func(t *testing.T) {
			s := newClaimScenario()
			require.NoError(t, s.fake.Tracker().Create(inventory.ModulePackageGVR, &unstructured.Unstructured{Object: map[string]any{
				"apiVersion": inventory.APIVersionModuleInstance, "kind": "ModulePackage",
				"metadata": map[string]any{"name": "shop", "namespace": "apps"},
				"status":   map[string]any{"instanceUUID": "uuid-demo"},
			}}, "apps"))

			out, err := s.confirm(t, "demo", deleteFlags{SkipConfirm: true, DryRun: dryRun}, "")

			requireExitCode(t, err, opmexit.ExitValidationError)
			assert.Contains(t, err.Error(), `ModulePackage "shop"`)
			assert.Contains(t, err.Error(), "kubectl delete moduleinstance demo -n apps")
			assert.True(t, s.exists(configMapGVR, "web"), "%s", out)
			assert.True(t, s.exists(inventory.ModuleInstanceGVR, "demo"))
		})
	}
}
