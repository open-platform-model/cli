package render

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	liberrors "github.com/open-platform-model/library/opm/errors"
	"github.com/open-platform-model/library/opm/k8s/object"
	"github.com/open-platform-model/library/opm/kernel"

	"github.com/open-platform-model/cli/internal/output"
	"github.com/open-platform-model/cli/internal/platform"
)

// captureValidationOutput runs printValidationError and returns the log
// stream and the details stream (stderr) it wrote.
func captureValidationOutput(t *testing.T, err error) (logs, details string) {
	t.Helper()
	var logBuf bytes.Buffer
	output.SetupLogging(output.LogConfig{})
	output.SetLogWriter(&logBuf)

	oldStderr := os.Stderr
	r, w, pipeErr := os.Pipe()
	require.NoError(t, pipeErr)
	os.Stderr = w
	defer func() { os.Stderr = oldStderr }()

	printValidationError(err)
	require.NoError(t, w.Close())
	raw, readErr := io.ReadAll(r)
	require.NoError(t, readErr)
	require.NoError(t, r.Close())
	return logBuf.String(), string(raw)
}

func TestPrintValidationError_RenderErrorPrintsItsFindings(t *testing.T) {
	renderErr := &kernel.RenderError{
		Err: errors.Join(
			&liberrors.UnresolvedDemandsError{Demands: []liberrors.UnresolvedDemand{
				{Component: "web", Kind: "trait", FQN: "opmodel.dev/catalogs/opm@v4#Expose", Alternatives: []string{"example.com/catalogs/extra@v1#Expose"}},
			}},
			&liberrors.OverSubscribedContractsError{Contracts: []liberrors.OverSubscribedContract{
				{Key: "opmodel.dev/contracts/ingress@v1", Catalogs: []string{"opmodel.dev/catalogs/a@v1", "opmodel.dev/catalogs/b@v1"}},
			}},
		),
		Diagnostics: kernel.RenderDiagnostics{Unmatched: []liberrors.UnmatchedComponent{{
			Component: "worker",
			Candidates: []liberrors.CandidateVerdict{
				{Transformer: "opmodel.dev/catalogs/opm@v4#DeploymentTransformer", MissingLabels: []string{"workload.opmodel.dev/type=stateless"}},
			},
		}}},
	}

	logs, details := captureValidationOutput(t, fmt.Errorf("wrapped: %w", renderErr))

	assert.Contains(t, logs, "render failed: 2 issues")
	assert.Contains(t, details, `components.web: needs the trait "opmodel.dev/catalogs/opm@v4#Expose", and the platform has it only as example.com/catalogs/extra@v1#Expose`)
	assert.Contains(t, details, `"opmodel.dev/contracts/ingress@v1" has more than one provider on the platform`)
	assert.NotContains(t, details, "candidate", "the candidates are for --verbose")
	assert.NotContains(t, logs+details, "render refused", "the kernel's text is not printed")
}

// The candidate matrix the kernel now carries on the unmatched rows is
// printed in verbose mode only: the labels the predicate found missing, or
// the FQNs the always-unify rung conflicted at (looked up on the Unify rows).
func TestFormatCandidates_UnmatchedCandidatesVerbose(t *testing.T) {
	d := kernel.RenderDiagnostics{
		Unmatched: []liberrors.UnmatchedComponent{{
			Component: "worker",
			Candidates: []liberrors.CandidateVerdict{
				{Transformer: "opmodel.dev/catalogs/opm@v4#DeploymentTransformer", MissingLabels: []string{"workload.opmodel.dev/type=stateless"}},
				{Transformer: "opmodel.dev/catalogs/opm@v4#StatefulSetTransformer"},
				{Transformer: "opmodel.dev/catalogs/opm@v4#JobTransformer", Matched: true},
			},
		}},
		Unify: []liberrors.UnifyRefusal{
			{Component: "worker", Transformer: "opmodel.dev/catalogs/opm@v4#StatefulSetTransformer", Conflicts: []string{"opmodel.dev/catalogs/opm/resources/container@v1"}},
		},
	}

	verbose := formatCandidates(d)
	assert.Contains(t, verbose, `component "worker": candidate "opmodel.dev/catalogs/opm@v4#DeploymentTransformer" did not match: missing labels workload.opmodel.dev/type=stateless`)
	assert.Contains(t, verbose, `component "worker": candidate "opmodel.dev/catalogs/opm@v4#StatefulSetTransformer" did not match: bodies conflict at opmodel.dev/catalogs/opm/resources/container@v1`)
	assert.NotContains(t, verbose, "JobTransformer", "a matched candidate is not a refusal")
}

