package cmdutil

import (
	"errors"
	"fmt"

	"github.com/open-platform-model/cli/internal/findings"
	"github.com/open-platform-model/cli/internal/output"
	pkgerrors "github.com/open-platform-model/cli/pkg/errors"
)

// PrintValidationError prints a render or validation error. A ValidationError
// with details keeps its own form. An error of the kernel or of CUE is printed
// as its findings, never as its text, which can quote a secret. Every other
// error is one key-value log line.
func PrintValidationError(msg string, err error) {
	PrintRelocated(msg, err, nil)
}

// PrintRelocated is PrintValidationError with the positions of each finding
// passed through relocate.
func PrintRelocated(msg string, err error, relocate findings.Relocate) {
	var explained *findings.ExplainedError
	if errors.As(err, &explained) {
		explained.Print()
		return
	}

	var valErr *pkgerrors.ValidationError
	if errors.As(err, &valErr) && valErr.Details != "" {
		output.Error(fmt.Sprintf("%s: %s", msg, valErr.Message))
		output.Details(valErr.Details)
		return
	}

	if findings.FromKernel(err) {
		findings.New(msg, err, relocate).Print()
		return
	}

	output.Error(msg, "error", err)
}
