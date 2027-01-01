package cmd

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"cuelang.org/go/mod/modregistrytest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/workflow/render"
)

const (
	frontModule = "example.com/modules/shop_front@v0"
	frontMemory = `.spec.template.spec.containers[name="podinfo"].resources.limits.memory`

	frontDeployment = "/apis/apps/v1/namespaces/shop/deployments/shop-podinfo"
	frontConfigMap  = "/api/v1/namespaces/shop/configmaps/shop-notes-motd"

	noDifferences = "No differences found"
	willNotApply  = "The controller will not apply"

	// limitFile, configMapFile and restartFile are files of the instance that
	// set what the module has no setting for. Without the last one the module
	// cannot be built: it leaves the restart policy open when a value says so.
	limitFile = `package instance

components: podinfo: spec: statelessWorkload: container: resources: limits: memory: "77Mi"
`
	configMapFile = `package instance

import res "opmodel.dev/catalogs/opm/resources/v1beta1"

components: notes: {
	res.#ConfigMaps
	metadata: {name: "notes", resourceName: "shop-notes"}
	spec: configMaps: motd: data: text: "hello"
}
`
	restartFile = `package instance

components: podinfo: spec: statelessWorkload: restartPolicy: "Always"
`
)

// filesCluster is a shopCluster whose instance "shop" comes from files in dir,
// an instance package of a module that a registry serves.
type filesCluster struct {
	*shopCluster
	dir string
	// module is the same module in a folder.
	module string
}

// frontFiles is the podinfo fixture under another path, with one more setting:
// open leaves the restart policy to whoever uses the module.
func frontFiles(t *testing.T) (content map[string]string, version string) {
	t.Helper()
	root := filepath.Join("..", "..", "tests", "fixtures", "modules", "podinfo")
	content = map[string]string{}
	sum := sha256.New()
	require.NoError(t, filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		name, err := filepath.Rel(root, path)
		text := strings.ReplaceAll(string(data), "testing.opmodel.dev/modules/cli/podinfo", "example.com/modules/shop_front")
		text = strings.Replace(text, "package podinfo", "package shop_front", 1)
		text = strings.Replace(text, "replicas: int | *1", "replicas: int | *1\n\topen: bool | *false", 1)
		text = strings.Replace(text, `restartPolicy: "Always"`, "if !#config.open {restartPolicy: \"Always\"}\n\t\t\t\tif #config.open {restartPolicy: string}", 1)
		content[filepath.ToSlash(name)] = text
		fmt.Fprint(sum, name, text)
		return err
	}))
	// The modules that were fetched are kept for the next run, so another
	// content needs another version.
	bare := fmt.Sprintf("0.1.0-h%x", sum.Sum(nil)[:6])
	content["identity/identity.cue"] = regexp.MustCompile(`(?m)^Version: .*$`).ReplaceAllString(content["identity/identity.cue"], `Version: "`+bare+`"`)
	return content, "v" + bare
}

// newFilesCluster holds the objects that module and values of the instance
// give, as owner applied them. Files are written into the package afterwards.
func newFilesCluster(t *testing.T, owner string, extra map[string]string) *filesCluster {
	t.Helper()
	if os.Getenv("OPM_SKIP_REGISTRY_TESTS") != "" {
		t.Skip("skipping registry-backed tests")
	}
	content, version := frontFiles(t)
	served := fstest.MapFS{}
	for name, text := range content {
		served["example.com_modules_shop_front_"+version+"/"+name] = &fstest.MapFile{Data: []byte(text)}
	}
	reg, err := modregistrytest.New(served, "")
	require.NoError(t, err)
	t.Cleanup(reg.Close)

	c := &filesCluster{shopCluster: newShopCluster(t, owner), module: files(t, content)}
	c.registry = "example.com=" + reg.Host() + "+insecure,opmodel.dev=ghcr.io/open-platform-model,registry.cue.works"
	if c.cueCache = os.Getenv("CUE_CACHE_DIR"); c.cueCache == "" {
		cache, err := os.UserCacheDir()
		require.NoError(t, err)
		c.cueCache = filepath.Join(cache, "cue")
	}
	if _, err := config.NewKernel(c.registry).SchemaCache().Get(); err != nil {
		t.Skipf("core v1 schema unavailable (registry/cache): %v", err)
	}
	_, deps, found := strings.Cut(content["cue.mod/module.cue"], "deps:")
	require.True(t, found, "the module names what it needs")
	c.dir = files(t, map[string]string{
		"cue.mod/module.cue": "module: \"instance.local/shop@v0\"\nlanguage: version: \"v0.17.0\"\n" +
			"deps:" + deps + "deps: \"" + frontModule + "\": v: \"" + version + "\"\n",
		"instance.cue": "package instance\n\nimport (\n\tcore \"opmodel.dev/core@v1\"\n\tfront \"" + frontModule + "\"\n)\n\n" +
			"core.#ModuleInstance\n\nmetadata: {name: \"shop\", namespace: \"shop\"}\n\n#module: front\n",
		"values.cue": "package instance\n\nvalues: {}\n",
	})

	if owner == inventory.OwnerController {
		c.manager = opmlabels.ManagedByController
	}
	built := c.build()
	// The instance has none of the objects that other tests use, and there is
	// no Platform, so that the catalogs are those that the package pins.
	for _, path := range []string{shopDeployment, shopService, platformPath} {
		delete(c.objects, path)
	}
	c.app = appBuild{objects: map[string]object{}}
	c.recordEntries()
	c.edit("spec", object{"module": object{"path": frontModule, "version": version}, "values": object{"replicas": 1}})
	c.edit("status", object{"instanceUUID": built.Instance.UUID, "lastAppliedRenderDigest": built.RenderDigest})
	if owner == inventory.OwnerController {
		c.report("Ready", "True", "ReconciliationSucceeded", "applied")
	}
	for _, obj := range built.Resources {
		c.addObject(pathOf(t, obj), obj.Object)
	}
	require.NotNil(t, c.objects[frontDeployment])
	for name, text := range extra {
		c.writeFile(name, text)
	}
	return c
}

