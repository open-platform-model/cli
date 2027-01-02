package render

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/k8s/revisions"

	"github.com/open-platform-model/cli/internal/config"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/platform"
	"github.com/open-platform-model/cli/tests/fixtures"
)

// recordOfInit applies nothing: it builds the instance package that
// `opm instance init` writes, and returns that build with the record that an
// apply of it would leave.
func recordOfInit(t *testing.T) (*Result, *inventory.Record) {
	t.Helper()
	if os.Getenv("OPM_SKIP_REGISTRY_TESTS") != "" {
		t.Skip("skipping registry-backed tests")
	}
	k := config.NewKernel(instanceDepsRegistry)
	if _, err := k.SchemaCache().Get(); err != nil {
		t.Skipf("core v1 schema unavailable (registry/cache): %v", err)
	}
	files, err := FromInstanceFile(context.Background(), InstanceFileOpts{
		InstanceFilePath: writeInitInstance(t, k),
		ClusterPlatform:  absentClusterPlatform(),
		Config:           &config.GlobalConfig{ConfigPath: filepath.Join(t.TempDir(), "config.cue"), Registry: instanceDepsRegistry},
		K8sConfig:        &config.ResolvedKubernetesConfig{},
	})
	require.NoError(t, err)
	path, version := CanonicalModuleRef(files.Module)
	return files, &inventory.Record{
		Name: files.Instance.Name, Namespace: files.Instance.Namespace, InstanceUUID: files.Instance.UUID,
		ModulePath: path, ModuleVersion: version, SpecValues: files.Values,
	}
}

func fromRecord(t *testing.T, opts RecordOpts) (*Result, error) {
	t.Helper()
	if opts.ClusterPlatform == nil {
		opts.ClusterPlatform = absentClusterPlatform()
	}
	if opts.Config == nil {
		opts.Config = &config.GlobalConfig{ConfigPath: filepath.Join(t.TempDir(), "config.cue"), Registry: instanceDepsRegistry}
	}
	// The namespace of the user's context is not the one of the instance.
	opts.K8sConfig = &config.ResolvedKubernetesConfig{
		Namespace: config.ResolvedField{Value: "elsewhere", Source: config.SourceConfig},
	}
	return FromRecord(context.Background(), opts)
}

// Without fields beside the values, the record gives the very build that the
// files gave, so that the digest tells it.
func TestFromRecord_IsTheBuildOfTheFiles(t *testing.T) {
	files, rec := recordOfInit(t)

	got, err := fromRecord(t, RecordOpts{Record: rec})

	require.NoError(t, err)
	assert.Equal(t, files.RenderDigest, got.RenderDigest)
	assert.Equal(t, files.Resources, got.Resources)
	assert.Equal(t, files.Instance.UUID, got.Instance.UUID)
	assert.Equal(t, rec.Namespace, got.Instance.Namespace)
	assert.Equal(t, files.Values, got.Values)
	assert.False(t, got.SourceLocal)
}

func TestFromRecord_RuntimeName(t *testing.T) {
	_, rec := recordOfInit(t)
	for given, want := range map[string]string{"": opmlabels.ManagedByCLI, opmlabels.ManagedByController: opmlabels.ManagedByController} {
		got, err := fromRecord(t, RecordOpts{Record: rec, RuntimeName: given})
		require.NoError(t, err)
		require.NotEmpty(t, got.Resources)
		for _, obj := range got.Resources {
			assert.Equal(t, want, obj.GetLabels()[opmlabels.ManagedBy], "%s/%s", obj.GetKind(), obj.GetName())
		}
	}
}

// The caller can ask for other values and another version than the record has.
func TestFromRecord_TheCallerChoosesVersionAndValues(t *testing.T) {
	_, rec := recordOfInit(t)

	t.Run("other values", func(t *testing.T) {
		values := maps.Clone(rec.SpecValues)
		values["replicas"] = int64(3)
		got, err := fromRecord(t, RecordOpts{Record: rec, Values: values})
		require.NoError(t, err)
		var replicas []int64
		for _, obj := range got.Resources {
			if n, found, err := unstructured.NestedInt64(obj.Object, "spec", "replicas"); found && err == nil {
				replicas = append(replicas, n)
			}
		}
		assert.Equal(t, []int64{3}, replicas)
	})
	t.Run("values that do not fit", func(t *testing.T) {
		_, err := fromRecord(t, RecordOpts{Record: rec, Values: map[string]any{"no-such-setting": map[string]any{"a": 1}}})
		assertExitCode(t, err, opmexit.ExitValidationError)
	})
	t.Run("the version, not that of the record", func(t *testing.T) {
		old := *rec
		old.ModuleVersion = "v0.0.999"
		got, err := fromRecord(t, RecordOpts{Record: &old, ModuleVersion: rec.ModuleVersion})
		require.NoError(t, err)
		assert.NotEmpty(t, got.Resources)
	})
	t.Run("the record is not changed", func(t *testing.T) {
		assert.Equal(t, fixtures.Must(t, "podinfo").Tag(), rec.ModuleVersion)
		assert.NotContains(t, rec.SpecValues, "no-such-setting")
	})
}