func TestPrintValidationError_SkewErrorNamesBothVersions(t *testing.T) {
	skew := &liberrors.SkewError{Path: "opmodel.dev/catalogs/opm@v4", ModuleVersion: "v4.1.0", PlatformVersion: "v4.0.1"}

	logs, details := captureValidationOutput(t, errors.Join(skew))

	assert.Contains(t, logs, "render failed: 1 issue")
	assert.Contains(t, details, `the module needs "opmodel.dev/catalogs/opm@v4" v4.1.0 and the platform has v4.0.1`)
}

func TestPrintValidationError_CoreTooOldNamesTheRelease(t *testing.T) {
	tooOld := &liberrors.PlatformCoreTooOldError{Platform: "p", Field: "providedBy", Since: "2.0.0-alpha.12"}

	logs, details := captureValidationOutput(t, fmt.Errorf("render refused before staging: %w", tooOld))

	assert.Contains(t, logs, "render failed")
	assert.Contains(t, details, "use v2.0.0-alpha.12 or later")
}

// A module that lists no core at the kernel's major is named with the core
// path that it lists, and the load failure inside the error is not printed.
func TestPrintValidationError_ModuleCoreMissing(t *testing.T) {
	loadFailure := cuecontext.New().CompileString("a: 1\na: 2\n", cue.Filename("instance.cue")).Err()
	require.Error(t, loadFailure)
	missing := &liberrors.ModuleCoreMissingError{
		Module: "example.com/modules/app@v0",
		Core:   "opmodel.dev/core@v1",
		Listed: []string{"opmodel.dev/core@v2"},
		Err:    loadFailure,
	}

	logs, details := captureValidationOutput(t, fmt.Errorf("instance synthesis: %w", missing))

	assert.Contains(t, logs, "render failed: 1 issue")
	assert.Contains(t, details, "example.com/modules/app@v0 does not depend on opmodel.dev/core@v1 (it lists opmodel.dev/core@v2)")
	assert.NotContains(t, details, "conflicting values")
}

// A not-routable refusal carries no row: the kernel's message under the
// render-failed header is the whole output.
func TestPrintValidationError_NotRoutablePrintsTheKernelMessage(t *testing.T) {
	notRoutable := &liberrors.NotRoutableError{}
	logs, details := captureValidationOutput(t, &kernel.RenderError{Err: notRoutable})

	assert.Contains(t, logs, "render failed: 1 issue")
	assert.Contains(t, details, "the platform cannot route its contracts")
}

func TestFormatCandidates_EmptyIsEmpty(t *testing.T) {
	assert.Empty(t, formatCandidates(kernel.RenderDiagnostics{Pairs: []kernel.RenderPair{{Component: "web", Transformer: "x"}}}),
		"matched pairs are not refusals and are not repeated")
}

// The kernel's values-validation error tree (a -f file violating #config)
// prints through the grouped branch: one summary line and every position
// attributed to the source's origin.
func TestPrintValidationError_UsesGroupedFormatting(t *testing.T) {
	k := kernel.New()
	schema := cuecontext.New().CompileString(`close({
		media?: [Name=string]: {
			mountPath: string
			type:      "pvc" | *"emptyDir"
			size:      string
		}
	})`, cue.Filename("module.cue"))
	require.NoError(t, schema.Err())
	src, err := k.LoadSourceFromBytes("values.cue", []byte(`{
		test: "test"
		media: {
			test: "test"
		}
	}`))
	require.NoError(t, err)

	cfgErr := k.ValidateConfigDetailed(schema, []kernel.Source{src})
	require.Error(t, cfgErr)

	logs, details := captureValidationOutput(t, cfgErr)

	assert.Contains(t, logs, "render failed: 2 issues")
	assert.Contains(t, details, `the module has no field "test"`)
	assert.Contains(t, details, "values.test")
	assert.Contains(t, details, "> values.cue:2:3")
	assert.Contains(t, details, "> values.cue:4:10")
	assert.Contains(t, details, "got a string, want a group of fields")
	assert.NotContains(t, logs, "values do not satisfy #config")
}

