package publish

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// coldCUECache points CUE_CACHE_DIR at a fresh directory for this test. The
// cache extracts module files read-only, so t.TempDir's own cleanup would
// fail on them — the cleanup here chmods before removing.
func coldCUECache(t *testing.T) {
	t.Helper()
	dir, err := os.MkdirTemp("", "opm-cue-cache-*")
	require.NoError(t, err)
	t.Setenv("CUE_CACHE_DIR", dir)
	t.Cleanup(func() {
		_ = filepath.WalkDir(dir, func(p string, _ fs.DirEntry, err error) error {
			if err == nil {
				_ = os.Chmod(p, 0o700)
			}
			return nil
		})
		_ = os.RemoveAll(dir)
	})
}

// The multi-build tests below publish real builds into the in-process
// registry and then gate the next one. Every test that fetches published
// history pins CUE_CACHE_DIR to a fresh temp dir: the on-disk module cache is
// keyed by path@version alone, and every test publishes the same fixture path
// with different bytes — a warm shared cache would serve one test's build to
// another (and, measured, makes dead-registry setups pass by never dialing).

// memberCatalogFilesAt is memberCatalogFiles restamped at another catalog
// version — identity Version, every member's catalogVersion, and the
// transformer's build-keyed fqn move together, as a release does.
func memberCatalogFilesAt(version string) map[string]string {
	files := memberCatalogFiles()
	out := make(map[string]string, len(files))
	for k, v := range files {
		out[k] = strings.ReplaceAll(v, "1.2.0", version)
	}
	return out
}

// pushCatalog publishes a catalog fixture build for real.
func pushCatalog(t *testing.T, registry string, files map[string]string) {
	t.Helper()
	dir := writeTree(t, files)
	var opts Options
	p := runDir(t, KindCatalog, dir, func(o *Options) {
		o.Registry = registry
		opts = *o
	})
	require.True(t, p.Go(), refusalHeadlines(p))
	require.NoError(t, Push(context.Background(), opts, p))
}

// runCatalog computes the plan for a catalog fixture against the registry.
func runCatalog(t *testing.T, registry string, files map[string]string) *Plan {
	t.Helper()
	dir := writeTree(t, files)
	return runDir(t, KindCatalog, dir, func(o *Options) { o.Registry = registry })
}

// refusalDetails joins every refusal's rendered detail block.
func refusalDetails(p *Plan) string {
	var b strings.Builder
	for _, r := range p.Refusals {
		b.WriteString(r.Details())
		b.WriteString("\n")
	}
	return b.String()
}

func TestGateCompat_CleanHistoryPasses(t *testing.T) {
	coldCUECache(t)
	registry := emptyTestRegistry(t)
	pushCatalog(t, registry, memberCatalogFilesAt("1.0.0"))

	p := runCatalog(t, registry, memberCatalogFilesAt("1.2.0"))
	require.True(t, p.Go(), refusalHeadlines(p))
	require.True(t, p.CompatChecked)

	// The four beta/GA contract members compared; the alpha trait was
	// exempted before any registry work; the transformer never entered.
	assert.Equal(t, 4, p.CatalogGates.CompatCompared)
	assert.Equal(t, 1, p.CatalogGates.CompatAlpha)
	assert.Equal(t, 0, p.CatalogGates.CompatNew)
	assert.Equal(t, 0, p.CatalogGates.CompatRefused)
	assert.Contains(t, p.Render(), "4 compared, 0 refused, 1 alpha-exempt, 0 prerelease-exempt, 0 new")
	assert.Contains(t, p.Render(), "GO —")
}

