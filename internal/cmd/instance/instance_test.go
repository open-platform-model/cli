package instance

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/open-platform-model/cli/internal/cmdutil"
	"github.com/open-platform-model/cli/internal/config"
	opmexit "github.com/open-platform-model/cli/internal/exit"
)

// The instance command surface is a published contract (README command table,
// SemVer major on removal), so the set is asserted exhaustively: an added or
// dropped subcommand must show up here deliberately. No ownership-transfer
// command exists — spec.owner is set at creation and changed only outside the
// CLI (inventory-ownership spec).
func TestNewInstanceCmd_Subcommands(t *testing.T) {
	cmd := NewInstanceCmd(&config.GlobalConfig{})
	got := make([]string, 0, len(cmd.Commands()))
	for _, c := range cmd.Commands() {
		got = append(got, c.Name())
	}
	assert.ElementsMatch(t, []string{
		"init", "vet", "build", "apply", "diff",
		"status", "tree", "events", "delete", "list",
	}, got)
}

// The instance render commands refuse a namespace that disagrees with the
// instance file, and their -n help says so.
func TestInstanceRenderCmds_NamespaceHelp(t *testing.T) {
	cfg := &config.GlobalConfig{}
	for name, cmd := range map[string]*cobra.Command{
		"apply": NewInstanceApplyCmd(cfg),
		"build": NewInstanceBuildCmd(cfg),
		"diff":  NewInstanceDiffCmd(cfg),
		"vet":   NewInstanceVetCmd(cfg),
	} {
		f := cmd.Flags().Lookup("namespace")
		require.NotNil(t, f, name)
		assert.Equal(t, "Namespace; must equal the instance file's metadata.namespace", f.Usage, name)
		assert.Equal(t, "n", f.Shorthand, name)
	}
}

// --- 8.1 Unit tests for instance render commands ---

func TestNewInstanceVetCmd(t *testing.T) {
	cmd := NewInstanceVetCmd(&config.GlobalConfig{})
	assert.Equal(t, "vet <instance.cue>", cmd.Use)
	assert.NotEmpty(t, cmd.Short)
	assert.NotEmpty(t, cmd.Long)
	assert.NotNil(t, cmd.Args, "should require exactly 1 positional arg")
}

func TestNewInstanceVetCmd_Flags(t *testing.T) {
	cmd := NewInstanceVetCmd(&config.GlobalConfig{})
	assert.Nil(t, cmd.Flags().Lookup("provider"), "--provider is retired in favor of --platform (enhancement 0006)")
	assert.NotNil(t, cmd.Flags().Lookup("platform"))
	assert.NotNil(t, cmd.Flags().Lookup("namespace"), "--namespace/-n flag should be registered")
	assert.NotNil(t, cmd.Flags().Lookup("values"), "--values/-f flag should be registered")
}

func TestNewInstanceBuildCmd(t *testing.T) {
	cmd := NewInstanceBuildCmd(&config.GlobalConfig{})
	assert.Equal(t, "build <instance.cue | instance-dir>", cmd.Use)
	assert.NotEmpty(t, cmd.Short)
}

func TestNewInstanceBuildCmd_Flags(t *testing.T) {
	cmd := NewInstanceBuildCmd(&config.GlobalConfig{})
	assert.NotNil(t, cmd.Flags().Lookup("output"), "--output/-o flag should be registered")
	assert.NotNil(t, cmd.Flags().Lookup("values"), "--values/-f flag should be registered")
	assert.Nil(t, cmd.Flags().Lookup("name"), "an instance names itself; --name belongs to module build")
}

// --name is an unknown flag: cobra's usage error, which is not an
// *opmexit.ExitError, so main exits 1, and nothing renders.
func TestInstanceBuildCmd_NameIsUnknownFlag(t *testing.T) {
	cmd := NewInstanceBuildCmd(&config.GlobalConfig{})
	cmd.SetArgs([]string{"./real-instance.cue", "--name", "foo"})
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)

	err := cmd.Execute()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown flag: --name")
	var exitErr *opmexit.ExitError
	assert.False(t, errors.As(err, &exitErr), "a usage error exits 1 through main's non-ExitError path")
}

