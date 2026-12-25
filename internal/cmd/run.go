package cmd

import (
	"errors"
	"fmt"
	"io"
	"runtime/debug"
	"strings"

	"github.com/spf13/cobra"

	"github.com/open-platform-model/cli/internal/config"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/findings"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
)

// Run executes the root command with args and returns the process exit code.
// An error that carries an exit code decides it. Any other error exits 1:
// that covers cobra's usage errors (unknown command, unknown flag, wrong
// number of arguments), which never carry a code. An error is printed on
// stderr unless the command layer already printed it.
func Run(args []string, stderr io.Writer) int {
	return runRecovered(newRunnableRoot(args), stderr)
}

// runRecovered executes root and turns a panic into one sentence and the general exit
// code. The CUE evaluator can panic on some input; the trace says nothing to
// a user and can quote values, so only --verbose prints it.
func runRecovered(root *cobra.Command, stderr io.Writer) (code int) {
	defer func() {
		cause := recover()
		if cause == nil {
			return
		}
		code = opmexit.ExitGeneralError
		fmt.Fprintln(stderr, "opm stopped on an internal error, in opm or in the CUE evaluator; run the command again with --verbose for the trace to report")
		if verbose, err := root.PersistentFlags().GetBool("verbose"); err == nil && verbose {
			fmt.Fprintf(stderr, "panic: %v\n%s\n", cause, debug.Stack())
		}
	}()
	return exitCode(root.Execute(), stderr)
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

	code, printed := opmexit.ExitGeneralError, false
	var exitErr *opmexit.ExitError
	if errors.As(err, &exitErr) {
		code, printed = exitErr.Code, exitErr.Printed
	}
	if !printed {
		fmt.Fprintln(stderr, output.Plain(message(err, code)))
	}
	var unreachable *kubernetes.UnreachableError
	if errors.As(err, &unreachable) {
		fmt.Fprintln(stderr, kubernetes.UnreachableHint)
	}
	return code
}

// message is what an error that nothing printed yet says. An error of the
// kernel or of CUE says its findings, never its text, which can quote a
// secret. A registry failure keeps the words the command gave it.
func message(err error, code int) string {
	var explained *findings.ExplainedError
	var noRegistry *config.NoRegistryError
	verdict := code == opmexit.ExitValidationError || code == opmexit.ExitGeneralError
	if !verdict || errors.As(err, &explained) || errors.As(err, &noRegistry) || !findings.FromKernel(err) {
		return err.Error()
	}
	return findings.New("the command failed", err, nil).Error()
}