func TestGateCompat_AdditiveChangeComparesClean(t *testing.T) {
	// A genuinely changed member (so the identical-modulo-provenance fast
	// path cannot fire) whose change is additive: the walk itself must pass
	// it.
	coldCUECache(t)
	registry := emptyTestRegistry(t)
	pushCatalog(t, registry, memberCatalogFilesAt("1.0.0"))

	next := memberCatalogFilesAt("1.2.0")
	next["resources/v1beta1/thing.cue"] = strings.Replace(
		next["resources/v1beta1/thing.cue"], "note?: string", "note?: string\n\t\tadded?: int", 1)
	p := runCatalog(t, registry, next)
	require.True(t, p.Go(), refusalHeadlines(p)+refusalDetails(p))
	assert.Equal(t, 4, p.CatalogGates.CompatCompared)
}

func TestGateCompat_FieldRemovedRefused(t *testing.T) {
	coldCUECache(t)
	registry := emptyTestRegistry(t)
	pushCatalog(t, registry, memberCatalogFilesAt("1.0.0"))

	next := memberCatalogFilesAt("1.2.0")
	next["resources/v1beta1/thing.cue"] = strings.Replace(
		next["resources/v1beta1/thing.cue"], "size: int\n", "", 1)
	p := runCatalog(t, registry, next)
	require.False(t, p.Go())
	require.Equal(t, 1, p.CatalogGates.CompatRefused)

	r := p.Refusals[len(p.Refusals)-1]
	assert.Contains(t, r.Headline, "example.com/catalogs/demo would break a contract it already published")
	details := r.Details()
	assert.Contains(t, details, "#ThingResource")
	assert.Contains(t, details, "v1beta1")
	assert.Contains(t, details, "compared against example.com/catalogs/demo@1.0.0")
	assert.Contains(t, details, "spec.size")
	assert.Contains(t, details, "field removed")
	assert.Contains(t, details, "may gain fields and options, never lose them")
	assert.Contains(t, r.Action, "new apiVersion (v1beta2)")
}

func TestGateCompat_RemoveThenReaddRefused(t *testing.T) {
	// The laundering hole the literal rule of enhancement 0011 closes: remove the member in one
	// build, re-add it reshaped in the next. The immediate predecessor does
	// not carry it — the scan probes past the absent package (the negative
	// signal) and finds the older build.
	coldCUECache(t)
	registry := emptyTestRegistry(t)
	pushCatalog(t, registry, memberCatalogFilesAt("1.0.0"))

	removed := memberCatalogFilesAt("1.1.0")
	delete(removed, "resources/v1beta1/thing.cue")
	pushCatalog(t, registry, removed)

	readded := memberCatalogFilesAt("1.2.0")
	readded["resources/v1beta1/thing.cue"] = strings.Replace(
		readded["resources/v1beta1/thing.cue"], "size: int\n", "", 1)
	p := runCatalog(t, registry, readded)
	require.False(t, p.Go(), "an incompatible re-introduction must be refused against the older build")
	assert.Contains(t, refusalDetails(p), "compared against example.com/catalogs/demo@1.0.0")
	assert.Contains(t, refusalDetails(p), "spec.size")
}

func TestGateCompat_PrereleasePredecessorCompared(t *testing.T) {
	// The divergence from a stable-preferring selector (the struck
	// highestStable note): the newest build carrying the member is a
	// prerelease, and the comparison runs against IT — a break only
	// prerelease pinners (blessed by enhancement 0010) can see is still a break.
	coldCUECache(t)
	registry := emptyTestRegistry(t)
	pushCatalog(t, registry, memberCatalogFilesAt("1.0.0"))

	pre := memberCatalogFilesAt("1.1.0-alpha.1")
	pre["resources/v1beta1/thing.cue"] = strings.Replace(
		pre["resources/v1beta1/thing.cue"], "note?: string", "note?: string\n\t\textra?: string", 1)
	pushCatalog(t, registry, pre)

	// The current build drops extra? — clean against 1.0.0, a removal
	// against 1.1.0-alpha.1.
	p := runCatalog(t, registry, memberCatalogFilesAt("1.2.0"))
	require.False(t, p.Go(), "the prerelease predecessor must be the comparison target")
	details := refusalDetails(p)
	assert.Contains(t, details, "compared against example.com/catalogs/demo@1.1.0-alpha.1")
	assert.Contains(t, details, "spec.extra")
}