func TestNewInstanceBuildCmd_HelpListsOnlyInstanceForms(t *testing.T) {
	long := NewInstanceBuildCmd(&config.GlobalConfig{}).Long
	assert.Contains(t, long, "instance.cue")
	assert.Contains(t, long, "instance-dir")
	assert.NotContains(t, long, "module-dir")
	assert.NotContains(t, long, "synthesiz")
	assert.NotContains(t, long, "--name")
	assert.Contains(t, long, "opm module build", "a module package is pointed at module build")
}

func TestNewInstanceApplyCmd(t *testing.T) {
	cmd := NewInstanceApplyCmd(&config.GlobalConfig{})
	assert.Equal(t, "apply <instance.cue>", cmd.Use)
	assert.NotEmpty(t, cmd.Short)
}

func TestNewInstanceApplyCmd_Flags(t *testing.T) {
	cmd := NewInstanceApplyCmd(&config.GlobalConfig{})
	assert.NotNil(t, cmd.Flags().Lookup("dry-run"), "--dry-run flag should be registered")
	assert.NotNil(t, cmd.Flags().Lookup("values"), "--values/-f flag should be registered")

	wait := cmd.Flags().Lookup("wait")
	require.NotNil(t, wait, "--wait flag should be registered")
	assert.Equal(t, "false", wait.DefValue, "--wait is opt-in")
	assert.NotNil(t, cmd.Flags().Lookup("timeout"), "--timeout bounds the --wait wait")
}

// On an instance that the controller manages, --wait waits for the health too.
func TestNewInstanceApplyCmd_HelpSaysWhatWaitMeansForTheController(t *testing.T) {
	flags := NewInstanceApplyCmd(&config.GlobalConfig{}).Flags()

	assert.Contains(t, flags.Lookup("wait").Usage, "controller reports")
	assert.NotContains(t, flags.Lookup("wait").Usage, "always wait for the controller")
	assert.Contains(t, flags.Lookup("timeout").Usage, "health")
}

func TestNewInstanceDiffCmd(t *testing.T) {
	cmd := NewInstanceDiffCmd(&config.GlobalConfig{})
	assert.Equal(t, "diff <instance.cue>", cmd.Use)
	assert.NotEmpty(t, cmd.Short)
}

// --- 8.2 Unit tests for instance cluster-query commands ---

func TestNewInstanceStatusCmd(t *testing.T) {
	cmd := NewInstanceStatusCmd(&config.GlobalConfig{})
	assert.Equal(t, "status <file|name|uuid>", cmd.Use)
	assert.NotEmpty(t, cmd.Short)
	assert.NotNil(t, cmd.Args, "should require exactly 1 positional arg")
}

func TestNewInstanceTreeCmd(t *testing.T) {
	cmd := NewInstanceTreeCmd(&config.GlobalConfig{})
	assert.Equal(t, "tree <file|name|uuid>", cmd.Use)
	assert.NotEmpty(t, cmd.Short)
}

func TestNewInstanceEventsCmd(t *testing.T) {
	cmd := NewInstanceEventsCmd(&config.GlobalConfig{})
	assert.Equal(t, "events <file|name|uuid>", cmd.Use)
	assert.NotEmpty(t, cmd.Short)
}

func TestNewInstanceStatusCmd_Flags(t *testing.T) {
	cmd := NewInstanceStatusCmd(&config.GlobalConfig{})
	assert.NotNil(t, cmd.Flags().Lookup("namespace"), "--namespace/-n flag should be registered")
	assert.NotNil(t, cmd.Flags().Lookup("output"), "--output/-o flag should be registered")
	assert.NotNil(t, cmd.Flags().Lookup("details"), "--details flag should be registered")
}

func TestNewInstanceDeleteCmd(t *testing.T) {
	cmd := NewInstanceDeleteCmd(&config.GlobalConfig{})
	assert.Equal(t, "delete <file|name|uuid>", cmd.Use)
	assert.NotEmpty(t, cmd.Short)
	assert.NotNil(t, cmd.Flags().Lookup("dry-run"), "--dry-run flag should be registered")
	assert.NotNil(t, cmd.Flags().Lookup("timeout"), "--timeout flag should be registered")
}

