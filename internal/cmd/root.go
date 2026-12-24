// Package cmd provides CLI command implementations.
package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	cmdcatalog "github.com/open-platform-model/cli/internal/cmd/catalog"
	cmdconfig "github.com/open-platform-model/cli/internal/cmd/config"
	cmdcontroller "github.com/open-platform-model/cli/internal/cmd/controller"
	cmdinstance "github.com/open-platform-model/cli/internal/cmd/instance"
	cmdmodule "github.com/open-platform-model/cli/internal/cmd/module"
	cmdplatform "github.com/open-platform-model/cli/internal/cmd/platform"
	cmdregistry "github.com/open-platform-model/cli/internal/cmd/registry"
	"github.com/open-platform-model/cli/internal/cmdutil"
	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/output"
)

// NewRootCmd creates the root command for the OPM CLI.
func NewRootCmd() *cobra.Command {
	var cfg config.GlobalConfig

	// Raw flag values — bound to cobra flags, then folded into cfg by PersistentPreRunE.
	var (
		configFlag     string
		registryFlag   string
		verboseFlag    bool
		timestampsFlag bool
	)

	rootCmd := &cobra.Command{
		Use:   "opm",
		Short: "Open Platform Model CLI",
		Long: `OPM CLI manages module lifecycle and configuration for the Open Platform Model.

Exit codes:
  0  success
  1  general error, usage errors included (unknown command or flag,
     wrong number of arguments)
  2  validation error or refusal: broken input (a file that does not parse
     or load, a value outside the schema, a platform that does not build) or
     no registry configured
  3  connectivity error: the registry or the cluster cannot be reached or
     fails, or a download is corrupt
  4  permission denied by the registry or the cluster
  5  not found: a path, a published module or version, an instance, a
     Platform

Every command gives the same code for the same failure. The help of a command states where it differs, for example
'opm instance status', which exits 2 when a resource is not ready.`,
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			if cmd.Annotations[cmdutil.SkipConfigLoadAnnotation] == "true" {
				// These commands resolve and read the config file
				// themselves, so they need the flags that say which.
				cfg.Flags = config.GlobalFlags{
					Config:     configFlag,
					Registry:   registryFlag,
					Verbose:    verboseFlag,
					Timestamps: timestampsFlag,
				}
				output.SetupLogging(output.LogConfig{Verbose: verboseFlag})
				return nil
			}
			return initializeConfig(cmd, &cfg, configFlag, registryFlag, verboseFlag, timestampsFlag)
		},
	}

	// Add global flags
	rootCmd.PersistentFlags().StringVar(&configFlag, "config", "", "Path to config file (env: OPM_CONFIG)")
	rootCmd.PersistentFlags().BoolVarP(&verboseFlag, "verbose", "v", false, "Enable verbose output")
	rootCmd.PersistentFlags().StringVar(&registryFlag, "registry", "", "CUE registry URL (env: OPM_REGISTRY)")
	rootCmd.PersistentFlags().BoolVar(&timestampsFlag, "timestamps", true, "Show timestamps in log output")

	// Add subcommands — sub-packages receive *config.GlobalConfig for dependency injection.
	rootCmd.AddCommand(NewVersionCmd(&cfg))
	rootCmd.AddCommand(cmdmodule.NewModuleCmd(&cfg))
	rootCmd.AddCommand(cmdcatalog.NewCatalogCmd(&cfg))
	rootCmd.AddCommand(cmdconfig.NewConfigCmd(&cfg))
	rootCmd.AddCommand(cmdinstance.NewInstanceCmd(&cfg))
	rootCmd.AddCommand(cmdcontroller.NewControllerCmd(&cfg))
	rootCmd.AddCommand(cmdplatform.NewPlatformCmd(&cfg))
	rootCmd.AddCommand(cmdregistry.NewRegistryCmd(&cfg))

	return rootCmd
}

// initializeConfig sets up logging and loads configuration into cfg.
func initializeConfig(cmd *cobra.Command, cfg *config.GlobalConfig, configFlag, registryFlag string, verboseFlag, timestampsFlag bool) error {
	// Set raw flag values on cfg before loading
	cfg.Flags = config.GlobalFlags{
		Config:     configFlag,
		Registry:   registryFlag,
		Verbose:    verboseFlag,
		Timestamps: timestampsFlag,
	}

	// Load configuration — sets cfg.ConfigPath, cfg.Registry, cfg.Kubernetes,
	// cfg.Log, cfg.CueContext based on flag > env > config precedence (single
	// pass; no providers — enhancement 0006).
	err := config.Load(cfg, config.LoaderOptions{
		RegistryFlag: registryFlag,
		ConfigFlag:   configFlag,
	})
	if err != nil {
		// Config file exists but is invalid - fail immediately
		// If config doesn't exist, Load returns defaults (no error)
		return fmt.Errorf("configuration error: %w", err)
	}

	// Build LogConfig with precedence: flag > config > default(true)
	logCfg := output.LogConfig{
		Verbose: verboseFlag,
	}

	// Resolve timestamps: flag (if explicitly set) > config > default (nil = true)
	if cmd.Flags().Changed("timestamps") {
		logCfg.Timestamps = output.BoolPtr(timestampsFlag)
	} else if cfg.Log.Timestamps != nil {
		logCfg.Timestamps = cfg.Log.Timestamps
	}
	// else: nil means SetupLogging defaults to true

	output.SetupLogging(logCfg)

	// Log base config resolution at DEBUG level
	if verboseFlag {
		output.Debug("initializing CLI",
			"config", cfg.ConfigPath,
			"registry", cfg.Registry,
		)
	}

	return nil
}
