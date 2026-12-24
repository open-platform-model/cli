package config

import (
	"path/filepath"
	"strings"
)

// IsDefaultConfigPath reports whether path is ~/.opm/config.cue.
func IsDefaultConfigPath(path string) bool {
	paths, err := DefaultPaths()
	if err != nil {
		return false
	}
	abs, err := filepath.Abs(path)
	return err == nil && abs == filepath.Clean(paths.ConfigFile)
}

// HintCommand is a command for a hint: command, with the --config the user
// gave, so that running the hint as printed works on the same file.
func HintCommand(command, configFlag string) string {
	if configFlag == "" {
		return command
	}
	if strings.ContainsAny(configFlag, " \t'\"$`\\") {
		configFlag = "'" + strings.ReplaceAll(configFlag, "'", `'\''`) + "'"
	}
	return command + " --config " + configFlag
}
