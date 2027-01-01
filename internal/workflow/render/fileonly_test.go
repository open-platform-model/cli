package render

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/platform"
)

// besideValues is a file of an instance that sets what its module has no
// setting for: a limit and a mark, and a ConfigMap.
const besideValues = `package instance

import res "opmodel.dev/catalogs/opm/resources/v1beta1"

components: podinfo: {
	metadata: annotations: "opmodel.dev/keep": "true"
	spec: statelessWorkload: container: resources: limits: memory: "64Mi"
}
components: notes: {
	res.#ConfigMaps
	metadata: {name: "notes", resourceName: "hello-notes"}
	spec: configMaps: motd: data: text: "hello"
}
`

// filesAndPlain builds the instance package that `opm instance init` writes:
// with besideValues and replicas set to 3 in its files, and with that value
// alone. platformFlag is --platform.
func filesAndPlain(t *testing.T, platformFlag string) (files, plain *Result) {
	t.Helper()
	if _, err := config.NewKernel(instanceDepsRegistry).SchemaCache().Get(); err != nil {
		t.Skipf("core v1 schema unavailable (registry/cache): %v", err)
	}
	dir := writeInitInstance(t, config.NewKernel(instanceDepsRegistry))
	values := filepath.Join(t.TempDir(), "values.cue")
	writeD19File(t, values, "replicas: 3\n")
	writeD19File(t, filepath.Join(dir, "values.cue"), "package instance\n")
	build := func() *Result {
		result, err := FromInstanceFile(context.Background(), InstanceFileOpts{
			InstanceFilePath: dir,
			ValuesFiles:      []string{values},
			PlatformFlag:     platformFlag,
			ClusterPlatform:  absentClusterPlatform(),
			Config:           &config.GlobalConfig{ConfigPath: filepath.Join(t.TempDir(), "config.cue"), Registry: instanceDepsRegistry},
			K8sConfig:        &config.ResolvedKubernetesConfig{},
		})
		require.NoError(t, err)
		return result
	}
	plain = build()
	writeD19File(t, filepath.Join(dir, "extra.cue"), besideValues)
	return build(), plain
}

func withoutFiles(t *testing.T, files *Result, opts RecordOpts) (*Result, error) {
	t.Helper()
	opts.ClusterPlatform = func(context.Context) (*platform.ClusterPlatform, string, error) {
		t.Error("the Platform of the cluster is read a second time")
		return nil, "", errors.New("read twice")
	}
	opts.Config = &config.GlobalConfig{ConfigPath: filepath.Join(t.TempDir(), "config.cue"), Registry: instanceDepsRegistry}
	opts.K8sConfig = &config.ResolvedKubernetesConfig{}
	return WithoutFiles(context.Background(), files, opts)
}

// The build without the files has their values and nothing else of them, and
// the two builds differ in what the files set.
func TestWithoutFiles(t *testing.T) {
	files, plain := filesAndPlain(t, "")

	got, err := withoutFiles(t, files, RecordOpts{RuntimeName: opmlabels.ManagedByCLI})

	require.NoError(t, err)
	assert.Equal(t, plain.Resources, got.Resources)
	assert.Equal(t, plain.RenderDigest, got.RenderDigest)
	assert.Equal(t, files.Instance.UUID, got.Instance.UUID)
	assert.Equal(t, files.Values, got.Values)

	asController, err := withoutFiles(t, files, RecordOpts{})
	require.NoError(t, err)
	require.NotEmpty(t, asController.Resources)
	for _, obj := range asController.Resources {
		assert.Equal(t, opmlabels.ManagedByController, obj.GetLabels()[opmlabels.ManagedBy])
	}
	for name, record := range map[string]*Result{"as the CLI": got, "as the controller": asController} {
		paths := map[string][]string{}
		for _, field := range FileOnlyFields(files, record) {
			paths[field.Kind] = append(paths[field.Kind], field.Path)
		}
		assert.Contains(t, paths["Deployment"], `.spec.template.spec.containers[name="podinfo"].resources.limits.memory`, name)
		assert.Contains(t, paths["Deployment"], ".metadata.annotations.opmodel.dev/keep", name)
		assert.NotContains(t, paths["Deployment"], ".spec.replicas", "%s: a value is in the record", name)
		assert.Equal(t, []string{""}, paths["ConfigMap"], "%s: a whole object is named once", name)
	}
	assert.Empty(t, FileOnlyFields(plain, asController), "files that set the values only")
}