// An earlier version is built with the catalogs that it was built with then, and
// not with those that its module pins. A Platform in the cluster and --platform
// come first, as in every build.
func TestFromRecord_TheCatalogsOfThen(t *testing.T) {
	_, rec := recordOfInit(t)
	then := []revisions.Catalog{{Path: "opmodel.dev/catalogs/opm@v4", Version: "v4.9.0"}}

	t.Run("no Platform in the cluster", func(t *testing.T) {
		got, err := fromRecord(t, RecordOpts{Record: rec, Catalogs: then})

		require.NoError(t, err)
		assert.Equal(t, platform.SourceModuleDeps, got.Platform.Source)
		assert.Equal(t, then, got.Platform.Pins)
		assert.Equal(t, []string{"opmodel.dev/catalogs/opm@v4 v4.9.0"}, got.Platform.Catalogs)
		assert.NotEmpty(t, got.Resources)
	})
	t.Run("none noted", func(t *testing.T) {
		got, err := fromRecord(t, RecordOpts{Record: rec})

		require.NoError(t, err)
		// The release that the module pins differs between the release lines.
		require.Len(t, got.Platform.Pins, 1)
		assert.Equal(t, then[0].Path, got.Platform.Pins[0].Path)
		assert.NotEqual(t, then[0].Version, got.Platform.Pins[0].Version)
		assert.Equal(t, []string{got.Platform.Pins[0].Path + " " + got.Platform.Pins[0].Version}, got.Platform.Catalogs)
	})
	t.Run("a Platform in the cluster", func(t *testing.T) {
		got, err := fromRecord(t, RecordOpts{Record: rec, Catalogs: then, ClusterPlatform: func(context.Context) (*platform.ClusterPlatform, string, error) {
			return &platform.ClusterPlatform{Name: "cluster", Generation: 1, Spec: map[string]any{
				"type": "kubernetes", "registry": map[string]any{"opmodel.dev/catalogs/opm@v4": map[string]any{"version": "4.11.0"}},
			}}, "", nil
		}})

		require.NoError(t, err)
		assert.Equal(t, platform.SourceClusterCR, got.Platform.Source)
		assert.Empty(t, got.Platform.Pins)
	})
	t.Run("--platform", func(t *testing.T) {
		_, err := fromRecord(t, RecordOpts{Record: rec, Catalogs: then, PlatformFlag: filepath.Join(t.TempDir(), "none")})

		require.Error(t, err)
		assert.Contains(t, err.Error(), "--platform")
	})
	t.Run("a catalog that is gone", func(t *testing.T) {
		_, err := fromRecord(t, RecordOpts{Record: rec, Catalogs: []revisions.Catalog{{Path: "opmodel.dev/catalogs/opm@v4", Version: "v4.0.999"}}})

		require.Error(t, err)
		assert.Contains(t, err.Error(), "v4.0.999")
	})
}

// "Not there" and "no answer" are told apart by the exit code.
func TestFromRecord_TheModuleCannotBeFetched(t *testing.T) {
	t.Run("no such version", func(t *testing.T) {
		_, rec := recordOfInit(t)
		rec.ModuleVersion = "v0.0.999"
		_, err := fromRecord(t, RecordOpts{Record: rec})
		assertExitCode(t, err, opmexit.ExitNotFound)
	})
	t.Run("no answer", func(t *testing.T) {
		t.Setenv("CUE_CACHE_DIR", t.TempDir())
		rec := &inventory.Record{Name: "shop", Namespace: "shop", ModulePath: "example.com/modules/web_app@v1", ModuleVersion: "v1.2.0"}
		_, err := fromRecord(t, RecordOpts{Record: rec, Config: &config.GlobalConfig{
			ConfigPath: filepath.Join(t.TempDir(), "config.cue"), Registry: "127.0.0.1:1+insecure",
		}})
		assertExitCode(t, err, opmexit.ExitConnectivityError)
	})
}

func assertExitCode(t *testing.T, err error, code int) {
	t.Helper()
	var exitErr *opmexit.ExitError
	if assert.ErrorAs(t, err, &exitErr) {
		assert.Equal(t, code, exitErr.Code, "%v", err)
	}
}

// appliedFields are the managed fields of a live object: what each manager
// set, as the API server writes it.
func appliedFields(entries ...map[string]any) []any {
	all := make([]any, 0, len(entries))
	for _, entry := range entries {
		all = append(all, entry)
	}
	return all
}