// Controller-owned instances are no longer refused by delete — they route to the
// finalizer-delegating path (enhancement 0006). Ownership routing itself is
// covered by inventory.ResolveOwnership's tests; here we only assert that
// delete consumes that resolver rather than a private rule of its own.
func TestInstanceDelete_ControllerOwnedRoutesToDelegation(t *testing.T) {
	assert.Equal(t, inventory.ModeControllerOwned,
		inventory.ResolveOwnership(&inventory.Record{Owner: inventory.OwnerController, Name: "demo", Namespace: "apps"}))
	assert.Equal(t, inventory.ModeCLIExecutor,
		inventory.ResolveOwnership(&inventory.Record{Owner: inventory.OwnerCLI, Name: "demo", Namespace: "apps"}))
}

func TestNewInstanceListCmd(t *testing.T) {
	cmd := NewInstanceListCmd(&config.GlobalConfig{})
	assert.Equal(t, "list", cmd.Use)
	assert.NotEmpty(t, cmd.Short)
}

// TestInstanceClusterQueryArgParsing tests that positional arg is correctly resolved
// via ResolveInstanceIdentifier inside the command handlers.
// (ResolveInstanceIdentifier lives in cmdutil/flags.go and is renamed in the X4 slice.)
func TestInstanceClusterQueryArgParsing(t *testing.T) {
	tests := []struct {
		name     string
		arg      string
		wantName string
		wantUUID string
	}{
		{
			name:     "name identifier",
			arg:      "jellyfin",
			wantName: "jellyfin",
			wantUUID: "",
		},
		{
			name:     "UUID identifier",
			arg:      "550e8400-e29b-41d4-a716-446655440000",
			wantName: "",
			wantUUID: "550e8400-e29b-41d4-a716-446655440000",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			name, uuid := cmdutil.ResolveInstanceIdentifier(tt.arg)
			assert.Equal(t, tt.wantName, name)
			assert.Equal(t, tt.wantUUID, uuid)
		})
	}
}

// --- 8.6 Unknown-kind rejection ---
// Bundle support was removed; a stray kind: "BundleRelease" file now errors via DetectInstanceKind's
// default ("unknown instance kind"). This test only verifies arg-count enforcement.

func TestInstanceVetCmd_RejectsMissingArg(t *testing.T) {
	cmd := NewInstanceVetCmd(&config.GlobalConfig{})
	cmd.SetArgs([]string{}) // no args

	err := cmd.Execute()
	require.Error(t, err, "vet command should fail without an instance file arg")
}

func TestRunInstanceBuild_RejectsNonManifestOutput(t *testing.T) {
	// cmdutil.InstanceFileFlags is renamed in the X4 slice.
	err := runInstanceBuild("instance.cue", &config.GlobalConfig{}, &cmdutil.InstanceFileFlags{}, clusterLookup{offline: true}, "", "wide", false, "")
	assert.Error(t, err)
	assert.True(t, strings.Contains(err.Error(), "invalid output format"))
}

func TestRunInstanceBuild_MissingPath(t *testing.T) {
	err := runInstanceBuild("/nonexistent/instance/path", &config.GlobalConfig{}, &cmdutil.InstanceFileFlags{}, clusterLookup{offline: true}, "", "yaml", false, "")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}

// TestNewInstanceCmd verifies the instance command group is correctly configured.
func TestNewInstanceCmd(t *testing.T) {
	cmd := NewInstanceCmd(&config.GlobalConfig{})
	assert.Equal(t, "instance", cmd.Use)
	assert.Equal(t, []string{"i", "ins", "inst"}, cmd.Aliases)

	subcommands := make(map[string]bool)
	for _, sub := range cmd.Commands() {
		subcommands[sub.Name()] = true
	}
	for _, expected := range []string{"vet", "build", "apply", "diff", "status", "tree", "events", "delete", "list"} {
		assert.True(t, subcommands[expected], "instance group should have %q subcommand", expected)
	}
}

// The root help points at this command as the example of a command whose
// exit codes differ, so its own help has to state them.
func TestNewInstanceStatusCmd_HelpStatesTheExitCodes(t *testing.T) {
	long := NewInstanceStatusCmd(&config.GlobalConfig{}).Long
	for _, row := range []string{
		"0  every tracked resource is healthy",
		"1  usage error, or the instance record could not be read",
		"2  a resource is not ready, or a tracked resource could not be read",
		"3  the cluster could not be reached",
		"4  permission denied",
		"5  the instance or its resources were not found",
	} {
		assert.Contains(t, long, row)
	}
}