// The second build takes the platform of the first one, wherever that came
// from, and says nothing of it again.
func TestWithoutFiles_TakesThePlatformOfTheFiles(t *testing.T) {
	flag, err := filepath.Abs(filepath.Join("..", "..", "..", "hack", "platform"))
	require.NoError(t, err)
	for name, tc := range map[string]struct {
		flag   string
		source platform.Source
	}{
		"of --platform":         {flag, platform.SourceFlagDir},
		"pinned by the package": {"", platform.SourceModuleDeps},
	} {
		t.Run(name, func(t *testing.T) {
			files, plain := filesAndPlain(t, tc.flag)
			require.Equal(t, tc.source, files.Platform.Source)
			log := captureRenderLog(t)

			got, err := withoutFiles(t, files, RecordOpts{})

			require.NoError(t, err)
			assert.Equal(t, files.Platform, got.Platform)
			assert.NotContains(t, strings.ToLower(log.String()), "platform")
			require.NotEmpty(t, got.Resources)
			assert.Empty(t, FileOnlyFields(plain, got), "nothing that comes from the platform is named")
		})
	}
}

// Values that could not be read are not taken for none: the defaults of the
// module would look like what the controller applies.
func TestWithoutFiles_ValuesThatCannotBeRecorded(t *testing.T) {
	files, _ := filesAndPlain(t, "")
	files.Values, files.ValuesError = nil, errors.New("replicas is no exact number")

	_, err := withoutFiles(t, files, RecordOpts{})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "replicas is no exact number")
}

func TestFileOnlyFields(t *testing.T) {
	const web = `.spec.template.spec.containers[name="web"]`
	image := func(image string) map[string]any { return map[string]any{"image": image} }
	object := func(apiVersion, kind, namespace string) *unstructured.Unstructured {
		meta := map[string]any{"name": "shop"}
		if namespace != "" {
			meta["namespace"] = namespace
		}
		return &unstructured.Unstructured{Object: map[string]any{"apiVersion": apiVersion, "kind": kind, "metadata": meta}}
	}
	limited := map[string]any{"image": "web:1", "resources": map[string]any{"limits": map[string]any{"memory": "64Mi"}}}
	field := func(path string) Field {
		return Field{Group: "apps", Kind: "Deployment", Namespace: "shop", Name: "shop", Path: path}
	}
	plain := deployment(2, image("web:1"), nil)

	for name, tc := range map[string]struct {
		files, record []*unstructured.Unstructured
		want          []Field
	}{
		"the same":      {[]*unstructured.Unstructured{plain}, []*unstructured.Unstructured{plain}, nil},
		"a limit":       {[]*unstructured.Unstructured{deployment(2, limited, nil)}, []*unstructured.Unstructured{plain}, []Field{field(web + ".resources.limits.memory")}},
		"another value": {[]*unstructured.Unstructured{deployment(2, image("web:2"), nil)}, []*unstructured.Unstructured{plain}, []Field{field(web + ".image")}},
		"a mark, and no annotation in the module": {
			[]*unstructured.Unstructured{deployment(2, image("web:1"), map[string]any{"opmodel.dev/keep": "true"})},
			[]*unstructured.Unstructured{plain}, []Field{field(".metadata.annotations.opmodel.dev/keep")}},
		"a whole object": {[]*unstructured.Unstructured{plain, object("v1", "ConfigMap", "shop")}, []*unstructured.Unstructured{plain},
			[]Field{{Kind: "ConfigMap", Namespace: "shop", Name: "shop"}}},
		"an object without a namespace": {[]*unstructured.Unstructured{object("v1", "Namespace", "")}, nil, []Field{{Kind: "Namespace", Name: "shop"}}},
		"objects of one name are told apart": {
			[]*unstructured.Unstructured{object("v1", "Service", "shop"), object("example.com/v1", "Service", "shop"), object("v1", "Service", "other")},
			[]*unstructured.Unstructured{object("v1", "Service", "shop")},
			[]Field{{Group: "example.com", Kind: "Service", Namespace: "shop", Name: "shop"}, {Kind: "Service", Namespace: "other", Name: "shop"}}},
		"an object that the files switch off": {nil, []*unstructured.Unstructured{plain}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			assert.ElementsMatch(t, tc.want, FileOnlyFields(&Result{Resources: tc.files}, &Result{Resources: tc.record}))
		})
	}
}