func setBy(manager, operation string, fields map[string]any) map[string]any {
	return map[string]any{"manager": manager, "operation": operation, "apiVersion": "apps/v1", "fieldsType": "FieldsV1", "fieldsV1": fields}
}

func deployment(replicas int64, container, annotations map[string]any) *unstructured.Unstructured {
	container["name"] = "web"
	meta := map[string]any{"name": "shop", "namespace": "shop"}
	if annotations != nil {
		meta["annotations"] = annotations
	}
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "apps/v1", "kind": "Deployment", "metadata": meta,
		"spec": map[string]any{"replicas": replicas,
			"template": map[string]any{"spec": map[string]any{"containers": []any{container}}}},
	}}
}

// containerFields is the managed fields of a container named web in a
// Deployment, beside more fields of the spec.
func containerFields(container, spec map[string]any) map[string]any {
	container["."], container["f:name"] = map[string]any{}, map[string]any{}
	all := map[string]any{"f:template": map[string]any{"f:spec": map[string]any{
		"f:containers": map[string]any{`k:{"name":"web"}`: container}}}}
	for key, value := range spec {
		all[key] = value
	}
	return map[string]any{"f:spec": all}
}

func TestFileOnlyFieldsOf(t *testing.T) {
	const web = `.spec.template.spec.containers[name="web"]`
	leaf := func() map[string]any { return map[string]any{} }
	field := func(path string) Field {
		return Field{Group: "apps", Kind: "Deployment", Namespace: "shop", Name: "shop", Path: path}
	}
	limits := func() map[string]any {
		return map[string]any{"image": "web:1", "resources": map[string]any{"limits": map[string]any{"memory": "64Mi"}}}
	}
	limitFields := func() map[string]any {
		return map[string]any{"f:image": leaf(), "f:resources": map[string]any{"f:limits": map[string]any{"f:memory": leaf()}}}
	}
	cliFields := func(container map[string]any) map[string]any {
		return setBy("opm-cli", "Apply", containerFields(container, map[string]any{"f:replicas": leaf()}))
	}
	record := &Result{Resources: []*unstructured.Unstructured{deployment(2, map[string]any{"image": "web:1"}, nil)}}

	for name, tc := range map[string]struct {
		running *unstructured.Unstructured
		fields  []any
		record  *Result
		want    []Field
	}{
		"the same": {deployment(2, map[string]any{"image": "web:1"}, nil),
			appliedFields(cliFields(map[string]any{"f:image": leaf()})), record, nil},
		"a limit": {deployment(2, limits(), nil),
			appliedFields(cliFields(limitFields())), record, []Field{field(web + ".resources.limits.memory")}},
		"another value": {deployment(2, map[string]any{"image": "web:2"}, nil),
			appliedFields(cliFields(map[string]any{"f:image": leaf()})), record, []Field{field(web + ".image")}},
		"scaled by hand": {deployment(3, map[string]any{"image": "web:1"}, nil),
			appliedFields(
				setBy("opm-cli", "Apply", containerFields(map[string]any{"f:image": leaf()}, nil)),
				setBy("kubectl", "Update", map[string]any{"f:spec": map[string]any{"f:replicas": leaf()}})), record, nil},
		"a limit by hand": {deployment(2, limits(), nil),
			appliedFields(
				cliFields(map[string]any{"f:image": leaf()}),
				setBy("kubectl-edit", "Update", containerFields(map[string]any{
					"f:resources": map[string]any{"f:limits": map[string]any{"f:memory": leaf()}}}, nil))), record, nil},
		"an annotation": {deployment(2, map[string]any{"image": "web:1"}, map[string]any{"opmodel.dev/keep": "true"}),
			appliedFields(setBy("opm-cli", "Apply", map[string]any{
				"f:metadata": map[string]any{"f:annotations": map[string]any{"f:opmodel.dev/keep": leaf()}}})), record,
			[]Field{field(".metadata.annotations.opmodel.dev/keep")}},
		"the whole object": {deployment(2, map[string]any{"image": "web:1"}, nil),
			appliedFields(cliFields(map[string]any{"f:image": leaf()})), &Result{}, []Field{field("")}},
		"a whole object by somebody else": {deployment(2, map[string]any{"image": "web:1"}, nil),
			appliedFields(setBy("kubectl", "Update", containerFields(map[string]any{"f:image": leaf()}, nil))), &Result{}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			require.NoError(t, unstructured.SetNestedSlice(tc.running.Object, tc.fields, "metadata", "managedFields"))

			got := FileOnlyFieldsOf([]*unstructured.Unstructured{tc.running}, tc.record)

			assert.ElementsMatch(t, tc.want, got)
		})
	}
}
