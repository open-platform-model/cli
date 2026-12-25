package modulecmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/cuemod/cuemodtest"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/scaffold"
)

// runInit executes the init command with args and optional injected stdin,
// inside dir, returning the error.
func runInit(t *testing.T, dir, stdin string, args ...string) error {
	t.Helper()
	wd, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Chdir(dir))
	t.Cleanup(func() { _ = os.Chdir(wd) })

	c := NewModuleInitCmd(&config.GlobalConfig{})
	c.SetArgs(args)
	c.SetOut(new(bytes.Buffer))
	c.SetErr(new(bytes.Buffer))
	if stdin != "" {
		c.SetIn(strings.NewReader(stdin))
	}
	return c.Execute()
}

func exitCode(t *testing.T, err error) int {
	t.Helper()
	var exitErr *opmexit.ExitError
	require.ErrorAs(t, err, &exitErr)
	return exitErr.Code
}

func TestClassifyArgs(t *testing.T) {
	p, tpl, err := classifyArgs(nil)
	require.NoError(t, err)
	assert.Empty(t, p)
	assert.Empty(t, tpl)

	p, tpl, err = classifyArgs([]string{"example.com/modules/app@v0"})
	require.NoError(t, err)
	assert.Equal(t, "example.com/modules/app@v0", p)
	assert.Empty(t, tpl)

	p, tpl, err = classifyArgs([]string{"standard@v1"})
	require.NoError(t, err)
	assert.Empty(t, p)
	assert.Equal(t, "standard@v1", tpl)

	p, tpl, err = classifyArgs([]string{"example.com/modules/app@v0", "standard@v1"})
	require.NoError(t, err)
	assert.Equal(t, "example.com/modules/app@v0", p)
	assert.Equal(t, "standard@v1", tpl)

	// Two positionals with a bare word first is a grammar error, not a guess.
	_, _, err = classifyArgs([]string{"standard", "example.com/modules/app@v0"})
	assert.Error(t, err)
}

func TestPickTemplateRef(t *testing.T) {
	ref, err := pickTemplateRef("", initFlags{})
	require.NoError(t, err)
	assert.Empty(t, ref)

	ref, err = pickTemplateRef("standard", initFlags{})
	require.NoError(t, err)
	assert.Equal(t, "standard", ref)

	// -t is an alias for --from; either spelling alone works.
	ref, err = pickTemplateRef("", initFlags{template: "minimal"})
	require.NoError(t, err)
	assert.Equal(t, "minimal", ref)

	ref, err = pickTemplateRef("", initFlags{from: "example.com/modules/donor@v2"})
	require.NoError(t, err)
	assert.Equal(t, "example.com/modules/donor@v2", ref)

	// Naming it twice is refused rather than ranked.
	_, err = pickTemplateRef("standard", initFlags{from: "minimal"})
	assert.Error(t, err)
}

func TestInit_TemplateOnlyNonTTYRefuses(t *testing.T) {
	// No injected stdin: the command sees the process stdin, which is not a
	// terminal under go test — the template-only form must refuse rather
	// than hang or invent a path.
	err := runInit(t, t.TempDir(), "", "standard")
	assert.Equal(t, 2, exitCode(t, err))
	assert.Contains(t, err.Error(), "not a terminal")
}

func TestInit_InvalidNewPathRefusesBeforeAnyIO(t *testing.T) {
	err := runInit(t, t.TempDir(), "", "example.com/modules/My-App@v0")
	assert.Equal(t, 2, exitCode(t, err))
}

func TestInit_TemplateAgainstExistingModuleRefuses(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "app", "cue.mod"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "app", "cue.mod", "module.cue"),
		[]byte("module: \"example.com/modules/app@v0\"\n"), 0o644))

	err := runInit(t, dir, "", "example.com/modules/app@v0", "standard")
	assert.Equal(t, 2, exitCode(t, err))
	assert.Contains(t, err.Error(), "already holds a module")
}

