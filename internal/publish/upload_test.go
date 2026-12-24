package publish

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/open-platform-model/cli/internal/cueedit"
)

func TestUpload_PlanListsEveryFileWithTheTotalSize(t *testing.T) {
	files := edit(moduleFiles(), "files/nginx.conf", "server {}\n")
	files = edit(files, "cue.mod/local-module.cue", "")
	for _, kind := range []Kind{KindModule, KindCatalog} {
		t.Run(string(kind), func(t *testing.T) {
			tree := files
			if kind == KindCatalog {
				tree = edit(catalogFiles(), "files/nginx.conf", "server {}\n")
			}
			p := runFixture(t, kind, tree)
			out := p.Render()
			assert.Contains(t, out, "cue.mod/module.cue")
			assert.Contains(t, out, "files/nginx.conf")
			assert.Contains(t, out, "identity/identity.cue")
			assert.Regexp(t, `files\s+\d+ to upload, \d+(\.\d+)? (B|KiB|MiB) in all`, out)
			assert.NotContains(t, out, "local-module.cue  ", "a file that stays behind is not listed")
		})
	}
}

func TestUpload_SecretLookingFilesAreRefused(t *testing.T) {
	files := edit(moduleFiles(), ".env", "TOKEN=1\n")
	files = edit(files, "deploy/.env.production", "TOKEN=2\n")
	files = edit(files, "id_ed25519", "key\n")
	files = edit(files, ".env.example", "TOKEN=\n")

	p := runFixture(t, KindModule, files)
	require.Len(t, p.Refusals, 1, refusalHeadlines(p))
	r := p.Refusals[0]
	assert.Contains(t, r.Headline, "look like secrets")
	assert.Contains(t, r.Details(), ".env")
	assert.Contains(t, r.Details(), "deploy/.env.production")
	assert.Contains(t, r.Details(), "id_ed25519")
	assert.Contains(t, r.Details(), "out of the module directory")
	assert.NotRegexp(t, `\.env\.example\s+`, r.Details())

	clean := runFixture(t, KindModule, edit(moduleFiles(), ".env.example", "TOKEN=\n"))
	assert.Empty(t, clean.Refusals, refusalHeadlines(clean))
}

func TestUpload_SymlinksAreRefusedByName(t *testing.T) {
	dir := writeTree(t, moduleFiles())
	outside := filepath.Join(t.TempDir(), "shared.cue")
	require.NoError(t, os.WriteFile(outside, []byte("package demo\n"), 0o644))
	require.NoError(t, os.Symlink(outside, filepath.Join(dir, "components.cue")))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "files"), 0o755))
	require.NoError(t, os.Symlink(outside, filepath.Join(dir, "files", "nginx.conf")))

	p := runDir(t, KindModule, dir)
	require.Len(t, p.Refusals, 1, refusalHeadlines(p))
	r := p.Refusals[0]
	assert.Contains(t, r.Headline, "symbolic link")
	assert.Contains(t, r.Details(), "components.cue")
	assert.Contains(t, r.Details(), "files/nginx.conf")
}

func TestUpload_SymlinkedModuleDirectoryIsNotItselfRefused(t *testing.T) {
	dir := writeTree(t, moduleFiles())
	link := filepath.Join(t.TempDir(), "demo")
	require.NoError(t, os.Symlink(dir, link))

	p := runDir(t, KindModule, link)
	assert.Empty(t, p.Refusals, refusalHeadlines(p))
}

// A directory with its own cue.mod is a nested module and is not uploaded, so
// a module that imports from it loads in the working tree and nowhere else.
func TestUpload_ModuleIsJudgedFromTheUploadedFiles(t *testing.T) {
	files := edit(moduleFiles(), "extra/cue.mod/pkg/keep", "")
	files = edit(files, "extra/extra.cue", "package extra\n\nName: \"demo\"\n")
	files = edit(files, "uses.cue", "package demo\n\nimport \"example.com/modules/demo/extra@v1\"\n\n#extra: extra.Name\n")

	p := runFixture(t, KindModule, files)
	require.Len(t, p.Refusals, 1, refusalHeadlines(p))
	assert.Contains(t, p.Refusals[0].Headline, "the kernel would refuse to load this module")
}

func TestUpload_FilledModuleAndCatalogAreJudgedFromTheUploadedFiles(t *testing.T) {
	for _, kind := range []Kind{KindModule, KindCatalog} {
		t.Run(string(kind), func(t *testing.T) {
			tree, pkg := moduleFiles(), "demo"
			path := "example.com/modules/demo@v1"
			if kind == KindCatalog {
				tree, pkg, path = catalogFiles(), "democat", "example.com/catalogs/demo@v1"
			}
			tree = edit(tree, "identity/identity.cue",
				strings.Replace(tree["identity/identity.cue"], `Version:      "1.2.0"`, `Version:      string`, 1))
			tree["identity/identity.cue"] = strings.Replace(tree["identity/identity.cue"], `Version:    "1.2.0"`, `Version:    string`, 1)
			tree = edit(tree, "extra/cue.mod/pkg/keep", "")
			tree = edit(tree, "extra/extra.cue", "package extra\n\nName: \"demo\"\n")
			tree = edit(tree, "uses.cue", "package "+pkg+"\n\nimport \""+strings.TrimSuffix(path, "@v1")+"/extra@v1\"\n\n#extra: extra.Name\n")

			p := runFixture(t, kind, tree, func(o *Options) { o.VersionFlag = "1.2.0" })
			require.Len(t, p.Refusals, 1, refusalHeadlines(p))
			assert.Contains(t, p.Refusals[0].Headline, "do not load on their own")
		})
	}
}

