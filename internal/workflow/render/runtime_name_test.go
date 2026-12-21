package render

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	"github.com/open-platform-model/cli/internal/config"
	opmexit "github.com/open-platform-model/cli/internal/exit"
)

// runtimeNameOpts returns instance-file render options for the
// skip-unprovided fixture with backup off, so the instance renders both its
// components (a Deployment and a StatefulSet) with nothing to skip.
func runtimeNameOpts(t *testing.T, dir string, chooser func(ctx context.Context, name, namespace string) (string, error)) InstanceFileOpts {
	t.Helper()
	values := filepath.Join(t.TempDir(), "values.cue")
	require.NoError(t, os.WriteFile(values, []byte("backup: false\n"), 0o600))
	return InstanceFileOpts{
		InstanceFilePath: filepath.Join(dir, "instance"),
		ValuesFiles:      []string{values},
		RuntimeName:      chooser,
		Config:           skipFixtureConfig(t),
		K8sConfig:        &config.ResolvedKubernetesConfig{},
	}
}

// requireManagedByOnEvery asserts the render produced more than one object
// and that every object carries want as its managed-by label.
func requireManagedByOnEvery(t *testing.T, result *Result, want string) {
	t.Helper()
	require.Greater(t, len(result.Resources), 1, "the fixture renders more than one object")
	for _, r := range result.Resources {
		assert.Equal(t, want, r.GetLabels()[opmlabels.ManagedBy],
			"managed-by label of %s %s", r.GetKind(), r.GetName())
	}
}

// A chooser that returns the controller's runtime name makes the kernel
// stamp that name on every rendered object.
func TestFromInstanceFile_RuntimeNameChooserStampsChosenName(t *testing.T) {
	// Scenario: A render with a chosen runtime name stamps that name
	// Fails when: FromInstanceFile ignores the RuntimeName chooser and the kernel still stamps opm-cli, or the chosen name reaches only some objects
	dir := skipFixture(t)
	captureRenderLog(t)
	chooser := func(context.Context, string, string) (string, error) {
		return opmlabels.ManagedByController, nil
	}

	result, err := FromInstanceFile(context.Background(), runtimeNameOpts(t, dir, chooser))

	require.NoError(t, err)
	requireManagedByOnEvery(t, result, "opm-controller")
}

// The chooser is asked for the instance the file declares: its name and
// namespace from the instance metadata.
func TestFromInstanceFile_RuntimeNameChooserReceivesInstanceIdentity(t *testing.T) {
	// Scenario: A render with a chosen runtime name stamps that name
	// Fails when: the chooser is never called, or is called before the acquire with an empty or wrong instance name or namespace
	dir := skipFixture(t)
	captureRenderLog(t)
	var calls int
	var gotName, gotNamespace string
	chooser := func(_ context.Context, name, namespace string) (string, error) {
		calls++
		gotName, gotNamespace = name, namespace
		return opmlabels.ManagedByController, nil
	}

	_, err := FromInstanceFile(context.Background(), runtimeNameOpts(t, dir, chooser))

	require.NoError(t, err)
	require.Equal(t, 1, calls, "the chooser is called once per render")
	assert.Equal(t, "backup-demo", gotName)
	assert.Equal(t, "opm-skip-unprovided-itest", gotNamespace)
}

// Without a chooser the render keeps the cli's runtime identity: every
// object carries opm-cli and a non-empty instance uuid.
func TestFromInstanceFile_NilRuntimeNameKeepsCLIIdentity(t *testing.T) {
	// Scenario: Runtime identity stays in sync with Go constant
	// Scenario: Runtime label distinguishes actor
	// Fails when: a nil chooser stamps anything but opm-cli, or the rendered objects lose the module-instance uuid label
	dir := skipFixture(t)
	captureRenderLog(t)

	result, err := FromInstanceFile(context.Background(), runtimeNameOpts(t, dir, nil))

	require.NoError(t, err)
	requireManagedByOnEvery(t, result, "opm-cli")
	for _, r := range result.Resources {
		assert.NotEmpty(t, r.GetLabels()[opmlabels.ModuleInstanceUUID],
			"uuid label of %s %s", r.GetKind(), r.GetName())
	}
}

// A chooser that fails fails the render as a general error that carries the
// chooser's error.
func TestFromInstanceFile_RuntimeNameChooserErrorFailsAsGeneralError(t *testing.T) {
	// Scenario: A render with a chosen runtime name stamps that name (task case: a chooser error fails the render as a general error)
	// Fails when: a chooser error is ignored and the render succeeds, the error is dropped from the chain, or it exits with a class other than general
	dir := skipFixture(t)
	captureRenderLog(t)
	errChooser := errors.New("owner read failed")
	chooser := func(context.Context, string, string) (string, error) {
		return "", errChooser
	}

	result, err := FromInstanceFile(context.Background(), runtimeNameOpts(t, dir, chooser))

	require.Error(t, err)
	assert.Nil(t, result)
	assert.ErrorIs(t, err, errChooser)
	var exitErr *opmexit.ExitError
	require.ErrorAs(t, err, &exitErr)
	assert.Equal(t, opmexit.ExitGeneralError, exitErr.Code)
}

// A chooser that returns an empty name and no error fails the render as a
// general error: the render never falls back to opm-cli.
func TestFromInstanceFile_EmptyChosenRuntimeNameFailsAsGeneralError(t *testing.T) {
	// Scenario: Empty chosen runtime name is refused
	// Fails when: a chooser that returns "" with no error renders the instance as opm-cli, returns objects, or fails with a class other than general
	dir := skipFixture(t)
	captureRenderLog(t)
	chooser := func(context.Context, string, string) (string, error) {
		return "", nil
	}

	result, err := FromInstanceFile(context.Background(), runtimeNameOpts(t, dir, chooser))

	require.Error(t, err)
	assert.Nil(t, result, "no object is rendered")
	var exitErr *opmexit.ExitError
	require.ErrorAs(t, err, &exitErr)
	assert.Equal(t, opmexit.ExitGeneralError, exitErr.Code)
}