func TestGateCompat_NewPackagePasses(t *testing.T) {
	// The apiVersion-bump escape: a member at a key no published build has
	// carried passes trivially, package and all.
	coldCUECache(t)
	registry := emptyTestRegistry(t)
	pushCatalog(t, registry, memberCatalogFilesAt("1.0.0"))

	next := memberCatalogFilesAt("1.2.0")
	next["resources/v2/another.cue"] = `package v2

#AnotherResource: {
	kind: "Resource"
	metadata: {
		modulePath:     "example.com/catalogs/demo/resources/v2"
		name:           "another"
		apiVersion:     "v2"
		catalogVersion: "1.2.0"
		fqn:            "example.com/catalogs/demo/resources/another@v2"
	}
	spec: {
		whole: string
	}
}
`
	p := runCatalog(t, registry, next)
	require.True(t, p.Go(), refusalHeadlines(p))
	assert.Equal(t, 1, p.CatalogGates.CompatNew)
	assert.Equal(t, 4, p.CatalogGates.CompatCompared)
}

func TestGateCompat_ConnectivityAbortRendersNoVerdict(t *testing.T) {
	// A transport failure mid-walk aborts with no partial verdict: the plan
	// stays refusal-free and renders INCOMPLETE, never GO. Cold cache — a
	// warm one would satisfy the fetch without dialing (measured).
	coldCUECache(t)
	dir := writeTree(t, memberCatalogFilesAt("1.2.0"))
	opts := baseOptions(t, dir)
	opts.Registry = "127.0.0.1:1+insecure"

	members, refusals := enumerateMembers(opts, dir)
	require.Empty(t, refusals)
	p := &Plan{
		Kind:              KindCatalog,
		Dir:               dir,
		RegistryRepo:      "example.com/catalogs/demo",
		Major:             "v1",
		Tag:               "v1.2.0",
		RegistryChecked:   true,
		members:           members,
		publishedVersions: []string{"v1.0.0"},
	}

	err := gateCompat(p, opts)
	require.Error(t, err)
	var connErr *ConnectivityError
	require.ErrorAs(t, err, &connErr)

	assert.False(t, p.CompatChecked)
	assert.True(t, p.Go(), "a transport failure is never a refusal")
	assert.Contains(t, p.Render(), "INCOMPLETE")
	assert.NotContains(t, p.Render(), "GO —")
	assert.Contains(t, p.Render(), "compat gate")
	assert.Contains(t, p.Render(), "not completed")
}

func TestGateCompat_FirstPublishAllNew(t *testing.T) {
	// No history at all: every eligible member is new, nothing is fetched,
	// and the walk still completes.
	p := runFixture(t, KindCatalog, memberCatalogFiles())
	require.True(t, p.Go(), refusalHeadlines(p))
	assert.True(t, p.CompatChecked)
	assert.Equal(t, 4, p.CatalogGates.CompatNew)
	assert.Equal(t, 0, p.CatalogGates.CompatCompared)
}

func TestPredecessorVersions_WindowAndOrder(t *testing.T) {
	got := predecessorVersions(
		[]string{"v1.0.0", "v2.0.0", "v1.1.0-alpha.1", "v1.2.0", "v1.1.0", "bogus", "v1.3.0"},
		"v1.2.0", "v1")
	// Strictly below the effective tag, same major, prereleases included,
	// newest first.
	assert.Equal(t, []string{"v1.1.0", "v1.1.0-alpha.1", "v1.0.0"}, got)
}

func TestNextAPIVersion(t *testing.T) {
	assert.Equal(t, "v1beta2", nextAPIVersion("v1beta1"))
	assert.Equal(t, "v1alpha3", nextAPIVersion("v1alpha2"))
	assert.Equal(t, "v2", nextAPIVersion("v1"))
	assert.Equal(t, "<next-apiVersion>", nextAPIVersion("weird"))
}

