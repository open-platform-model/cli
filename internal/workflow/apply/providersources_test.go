package apply

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"cuelabs.dev/go/oci/ociregistry/ocimem"
	"cuelang.org/go/mod/modregistrytest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/library/opm/schema"

	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/cuemod/cuemodtest"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/platform"
)

// The catalogs the in-memory registry serves. Both sit under
// testing.opmodel.dev, so the build comparison covers the requirement of the
// provider on the base catalog.
const (
	srcBaseCatalog     = "testing.opmodel.dev/cli-gate/base@v0"
	srcProviderCatalog = "testing.opmodel.dev/cli-gate/provider@v0"
	srcTrait           = "testing.opmodel.dev/cli-gate/base/traits/backup@v1"
)

// addCatalogModule writes one catalog version in modregistrytest's layout.
func addCatalogModule(files fstest.MapFS, path, version, deps, body string) {
	base, _, _ := strings.Cut(path, "@")
	dir := strings.ReplaceAll(base, "/", "_") + "_v" + version
	pkg := base[strings.LastIndex(base, "/")+1:]
	core := schema.DefaultSchemaVersion()
	files[dir+"/cue.mod/module.cue"] = &fstest.MapFile{Data: fmt.Appendf(nil,
		"module: %q\nlanguage: version: \"v0.17.0\"\ndeps: \"opmodel.dev/core@v1\": v: %q\n%s", path, core, deps)}
	files[dir+"/catalog.cue"] = &fstest.MapFile{Data: fmt.Appendf(nil,
		"package %s\n\nimport c \"opmodel.dev/core@v1\"\n\nc.#Catalog\nmetadata: {modulePath: %q, version: %q, description: \"test\"}\n%s",
		pkg, path, version, body)}
}

// providerBody is a catalog whose one transformer requires a
// provider-fulfilled trait.
func providerBody(version string) string {
	transformer := "testing.opmodel.dev/cli-gate/provider/transformers/schedule@" + version
	//nolint:misspell // fulfilment is the field name core defines
	return fmt.Sprintf(`#transformers: %q: {
	kind: "ComponentTransformer"
	metadata: {name: "schedule", description: "schedule", fqn: %q}
	requiredTraits: %q: {
		kind: "Trait"
		metadata: {name: "backup", modulePath: "testing.opmodel.dev/cli-gate/base/traits", apiVersion: "v1", catalogVersion: "1.0.0", fqn: %q}
		fulfilment: "provider"
		optional:   bool | *false
		spec: backup: _
		appliesTo: []
	}
	#transform: output: {}
}
`, transformer, transformer, srcTrait, srcTrait)
}

// catalogRegistry serves the base catalog at 0.1.0 and 0.2.0 and the provider
// catalog at 0.1.0, built on base 0.1.0, and 0.2.0, built on base 0.2.0. Core
// comes from the public registry into a cold cache.
func catalogRegistry(t *testing.T) string {
	t.Helper()
	cuemodtest.ColdCache(t)
	t.Setenv("DOCKER_CONFIG", t.TempDir())
	files := fstest.MapFS{}
	for _, v := range []string{"0.1.0", "0.2.0"} {
		addCatalogModule(files, srcBaseCatalog, v, "", "")
		addCatalogModule(files, srcProviderCatalog, v,
			fmt.Sprintf("deps: %q: v: \"v%s\"\n", srcBaseCatalog, v), providerBody(v))
	}
	reg, err := modregistrytest.New(files, "")
	require.NoError(t, err)
	t.Cleanup(reg.Close)
	registry := "testing.opmodel.dev=" + reg.Host() + "+insecure," + schema.PublicRegistry
	t.Setenv("CUE_REGISTRY", registry)
	return registry
}

func sourcesFor(t *testing.T, registry string) ProviderSources {
	t.Helper()
	return NewProviderSources(&config.GlobalConfig{Registry: registry, ConfigPath: filepath.Join(t.TempDir(), "config.cue")})
}

func srcClaim(version string) *unstructured.Unstructured {
	claim := claimObject(claimName, srcProviderCatalog, srcTrait)
	claim.Object["spec"].(map[string]any)["version"] = version
	return claim
}

// The gate against the real sources: the catalog fetched from a registry and
// the platform generated and built as for a render from the cluster.
func TestProviderSources_JudgeAgainstAPublishedCatalog(t *testing.T) {
	registry := catalogRegistry(t)
	platformCR := func() *unstructured.Unstructured {
		row := map[string]any{"catalog": srcBaseCatalog, "version": "0.1.0", "enabled": true, "source": platform.EntrySourceSubscription}
		return recordedPlatform(row)
	}

	t.Run("accepted", func(t *testing.T) {
		withReleasedCLIVersion(t)
		logBuf := captureLog(t)
		cluster := providerCluster(platformCR())

		err := Execute(context.Background(), cluster.claimRequest(sourcesFor(t, registry), Options{}, srcClaim("0.1.0")))

		require.NoError(t, err)
		assert.NotContains(t, logBuf.String(), "the controller")
		assert.Contains(t, cluster.writes(), "patch transformerregistrations "+claimName)
	})

	t.Run("build incompatible", func(t *testing.T) {
		withReleasedCLIVersion(t)
		captureLog(t)
		stored := activeClaim(claimName, srcProviderCatalog, srcTrait)
		stored.Object["spec"].(map[string]any)["version"] = "0.1.0"
		cluster := providerCluster(platformCR(), stored, demandingInstance("team-a", "db", srcTrait))

		err := Execute(context.Background(), cluster.claimRequest(sourcesFor(t, registry), Options{}, srcClaim("0.2.0")))

		requireExitCode(t, err, opmexit.ExitValidationError)
		assert.Contains(t, err.Error(), "(BuildIncompatible)")
		assert.Contains(t, err.Error(), "team-a/db")
		assert.Empty(t, cluster.writes())
	})

	t.Run("build incompatible with no dependent", func(t *testing.T) {
		withReleasedCLIVersion(t)
		logBuf := captureLog(t)
		cluster := providerCluster(platformCR())

		err := Execute(context.Background(), cluster.claimRequest(sourcesFor(t, registry), Options{}, srcClaim("0.2.0")))

		require.NoError(t, err)
		assert.Contains(t, logBuf.String(), "fix. No instance loses a provider")
	})
}

// A registry that refuses the login gives no verdict, and the message names
// its host.
func TestProviderSources_RefusedLogin(t *testing.T) {
	cuemodtest.ColdCache(t)
	t.Setenv("DOCKER_CONFIG", t.TempDir())
	reg, err := modregistrytest.NewServer(ocimem.New(),
		&modregistrytest.AuthConfig{Username: "opm", Password: "sesame"})
	require.NoError(t, err)
	t.Cleanup(reg.Close)
	host := reg.Host() + "+insecure"
	withReleasedCLIVersion(t)
	captureLog(t)
	cluster := providerCluster(defaultPlatform(), activeClaim(claimName, srcProviderCatalog, srcTrait),
		demandingInstance("team-a", "db", srcTrait))

	err = Execute(context.Background(), cluster.claimRequest(sourcesFor(t, "testing.opmodel.dev="+host), Options{}, srcClaim("0.1.0")))

	requireExitCode(t, err, opmexit.ExitPermissionDenied)
	assert.Contains(t, err.Error(), "opm registry login "+host)
	assert.Empty(t, cluster.writes())
}