// A duplicate-identity refusal reaches the user in the CLI's two streams:
// the library's header line under render failed, every shared identity with
// both producing components as details. The words are the library's, so the
// controller refuses the same module identically; only the split is the CLI's.
func TestPrintValidationError_DuplicateIdentitiesSplitsHeaderAndRows(t *testing.T) {
	dupErr := &object.DuplicateIdentitiesError{Duplicates: []object.Duplicate{{
		Identity: object.Identity{
			APIVersion: "opmodel.dev/v1alpha1",
			Kind:       "TransformerRegistration",
			Namespace:  "backup-system",
			Name:       "backup-system.k8up",
		},
		Producers: []object.Producer{
			{Component: "registration", Transformer: "opmodel.dev/catalogs/opm/transformers/transformer-registration-transformer@4.4.0"},
			{Component: "registration-copy", Transformer: "opmodel.dev/catalogs/opm/transformers/transformer-registration-transformer@4.4.0"},
		},
	}}}

	logs, details := captureValidationOutput(t, fmt.Errorf("wrapped: %w", dupErr))

	header, rows, found := strings.Cut(dupErr.Error(), "\n")
	require.True(t, found, "the library's message is a header line plus at least one identity row")
	assert.Contains(t, logs, "render failed: "+header)
	assert.NotContains(t, logs, rows, "the identity rows are details, not part of the header line")
	assert.Contains(t, details, "opmodel.dev/v1alpha1 TransformerRegistration backup-system/backup-system.k8up")
	assert.Contains(t, details, `component "registration"`)
	assert.Contains(t, details, `component "registration-copy"`)
}