func TestKindGate(t *testing.T) {
	asCatalog := func(files map[string]string) map[string]string {
		return edit(files, "module.cue", `package demo

kind: "Catalog"
metadata: {
	name:       "demo"
	modulePath: "example.com/modules/demo@v1"
	version:    "1.2.0"
}
`)
	}
	t.Run("a module is not published as a catalog", func(t *testing.T) {
		p := runFixture(t, KindCatalog, moduleFiles())
		assert.Contains(t, refusalHeadlines(p), `expected kind "Catalog", got "Module"`)
	})
	t.Run("a catalog is not published as a module", func(t *testing.T) {
		p := runFixture(t, KindModule, asCatalog(moduleFiles()))
		require.Len(t, p.Refusals, 1, refusalHeadlines(p))
		assert.Contains(t, p.Refusals[0].Details(), "opm catalog publish")
	})
	t.Run("an open version does not waive the kind", func(t *testing.T) {
		files := edit(asCatalog(moduleFiles()), "identity/identity.cue", `package identity

ModulePath: "example.com/modules/demo@v1"
Version:    string
`)
		p := runFixture(t, KindModule, files, func(o *Options) { o.VersionFlag = "1.2.0" })
		assert.Contains(t, refusalHeadlines(p), `expected kind "Module", got "Catalog"`)
	})
}

func TestRegistryCheck_ModuleIsAFinding(t *testing.T) {
	registry := emptyTestRegistry(t)
	rawPush(t, registry, moduleFiles(), "example.com/modules/demo@v1", "v1.2.0")

	report, err := RegistryCheck(context.Background(), CheckOptions{
		Coordinate: "example.com/modules/demo@v1.2.0",
		Context:    baseOptions(t, t.TempDir()).Context,
		Registry:   registry,
	})
	require.NoError(t, err)
	require.Len(t, report.Findings, 1)
	assert.Contains(t, report.Findings[0].Headline, `expected kind "Catalog", got "Module"`)
}

func TestVersionForm(t *testing.T) {
	for _, bad := range []string{"0.2.0+b1", "0.02.0", "0.2.0-01"} {
		require.Error(t, cueedit.CheckVersion(bad), bad)
	}
	for _, good := range []string{"0.2.0", "1.0.0-rc.1", "0.2.0-0.dev.1.gabc"} {
		require.NoError(t, cueedit.CheckVersion(good), good)
	}

	declared := func(v string) map[string]string {
		files := edit(moduleFiles(), "identity/identity.cue",
			"package identity\n\nModulePath: \"example.com/modules/demo@v1\"\nVersion:    \""+v+"\"\n")
		return edit(files, "module.cue", `package demo

kind: "Module"
metadata: {
	name:       "demo"
	modulePath: "example.com/modules/demo@v1"
	version:    "`+v+`"
}
`)
	}
	t.Run("publish and dry run refuse a declared version that cannot be a tag", func(t *testing.T) {
		p := runFixture(t, KindModule, declared("1.2.0+b1"))
		assert.Contains(t, refusalHeadlines(p), "cannot be published")
	})
	t.Run("vet refuses it too", func(t *testing.T) {
		p, _ := runVetChecks(t, declared("1.2.0+b1"))
		assert.Contains(t, refusalHeadlines(p), "cannot be published")
	})
	t.Run("the flag is held to the same rule and nothing is written", func(t *testing.T) {
		files := edit(moduleFiles(), "identity/identity.cue",
			"package identity\n\nModulePath: \"example.com/modules/demo@v1\"\nVersion:    string\n")
		p := runFixture(t, KindModule, files, func(o *Options) { o.VersionFlag = "1.5.0+meta" })
		assert.Contains(t, refusalHeadlines(p), "cannot be published")
		assert.Empty(t, p.FillVersion)
	})
}

func TestPush_FailureLeavesTheIdentityFileUnchanged(t *testing.T) {
	const open = "package identity\n\nModulePath: \"example.com/modules/demo@v1\"\nVersion:    string\n"
	files := edit(moduleFiles(), "identity/identity.cue", open)
	dir := writeTree(t, files)
	var opts Options
	p := runDir(t, KindModule, dir, func(o *Options) {
		o.VersionFlag = "1.2.0"
		opts = *o
	})
	require.True(t, p.Go(), refusalHeadlines(p))

	// The plan's client is dropped and the registry is unreachable.
	p.registryClient = nil
	opts.Registry = "127.0.0.1:1+insecure"
	require.Error(t, Push(context.Background(), opts, p))

	got, err := os.ReadFile(filepath.Join(dir, "identity", "identity.cue"))
	require.NoError(t, err)
	assert.Equal(t, open, string(got))
}
