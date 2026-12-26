package cmdutil

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/open-platform-model/cli/internal/findings"

	"cuelang.org/go/mod/modfile"
	"github.com/spf13/cobra"

	liberrors "github.com/open-platform-model/library/opm/errors"

	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/cuemod"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/publish"
	"github.com/open-platform-model/cli/pkg/loader"
)

// rateLimited is what every command says of a registry that limits the rate of
// requests: it is no login problem.
const rateLimited = "the registry is limiting the rate of requests; try again later"

// corruptDownload is what every command says of a download that does not
// match its digest.
const corruptDownload = "the download from the registry is corrupt: what arrived does not match its digest\n" +
	"  Try again. If it fails again, check the registry and any proxy in front of it."

// FetchFailure maps a failed load that a registry is the cause of to its exit
// error, and returns nil for every other failure, which the caller reports as
// its own. modules are the module paths the load may have fetched; they name
// the registry host to log in to, and tell a refused registry apart from a
// module that nothing publishes. Exit codes: 2 when no registry is
// configured, 3 when the registry cannot be reached, fails, limits the rate or
// sends corrupt content, 4 when it refuses the caller, 5 when it does not hold what was
// asked for.
func FetchFailure(ctx context.Context, cfg *config.GlobalConfig, err error, modules ...string) error {
	if err == nil {
		return nil
	}
	var exitErr *opmexit.ExitError
	if errors.As(err, &exitErr) {
		return exitErr
	}
	// A refused or ill-typed value is no registry failure, whatever its text
	// says, and its text is not printed.
	if valueFailure(err) {
		return nil
	}
	if cuemod.IsCorruptDownload(err) {
		return &opmexit.ExitError{Code: opmexit.ExitConnectivityError, Err: fmt.Errorf("%s\n  %w", corruptDownload, err)}
	}

	// Only a module that the error names is asked about: a refusal of another
	// one says nothing about this failure.
	named := namedIn(err, modules)
	classified := liberrors.Classify(err)
	var resolutionErr *liberrors.ResolutionError
	if errors.As(classified, &resolutionErr) {
		// An import that nothing provides is also what a refused listing
		// looks like.
		return DeniedError(ctx, cfg, err, named...)
	}
	var fetchErr *liberrors.FetchError
	if !errors.As(classified, &fetchErr) {
		return nil
	}
	if noReg := NoRegistryError(cfg, "fetching from the registry", err); noReg != nil {
		return noReg
	}
	switch fetchErr.Kind {
	case liberrors.FetchUnauthorized:
		if cuemod.IsRateLimited(err) {
			return &opmexit.ExitError{Code: opmexit.ExitConnectivityError, Err: fmt.Errorf("%s: %w", rateLimited, err)}
		}
		return &opmexit.ExitError{Code: opmexit.ExitPermissionDenied, Err: fmt.Errorf("the registry refused the credentials: %w\n  %s",
			err, config.RegistryLoginHint(refusingHosts(ctx, cfg, fetchErr.Coordinate, named, modules)...))}
	case liberrors.FetchNotFound:
		if denied := DeniedError(ctx, cfg, err, named...); denied != nil {
			return denied
		}
		return &opmexit.ExitError{Code: opmexit.ExitNotFound, Err: fmt.Errorf("the registry does not hold what was asked for: %w", err)}
	case liberrors.FetchUnreachable:
		return &opmexit.ExitError{Code: opmexit.ExitConnectivityError, Err: fmt.Errorf("cannot reach the registry: %w", err)}
	case liberrors.FetchOther:
	}
	return &opmexit.ExitError{Code: opmexit.ExitConnectivityError, Err: fmt.Errorf("the registry request failed: %w", err)}
}

// DeniedError is the exit error for the first of modules whose registry
// refuses to list it, and nil when none does: 4, or 3 for a rate limit. A
// command asks it after a lookup came back empty, before it says that nothing
// is published. cause is the failure that led here, nil for an empty lookup;
// it stays in the message.
func DeniedError(ctx context.Context, cfg *config.GlobalConfig, cause error, modules ...string) error {
	if cfg == nil || !config.RegistryConfigured(cfg.Registry) {
		return nil
	}
	for _, path := range modules {
		listing := publish.ProbeListing(ctx, cfg.Registry, path)
		if !listing.Refused {
			continue
		}
		code := opmexit.ExitPermissionDenied
		text := fmt.Sprintf("the registry refused access to %s: your login may not read it, or nothing is published under this path\n"+
			"  The registry answered: %s", path, listing.Answer)
		next := "\n  " + config.RegistryLoginHint(publish.RegistryHost(cfg.Registry, path))
		if listing.RateLimited {
			code = opmexit.ExitConnectivityError
			text = fmt.Sprintf("%s\n  The registry answered: %s", rateLimited, listing.Answer)
			next = ""
		}
		if cause != nil {
			return &opmexit.ExitError{Code: code, Err: fmt.Errorf("%s\n  %w%s", text, cause, next)}
		}
		return &opmexit.ExitError{Code: code, Err: errors.New(text + next)}
	}
	return nil
}