func TestRefusalHint(t *testing.T) {
	unresolved := &kernel.RenderError{Err: &liberrors.UnresolvedDemandsError{Demands: []liberrors.UnresolvedDemand{
		{Component: "web", Kind: "trait", FQN: "opmodel.dev/core/contracts/backup@v1#Backup"},
	}}}
	unmatched := &kernel.RenderError{Err: &liberrors.UnmatchedComponentsError{}}
	backup := liberrors.UnresolvedDemand{Component: "db", Kind: "trait", FQN: "opmodel.dev/catalogs/opm/traits/backup@v1alpha1", DefinedBy: "opmodel.dev/catalogs/opm@v4", Unprovided: true}
	unprovided := &kernel.RenderError{Err: &liberrors.UnresolvedDemandsError{Demands: []liberrors.UnresolvedDemand{backup}}}
	mixed := &kernel.RenderError{Err: &liberrors.UnresolvedDemandsError{Demands: []liberrors.UnresolvedDemand{
		{Component: "web", Kind: "trait", FQN: "opmodel.dev/catalogs/opm/traits/expose@v1beta1"}, backup,
	}}}
	deps := platform.Resolution{Source: platform.SourceModuleDeps, DepsKind: platform.DepsModule}
	depsWithCatalog := platform.Resolution{Source: platform.SourceModuleDeps, DepsKind: platform.DepsModule, Catalogs: []string{"opmodel.dev/catalogs/opm@v4 v4.4.0"}}
	instDeps := platform.Resolution{Source: platform.SourceModuleDeps, DepsKind: platform.DepsInstance}
	instDepsWithCatalog := platform.Resolution{Source: platform.SourceModuleDeps, DepsKind: platform.DepsInstance, Catalogs: []string{"opmodel.dev/catalogs/opm@v4 v4.4.0"}}
	cluster := platform.Resolution{Source: platform.SourceClusterCR}
	flag := platform.Resolution{Source: platform.SourceFlagDir}
	flagDir := platform.Resolution{Source: platform.SourceFlagDir, Location: "/work/p", Dir: "/work/p"}
	// Under a collision the unresolved rows are read against a distorted
	// inventory, so no provider hint is added beside it.
	colliding := &kernel.RenderError{Err: errors.Join(
		&liberrors.ContractCollisionsError{Contracts: []liberrors.ContractCollision{
			{Key: "opmodel.dev/catalogs/opm/resources/container@v1beta1", Catalogs: []string{"opmodel.dev/catalogs/opm@v4", "testing.opmodel.dev/catalogs/opm-shadow@v1"}},
		}},
		&liberrors.UnresolvedDemandsError{Demands: []liberrors.UnresolvedDemand{
			{Component: "web", Kind: "resource", FQN: "opmodel.dev/catalogs/opm/resources/container@v1beta1", Colliding: []string{"opmodel.dev/catalogs/opm@v4", "testing.opmodel.dev/catalogs/opm-shadow@v1"}},
		}},
	)}
	tooOld := fmt.Errorf("render refused before staging: %w",
		&liberrors.PlatformCoreTooOldError{Platform: "p", Field: "providedBy", Since: "2.0.0-alpha.12"})

	tests := []struct {
		name string
		err  error
		res  platform.Resolution
		want string
	}{
		{"unresolved demand against the deps names the platform flag", fmt.Errorf("wrapped: %w", unresolved), depsWithCatalog, moduleDepsProviderHint},
		{"unmatched with no catalog names tidy", unmatched, deps, moduleDepsNoCatalogHint},
		{"unmatched with a catalog has no hint", unmatched, depsWithCatalog, ""},
		{"a flag platform has no hint", unresolved, flag, ""},
		{"a flag platform with no catalog has no hint", unmatched, flag, ""},
		{"another refusal has no hint", errors.New("boom"), deps, ""},
		{"instance deps: unresolved demand names the platform flag", unresolved, instDepsWithCatalog, instanceDepsProviderHint},
		{"instance deps: unmatched with no catalog names cue mod tidy", unmatched, instDeps, instanceDepsNoCatalogHint},
		{"instance deps: unmatched with a catalog has no hint", unmatched, instDepsWithCatalog, ""},
		{"a cluster platform has no hint", unresolved, cluster, ""},
		{"unprovided against the module deps names the three ways out", unprovided, depsWithCatalog, unprovidedHint},
		{"unprovided against the instance deps names the three ways out", fmt.Errorf("wrapped: %w", unprovided), instDepsWithCatalog, unprovidedHint},
		{"unprovided against the cluster names the three ways out", unprovided, cluster, unprovidedHint},
		{"unprovided against --platform names the three ways out", unprovided, flag, unprovidedHint},
		{"one unprovided row among others names the three ways out", mixed, flag, unprovidedHint},
		{"an older-core --platform directory names the re-pin", tooOld, flagDir, platform.CoreRepinHint("/work/p")},
		{"an older-core cluster platform has no hint", tooOld, cluster, ""},
		{"an older-core deps platform has no hint", tooOld, depsWithCatalog, ""},
		{"a collision against the deps has no hint", colliding, depsWithCatalog, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, refusalHint(tt.err, tt.res))
		})
	}
	assert.Contains(t, moduleDepsProviderHint, "--platform <dir>")
	assert.Contains(t, moduleDepsNoCatalogHint, "'opm module tidy'")
	assert.Contains(t, moduleDepsNoCatalogHint, "--platform <dir>")
	assert.Contains(t, instanceDepsProviderHint, "--platform <dir>")
	assert.Contains(t, instanceDepsNoCatalogHint, "'cue mod tidy' in the package directory")
	assert.Contains(t, instanceDepsNoCatalogHint, "--platform <dir>")
	assert.Contains(t, unprovidedHint, "install one")
	assert.Contains(t, unprovidedHint, "--platform <dir>")
	assert.Contains(t, unprovidedHint, "--skip-unprovided")
}

// With --verbose a render refusal also says why each candidate did not match.
func TestPrintValidationError_VerboseNamesTheCandidates(t *testing.T) {
	renderErr := &kernel.RenderError{
		Err: &liberrors.UnmatchedComponentsError{},
		Diagnostics: kernel.RenderDiagnostics{Unmatched: []liberrors.UnmatchedComponent{{
			Component: "worker",
			Candidates: []liberrors.CandidateVerdict{
				{Transformer: "opmodel.dev/catalogs/opm@v4#Deployment", MissingLabels: []string{"workload.opmodel.dev/type=stateless"}},
			},
		}}},
	}
	output.SetupLogging(output.LogConfig{Verbose: true})
	t.Cleanup(func() { output.SetupLogging(output.LogConfig{}) })
	r, w, err := os.Pipe()
	require.NoError(t, err)
	stderr := os.Stderr
	os.Stderr = w
	t.Cleanup(func() { os.Stderr = stderr })

	printValidationError(renderErr)

	os.Stderr = stderr
	require.NoError(t, w.Close())
	printed, err := io.ReadAll(r)
	require.NoError(t, err)
	assert.Contains(t, string(printed), `component "worker": candidate "opmodel.dev/catalogs/opm@v4#Deployment" did not match: missing labels`)
}
