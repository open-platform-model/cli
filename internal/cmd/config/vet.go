package config

import (
	"fmt"
	"os"

	opmexit "github.com/open-platform-model/cli/internal/exit"

	"github.com/spf13/cobra"

	"github.com/open-platform-model/cli/internal/cmdutil"
	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/output"
	oerrors "github.com/open-platform-model/cli/pkg/errors"
)

// NewConfigVetCmd creates the config vet command.
func NewConfigVetCmd(cfg *config.GlobalConfig) *cobra.Command {
	c := &cobra.Command{
		Use:   "vet",
		Short: "Validate configuration",
		Args: func(c *cobra.Command, args []string) error {
			if len(args) == 0 {
				return nil
			}
			return fmt.Errorf("%w\n  To check that file:  %s --config %s", cmdutil.NoArgs(c, args), c.CommandPath(), args[0])
		},
		Long: `Validate the OPM CLI configuration files.

Checks performed:
  1. Config file exists at resolved path
  2. Config file is valid CUE and matches the embedded schema

No platform is built or loaded. A platform/ directory left next to the
config file by an earlier release is no longer read by any command: vet
warns about it and passes. Check a platform module directory with
'opm platform check <dir>'. A data-only platform.cue beside the default
config file is not read either: vet names it in a notice and passes.

The config path is resolved using precedence:
  --config flag > OPM_CONFIG env > ~/.opm/config.cue

Examples:
  # Validate default configuration
  opm config vet

  # Validate custom config path
  opm config vet --config /path/to/config.cue`,
		RunE: func(c *cobra.Command, args []string) error {
			return runConfigVet(c, args, cfg)
		},
		Annotations: map[string]string{
			cmdutil.SkipConfigLoadAnnotation: "true",
		},
	}

	return c
}

func runConfigVet(_ *cobra.Command, _ []string, cfg *config.GlobalConfig) error {
	// Resolve config path using precedence: cfg.Flags.Config > env > default
	pathResult, err := config.ResolveConfigPath(config.ResolveConfigPathOptions{
		FlagValue: cfg.Flags.Config,
	})
	if err != nil {
		return &opmexit.ExitError{
			Code: opmexit.ExitNotFound,
			Err:  oerrors.Wrap(oerrors.ErrNotFound, "could not resolve config path"),
		}
	}

	configPath := pathResult.ConfigPath

	output.Debug("validating config",
		"path", configPath,
		"source", pathResult.Source,
	)

	// Check 1: Config file exists
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		return &opmexit.ExitError{
			Code: opmexit.ExitNotFound,
			Err: &oerrors.DetailError{
				Type:     "not found",
				Message:  "configuration file not found",
				Location: configPath,
				Hint:     "Run '" + config.HintCommand("opm config init", cfg.Flags.Config) + "' to create default configuration",
				Cause:    oerrors.ErrNotFound,
			},
		}
	}
	output.Println(output.FormatVetCheck("Config file found", configPath))

	// Check 2: Validate config syntax + schema via a single-pass load into a
	// throwaway GlobalConfig.
	var temp config.GlobalConfig
	err = config.Load(&temp, config.LoaderOptions{
		RegistryFlag: cfg.Flags.Registry,
		ConfigFlag:   cfg.Flags.Config,
	})
	if err != nil {
		// The error from Load already includes hints
		return &opmexit.ExitError{
			Code: opmexit.ExitValidationError,
			Err:  err,
		}
	}
	output.Println(output.FormatVetCheck("Config schema validation passed", ""))

	// Leftovers of an earlier release, which no command reads: say so and
	// pass. Only the default config file has a data file: beside a named
	// file, a platform.cue is the user's own.
	if legacy := config.LegacyPlatformFilePath(configPath); config.IsDefaultConfigPath(configPath) && fileExists(legacy) {
		output.Println(output.FormatNotice(legacyPlatformNotice(legacy)))
	}
	if platformDir := config.LegacyPlatformDirPath(configPath); dirExists(platformDir) {
		output.Warn(platformDir + " is no longer read by any command; pass it with --platform <dir> or delete it")
	}

	return nil
}

// dirExists reports whether path exists and is a directory.
func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