// writeFile writes a file of the instance package.
func (c *filesCluster) writeFile(name, text string) {
	c.t.Helper()
	require.NoError(c.t, os.WriteFile(filepath.Join(c.dir, filepath.FromSlash(name)), []byte(text), 0o600))
}

// build is what the files give, as the owner of the instance names itself.
func (c *filesCluster) build() *render.Result {
	c.t.Helper()
	c.t.Setenv("CUE_CACHE_DIR", c.cueCache)
	result, err := render.FromInstanceFile(context.Background(), render.InstanceFileOpts{
		InstanceFilePath: c.dir,
		RuntimeName:      func(context.Context, string, string) (string, error) { return c.manager, nil },
		Config:           &config.GlobalConfig{ConfigPath: filepath.Join(c.t.TempDir(), "config.cue"), Registry: c.registry},
		K8sConfig:        &config.ResolvedKubernetesConfig{},
	})
	require.NoError(c.t, err)
	return result
}

// runObject puts the object at path into the cluster, as the files give it.
func (c *filesCluster) runObject(path string) {
	c.t.Helper()
	for _, obj := range c.build().Resources {
		if pathOf(c.t, obj) == path {
			c.addObject(path, obj.Object)
			return
		}
	}
	require.Fail(c.t, "the files do not give "+path)
}

func pathOf(t *testing.T, obj *unstructured.Unstructured) string {
	t.Helper()
	group, resource := "/api/", strings.ToLower(obj.GetKind())+"s"
	if strings.Contains(obj.GetAPIVersion(), "/") {
		group = "/apis/"
	}
	return group + obj.GetAPIVersion() + "/namespaces/" + obj.GetNamespace() + "/" + resource + "/" + obj.GetName()
}

func (c *filesCluster) diff(args ...string) (code int, printed, said string) {
	c.t.Helper()
	code, printed, said = c.run(append([]string{"instance", "diff", c.dir}, args...)...)
	assert.Empty(c.t, c.writes, "a diff writes nothing")
	return code, printed, said
}

// A field that only the files set is no change that is still to come. It is
// listed apart, after the changes.
func TestDiff_OnlyTheFilesDiffer(t *testing.T) {
	c := newFilesCluster(t, inventory.OwnerController, map[string]string{"extra.cue": limitFile})

	code, printed, said := c.diff()

	assert.Equal(t, 0, code, said)
	assert.Contains(t, printed, willNotApply+" 1 field")
	assert.Regexp(t, `Deployment/shop-podinfo\s+`+regexp.QuoteMeta(frontMemory)+`\n`, printed)
	assert.NotContains(t, printed, noDifferences)
	assert.NotContains(t, printed, "[modified]")
	assert.NotContains(t, printed, "77Mi")
}

func TestDiff_FilesThatSetTheValuesOnly(t *testing.T) {
	c := newFilesCluster(t, inventory.OwnerController, nil)

	code, printed, said := c.diff()

	assert.Equal(t, 0, code, said)
	assert.Equal(t, noDifferences+"\n", printed)
	assert.NotContains(t, strings.ToLower(said), "will not apply")
}

func TestDiff_AChangedValueAndAFieldOfTheFiles(t *testing.T) {
	c := newFilesCluster(t, inventory.OwnerController, map[string]string{"extra.cue": limitFile})
	values := filepath.Join(files(t, map[string]string{"more.cue": "replicas: 5\n"}), "more.cue")

	code, printed, said := c.diff("-f", values)

	assert.Equal(t, 0, code, said)
	changes, list, found := strings.Cut(printed, willNotApply)
	require.True(t, found, printed)
	assert.Contains(t, changes, "--- Deployment/shop-podinfo (shop) [modified]")
	assert.Contains(t, changes, "replicas")
	assert.Contains(t, changes, "5")
	assert.NotContains(t, changes, "memory")
	assert.NotContains(t, changes, "77Mi")
	assert.Contains(t, list, frontMemory)
	assert.NotContains(t, list, "replicas")
}