func TestIsDevTag(t *testing.T) {
	cases := map[string]bool{
		"v2.0.0-0.dev.1787747172.gcf5f131": true,
		"v1.1.0-dev.1":                     true,
		"v1.0.0-alpha.1.dev.3":             true,
		"v2.0.0-alpha.5":                   false,
		"v2.0.0-beta.2":                    false,
		"v2.0.0-rc.1":                      false,
		"v2.0.0":                           false,
		"v2.0.0-devel.1":                   false,
		"":                                 false,
	}
	for tag, want := range cases {
		assert.Equal(t, want, IsDevTag(tag), tag)
	}
}

func TestPredecessorVersions_DevTagsExcluded(t *testing.T) {
	// The measured ordering: -0.dev.* sorts below -alpha.N, so before the dev-build exemption (enhancement 0011) a
	// dev tag's window held only older dev tags and a release tag's window
	// reached dev tags only behind every release. Now dev tags are out of
	// every window; alpha/beta/rc release prereleases stay, newest first.
	published := []string{
		"v2.0.0-alpha.4", "v2.0.0-0.dev.1787747172.gcf5f131",
		"v2.0.0-0.dev.1787800000.gabc1234", "v2.0.0-alpha.3", "v2.0.0-beta.1",
	}
	assert.Equal(t, []string{"v2.0.0-beta.1", "v2.0.0-alpha.4", "v2.0.0-alpha.3"},
		predecessorVersions(published, "v2.0.0", "v2"))
	assert.Equal(t, []string{"v2.0.0-alpha.4", "v2.0.0-alpha.3"},
		predecessorVersions(published, "v2.0.0-alpha.5", "v2"))
	// A dev tag's own window: only the release tags below it, no dev tags.
	assert.Equal(t, []string{"v2.0.0-alpha.4", "v2.0.0-alpha.3"},
		predecessorVersions(published, "v2.0.0-alpha.5-0.dev.1787900000.gdead000", "v2"))
	assert.Empty(t, predecessorVersions(published, "v2.0.0-0.dev.1787900000.gdead000", "v2"))
}

func TestGateCompat_DevBuildNotJudged(t *testing.T) {
	// Enhancement 0011, dev-build exemption: a dev-tagged tree that breaks a beta contract is not
	// refused on compatibility, and the plan says so rather than reading as
	// a clean compare.
	coldCUECache(t)
	registry := emptyTestRegistry(t)
	pushCatalog(t, registry, memberCatalogFilesAt("1.0.0"))

	dev := memberCatalogFilesAt("1.1.0-0.dev.7.gabc1234")
	dev["resources/v1beta1/thing.cue"] = strings.Replace(
		dev["resources/v1beta1/thing.cue"], "size: int\n", "", 1)
	p := runCatalog(t, registry, dev)
	require.True(t, p.Go(), refusalHeadlines(p))
	require.True(t, p.CompatChecked)
	assert.True(t, p.CatalogGates.CompatDevExempt)
	assert.Equal(t, 0, p.CatalogGates.CompatCompared)
	assert.Contains(t, p.Render(), "compat gate     dev-exempt")
}

