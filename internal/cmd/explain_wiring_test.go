package cmd

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"testing/fstest"

	"cuelang.org/go/cue/cuecontext"
	"cuelang.org/go/mod/modregistrytest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/open-platform-model/cli/internal/cmdutil"
	"github.com/open-platform-model/cli/internal/config"
	ctrllib "github.com/open-platform-model/cli/internal/controller"
	"github.com/open-platform-model/cli/internal/cuemod/cuemodtest"
	opmexit "github.com/open-platform-model/cli/internal/exit"
)

// conflict is a CUE error whose text quotes both values.
func conflict(t *testing.T) error {
	t.Helper()
	err := cuecontext.New().CompileString("password: \"HUNTER2marker\"\npassword: \"other\"\n").Validate()
	require.Error(t, err)
	require.Contains(t, err.Error(), secretWord, "the text of the error quotes the value")
	return err
}

// An error that nothing printed yet says its findings, unless it is a failure
// of a registry or of the cluster.
func TestRun_AnUnprintedKernelErrorSaysItsFindings(t *testing.T) {
	var out bytes.Buffer
	exitCode(&opmexit.ExitError{Code: opmexit.ExitValidationError, Err: fmt.Errorf("loading: %w", conflict(t))}, &out)
	assert.Contains(t, out.String(), "the command failed: 1 issue")
	assert.Contains(t, out.String(), "password: two different values")
	assert.NotContains(t, out.String(), secretWord)

	out.Reset()
	exitCode(&opmexit.ExitError{Code: opmexit.ExitConnectivityError, Err: errors.New("cannot reach the registry")}, &out)
	assert.Equal(t, "cannot reach the registry\n", out.String())
}

// A refused value is never taken for a registry failure, whatever words it
// holds: the failure would print the text of the error.
func TestFetchFailure_LeavesARefusedValueAlone(t *testing.T) {
	// The words of a refused connection, as a value.
	const words = `cannot do HTTP request: Get \"http://r/v2/x/tags/list\": dial tcp: connect: connection refused`
	err := cuecontext.New().CompileString("a: \"" + words + "\"\na: \"b\"\n").Validate()
	require.Error(t, err)

	assert.NoError(t, cmdutil.FetchFailure(t.Context(), &config.GlobalConfig{Registry: "example.com"}, err))
}

const broken = "x: 1\nx: 2\n"

// assertFindings asserts that the output holds the findings of broken and none
// of CUE's own words.
func assertFindings(t *testing.T, code int, printed string) {
	t.Helper()
	assert.NotEqual(t, 0, code, printed)
	assert.Contains(t, printed, "two different values", printed)
	assert.NotContains(t, printed, "conflicting values", printed)
}

func TestBrokenModulesPrintFindings(t *testing.T) {
	cuemodtest.ColdCache(t)
	module := func(t *testing.T) string {
		return files(t, map[string]string{
			"cue.mod/module.cue":    demoModCue + "source: kind: \"self\"\n",
			"identity/identity.cue": "package identity\n\nModulePath: \"example.com/modules/demo@v0\"\nVersion: \"0.1.0\"\n",
			"module.cue":            "package demo\n\nkind: \"Module\"\n" + broken,
		})
	}
	for name, args := range map[string]func() []string{
		"module vet":     func() []string { return []string{"module", "vet", module(t)} },
		"module eval":    func() []string { return []string{"module", "eval", module(t)} },
		"module build":   func() []string { return []string{"module", "build", module(t)} },
		"module publish": func() []string { return []string{"module", "publish", module(t), "--dry-run"} },
		"platform check": func() []string {
			return []string{"platform", "check", files(t, map[string]string{
				"cue.mod/module.cue": demoModCue, "platform.cue": "package platform\n" + broken,
			})}
		},
	} {
		t.Run(name, func(t *testing.T) {
			code, printed := say(t, fakeRegistry(t), args()...)
			assertFindings(t, code, printed)
			if name == "platform check" {
				// The class of the failure is not a second problem.
				assert.Contains(t, printed, "does not build: 1 issue")
			}
		})
	}
}

