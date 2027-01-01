package render

import (
	"context"
	"errors"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/platform"
)

// RecordOpts is what FromRecord builds from.
type RecordOpts struct {
	Record *inventory.Record
	// ModuleVersion is the version to build. Empty: the one of Record.
	ModuleVersion string
	// Values are the values to build with. Nil: those of Record.
	Values map[string]any
	// RuntimeName is the managed-by value of the objects. Empty: RuntimeName
	// of this package.
	RuntimeName     string
	ClusterPlatform platform.ClusterPlatformGetter
	K8sConfig       *config.ResolvedKubernetesConfig
	Config          *config.GlobalConfig
}

// FromRecord builds an app from its ModuleInstance alone.
func FromRecord(_ context.Context, _ RecordOpts) (*Result, error) {
	return nil, errors.New("a build from the ModuleInstance alone is not there yet")
}

// Field is a field of an object, or the whole object when Path is empty. It
// never holds a value. Path has the form that kubectl prints in a conflict:
// .spec.template.spec.containers[name="web"].resources
type Field struct{ Group, Kind, Namespace, Name, Path string }

// FileOnlyFieldsOf are the fields of running that the CLI applied and that the
// build from the record does not give.
func FileOnlyFieldsOf(_ []*unstructured.Unstructured, _ *Result) []Field {
	return nil
}