func TestGateCompat_DevBuildNeverBaseline(t *testing.T) {
	// A dev tag newer than the latest release carries an extra field and a
	// member no release has; the next release drops the field and ships the
	// member — clean against 1.0.0, and the dev build is never consulted.
	coldCUECache(t)
	registry := emptyTestRegistry(t)
	pushCatalog(t, registry, memberCatalogFilesAt("1.0.0"))

	dev := memberCatalogFilesAt("1.1.0-0.dev.7.gabc1234")
	dev["resources/v1beta1/thing.cue"] = strings.Replace(
		dev["resources/v1beta1/thing.cue"], "note?: string", "note?: string\n\t\textra?: string", 1)
	dev["resources/v1beta1/other.cue"] = strings.NewReplacer("Thing", "Other", "thing", "other").Replace(dev["resources/v1beta1/thing.cue"])
	pushCatalog(t, registry, dev)

	next := memberCatalogFilesAt("1.1.0")
	next["resources/v1beta1/other.cue"] = strings.NewReplacer("Thing", "Other", "thing", "other").Replace(next["resources/v1beta1/thing.cue"])
	p := runCatalog(t, registry, next)
	require.True(t, p.Go(), refusalHeadlines(p))
	require.True(t, p.CompatChecked)
	assert.False(t, p.CatalogGates.CompatDevExempt)
	assert.NotContains(t, refusalDetails(p), "0.dev")
	// thing (and the other beta/GA members) compared against 1.0.0; other is
	// new at its key because only the dev build carried it.
	assert.Equal(t, 4, p.CatalogGates.CompatCompared)
	assert.Equal(t, 1, p.CatalogGates.CompatNew)
}

func TestIsReleasePrerelease(t *testing.T) {
	cases := map[string]bool{
		"v1.0.0-alpha.1":                   true,
		"v1.0.0-beta.2":                    true,
		"v1.0.0-rc.1":                      true,
		"v2.0.0-0.dev.1787747172.gcf5f131": false,
		"v1.0.0-dev.3":                     false,
		"v1.0.0":                           false,
		"":                                 false,
	}
	for tag, want := range cases {
		assert.Equal(t, want, isReleasePrerelease(tag), tag)
	}
}

func TestGateCompat_PrereleaseLineExempt(t *testing.T) {
	// Enhancement 0011, prerelease-line exemption: on a release-prerelease module line a narrowed beta field
	// is not compared; the exemption is counted and printed, and no registry
	// history is loaded.
	coldCUECache(t)
	registry := emptyTestRegistry(t)
	pushCatalog(t, registry, memberCatalogFilesAt("1.0.0-alpha.1"))

	next := memberCatalogFilesAt("1.0.0-alpha.2")
	next["resources/v1beta1/thing.cue"] = strings.Replace(
		next["resources/v1beta1/thing.cue"], "size: int\n", "", 1)
	p := runCatalog(t, registry, next)
	require.True(t, p.Go(), refusalHeadlines(p))
	require.True(t, p.CompatChecked)
	assert.Equal(t, 0, p.CatalogGates.CompatCompared)
	assert.Equal(t, 4, p.CatalogGates.CompatPrerelease)
	assert.Equal(t, 1, p.CatalogGates.CompatAlpha)
	assert.Contains(t, p.Render(), "0 compared, 0 refused, 1 alpha-exempt, 4 prerelease-exempt, 0 new")
}

func TestGateCompat_FirstStableArmsGate(t *testing.T) {
	// The same break at the first stable tag is refused against the newest
	// prerelease that carried the member.
	coldCUECache(t)
	registry := emptyTestRegistry(t)
	pushCatalog(t, registry, memberCatalogFilesAt("1.0.0-alpha.1"))
	pushCatalog(t, registry, memberCatalogFilesAt("1.0.0-alpha.2"))

	stable := memberCatalogFilesAt("1.0.0")
	stable["resources/v1beta1/thing.cue"] = strings.Replace(
		stable["resources/v1beta1/thing.cue"], "size: int\n", "", 1)
	p := runCatalog(t, registry, stable)
	require.False(t, p.Go(), "the first stable tag arms the gate")
	assert.Equal(t, 0, p.CatalogGates.CompatPrerelease)
	assert.Equal(t, 1, p.CatalogGates.CompatRefused)
	details := refusalDetails(p)
	assert.Contains(t, details, "compared against example.com/catalogs/demo@1.0.0-alpha.2")
	assert.Contains(t, details, "spec.size")
}

// The equal-value rule at the gate. Two schema modules hold the same name
// type under two module paths; a member typed against either is the same
// contract. A fixture build is pushed as the predecessor, the next build is
// run through the whole pipeline, all inside the in-process registry.

