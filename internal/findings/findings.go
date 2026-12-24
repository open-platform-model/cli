// Package findings prints a kernel or CUE error as the findings that the
// library reads from it: for each problem one sentence, the places in the
// user's own files and at most one place inside a module.
//
// The text of such an error is never printed: it can quote a secret value.
package findings

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	cueerrors "cuelang.org/go/cue/errors"

	liberrors "github.com/open-platform-model/library/opm/errors"
	"github.com/open-platform-model/library/opm/kernel"

	"github.com/open-platform-model/cli/internal/output"
)

// Relocate changes where a finding points, for a values source that is not a
// file of the user's.
type Relocate func(*liberrors.Finding)

// FromKernel reports whether err is an error of the kernel or of CUE, whose
// text must not be printed.
func FromKernel(err error) bool {
	if err == nil {
		return false
	}
	var (
		cueErr     cueerrors.Error
		render     *kernel.RenderError
		unresolved *liberrors.UnresolvedDemandsError
		unmatched  *liberrors.UnmatchedComponentsError
		over       *liberrors.OverSubscribedContractsError
		collision  *liberrors.ContractCollisionsError
		routable   *liberrors.NotRoutableError
		skew       *liberrors.SkewError
		tooOld     *liberrors.PlatformCoreTooOldError
		coreMajor  *liberrors.CoreMajorMismatchError
		noCore     *liberrors.ModuleCoreMissingError
		transform  *liberrors.TransformError
	)
	return errors.As(err, &cueErr) || errors.As(err, &render) || errors.As(err, &unresolved) ||
		errors.As(err, &unmatched) || errors.As(err, &over) || errors.As(err, &collision) ||
		errors.As(err, &routable) || errors.As(err, &skew) || errors.As(err, &tooOld) ||
		errors.As(err, &coreMajor) || errors.As(err, &noCore) || errors.As(err, &transform)
}

// ExplainedError is a kernel or CUE error whose message is its findings. It wraps
// the error, so that errors.Is and errors.As still reach it.
type ExplainedError struct {
	// Header says what failed.
	Header string

	relocate Relocate
	err      error
}

// Wrap is err under header: an *ExplainedError for an error of the kernel or CUE,
// else the plain wrap.
func Wrap(header string, err error) error {
	if !FromKernel(err) {
		return fmt.Errorf("%s: %w", header, err)
	}
	return New(header, err, nil)
}

// New is err as findings under header, whatever kind of error it is.
func New(header string, err error, relocate Relocate) *ExplainedError {
	return &ExplainedError{Header: header, relocate: relocate, err: err}
}

// Unwrap returns the explained error.
func (e *ExplainedError) Unwrap() error { return e.err }

// Error is the headline and the findings.
func (e *ExplainedError) Error() string {
	return e.Headline() + "\n\n" + e.Block()
}

// Headline is the header with the number of problems.
func (e *ExplainedError) Headline() string {
	x := liberrors.Explain(e.err)
	n, noun := len(x.Findings)+x.More, "issues"
	if n == 1 {
		noun = "issue"
	}
	return fmt.Sprintf("%s: %d %s", e.Header, n, noun)
}

// Block is the findings, one paragraph each.
func (e *ExplainedError) Block() string {
	x := liberrors.Explain(e.err)
	wd, err := os.Getwd()
	if err != nil {
		wd = ""
	}
	blocks := make([]string, 0, len(x.Findings)+1)
	for i := range x.Findings {
		f := x.Findings[i]
		if e.relocate != nil {
			e.relocate(&f)
		}
		withoutName(&f)
		var b strings.Builder
		b.WriteString(inDirectory(wd, f.String()))
		for _, p := range oneEachLine(f.Positions) {
			p.File = shorten(wd, p.File)
			b.WriteString("\n    > " + p.String())
		}
		if len(f.ModulePositions) > 0 {
			b.WriteString("\n    > " + f.ModulePositions[0].String())
		}
		blocks = append(blocks, b.String())
	}
	if x.More > 0 {
		blocks = append(blocks, fmt.Sprintf("and %d more", x.More))
	}
	return strings.Join(blocks, "\n\n")
}

// Print writes the headline to the log and the findings below it.
func (e *ExplainedError) Print() {
	output.Error(e.Headline())
	output.Details(e.Block())
}

// shorten is file relative to the working directory wd, when that is shorter
// and climbs at most one folder. A source that is no path stays as it is.
func shorten(wd, file string) string {
	if wd == "" || !filepath.IsAbs(file) {
		return file
	}
	rel, err := filepath.Rel(wd, file)
	if err != nil || len(rel) >= len(file) || strings.HasPrefix(rel, filepath.Join("..", "..")) {
		return file
	}
	return rel
}

// oneEachLine keeps one position for each line of a file: of a field and its
// value on one line, the later one, which is the value.
func oneEachLine(positions []liberrors.Position) []liberrors.Position {
	type line struct {
		file string
		line int
	}
	at := map[line]int{}
	out := make([]liberrors.Position, 0, len(positions))
	for _, p := range positions {
		key := line{p.File, p.Line}
		if i, ok := at[key]; ok {
			if p.Column > out[i].Column {
				out[i] = p
			}
			continue
		}
		at[key] = len(out)
		out = append(out, p)
	}
	return out
}

// inDirectory writes the files that a sentence names below the working
// directory wd without it.
func inDirectory(wd, sentence string) string {
	if wd == "" || wd == string(filepath.Separator) {
		return sentence
	}
	return strings.ReplaceAll(sentence, wd+string(filepath.Separator), "")
}
