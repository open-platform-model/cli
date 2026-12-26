package render

import (
	"strings"
	"testing"

	"cuelang.org/go/cue/cuecontext"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/open-platform-model/cli/internal/platform"
)

func depsOf(paths ...string) []byte {
	var b strings.Builder
	b.WriteString("module: \"example.com/modules/demo@v0\"\nlanguage: version: \"v0.17.0\"\ndeps: {\n")
	for _, p := range paths {
		path, version, _ := strings.Cut(p, " ")
		b.WriteString("\t\"" + path + "\": v: \"" + version + "\"\n")
	}
	b.WriteString("}\n")
	return []byte(b.String())
}

const (
	dep4 = "opmodel.dev/catalogs/opm@v4 v4.11.0"
	dep5 = "opmodel.dev/catalogs/opm@v5 v5.0.0"
	core = "opmodel.dev/core@v1 v1.2.0"
)

func TestCatalogMajorHint(t *testing.T) {
	cluster := platform.Resolution{Source: platform.SourceClusterCR, Location: "cluster"}
	dir := platform.Resolution{Source: platform.SourceFlagDir, Dir: "/work/p"}
	only4 := []string{"opmodel.dev/catalogs/opm@v4"}
	only5 := []string{"opmodel.dev/catalogs/opm@v5"}

	got := catalogMajorHint(depsOf(dep5, core), only4, cluster)
	assert.Equal(t, `the platform has no opmodel.dev/catalogs/opm@v5, which this module depends on; add it: `+
		`kubectl patch platform cluster --type=merge -p '{"spec":{"registry":{"opmodel.dev/catalogs/opm@v5":{"version":"5.0.0"}}}}' `+
		`(catalog 5 needs controller 1.5.0 or newer)`, got)
	assert.NotContains(t, got, "\n")

	got = catalogMajorHint(depsOf(dep4, core), only5, cluster)
	assert.Contains(t, got, `{"opmodel.dev/catalogs/opm@v4":{"version":"4.11.0"}}`)
	assert.NotContains(t, got, "controller 1.5.0")

	got = catalogMajorHint(depsOf(dep5, core), only4, dir)
	assert.Contains(t, got, "opmodel.dev/catalogs/opm@v5")
	assert.Contains(t, got, "/work/p")
	assert.NotContains(t, got, "kubectl")

	// Any catalog: one that the platform holds at another major.
	got = catalogMajorHint(depsOf("example.com/kits/db@v2 v2.1.0", core), []string{"example.com/kits/db@v1"}, cluster)
	assert.Contains(t, got, `{"example.com/kits/db@v2":{"version":"2.1.0"}}`)

	// Two missing majors are one line and one patch.
	got = catalogMajorHint(depsOf(dep5, "opmodel.dev/catalogs/k8up@v1 v1.0.0"), only4, cluster)
	assert.Contains(t, got, `"opmodel.dev/catalogs/k8up@v1":{"version":"1.0.0"},"opmodel.dev/catalogs/opm@v5":{"version":"5.0.0"}`)

	// No hint when the platform has the major, for a dependency that is no
	// catalog, or for an unreadable module file.
	assert.Empty(t, catalogMajorHint(depsOf(dep4, core), only4, cluster))
	assert.Empty(t, catalogMajorHint(depsOf(dep5, core), []string{only4[0], only5[0]}, cluster))
	assert.Empty(t, catalogMajorHint(depsOf("cue.dev/x/k8s.io@v0 v0.12.0", core), only4, cluster))
	assert.Empty(t, catalogMajorHint([]byte("{"), only4, cluster))
}

func TestRegistryPaths(t *testing.T) {
	v := cuecontext.New().CompileString(`#registry: {"opmodel.dev/catalogs/opm@v4": {}, "example.com/c@v1": {}}`)
	require.NoError(t, v.Err())
	assert.ElementsMatch(t, []string{"opmodel.dev/catalogs/opm@v4", "example.com/c@v1"}, registryPaths(v))
}
