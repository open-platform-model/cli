package config

import (
	"os"
	"path/filepath"

	opmexit "github.com/open-platform-model/cli/internal/exit"

	"github.com/spf13/cobra"

	"github.com/open-platform-model/cli/internal/cmdutil"
	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/output"
	oerrors "github.com/open-platform-model/cli/pkg/errors"
)

// NewConfigInitCmd creates the config init command.
func NewConfigInitCmd(cfg *config.GlobalConfig) *cobra.Command {
	// Init-specific flags (local to this command)
	var forceFlag bool

	c := &cobra.Command{
		Use:   "init",
		Short: "Initialize default configuration",
		Args:  cmdutil.NoArgs,
		Long: `Initialize the OPM CLI configuration.

Creates the config file: the CLI configuration (registry, kubernetes, log,
skewPolicy), plain data. Init is offline; nothing is resolved.

The config path is resolved using precedence:
  --config flag > OPM_CONFIG env > ~/.opm/config.cue

Init writes no platform. A render resolves its platform from --platform
<dir>, else the cluster's Platform, else a platform generated from the
render's own dependency pins. An existing ~/.opm/platform/ from an earlier
release is left untouched and no longer read; pass it with
--platform ~/.opm/platform to keep rendering against it.

A legacy data-only platform.cue beside the config file, from an earlier
release, is removed.

Examples:
  # Initialize configuration
  opm config init

  # Overwrite existing configuration
  opm config init --force

  # Write another file
  opm config init --config ./ci/config.cue`,
		RunE: func(c *cobra.Command, args []string) error {
			return runConfigInit(cfg.Flags.Config, forceFlag)
		},
		Annotations: map[string]string{
			cmdutil.SkipConfigLoadAnnotation: "true",
		},
	}

	c.Flags().BoolVarP(&forceFlag, "force", "f", false,
		"Overwrite existing configuration")

	return c
}

func runConfigInit(configFlag string, force bool) error {
	resolved, err := config.ResolveConfigPath(config.ResolveConfigPathOptions{FlagValue: configFlag})
	if err != nil {
		return &opmexit.ExitError{
			Code: opmexit.ExitNotFound,
			Err:  oerrors.Wrap(oerrors.ErrNotFound, "could not determine home directory"),
		}
	}
	configFile := resolved.ConfigPath
	configDir := filepath.Dir(configFile)

	// Check if config exists
	if _, err := os.Stat(configFile); err == nil && !force {
		return &opmexit.ExitError{
			Code: opmexit.ExitValidationError,
			Err: &oerrors.DetailError{
				Type:     "validation failed",
				Message:  "configuration already exists",
				Location: configFile,
				Hint:     overwriteHint(configFlag),
				Cause:    oerrors.ErrValidation,
			},
		}
	}

	// Create directory with secure permissions (0700)
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		return &opmexit.ExitError{
			Code: opmexit.ExitPermissionDenied,
			Err:  oerrors.Wrap(oerrors.ErrPermission, "could not create "+configDir),
		}
	}

	// Write config.cue with secure permissions (0600)
	if err := os.WriteFile(configFile, []byte(config.DefaultConfigTemplate), 0o600); err != nil {
		return &opmexit.ExitError{
			Code: opmexit.ExitPermissionDenied,
			Err:  oerrors.Wrap(oerrors.ErrPermission, "could not write "+configFile),
		}
	}

	// A pre-0019 data-only platform.cue is a stale artifact of an earlier
	// release; remove it and say so.
	// Beside a named config file a platform.cue is the user's own.
	removedLegacy, err := "", error(nil)
	if config.IsDefaultConfigPath(configFile) {
		removedLegacy, err = removeLegacyPlatformFile(config.LegacyPlatformFilePath(configFile))
	}
	if err != nil {
		return &opmexit.ExitError{
			Code: opmexit.ExitPermissionDenied,
			Err:  oerrors.Wrap(oerrors.ErrPermission, "could not remove the legacy platform file: "+err.Error()),
		}
	}

	output.Println(output.FormatCheckmark("Configuration initialized at " + configDir))
	output.Println("")
	output.Println("Created files:")
	output.Println("  " + configFile)
	if removedLegacy != "" {
		output.Println("")
		output.Println(output.FormatNotice("Removed legacy platform file " + removedLegacy + " (no command reads it)"))
	}
	output.Println("")
	output.Println("Validate with: " + config.HintCommand("opm config vet", configFlag))

	return nil
}

// overwriteHint says how to overwrite the config file that --config named, or
// the one in use when it named none.
func overwriteHint(configFlag string) string {
	if configFlag == "" {
		return "Use --force to overwrite existing configuration."
	}
	return "Run '" + config.HintCommand("opm config init", configFlag) + " --force' to overwrite it."
}

// removeLegacyPlatformFile deletes the pre-0019 data-only platform file at
// path when it exists and returns the path removed ("" when there was none).
func removeLegacyPlatformFile(path string) (string, error) {
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	if err := os.Remove(path); err != nil {
		return "", err
	}
	return path, nil
}
