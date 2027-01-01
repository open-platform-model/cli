// Package output provides terminal output utilities.
package output

import (
	"fmt"
	"io"
	"os"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/log"
)

// LogConfig holds configuration for the logger.
type LogConfig struct {
	// Verbose enables debug-level logging, timestamps, and caller info.
	Verbose bool

	// Timestamps controls timestamp display. Nil means use default (true).
	// When Verbose is true, timestamps are forced on regardless.
	Timestamps *bool
}

// Logger is the global logger instance.
// Initialized with default options; call SetupLogging to configure.
var logger = newLogger(os.Stderr, log.Options{
	ReportTimestamp: true,
	ReportCaller:    false,
	TimeFormat:      "15:04:05",
})

// unprobed hides from charmbracelet/log that its writer is a terminal.
type unprobed struct{ io.Writer }

// Write writes one record, in the plain words of Plain.
func (u unprobed) Write(record []byte) (int, error) {
	if _, err := io.WriteString(u.Writer, Plain(string(record))); err != nil {
		return 0, err
	}
	return len(record), nil
}

// newLogger builds a logger on w that asks the terminal nothing. Given a
// terminal, charmbracelet/log queries its foreground and background colors
// and waits up to ten seconds for a terminal that does not answer, although
// no style here reads either. The color profile is still the one of w: it
// comes from the environment (TERM, NO_COLOR, CI) alone.
func newLogger(w io.Writer, opts log.Options) *log.Logger {
	l := log.NewWithOptions(unprobed{w}, opts)
	l.SetColorProfile(lipgloss.NewRenderer(w).ColorProfile())
	return l
}

// SetupLogging configures the global logger based on the provided config.
func SetupLogging(cfg LogConfig) {
	level := log.InfoLevel
	if cfg.Verbose {
		level = log.DebugLevel
	}

	// Resolve timestamps: verbose forces on, otherwise flag/config/default(true).
	showTimestamps := true
	if cfg.Timestamps != nil {
		showTimestamps = *cfg.Timestamps
	}
	if cfg.Verbose {
		showTimestamps = true
	}

	logger = newLogger(os.Stderr, log.Options{
		Level:           level,
		ReportTimestamp: showTimestamps,
		ReportCaller:    cfg.Verbose,
		TimeFormat:      "15:04:05",
	})
}

// IsVerbose reports whether the logger runs at debug level — the invocation's
// --verbose flag, which SetupLogging maps to the level. Output paths with no
// verbose option in reach (a render refusal has no result to show through
// ShowOutputOpts) read the setting here rather than threading a flag.
func IsVerbose() bool {
	return logger.GetLevel() <= log.DebugLevel
}

// InstanceLogger returns a child logger scoped to a instance name.
// The prefix renders as: m:<name>:
// with dim "m:" and cyan instance name. The trailing ":" is appended
// automatically by charmbracelet/log's prefix renderer.
func InstanceLogger(name string) *log.Logger {
	prefix := fmt.Sprintf("%s%s",
		styleDim.Render("m:"),
		StyleNoun(name),
	)

	return logger.WithPrefix(prefix)
}

// Debug logs a debug message.
func Debug(msg string, keyvals ...interface{}) {
	logger.Debug(msg, keyvals...)
}

// Info logs an info message.
func Info(msg string, keyvals ...interface{}) {
	logger.Info(msg, keyvals...)
}

// Warn logs a warning message.
func Warn(msg string, keyvals ...interface{}) {
	logger.Warn(msg, keyvals...)
}

// Error logs an error message.
func Error(msg string, keyvals ...interface{}) {
	logger.Error(msg, keyvals...)
}

// Print prints a message to stdout without any formatting.
func Print(msg string) {
	os.Stdout.WriteString(msg)
}

// Println prints a message to stdout with a newline.
func Println(msg string) {
	os.Stdout.WriteString(msg + "\n")
}

// Details prints supplementary multi-line content to stderr.
// Use for structured error details (e.g. CUE validation output)
// that don't fit the key-value log format.
func Details(msg string) {
	fmt.Fprintln(os.Stderr)
	fmt.Fprintln(os.Stderr, msg)
}

// DetailLine prints one line of supplementary content to stderr.
func DetailLine(msg string) {
	fmt.Fprintln(os.Stderr, msg)
}

// Prompt prints an interactive prompt to stderr (no newline).
// Use for user input prompts like confirmation dialogs.
func Prompt(msg string) {
	os.Stderr.WriteString(msg)
}

// BoolPtr returns a pointer to a bool value. Convenience for LogConfig.Timestamps.
func BoolPtr(b bool) *bool {
	return &b
}

// SetLogWriter redirects the logger output to the specified writer.
// Preserves the current log level. Intended for testing.
func SetLogWriter(w io.Writer) {
	logger = newLogger(w, log.Options{
		Level:           logger.GetLevel(),
		ReportTimestamp: false,
		ReportCaller:    false,
		TimeFormat:      "15:04:05",
	})
}
