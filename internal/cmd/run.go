package cmd

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	opmexit "github.com/open-platform-model/cli/internal/exit"
)

// Run executes the root command with args and returns the process exit code.
// An error that carries an exit code decides it. Any other error exits 1:
// that covers cobra's usage errors (unknown command, unknown flag, wrong
// number of arguments), which never carry a code. An error is printed on
// stderr unless the command layer already printed it.
func Run(args []string, stderr io.Writer) int {
	return exitCode(newRunnableRoot(args).Execute(), stderr)
}

// newRunnableRoot builds the command tree as Run executes it on args.
func newRunnableRoot(args []string) *cobra.Command {
	rootCmd := NewRootCmd()
	rootCmd.SetArgs(args)
	// Cobra adds "completion" only as it runs; it is a group like the others.
	rootCmd.InitDefaultCompletionCmd(args...)
	refuseUnknownSubcommands(rootCmd)
	// A group runs only to refuse a word it does not know, so its help does
	// not offer the bare form. The template is inherited by every command.
	rootCmd.SetUsageTemplate(strings.Replace(rootCmd.UsageTemplate(),
		"{{if .Runnable}}", "{{if and .Runnable (not .HasAvailableSubCommands)}}", 1))
	return rootCmd
}

// exitCode maps the error of a command run to the process exit code and
// prints it on stderr when nothing printed it yet.
func exitCode(err error, stderr io.Writer) int {
	if err == nil {
		return opmexit.ExitSuccess
	}

	var exitErr *opmexit.ExitError
	if errors.As(err, &exitErr) {
		if !exitErr.Printed {
			fmt.Fprintln(stderr, err)
		}
		return exitErr.Code
	}
	fmt.Fprintln(stderr, err)
	return opmexit.ExitGeneralError
}