func TestDiff_AnObjectThatOnlyTheFilesHave(t *testing.T) {
	t.Run("it does not run", func(t *testing.T) {
		c := newFilesCluster(t, inventory.OwnerController, map[string]string{"extra.cue": configMapFile})

		code, printed, said := c.diff()

		assert.Equal(t, 0, code, said)
		assert.NotContains(t, printed, "[new resource]")
		assert.NotContains(t, printed, noDifferences)
		_, list, found := strings.Cut(printed, willNotApply)
		require.True(t, found, printed)
		assert.Equal(t, 1, strings.Count(list, "ConfigMap/shop-notes-motd"), printed)
	})
	for prune, fate := range map[bool]string{true: "the controller removes it: spec.prune of the instance is set", false: "kept: spec.prune of the instance is false"} {
		t.Run("it runs, and "+fate, func(t *testing.T) {
			c := newFilesCluster(t, inventory.OwnerController, map[string]string{"extra.cue": configMapFile})
			c.runObject(frontConfigMap)
			c.edit("spec", object{"prune": prune})

			code, printed, said := c.diff()

			assert.Equal(t, 0, code, said)
			changes, list, found := strings.Cut(printed, willNotApply)
			require.True(t, found, printed)
			assert.Contains(t, changes, "~~~ ConfigMap/shop-notes-motd (shop) [orphaned - "+fate+"]")
			assert.Contains(t, list, "ConfigMap/shop-notes-motd")
		})
	}
}

// Without a second build the diff shows what the files give, as before, and
// says that the controller may not apply all of it.
func TestDiff_TheSecondBuildFails(t *testing.T) {
	c := newFilesCluster(t, inventory.OwnerController, map[string]string{
		"extra.cue": limitFile, "policy.cue": restartFile, "values.cue": "package instance\n\nvalues: open: true\n",
	})

	code, printed, said := c.diff()

	assert.Equal(t, 0, code, said)
	assert.Contains(t, printed, "--- Deployment/shop-podinfo (shop) [modified]")
	assert.Contains(t, printed, "77Mi")
	assert.NotContains(t, printed, willNotApply)
	assert.Regexp(t, `WARN.*controller may not apply`, said)
}

func TestDiff_AModuleOfALocalFolder(t *testing.T) {
	c := newFilesCluster(t, inventory.OwnerController, map[string]string{"extra.cue": limitFile})
	c.writeFile("cue.mod/local-module.cue", "deps: \""+frontModule+"\": replaceWith: \""+c.module+"\"\n")

	code, printed, said := c.diff()

	assert.Equal(t, 0, code, said)
	assert.Contains(t, printed, "77Mi", "the files are compared")
	for _, out := range []string{printed, said} {
		assert.NotContains(t, strings.ToLower(out), "will not apply")
		assert.NotContains(t, strings.ToLower(out), "may not apply")
	}
}

// What the files of an instance of the CLI set is a change that is to come.
func TestDiff_AnInstanceOfTheCLI(t *testing.T) {
	c := newFilesCluster(t, inventory.OwnerCLI, map[string]string{"extra.cue": limitFile})

	code, printed, said := c.diff()

	assert.Equal(t, 0, code, said)
	assert.Contains(t, printed, "[modified]")
	assert.Contains(t, printed, "77Mi")
	assert.NotContains(t, strings.ToLower(printed+said), "will not apply")
}

// The command gives the apply its second build, and only for files and for an
// instance of the controller.
func TestApply_BuildsWithoutTheFiles(t *testing.T) {
	for name, tc := range map[string]struct {
		owner  string
		module bool
		named  bool
	}{
		"an instance of the controller":               {owner: inventory.OwnerController, named: true},
		"an instance of the CLI":                      {owner: inventory.OwnerCLI},
		"a module, for an instance of the controller": {owner: inventory.OwnerController, module: true},
	} {
		t.Run(name, func(t *testing.T) {
			c := newFilesCluster(t, tc.owner, map[string]string{"extra.cue": limitFile})
			args := []string{"instance", "apply", c.dir, "--dry-run"}
			if tc.module {
				_, version, _ := strings.Cut(fmt.Sprint(c.at("spec", "module")["version"]), "v")
				args = []string{"module", "apply", strings.TrimSuffix(frontModule, "@v0"), "--version", version, "--name", "shop", "-n", "shop", "--dry-run"}
			}

			code, printed, said := c.run(args...)

			assert.Equal(t, 0, code, said)
			assert.Empty(t, c.writes)
			assert.Equal(t, 1, strings.Count(said, "platform: "), "no message about the platform comes twice: %s", said)
			if !tc.named {
				assert.NotContains(t, strings.ToLower(printed+said), "will not apply")
				return
			}
			assert.Contains(t, said, "the controller will not apply 1 field")
			assert.Regexp(t, `Deployment/shop-podinfo\s+`+regexp.QuoteMeta(frontMemory), said)
			assert.NotContains(t, said, "77Mi")
		})
	}
}
