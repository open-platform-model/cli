package render

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"golang.org/x/mod/semver"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/library/opm/k8s/revisions"
	"github.com/open-platform-model/library/opm/kernel"

	"github.com/open-platform-model/cli/internal/config"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/modref"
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
	// Catalogs are the catalogs to build with where the cluster has no
	// Platform. None: those that the module pins.
	Catalogs []revisions.Catalog
	// PlatformFlag and SkipUnprovided are the flags --platform and
	// --skip-unprovided.
	PlatformFlag   string
	SkipUnprovided bool
	K8sConfig      *config.ResolvedKubernetesConfig
	Config         *config.GlobalConfig

	// sameAs is a build whose platform this one takes, in place of looking for
	// one.
	sameAs *Result
}

// FromRecord builds an app from its ModuleInstance alone.
func FromRecord(ctx context.Context, opts RecordOpts) (*Result, error) {
	rec := opts.Record
	version := opts.ModuleVersion
	if version == "" {
		version = rec.ModuleVersion
	}
	path, major, _ := strings.Cut(rec.ModulePath, "@")
	if major == "" {
		major = semver.Major(ensureVPrefix(version))
	}
	given := opts.Values
	if given == nil {
		given = rec.SpecValues
	}
	// Always a source, also for no values: without one the build takes the
	// debugValues of the module.
	data := []byte("{}")
	if len(given) > 0 {
		var err error
		if data, err = json.Marshal(given); err != nil {
			return nil, &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: fmt.Errorf("the values of %s cannot be read: %w", rec.Name, err)}
		}
	}
	values, err := config.NewKernel(opts.Config.Registry).LoadSourceFromBytes("the values of ModuleInstance "+rec.Name, data)
	if err != nil {
		return nil, inputFailure(err)
	}
	return FromModule(ctx, ModuleOpts{
		Published:       &modref.Resolution{Path: path, Major: major, Version: ensureVPrefix(version)},
		Values:          []kernel.Source{values},
		Name:            rec.Name,
		Namespace:       rec.Namespace,
		RuntimeName:     opts.RuntimeName,
		fromRecord:      true,
		sameAs:          opts.sameAs,
		ClusterPlatform: opts.ClusterPlatform,
		catalogs:        opts.Catalogs,
		PlatformFlag:    opts.PlatformFlag,
		SkipUnprovided:  opts.SkipUnprovided,
		K8sConfig:       opts.K8sConfig,
		Config:          opts.Config,
	})
}

// Field is a field of an object, or the whole object when Path is empty. It
// never holds a value. Path has the form that kubectl prints in a conflict:
// .spec.template.spec.containers[name="web"].resources
type Field struct{ Group, Kind, Namespace, Name, Path string }

// FileOnlyFieldsOf are the fields of running that the CLI applied and that the
// build from the record does not give, or gives with another value. An object
// that the build does not have counts as one field. running are live objects
// with their managed fields; record has to be a build of the version and the
// values that they were applied with.
func FileOnlyFieldsOf(running []*unstructured.Unstructured, record *Result) []Field {
	var fields []Field
	for _, live := range running {
		gvk := live.GroupVersionKind()
		field := Field{Group: gvk.Group, Kind: gvk.Kind, Namespace: live.GetNamespace(), Name: live.GetName()}
		at := slices.IndexFunc(record.Resources, func(obj *unstructured.Unstructured) bool { return sameObject(obj, live) })
		if at < 0 {
			if kubernetes.AppliedByCLI(live) {
				fields = append(fields, field)
			}
			continue
		}
		for _, beside := range kubernetes.FieldsBeside(live, record.Resources[at]) {
			field.Path = beside.Path
			fields = append(fields, field)
		}
	}
	return fields
}

func sameObject(a, b *unstructured.Unstructured) bool {
	return a.GroupVersionKind().GroupKind() == b.GroupVersionKind().GroupKind() &&
		a.GetNamespace() == b.GetNamespace() && a.GetName() == b.GetName()
}