const schemaTypesSrc = `package schema

import "strings"

#NameType: =~"^[a-z]([a-z0-9-]*[a-z0-9])?$" & strings.MinRunes(1) & strings.MaxRunes(63)
`

const (
	schemaV2 = "example.com/schema@v2"
	schemaV1 = "example.com/schema@v1"
	thingCUE = "resources/v1beta1/thing.cue"
)

// schemaModuleFiles is a schema module that holds the name type under path.
func schemaModuleFiles(path string) map[string]string {
	return map[string]string{
		"cue.mod/module.cue": "module: \"" + path + "\"\nlanguage: version: \"v0.17.0\"\n",
		"types.cue":          schemaTypesSrc,
	}
}

// schemaTypedCatalogFiles is the member catalog at version whose thing
// resource types two leaves (#nameConstraint and spec.name) by the name type
// of the schema module at schemaPath, and holds an option list (spec.type)
// and a defaulted field (spec.optional).
func schemaTypedCatalogFiles(version, schemaPath, schemaVersion string) map[string]string {
	files := memberCatalogFilesAt(version)
	files["cue.mod/module.cue"] += "deps: \"" + schemaPath + "\": v: \"" + schemaVersion + "\"\n"
	files[thingCUE] = `package v1beta1

import c "` + schemaPath + `"

#ThingResource: {
	kind: "Resource"
	metadata: {
		modulePath:     "example.com/catalogs/demo/resources/v1beta1"
		name:           "thing"
		apiVersion:     "v1beta1"
		catalogVersion: "` + version + `"
		fqn:            "example.com/catalogs/demo/resources/thing@v1beta1"
	}
	#nameConstraint: c.#NameType
	spec: {
		size:     int
		note?:    string
		name!:    c.#NameType
		type:     "ClusterIP" | "NodePort" | "LoadBalancer"
		optional: bool | *true
	}
}
`
	return files
}

// schemaGateRegistry pushes both schema modules and the predecessor build
// (1.0.0, typed against schemaV2) into a fresh in-process registry.
func schemaGateRegistry(t *testing.T) string {
	t.Helper()
	coldCUECache(t)
	registry := emptyTestRegistry(t)
	rawPush(t, registry, schemaModuleFiles(schemaV2), schemaV2, "v2.0.0")
	rawPush(t, registry, schemaModuleFiles(schemaV1), schemaV1, "v1.0.0")
	rawPush(t, registry, schemaTypedCatalogFiles("1.0.0", schemaV2, "v2.0.0"), "example.com/catalogs/demo@v1", "v1.0.0")
	return registry
}

// movedSchemaCatalogFiles is the next build (1.2.0) typed against the same
// name type at the other import path.
func movedSchemaCatalogFiles() map[string]string {
	return schemaTypedCatalogFiles("1.2.0", schemaV1, "v1.0.0")
}

func TestGateCompat_SchemaMovedToAnotherImportPathPasses(t *testing.T) {
	registry := schemaGateRegistry(t)

	p := runCatalog(t, registry, movedSchemaCatalogFiles())
	require.True(t, p.Go(), refusalHeadlines(p)+refusalDetails(p))
	assert.Equal(t, 4, p.CatalogGates.CompatCompared)
	assert.Equal(t, 0, p.CatalogGates.CompatRefused)
	assert.Empty(t, p.Refusals)
}

func TestGateCompat_NameTypeUnifiedWithItselfPasses(t *testing.T) {
	registry := schemaGateRegistry(t)

	next := schemaTypedCatalogFiles("1.2.0", schemaV2, "v2.0.0")
	next[thingCUE] = strings.Replace(next[thingCUE], "name!:    c.#NameType", "name!:    c.#NameType & c.#NameType", 1)
	p := runCatalog(t, registry, next)
	require.True(t, p.Go(), refusalHeadlines(p)+refusalDetails(p))
	assert.Equal(t, 4, p.CatalogGates.CompatCompared)
	assert.Equal(t, 0, p.CatalogGates.CompatRefused)
}

