package cmdutil

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"cuelang.org/go/mod/modfile"
	"github.com/spf13/cobra"

	liberrors "github.com/open-platform-model/library/opm/errors"

	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/cuemod"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/publish"
	"github.com/open-platform-model/cli/pkg/loader"
)

// corruptDownload is what every command says of a download that does not
// match its digest.
const corruptDownload = "the download from the registry is corrupt: what arrived does not match its digest\n" +
	"  Try again. If it fails again, check the registry and any proxy in front of it."

// FetchFailure maps a failed load that a registry is the cause of to its exit
// error, and returns nil for every other failure, which the caller reports as
// its own. modules are the module paths the load may have fetched; they name
// the registry host to log in to, and tell a refused registry apart from a
// module that nothing publishes. Exit codes: 2 when no registry is
// configured, 3 when the registry cannot be reached, fails or sends corrupt
// content, 4 when it refuses the caller, 5 when it does not hold what was
// asked for.
func FetchFailure(ctx context.Context, cfg *config.GlobalConfig, err error, modules ...string) error {
	if err == nil {
		return nil
	}
	var exitErr *opmexit.ExitError
	if errors.As(err, &exitErr) {
		return exitErr
	}
	if cuemod.IsCorruptDownload(err) {
		return &opmexit.ExitError{Code: opmexit.ExitConnectivityError, Err: fmt.Errorf("%s\n  %w", corruptDownload, err)}
	}

	classified := liberrors.Classify(err)
	var resolutionErr *liberrors.ResolutionError
	if errors.As(classified, &resolutionErr) {
		// An import that nothing provides is also what a refused listing
		// looks like.
		return DeniedError(ctx, cfg, modules...)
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
		return &opmexit.ExitError{Code: opmexit.ExitPermissionDenied, Err: fmt.Errorf("the registry refused the credentials: %w\n  %s",
			err, config.RegistryLoginHint(oneHost(cfg, modules)))}
	case liberrors.FetchNotFound:
		if denied := DeniedError(ctx, cfg, modules...); denied != nil {
			return denied
		}
		return &opmexit.ExitError{Code: opmexit.ExitNotFound, Err: fmt.Errorf("the registry does not hold what was asked for: %w", err)}
	case liberrors.FetchUnreachable:
		return &opmexit.ExitError{Code: opmexit.ExitConnectivityError, Err: fmt.Errorf("cannot reach the registry: %w", err)}
	case liberrors.FetchOther:
	}
	return &opmexit.ExitError{Code: opmexit.ExitConnectivityError, Err: fmt.Errorf("the registry request failed: %w", err)}
}

// DeniedError is the exit error (4) for the first of modules whose registry
// refuses to list it, and nil when none does. A command asks it after a lookup
// came back empty, before it says that nothing is published.
func DeniedError(ctx context.Context, cfg *config.GlobalConfig, modules ...string) error {
	if cfg == nil || !config.RegistryConfigured(cfg.Registry) {
		return nil
	}
	for _, path := range modules {
		if !publish.ListingRefused(ctx, cfg.Registry, path) {
			continue
		}
		return &opmexit.ExitError{Code: opmexit.ExitPermissionDenied, Err: fmt.Errorf(
			"the registry refused access to %s: your login may not read it, or nothing is published under this path\n  %s",
			path, config.RegistryLoginHint(publish.RegistryHost(cfg.Registry, path)))}
	}
	return nil
}

// oneHost is the registry host all of modules are routed to, "" when they
// name none or several.
func oneHost(cfg *config.GlobalConfig, modules []string) string {
	if cfg == nil {
		return ""
	}
	var hosts []string
	for _, path := range modules {
		if h := publish.RegistryHost(cfg.Registry, path); h != "" && !slices.Contains(hosts, h) {
			hosts = append(hosts, h)
		}
	}
	if len(hosts) != 1 {
		return ""
	}
	return hosts[0]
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