// A published artifact that does not load is printed as findings too.
func TestBrokenPublishedArtifactsPrintFindings(t *testing.T) {
	cuemodtest.ColdCache(t)
	const lang = "language: version: \"v0.17.0\"\n"
	reg, err := modregistrytest.New(fstest.MapFS{
		"example.com_catalogs_bad_v0.1.0/cue.mod/module.cue": {Data: []byte("module: \"example.com/catalogs/bad@v0\"\n" + lang)},
		"example.com_catalogs_bad_v0.1.0/catalog.cue":        {Data: []byte("package bad\n" + broken)},
		"example.com_modules_bad_v0.1.0/cue.mod/module.cue": {Data: []byte("module: \"example.com/modules/bad@v0\"\n" + lang +
			"deps: \"opmodel.dev/core@v1\": v: \"v1.2.0\"\n")},
		"example.com_modules_bad_v0.1.0/module.cue": {Data: []byte("package bad\n" + broken)},
	}, "")
	require.NoError(t, err)
	t.Cleanup(reg.Close)

	code, printed := say(t, reg.Host()+"+insecure", "catalog", "registry", "check", "example.com/catalogs/bad@v0.1.0")

	assertFindings(t, code, printed)
	assert.Contains(t, printed, "root package does not load")
}

func TestOtherLoadsPrintFindings(t *testing.T) {
	cuemodtest.ColdCache(t)

	t.Run("module init repairing a tree that does not load", func(t *testing.T) {
		dir := files(t, map[string]string{
			"cue.mod/module.cue": demoModCue,
			"module.cue":         "package demo\n\nkind: \"Module\"\nmetadata: {modulePath: \"example.com/modules/demo@v0\"}\n" + broken,
		})

		code, printed := say(t, fakeRegistry(t), "module", "init", "example.com/modules/demo@v0", "--dir", dir, "--yes")

		assertFindings(t, code, printed)
		assert.Contains(t, printed, "tree does not load")
	})

	t.Run("a values file of controller install that is not concrete", func(t *testing.T) {
		file := filepath.Join(files(t, map[string]string{"v.cue": "values: x: string\n"}), "v.cue")
		_, err := ctrllib.MergeValues(ctrllib.ValuesInput{Files: []string{file}})
		require.Error(t, err)

		var out bytes.Buffer
		exitCode(&opmexit.ExitError{Code: opmexit.ExitValidationError, Err: err}, &out)

		assert.Contains(t, out.String(), "is not concrete: 1 issue")
		assert.Contains(t, out.String(), "values.x: ")
		assert.Contains(t, out.String(), "v.cue:1:")
	})

	t.Run("recorded values that are refused", func(t *testing.T) {
		err := &ctrllib.RecordedValuesError{Err: conflict(t)}

		assert.NotContains(t, err.Error(), secretWord)
		assert.Contains(t, err.Error(), "--reset-values")
	})
}

func TestInstanceInitOfABrokenModulePrintsFindings(t *testing.T) {
	cuemodtest.ColdCache(t)
	reg, err := modregistrytest.New(fstest.MapFS{
		"example.com_modules_bad_v0.1.0/cue.mod/module.cue": {Data: []byte("module: \"example.com/modules/bad@v0\"\n" +
			"language: version: \"v0.17.0\"\ndeps: \"opmodel.dev/core@v1\": v: \"v1.2.0\"\n")},
		"example.com_modules_bad_v0.1.0/module.cue": {Data: []byte("package bad\n" + broken)},
	}, "")
	require.NoError(t, err)
	t.Cleanup(reg.Close)

	code, printed := say(t, reg.Host()+"+insecure", "instance", "init", "web", "example.com/modules/bad",
		"-n", "default", "--dir", filepath.Join(t.TempDir(), "web"))

	assertFindings(t, code, printed)
}

// A value that holds the words of a corrupt download is a refused value.
func TestFetchFailure_AValueWithTheWordsOfACorruptDownload(t *testing.T) {
	err := cuecontext.New().CompileString("a: \"digest mismatch\"\na: \"b\"\n").Validate()
	require.Error(t, err)

	assert.NoError(t, cmdutil.FetchFailure(t.Context(), &config.GlobalConfig{Registry: "example.com"}, err))
}

// A failure that no command prints itself keeps what it was about.
func TestAFailureKeepsItsContext(t *testing.T) {
	cuemodtest.ColdCache(t)

	t.Run("module tidy with a broken cue.mod", func(t *testing.T) {
		dir := files(t, map[string]string{"cue.mod/module.cue": "module: \"example.com/x@v0\"\nlanguage: {\n"})

		code, printed := say(t, fakeRegistry(t), "module", "tidy", dir)

		assert.NotEqual(t, 0, code, printed)
		assert.Contains(t, printed, "tidying "+dir)
	})

	t.Run("module eval with a broken expression", func(t *testing.T) {
		code, printed := say(t, fakeRegistry(t), "module", "eval", goodModule(t), "-e", "a b(")

		assert.Equal(t, 2, code, printed)
		assert.Contains(t, printed, `invalid expression "a b("`)
	})
}