// refusedBesideMove runs the next build with the schema moved and one real
// change, and returns the refusal details of the single refused member.
func refusedBesideMove(t *testing.T, old, replacement string) string {
	t.Helper()
	registry := schemaGateRegistry(t)
	next := movedSchemaCatalogFiles()
	require.Contains(t, next[thingCUE], old, "fixture lacks the text to change")
	next[thingCUE] = strings.Replace(next[thingCUE], old, replacement, 1)
	p := runCatalog(t, registry, next)
	require.False(t, p.Go(), "a real narrowing beside the path move is refused")
	assert.Equal(t, 1, p.CatalogGates.CompatRefused)
	return refusalDetails(p)
}

func TestGateCompat_RemovedOptionBesideSchemaMoveRefused(t *testing.T) {
	details := refusedBesideMove(t, `"ClusterIP" | "NodePort" | "LoadBalancer"`, `"ClusterIP" | "NodePort"`)
	assert.Regexp(t, `spec\.type\s+domain narrowed`, details)
	// The leaves typed by the unchanged name type did not change.
	assert.NotContains(t, details, "#nameConstraint")
	assert.NotContains(t, details, "spec.name")
}

func TestGateCompat_TighterPatternBesideSchemaMoveRefused(t *testing.T) {
	details := refusedBesideMove(t, "#nameConstraint: c.#NameType", `#nameConstraint: c.#NameType & =~"^[a-z]{1,10}$"`)
	assert.Regexp(t, `#nameConstraint\s+domain narrowed`, details)
	assert.NotContains(t, details, "spec.name")
	assert.NotContains(t, details, "spec.type")
	assert.NotContains(t, details, "spec.optional")
}

// Guard: a leaf with a default is outside the equal-value rule, so its
// verdict under a path move stays what it was before the rule (refused).
func TestGateCompat_DefaultedLeafTypedByMovedSchemaStillRefused(t *testing.T) {
	coldCUECache(t)
	registry := emptyTestRegistry(t)
	rawPush(t, registry, schemaModuleFiles(schemaV2), schemaV2, "v2.0.0")
	rawPush(t, registry, schemaModuleFiles(schemaV1), schemaV1, "v1.0.0")
	withDefaulted := func(files map[string]string) map[string]string {
		const anchor = "size:     int\n"
		require.Contains(t, files[thingCUE], anchor, "fixture lacks the anchor")
		files[thingCUE] = strings.Replace(files[thingCUE], anchor, anchor+"\t\tlabel:    *\"a\" | c.#NameType\n", 1)
		return files
	}
	rawPush(t, registry, withDefaulted(schemaTypedCatalogFiles("1.0.0", schemaV2, "v2.0.0")), "example.com/catalogs/demo@v1", "v1.0.0")

	p := runCatalog(t, registry, withDefaulted(schemaTypedCatalogFiles("1.2.0", schemaV1, "v1.0.0")))
	require.False(t, p.Go(), "a defaulted leaf typed by the moved schema is still refused")
	assert.Equal(t, 1, p.CatalogGates.CompatRefused)
	details := refusalDetails(p)
	assert.Regexp(t, `spec\.label\s+domain narrowed`, details)
	// The leaves with no default, typed by the same name type, are not named.
	assert.NotContains(t, details, "#nameConstraint")
	assert.NotContains(t, details, "spec.name")
}

func TestGateCompat_DefaultMadeConcreteBesideSchemaMoveRefused(t *testing.T) {
	details := refusedBesideMove(t, "optional: bool | *true", "optional: true")
	assert.Regexp(t, `spec\.optional\s+default removed`, details)
	assert.Regexp(t, `spec\.optional\s+domain narrowed`, details)
	assert.NotContains(t, details, "#nameConstraint")
	assert.NotContains(t, details, "spec.name")
}
