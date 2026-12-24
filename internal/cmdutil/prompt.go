package cmdutil

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/output"
	"github.com/open-platform-model/cli/internal/publish"
)

// StdinReader returns the command's input and whether it may be prompted:
// an injected reader (tests) always may; the process stdin only when it is a
// terminal.
func StdinReader(c *cobra.Command) (io.Reader, bool) {
	in := c.InOrStdin()
	if f, ok := in.(*os.File); ok && f == os.Stdin {
		return in, term.IsTerminal(int(os.Stdin.Fd()))
	}
	return in, true
}

// PromptLine prints prompt on standard error and reads one trimmed line
// from r. what names the answer in a read error ("module path").
//
// It reads byte by byte and never past the newline, so consecutive prompts
// on one reader each get their own line.
func PromptLine(r io.Reader, prompt, what string) (string, error) {
	output.Prompt(prompt)
	var line strings.Builder
	buf := make([]byte, 1)
	for {
		n, err := r.Read(buf)
		if n == 1 {
			if buf[0] == '\n' {
				return strings.TrimSpace(line.String()), nil
			}
			line.WriteByte(buf[0])
		}
		if err != nil {
			return "", fmt.Errorf("reading %s: %w", what, err)
		}
	}
}

// RefusalCode is the exit code of a refusal: 5 when it says that what was
// asked for is not published, else 2.
func RefusalCode(r publish.Refusal) int {
	if r.Missing {
		return opmexit.ExitNotFound
	}
	return opmexit.ExitValidationError
}

// Refuse prints one refusal through the house funnel and exits with its
// RefusalCode.
func Refuse(r publish.Refusal) error {
	PrintRefusals([]publish.Refusal{r})
	return &opmexit.ExitError{
		Code:    RefusalCode(r),
		Err:     errors.New(r.Headline),
		Printed: true,
	}
}

// ValidationError is a plain exit-2 error with a hint.
func ValidationError(msg, hint string) error {
	return &opmexit.ExitError{
		Code: opmexit.ExitValidationError,
		Err:  fmt.Errorf("%s\n  %s", msg, hint),
	}
}
