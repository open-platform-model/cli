package errors

import (
	"fmt"
	"path/filepath"
	"strings"

	cueerrors "cuelang.org/go/cue/errors"
)

// GroupedErrorsFromError extracts the CUE errors carried by any error
// (including wrapped ones such as fmt.Errorf("...: %w", cueErr)) and groups
// them by message. Each GroupedError holds the message and all distinct
// source positions (primary + contributing) that report it, so conflicts
// between multiple files appear as a single entry with multiple locations.
// The kernel's values validation returns exactly such a tree.
//
// Returns nil if no CUE error information can be extracted.
//
// Deprecated: the cli no longer uses it. It quotes the values that CUE's
// messages hold, secrets among them. Use errors.Explain of
// github.com/open-platform-model/library/opm/errors.
func GroupedErrorsFromError(err error) []GroupedError {
	if err == nil {
		return nil
	}
	return groupCUEErrors(err)
}

// groupCUEErrors walks the CUE error tree obtained from err and groups
// errors by message, collecting all source positions (primary +
// contributing via InputPositions) per group.
func groupCUEErrors(err error) []GroupedError {
	cueErrs := cueerrors.Errors(err)
	if len(cueErrs) == 0 {
		return nil
	}

	// groupOrder preserves insertion order of first-seen message/path pairs.
	type groupKey struct {
		msg  string
		path string
	}
	var groupOrder []groupKey
	groupMap := make(map[groupKey]*GroupedError)

	for _, ce := range cueErrs {
		path := normalizeCUEPath(ce.Path())

		format, args := ce.Msg()
		msg := formatMessage(format, args)

		// Skip disjunction summary lines — they add noise without actionable info.
		// CUE gives the summary line no type of its own, so its text is the
		// only signal. The filter drops a display line and decides no
		// answer; it is one of the named text matches TestNoErrorTextMatch
		// allows.
		if strings.Contains(msg, "errors in empty disjunction") {
			continue
		}

		// The filter above reads only the outermost message, so a cause
		// never drops the error that wraps it.
		msg = withCause(ce, msg)

		key := groupKey{msg: msg, path: path}
		ge, exists := groupMap[key]
		if !exists {
			ge = &GroupedError{Message: msg}
			groupMap[key] = ge
			groupOrder = append(groupOrder, key)
		}

		// Collect all positions: primary + contributing (e.g. both sides of a
		// conflict). cueerrors.Positions returns Position() + InputPositions()
		// deduped and sorted.
		seen := make(map[string]bool, len(ge.Locations))
		for _, loc := range ge.Locations {
			seen[fmt.Sprintf("%s:%d:%d", loc.File, loc.Line, loc.Column)] = true
		}
		for _, pos := range cueerrors.Positions(ce) {
			if !pos.IsValid() {
				continue
			}
			file := filepath.Base(pos.Filename())
			locKey := fmt.Sprintf("%s:%d:%d", file, pos.Line(), pos.Column())
			if seen[locKey] {
				continue
			}
			seen[locKey] = true
			ge.Locations = append(ge.Locations, ErrorLocation{
				File:   file,
				Line:   pos.Line(),
				Column: pos.Column(),
				Path:   path,
			})
		}

		// If no valid position existed, record a position-less location so the
		// error message is still surfaced.
		if len(ge.Locations) == 0 {
			ge.Locations = append(ge.Locations, ErrorLocation{Path: path})
		}
	}

	out := make([]GroupedError, 0, len(groupOrder))
	for _, key := range groupOrder {
		out = append(out, *groupMap[key])
	}
	return out
}

// formatMessage formats what Msg of a CUE error returns. It is the message of
// that error alone, without the errors it wraps.
func formatMessage(format string, args []any) string {
	if len(args) == 0 {
		return format
	}
	return fmt.Sprintf(format, args...)
}

// withCause appends to msg, the own message of ce, the messages of the errors
// ce wraps: Msg holds only the outermost one. The path is left out, because
// it is shown with each location. A CUE error that formats its cause into its
// own message (some embed failures do) holds that error as an argument, and
// does not get it a second time.
func withCause(ce cueerrors.Error, msg string) string {
	cause := cueerrors.Unwrap(ce)
	if cause == nil {
		return msg
	}
	_, args := ce.Msg()
	for _, arg := range args {
		if argErr, ok := arg.(error); ok && cueerrors.Is(argErr, cause) {
			return msg
		}
	}

	var rest string
	// A direct assertion, not As: a plain error that wraps a CUE error
	// prints its own text.
	if inner, ok := cause.(cueerrors.Error); ok { //nolint:errorlint // As would drop the text of a plain wrapper
		rest = withCause(inner, formatMessage(inner.Msg()))
	} else {
		rest = cause.Error()
	}

	switch {
	case msg == "":
		return rest
	case rest == "":
		return msg
	default:
		return msg + ": " + rest
	}
}

func normalizeCUEPath(parts []string) string {
	if len(parts) == 0 {
		return ""
	}

	path := strings.Join(parts, ".")
	path = strings.TrimPrefix(path, "#module.#config.")
	path = strings.TrimPrefix(path, "#module.#config")
	path = strings.TrimPrefix(path, "#config.")
	path = strings.TrimPrefix(path, "#config")
	path = strings.TrimPrefix(path, ".")
	if path == "" {
		return "values"
	}
	if strings.HasPrefix(path, "values.") || path == "values" {
		return path
	}
	return "values." + path
}
