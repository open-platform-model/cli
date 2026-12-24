package cmdutil

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/mod/semver"

	"github.com/open-platform-model/cli/internal/cueedit"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/output"
	"github.com/open-platform-model/cli/internal/publish"
)

// RunVersionSet is the shared body of `opm module version set` and
// `opm catalog version set`: rewrite identity/identity.cue's Version in
// place, idempotently and offline (enhancement 0011). Setting the already-declared
// version touches nothing — no write, no mtime change — and reports the no-op
// as success; both outcomes exit 0. A structurally non-conformant identity
// file is refused (exit 2) through the standard funnel, pointing at the
// kind's own full-conformance check — `opm module vet` for modules,
// `opm catalog publish --dry-run` for catalogs (no catalog vet exists, by
// cli-catalog-gates' recorded scope call). No registry I/O ever happens here
// — type-level defects are that next command's to catch.
func RunVersionSet(kind publish.Kind, version string, pathArgs []string) error {
	dir := ResolveModulePath(pathArgs)
	if err := RequirePath(string(kind)+" directory", dir); err != nil {
		return err
	}

	if err := cueedit.CheckVersion(version); err != nil {
		return &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: err}
	}

	if err := checkVersionMajor(dir, version); err != nil {
		return &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: err}
	}

	// The pre-read only supplies the message's old value; whether anything
	// was written is the writer's own verdict, so the no-op decision has one
	// home (cueedit's byte comparison) instead of a second copy here.
	if _, err := os.Stat(filepath.Join(dir, "identity", "identity.cue")); errors.Is(err, os.ErrNotExist) {
		return &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: fmt.Errorf(
			"%s is not a %s: it has no identity/identity.cue\n  Pass the %s directory:  opm %s version set %s <dir>",
			absOrSelf(dir), kind, kind, kind, version)}
	}

	current, _, err := cueedit.ReadIdentityVersion(dir)
	if err != nil {
		return versionSetError(kind, err)
	}

	changed, err := cueedit.SetIdentityVersion(dir, version)
	if err != nil {
		return versionSetError(kind, err)
	}
	switch {
	case !changed:
		output.Info(fmt.Sprintf("Version already %s; identity/identity.cue untouched", version))
	case current == "":
		output.Info(output.FormatCheckmark(fmt.Sprintf("Set %s version %s (identity/identity.cue)", kind, version)))
	default:
		output.Info(output.FormatCheckmark(fmt.Sprintf("Set %s version %s -> %s (identity/identity.cue)", kind, current, version)))
	}
	return nil
}

// checkVersionMajor refuses a version outside the major that the declared
// module path names, which vet and publish would refuse. An identity that
// states no readable ModulePath is left to the writer and to those commands.
func checkVersionMajor(dir, version string) error {
	modulePath, err := cueedit.ReadIdentityModulePath(dir)
	if err != nil {
		return nil //nolint:nilerr // the writer reports a shape mismatch
	}
	_, major, ok := strings.Cut(modulePath, "@")
	if !ok || semver.Major("v"+version) == major {
		return nil
	}
	return fmt.Errorf("version %s is not within the major of %s: set a %s.x.y version, or move the path to its next major first",
		version, modulePath, strings.TrimPrefix(major, "v"))
}

// versionSetError maps writer failures to exit codes: an identity shape
// mismatch is a refusal (2) printed through the refusal funnel — the message
// already names the file and the path element it failed to find — and
// anything else is unexpected (1).
func versionSetError(kind publish.Kind, err error) error {
	if errors.Is(err, cueedit.ErrIdentityShape) {
		PrintRefusals([]publish.Refusal{versionSetRefusal(kind, err)})
		return &opmexit.ExitError{
			Code:    opmexit.ExitValidationError,
			Err:     err,
			Printed: true,
		}
	}
	return &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: err}
}

// versionSetRefusal frames a shape mismatch as a refusal whose action names
// the kind's own full-conformance check — a module has `opm module vet`; a
// catalog has no vet (cli-catalog-gates' recorded scope call), so the check
// that runs its full identity conformance is the publish dry run.
func versionSetRefusal(kind publish.Kind, err error) publish.Refusal {
	action := "Fix the identity package, then check full conformance:  opm module vet"
	if kind == publish.KindCatalog {
		action = "Fix the identity package, then check full conformance:  opm catalog publish --dry-run"
	}
	return publish.Refusal{
		Headline:    err.Error(),
		Consequence: "Nothing was written.",
		Action:      action,
	}
}
