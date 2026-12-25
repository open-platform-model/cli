package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"cuelang.org/go/cue/parser"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/fsatomic"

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

An existing config file is refused unless --force is given. --force saves the
old content beside it as <file>.bak (or <file>.bak.1, .bak.2, ...) before it
writes. A file named by --config or OPM_CONFIG is replaced only when it is an
opm config: it has the package clause "config" or the header
"// OPM CLI Configuration". A linked config file is written where the link
points.

The config path is resolved using precedence:
  --config flag > OPM_CONFIG env > ~/.opm/config.cue

Init writes no platform. A render resolves its platform from --platform
<dir>, else the cluster's Platform, else a platform generated from the
render's own dependency pins. An existing ~/.opm/platform/ from an earlier
release is left untouched and no longer read; pass it with
--platform ~/.opm/platform to keep rendering against it.

A data-only platform.cue beside the default config file, from an earlier
release, is left where it is: no command reads it, and you can delete it.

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
		"Overwrite an existing opm configuration; keeps a .bak copy")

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

	info, statErr := os.Stat(configFile)
	exists := statErr == nil
	if !exists {
		info = nil
	}
	if statErr != nil && !errors.Is(statErr, fs.ErrNotExist) {
		return permissionError("could not check "+configFile, statErr)
	}
	if exists && !force {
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

	backup, err := writeConfig(configFile, info)
	if err != nil {
		return err
	}

	output.Println(output.FormatCheckmark("Configuration initialized at " + configDir))
	output.Println("")
	output.Println("Created files:")
	output.Println("  " + configFile)
	if backup != "" {
		output.Println("")
		output.Println("Previous content saved to " + backup)
	}
	// Beside a named config file a platform.cue is the user's own.
	if legacy := config.LegacyPlatformFilePath(configFile); config.IsDefaultConfigPath(configFile) && fileExists(legacy) {
		output.Println("")
		output.Println(output.FormatNotice(legacyPlatformNotice(legacy)))
	}
	output.Println("")
	output.Println("Validate with: " + config.HintCommand("opm config vet", configFlag))

	return nil
}

// writeConfig puts the default config at path. info describes the file that is
// there and is to be replaced, nil when there is none. It returns the path of
// the copy it saved of the old content, "" when it saved none.
func writeConfig(path string, info fs.FileInfo) (string, error) {
	// The file behind a link is the one to write; the link stays.
	target, err := fsatomic.Resolve(path)
	if err != nil {
		return "", permissionError("could not resolve "+path, err)
	}
	var old []byte
	if info != nil {
		if old, err = readReplaceableConfig(path, info); err != nil {
			return "", err
		}
	}

	// Create directories with secure permissions (0700)
	for _, dir := range []string{filepath.Dir(path), filepath.Dir(target)} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return "", permissionError("could not create "+dir, err)
		}
	}

	content := []byte(config.DefaultConfigTemplate)
	backup := ""
	if info != nil {
		if bytes.Equal(old, content) {
			return "", nil
		}
		if backup, err = saveBackup(path, old); err != nil {
			return "", permissionError("could not save a copy of "+path, err)
		}
	}
	// A new config.cue gets secure permissions (0600)
	if err := fsatomic.WriteFile(target, content, 0o600); err != nil {
		return "", permissionError("could not write "+path, err)
	}
	return backup, nil
}

// readReplaceableConfig reads the existing config file that --force is to
// replace, and refuses a file that must stay. At the default path anything may
// be replaced, so that a broken config can be repaired. A file the user named
// may be a file of something else, so it must show that it is an opm config.
func readReplaceableConfig(path string, info fs.FileInfo) ([]byte, error) {
	refuse := func(message string) error {
		return &opmexit.ExitError{
			Code: opmexit.ExitValidationError,
			Err: &oerrors.DetailError{
				Type:     "validation failed",
				Message:  message + "; nothing was changed",
				Location: path,
				Hint:     "Name another file, or move this one away",
				Cause:    oerrors.ErrValidation,
			},
		}
	}
	if !info.Mode().IsRegular() {
		return nil, refuse("the config path is no regular file")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, permissionError("could not read "+path, err)
	}
	if !config.IsDefaultConfigPath(path) && !isOPMConfig(data) {
		return nil, refuse("the file is not an opm config")
	}
	return data, nil
}

// isOPMConfig reports whether data has the header of a generated config or the
// package clause of a config. The clause is read alone, so a config that is
// broken further down still counts.
func isOPMConfig(data []byte) bool {
	first, _, _ := strings.Cut(string(data), "\n")
	if strings.TrimSuffix(first, "\r") == "// OPM CLI Configuration" {
		return true
	}
	f, err := parser.ParseFile("config.cue", data, parser.PackageClauseOnly)
	return err == nil && f.PackageName() == "config"
}

// saveBackup writes data to the first free name of <path>.bak, <path>.bak.1,
// <path>.bak.2, ... and returns it. No earlier copy is replaced.
func saveBackup(path string, data []byte) (string, error) {
	name := path + ".bak"
	for i := 1; ; i++ {
		err := fsatomic.CreateNew(name, data, 0o600)
		if !errors.Is(err, fs.ErrExist) {
			return name, err
		}
		name = fmt.Sprintf("%s.bak.%d", path, i)
	}
}

func permissionError(message string, err error) error {
	return &opmexit.ExitError{
		Code: opmexit.ExitPermissionDenied,
		Err:  oerrors.Wrap(oerrors.ErrPermission, message+": "+err.Error()),
	}
}

// fileExists reports whether anything is at path.
func fileExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// legacyPlatformNotice says what a data-only platform.cue of an earlier
// release is.
func legacyPlatformNotice(path string) string {
	return "No command reads " + path + "; you can delete it"
}

// overwriteHint says how to overwrite the config file that --config named, or
// the one in use when it named none.
func overwriteHint(configFlag string) string {
	if configFlag == "" {
		return "Use --force to overwrite existing configuration."
	}
	return "Run '" + config.HintCommand("opm config init", configFlag) + " --force' to overwrite it."
}