func TestInit_RepairConfirmationIsStdinDriven(t *testing.T) {
	// A tree whose identity states the path but whose cue.mod is missing:
	// repair plans one create. "n" declines it; the file must not appear.
	files := map[string]string{
		"identity/identity.cue": `package identity

ModulePath: "example.com/modules/app@v1"
Version:    "1.0.0"
`,
	}
	writeRepairTree := func(t *testing.T) string {
		t.Helper()
		dir := t.TempDir()
		mod := filepath.Join(dir, "app")
		for rel, content := range files {
			path := filepath.Join(mod, rel)
			require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
			require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
		}
		return dir
	}

	t.Run("declined leaves the tree untouched", func(t *testing.T) {
		dir := writeRepairTree(t)
		err := runInit(t, dir, "n\n", "--dir", "app")
		assert.Equal(t, 2, exitCode(t, err))
		assert.NoFileExists(t, filepath.Join(dir, "app", "cue.mod", "module.cue"))
	})

	t.Run("accepted applies the plan", func(t *testing.T) {
		dir := writeRepairTree(t)
		err := runInit(t, dir, "y\n", "--dir", "app")
		require.NoError(t, err)
		data, err := os.ReadFile(filepath.Join(dir, "app", "cue.mod", "module.cue"))
		require.NoError(t, err)
		assert.Contains(t, string(data), `module: "example.com/modules/app@v1"`)
	})

	t.Run("--yes bypasses the confirmation", func(t *testing.T) {
		dir := writeRepairTree(t)
		err := runInit(t, dir, "", "--dir", "app", "--yes")
		require.NoError(t, err)
		assert.FileExists(t, filepath.Join(dir, "app", "cue.mod", "module.cue"))
	})

	t.Run("non-TTY without --yes refuses", func(t *testing.T) {
		dir := writeRepairTree(t)
		err := runInit(t, dir, "", "--dir", "app")
		assert.Equal(t, 2, exitCode(t, err))
		assert.NoFileExists(t, filepath.Join(dir, "app", "cue.mod", "module.cue"))
	})
}

// TestInit_TemplateOnlyPromptsForThePath pins the interactive form: the
// template-only invocation reads the new module path from stdin before
// writing anything (enhancement 0011 says the command "asks for one"). The injected paths steer the run
// into deterministic offline refusals, proving the prompt was consumed and
// nothing was scaffolded.
func TestInit_TemplateOnlyPromptsForThePath(t *testing.T) {
	t.Run("prompted path is used before any write", func(t *testing.T) {
		// The prompted path's leaf directory already holds a module, so the
		// run refuses (template against an existing tree) without touching
		// the registry — reachable only by reading the path from stdin.
		dir := t.TempDir()
		require.NoError(t, os.MkdirAll(filepath.Join(dir, "my_app", "cue.mod"), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "my_app", "cue.mod", "module.cue"),
			[]byte("module: \"example.com/modules/my_app@v0\"\n"), 0o644))

		err := runInit(t, dir, "example.com/modules/my_app@v0\n", "standard")
		assert.Equal(t, 2, exitCode(t, err))
		assert.Contains(t, err.Error(), "already holds a module")
	})

	t.Run("empty answer refuses", func(t *testing.T) {
		dir := t.TempDir()
		err := runInit(t, dir, "\n", "standard")
		assert.Equal(t, 2, exitCode(t, err))
		assert.Contains(t, err.Error(), "must not be empty")
		assert.NoDirExists(t, filepath.Join(dir, "standard"))
	})

	t.Run("invalid answer refuses before any write", func(t *testing.T) {
		dir := t.TempDir()
		err := runInit(t, dir, "not a path\n", "standard")
		assert.Equal(t, 2, exitCode(t, err))
		entries, readErr := os.ReadDir(dir)
		require.NoError(t, readErr)
		assert.Empty(t, entries, "nothing may be written on a refused prompt")
	})
}