// namedIn is the modules whose path err names, as a whole path or as the
// start of a package path below it.
func namedIn(err error, modules []string) []string {
	text := err.Error()
	var named []string
	for _, module := range modules {
		path, _, _ := strings.Cut(module, "@")
		for from := 0; path != ""; {
			at := strings.Index(text[from:], path)
			if at < 0 {
				break
			}
			start, end := from+at, from+at+len(path)
			from = end
			if (start == 0 || !inPath(text[start-1]) || text[start-1] == '/') &&
				(end == len(text) || !inPath(text[end]) || text[end] == '/') {
				named = append(named, module)
				break
			}
		}
	}
	return named
}

// inPath reports a byte that can continue a module path.
func inPath(c byte) bool {
	return c == '/' || c == '.' || c == '-' || c == '_' ||
		(c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

// refusingHosts is the registry hosts to log in to after a refused fetch: the
// host of the module that failed where the failure names it, else that of the
// dependency whose registry refuses to be listed, else every host the
// dependencies are routed to.
func refusingHosts(ctx context.Context, cfg *config.GlobalConfig, coordinate string, named, modules []string) []string {
	if cfg == nil {
		return nil
	}
	if coordinate != "" {
		named = []string{coordinate}
	}
	if hosts := hostsOf(cfg, named); len(hosts) == 1 {
		return hosts
	}
	all := hostsOf(cfg, modules)
	if len(all) < 2 {
		return all
	}
	for _, path := range modules {
		if publish.RefusesListing(ctx, cfg.Registry, path) {
			return []string{publish.RegistryHost(cfg.Registry, path)}
		}
	}
	return all
}

// hostsOf is the registry hosts modules are routed to, each once.
func hostsOf(cfg *config.GlobalConfig, modules []string) []string {
	var hosts []string
	for _, path := range modules {
		if h := publish.RegistryHost(cfg.Registry, path); h != "" && !slices.Contains(hosts, h) {
			hosts = append(hosts, h)
		}
	}
	return hosts
}

// Dependencies lists the module paths the cue.mod/module.cue at or above dir
// depends on, sorted. A tree with no readable module file gives none.
func Dependencies(dir string) []string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil
	}
	root := loader.ModuleRootFrom(abs)
	if root == "" {
		return nil
	}
	name := filepath.Join(root, "cue.mod", "module.cue")
	data, err := os.ReadFile(name)
	if err != nil {
		return nil
	}
	mf, err := modfile.ParseNonStrict(data, name)
	if err != nil {
		return nil
	}
	paths := make([]string, 0, len(mf.Deps))
	for path := range mf.Deps {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	return paths
}

// RequirePath refuses a file or directory the user named that does not exist
// (exit 5). what names it ("module directory", "values file"). Any other stat
// failure is left to the read that follows.
func RequirePath(what, path string) error {
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return &opmexit.ExitError{Code: opmexit.ExitNotFound, Err: fmt.Errorf("%s %q not found", what, path)}
	}
	return nil
}

// CommandContext is c's context, or the background one for a command run
// without one.
func CommandContext(c *cobra.Command) context.Context {
	if ctx := c.Context(); ctx != nil {
		return ctx
	}
	return context.Background()
}

// valueFailure reports that err is about the values or the fields of the
// user's input.
func valueFailure(err error) bool {
	if !findings.FromKernel(err) {
		return false
	}
	for _, f := range liberrors.Explain(err).Findings {
		switch f.Kind {
		case liberrors.FindingUnknownField, liberrors.FindingWrongType, liberrors.FindingOutOfBounds,
			liberrors.FindingPattern, liberrors.FindingConflict, liberrors.FindingMissing:
			return true
		case liberrors.FindingOther, liberrors.FindingRegistry, liberrors.FindingPlatform:
		}
	}
	return false
}
