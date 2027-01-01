package cmd

import (
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/open-platform-model/library/opm/k8s/revisions"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
)

// builtCluster takes what the commands apply, and every version in it is built
// for real: of files in a folder, and of a module that a registry serves.
type builtCluster struct {
	*versionsCluster
	files *filesCluster
}

func newBuiltCluster(t *testing.T) *builtCluster {
	t.Helper()
	files := newFilesCluster(t, inventory.OwnerCLI, nil)
	c := &builtCluster{&versionsCluster{shopCluster: files.shopCluster, down: map[string]bool{}, owned: map[string][]string{}}, files}
	for _, obj := range files.build().Resources {
		delete(c.objects, pathOf(t, obj))
	}
	delete(c.objects, shopPath)
	c.knowsRevisions(true)
	srv := httptest.NewServer(c)
	t.Cleanup(srv.Close)
	c.url = srv.URL
	return c
}

func (c *builtCluster) succeeds(args ...string) (said string) {
	c.t.Helper()
	code, _, said := c.run(args...)
	require.Equal(c.t, 0, code, said)
	return said
}

// The commands hand the second build to the apply.
func TestApply_TheCommandsCheck(t *testing.T) {
	for name, tc := range map[string]struct {
		args   func(c *builtCluster) []string
		want   revisions.Restore
		fields []string
	}{
		"instance apply, only values": {func(c *builtCluster) []string {
			c.files.writeFile("values.cue", "package instance\n\nvalues: replicas: 5\n")
			return []string{"instance", "apply", c.files.dir}
		}, revisions.Exact, nil},
		"instance apply, a memory limit": {func(c *builtCluster) []string {
			c.files.writeFile("extra.cue", limitFile)
			return []string{"instance", "apply", c.files.dir}
		}, revisions.PackageFields, []string{"Deployment/shop-podinfo " + frontMemory}},
		"instance apply, a module from a folder": {func(c *builtCluster) []string {
			c.files.writeFile("cue.mod/local-module.cue", "deps: \""+frontModule+"\": replaceWith: \""+c.files.module+"\"\n")
			return []string{"instance", "apply", c.files.dir}
		}, revisions.LocalModule, nil},
		"module apply, published": {func(c *builtCluster) []string {
			_, version := frontFiles(c.t)
			values := filepath.Join(files(c.t, map[string]string{"more.cue": "replicas: 5\n"}), "more.cue")
			return []string{"module", "apply", strings.TrimSuffix(frontModule, "@v0"), "--version", strings.TrimPrefix(version, "v"),
				"--name", "shop", "-n", "shop", "-f", values}
		}, revisions.Exact, nil},
		"module apply, a folder": {func(c *builtCluster) []string {
			return []string{"module", "apply", c.files.module, "--name", "shop", "-n", "shop"}
		}, revisions.LocalModule, nil},
	} {
		t.Run(name, func(t *testing.T) {
			c := newBuiltCluster(t)

			said := c.succeeds(tc.args(c)...)

			c.requireNumbers(1)
			c.assertCheck(1, tc.want, tc.fields...)
			assert.Equal(t, tc.want != revisions.Exact, strings.Contains(said, cannotComeBack), said)
			assert.Equal(t, 1, strings.Count(said, "platform: "), "no message about the platform comes twice: %s", said)
			assert.NotContains(t, said, "77Mi")
		})
	}
}

func TestRollback_BuiltFromTheRecord(t *testing.T) {
	c := newBuiltCluster(t)
	c.succeeds("instance", "apply", c.files.dir, "--wait")
	good := c.content(frontDeployment)
	c.files.writeFile("extra.cue", limitFile)
	c.succeeds("instance", "apply", c.files.dir)
	c.requireNumbers(1, 2)
	require.Contains(t, c.content(frontDeployment), "77Mi")

	said := c.succeeds("instance", "rollback", "shop", "-n", "shop")

	assert.Contains(t, said, "from revision 2 to 1")
	assert.Equal(t, good, c.content(frontDeployment))
	c.requireNumbers(1, 2, 3)
	c.assertCheck(3, revisions.Exact)

	// The files still have the limit that somebody went back from.
	before := c.snapshot()
	code, _, said := c.run("instance", "apply", c.files.dir)
	assert.Equal(t, opmexit.ExitValidationError, code, said)
	assert.Contains(t, said, "--allow-rolled-back")
	assert.JSONEq(t, before, c.snapshot())

	code, _, said = c.run("instance", "rollback", "shop", "2", "-n", "shop")
	assert.Equal(t, opmexit.ExitValidationError, code, said)
	assert.Contains(t, said, frontMemory)
	assert.JSONEq(t, before, c.snapshot())
}

func TestRollback_TheRegistryDoesNotHoldItAnyMore(t *testing.T) {
	for name, tc := range map[string]struct {
		lose func(entry object)
		says string
	}{
		"the catalog": {func(entry object) {
			pins, _ := entry["catalogs"].([]any)
			require.NotEmpty(t, pins)
			pins[0].(object)["version"] = "v4.0.999"
		}, "v4.0.999"},
		"the module": {func(entry object) { entry["module"].(object)["version"] = "v0.0.999" }, "v0.0.999"},
	} {
		t.Run(name, func(t *testing.T) {
			c := newBuiltCluster(t)
			c.succeeds("instance", "apply", c.files.dir, "--wait")
			c.files.writeFile("values.cue", "package instance\n\nvalues: replicas: 5\n")
			c.succeeds("instance", "apply", c.files.dir)
			c.requireNumbers(1, 2)
			tc.lose(c.entry(1))
			c.entry(1)["restore"] = string(revisions.Exact)
			c.changes = nil
			before := c.snapshot()

			code, _, said := c.run("instance", "rollback", "shop", "1", "-n", "shop")

			assert.Equal(t, opmexit.ExitValidationError, code, said)
			for _, want := range []string{"revision 1", "cannot be brought back", tc.says} {
				assert.Contains(t, said, want, fmt.Sprintf("%q", want))
			}
			c.assertUntouched(before)
		})
	}
}