func TestInit_NothingToRepairIsSuccess(t *testing.T) {
	dir := t.TempDir()
	mod := filepath.Join(dir, "app")
	require.NoError(t, os.MkdirAll(filepath.Join(mod, "identity"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(mod, "cue.mod"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(mod, "cue.mod", "module.cue"),
		[]byte("module: \"example.com/modules/app@v1\"\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(mod, "identity", "identity.cue"),
		[]byte("package identity\n\nModulePath: \"example.com/modules/app@v1\"\nVersion: \"1.0.0\"\n"), 0o644))

	err := runInit(t, dir, "", "--dir", "app")
	assert.NoError(t, err)
}

// TestTemplateList_SharesTheExpansionTable asserts `template list` prints
// exactly the baked table shortcut expansion reads — one source, no drift.
func TestTemplateList_SharesTheExpansionTable(t *testing.T) {
	c := NewModuleTemplateCmd()
	out := new(bytes.Buffer)
	c.SetArgs([]string{"list"})
	c.SetOut(out)
	require.NoError(t, c.Execute())

	for _, tpl := range scaffold.Official {
		assert.Contains(t, out.String(), tpl.Name)
		assert.Contains(t, out.String(), tpl.DefaultMajor)

		ref, err := scaffold.ParseTemplateRef(tpl.Name)
		require.NoError(t, err)
		assert.Equal(t, scaffold.Segment+"/"+tpl.Name, ref.Base)
	}
}

func TestTemplateList_OutputJSONAndYAML(t *testing.T) {
	want := make([]map[string]string, 0, len(scaffold.Official))
	for _, tpl := range scaffold.Official {
		want = append(want, map[string]string{"name": tpl.Name, "description": tpl.Description, "defaultMajor": tpl.DefaultMajor})
	}

	for format, unmarshal := range map[string]func([]byte, any) error{"json": json.Unmarshal, "yaml": yaml.Unmarshal} {
		t.Run(format, func(t *testing.T) {
			c := NewModuleTemplateCmd()
			out := new(bytes.Buffer)
			c.SetArgs([]string{"list", "-o", format})
			c.SetOut(out)
			require.NoError(t, c.Execute())

			var got []map[string]string
			require.NoError(t, unmarshal(out.Bytes(), &got))
			assert.Equal(t, want, got, "one entry per official template, in the table's order")
		})
	}
}

func TestTemplateList_InvalidOutputFormat(t *testing.T) {
	c := NewModuleTemplateCmd()
	out := new(bytes.Buffer)
	c.SetArgs([]string{"list", "--output", "wide"})
	c.SetOut(out)
	c.SetErr(new(bytes.Buffer))
	c.SilenceUsage = true
	c.SilenceErrors = true

	err := c.Execute()
	require.Error(t, err)
	assert.Equal(t, `invalid output format "wide" (valid: table, json, yaml)`, err.Error())
	assert.Empty(t, out.String())
	var exitErr *opmexit.ExitError
	require.True(t, errors.As(err, &exitErr))
	assert.Equal(t, opmexit.ExitGeneralError, exitErr.Code)
}

// TestInit_NeverNestsAModuleInTheCurrentOne: the repair hint names the
// directory, and a path argument inside a module does not scaffold into it.
func TestInit_NeverNestsAModuleInTheCurrentOne(t *testing.T) {
	writeModule := func(t *testing.T) string {
		t.Helper()
		dir := t.TempDir()
		for rel, content := range map[string]string{
			"cue.mod/module.cue":    "module: \"example.com/modules/zz@v0\"\n",
			"identity/identity.cue": "package identity\n\nModulePath: \"example.com/modules/r@v0\"\nVersion:    \"0.1.0\"\n",
		} {
			path := filepath.Join(dir, rel)
			require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
			require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
		}
		return dir
	}

	t.Run("the hint repairs the tree it is about", func(t *testing.T) {
		dir := writeModule(t)
		_, err := scaffold.DetectRepair(t.Context(), nil, dir, "")
		var refusal *scaffold.RefusalError
		require.ErrorAs(t, err, &refusal)
		assert.Contains(t, refusal.Refusal.Action, "opm mod init example.com/modules/r@v0 --dir "+dir)
	})

	t.Run("a path argument does not create a module inside", func(t *testing.T) {
		dir := writeModule(t)
		err := runInit(t, dir, "", "example.com/modules/r@v0")
		assert.Equal(t, 2, exitCode(t, err))
		assert.Contains(t, err.Error(), "already holds a module")
		assert.Contains(t, err.Error(), "--dir r")
		assert.NoDirExists(t, filepath.Join(dir, "r"))
	})

	t.Run("the current module under its own path is repaired, not nested", func(t *testing.T) {
		dir := t.TempDir()
		require.NoError(t, os.MkdirAll(filepath.Join(dir, "cue.mod"), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "cue.mod", "module.cue"),
			[]byte("module: \"example.com/mono/app@v0\"\n"), 0o644))
		cuemodtest.NoRegistry(t)

		err := runInit(t, dir, "", "example.com/mono/app@v0")

		assert.Equal(t, 2, exitCode(t, err))
		assert.Contains(t, err.Error(), "opm mod init example.com/mono/app@v0 --dir .")
		assert.NoDirExists(t, filepath.Join(dir, "app"))
	})

	t.Run("a plain CUE module above is no obstacle", func(t *testing.T) {
		dir := t.TempDir()
		require.NoError(t, os.MkdirAll(filepath.Join(dir, "cue.mod"), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "cue.mod", "module.cue"),
			[]byte("module: \"example.com/mono@v0\"\n"), 0o644))
		cuemodtest.NoRegistry(t)

		// The run gets as far as the template lookup, which has no registry.
		err := runInit(t, dir, "", "example.com/mono/app@v0")

		require.Error(t, err)
		assert.Contains(t, err.Error(), "no registry is configured")
	})
}

// A repair that creates cue.mod also writes the dependencies the module
// imports, so that the module loads afterwards.
func TestInit_RepairWritesTheDependencies(t *testing.T) {
	cuemodtest.ColdCache(t)
	registry := cuemodtest.Registry(t)
	dir := filepath.Join(t.TempDir(), "app")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "identity"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "identity", "identity.cue"),
		[]byte("package identity\n\nModulePath: \"example.com/modules/app@v1\"\nVersion: \"1.0.0\"\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "module.cue"),
		[]byte("package app\n\nimport d \"example.com/dep@v0\"\n\nv: d.version\n"), 0o600))

	cmd := NewModuleInitCmd(&config.GlobalConfig{Registry: registry})
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"--dir", dir, "--yes"})
	require.NoError(t, cmd.Execute())

	assert.Contains(t, cuemodtest.ReadModule(t, dir), "example.com/dep@v0")
}
