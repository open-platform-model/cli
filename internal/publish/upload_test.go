package publish

import (
	"context"
	"net/http"
	"net/http/httptest"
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

// link creates the symbolic link name -> target under dir.
func link(t *testing.T, dir, target, name string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.Symlink(target, path))
}

func TestUpload_SymlinksTheModuleNeedsAreRefusedByName(t *testing.T) {
	outside := writeTree(t, map[string]string{
		"shared.cue":     "package demo\n",
		"lib/deep/a.cue": "package deep\n",
		"nginx.conf":     "server {}\n",
		"conf/one.conf":  "one\n",
	})
	files := edit(moduleFiles(), "embeds.cue", `@extern(embed)

package demo

#nginx: _ @embed(file="files/nginx.conf", type=text)
#all:   _ @embed(glob="conf/*.conf", type=text)
`)
	files = edit(files, "uses.cue", "package demo\n\nimport \"example.com/modules/demo/lib/deep@v1\"\n\n#deep: deep\n")
	dir := writeTree(t, files)
	link(t, dir, filepath.Join(outside, "shared.cue"), "components.cue")
	link(t, dir, filepath.Join(outside, "lib"), "lib")
	link(t, dir, filepath.Join(outside, "nginx.conf"), "files/nginx.conf")
	link(t, dir, filepath.Join(outside, "conf"), "conf")

	p := runDir(t, KindModule, dir)
	require.Len(t, p.Refusals, 1, refusalHeadlines(p))
	r := p.Refusals[0]
	assert.Contains(t, r.Headline, "symbolic link")
	for _, name := range []string{"components.cue", "lib", "files/nginx.conf", "conf"} {
		assert.Regexp(t, `(?m)^\s+`+name+`\s+→`, r.Details())
	}
}

func TestUpload_HarmlessSymlinkPublishesAndIsListed(t *testing.T) {
	dir := writeTree(t, edit(moduleFiles(), "README.md", "# demo\n"))
	link(t, dir, "README.md", "CLAUDE.md")
	link(t, dir, filepath.Join(t.TempDir(), "absent"), "result")

	p := runDir(t, KindModule, dir)
	require.Empty(t, p.Refusals, refusalHeadlines(p))
	assert.Equal(t, []string{"CLAUDE.md", "result"}, p.LeftOutPaths())
	out := p.Render()
	assert.Regexp(t, `left out\s+2 symbolic links`, out)
	assert.Contains(t, out, "CLAUDE.md → README.md")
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

// CUE behind a link matters only where the module loads it.
func TestUpload_LinkedCueThatNothingLoadsPublishes(t *testing.T) {
	outside := writeTree(t, map[string]string{"x.cue": "package x\n\nA: 1\n"})
	dir := writeTree(t, edit(moduleFiles(), "docs/README.md", "docs\n"))
	link(t, dir, filepath.Join(outside, "x.cue"), "docs/example.cue")
	link(t, dir, outside, "examples")
	link(t, dir, "..", "repo")

	p := runDir(t, KindModule, dir)
	require.Empty(t, p.Refusals, refusalHeadlines(p))
	assert.Equal(t, []string{"docs/example.cue", "examples", "repo"}, p.LeftOutPaths())
}

func TestUpload_LinkIntoAnImportedPackageIsRefused(t *testing.T) {
	outside := writeTree(t, map[string]string{"x.cue": "package extra\n\nName: \"demo\"\n"})
	files := edit(moduleFiles(), "uses.cue", "package demo\n\nimport \"example.com/modules/demo/extra@v1\"\n\n#extra: extra.Name\n")
	for name, make := range map[string]func(dir string){
		"the package directory": func(dir string) { link(t, dir, outside, "extra") },
		"a file of the package": func(dir string) { link(t, dir, filepath.Join(outside, "x.cue"), "extra/x.cue") },
	} {
		t.Run(name, func(t *testing.T) {
			dir := writeTree(t, files)
			make(dir)
			p := runDir(t, KindModule, dir)
			require.Len(t, p.Refusals, 1, refusalHeadlines(p))
			assert.Contains(t, p.Refusals[0].Headline, "symbolic link")
		})
	}
}

// A consumer may import any package of a catalog.
func TestUpload_LinkedCueInACatalogIsRefused(t *testing.T) {
	outside := writeTree(t, map[string]string{"x.cue": "package schemas\n"})
	dir := writeTree(t, catalogFiles())
	link(t, dir, outside, "schemas")

	p := runDir(t, KindCatalog, dir)
	require.Len(t, p.Refusals, 1, refusalHeadlines(p))
	assert.Contains(t, p.Refusals[0].Headline, "symbolic link")
}

func TestUpload_EmbeddedEnvFileIsAllowed(t *testing.T) {
	files := edit(moduleFiles(), "embeds.cue", `@extern(embed)

package demo

#env: _ @embed(file="files/.env.production", type=text)
`)
	files = edit(files, "files/.env.production", "LOG=info\n")
	p := runFixture(t, KindModule, files)
	require.Empty(t, p.Refusals, refusalHeadlines(p))

	p = runFixture(t, KindModule, edit(files, ".env", "TOKEN=1\n"))
	require.Len(t, p.Refusals, 1, refusalHeadlines(p))
	assert.NotContains(t, p.Refusals[0].Details(), "files/.env.production")
}

func TestUpload_OpenVersionDeclaredElsewhereIsARefusal(t *testing.T) {
	files := edit(moduleFiles(), "identity/identity.cue",
		"package identity\n\nModulePath: \"example.com/modules/demo@v1\"\n")
	files = edit(files, "identity/version.cue", "package identity\n\nVersion: string\n")
	files = edit(files, ".env", "TOKEN=1\n")

	p := runFixture(t, KindModule, files, func(o *Options) { o.VersionFlag = "1.2.0" })
	headlines := refusalHeadlines(p)
	assert.Contains(t, headlines, "--version cannot fill the Version")
	assert.Contains(t, headlines, "look like secrets", "the other refusals still show")
	assert.Contains(t, p.Render(), "REFUSED")
	for _, r := range p.Refusals {
		assert.NotContains(t, r.Details(), "opm-publish-")
	}
}

// The staging copy is gone before the first call that can hang on the registry,
// so an interrupted publish leaves nothing behind.
func TestUpload_StagingIsRemovedBeforeTheRegistryLookup(t *testing.T) {
	tmp := t.TempDir()
	var lookups int
	var left []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/tags/list") {
			lookups++
			found, _ := filepath.Glob(filepath.Join(tmp, "opm-publish-*"))
			left = append(left, found...)
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(server.Close)
	dir := writeTree(t, moduleFiles())
	opts := baseOptions(t, dir)
	opts.Kind = KindModule
	opts.Registry = strings.TrimPrefix(server.URL, "http://") + "+insecure"
	t.Setenv("TMPDIR", tmp)

	_, err := Run(context.Background(), opts)
	require.NoError(t, err)
	require.Positive(t, lookups)
	assert.Empty(t, left)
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
