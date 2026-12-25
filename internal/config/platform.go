// Package config provides configuration loading and management.
package config

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"cuelang.org/go/cue/ast"

	liberrors "github.com/open-platform-model/library/opm/errors"
	"github.com/open-platform-model/library/opm/platform"

	"github.com/open-platform-model/cli/internal/cuemod"
	oerrors "github.com/open-platform-model/cli/pkg/errors"
)

// platformModuleErrType is the DetailError type used for platform module
// build failures.
const platformModuleErrType = "platform module error"

// PlatformCacheDir returns the directory generated platform modules are
// cached under: cache/platforms beside the config file, so --config/OPM_CONFIG
// overrides move it together with the config. A cluster Platform CR or a
// render's own deps are generated into <PlatformCacheDir>/<content-hash>/
// before a render acquires the module. Derived state: safe to delete at any
// time.
func PlatformCacheDir(configPath string) string {
	return filepath.Join(filepath.Dir(configPath), "cache", "platforms")
}

// LegacyPlatformFilePath returns the path the pre-0019 data-only platform
// file lived at: platform.cue beside the config file. It exists for
// migration notices only (`opm config vet` and `opm config init` name it);
// nothing reads or removes the file.
func LegacyPlatformFilePath(configPath string) string {
	return filepath.Join(filepath.Dir(configPath), "platform.cue")
}

// LegacyPlatformDirPath returns the directory the retired local default
// platform module lived at: platform/ beside the config file. No command
// reads it; `opm config vet` warns when it is still on disk.
func LegacyPlatformDirPath(configPath string) string {
	return filepath.Join(filepath.Dir(configPath), "platform")
}

// BuildPlatformModule builds the platform module at dir through the kernel's
// shape-gated platform acquire: imports resolve (from registry, or the CUE
// module cache when warm), the value is a well-formed #Platform, and the
// schema's derived-entry tripwires (key-to-import binding, derived version)
// evaluate. registry overrides CUE_REGISTRY for the build; empty means the
// process environment.
//
// Failures surface as a DetailError naming the module directory, with the
// loader/CUE cause kept for errors.Is/As and a hint keyed on the cause: a
// missing directory or a directory that is not a CUE module names the
// expected shape, a refused registry credential the login command, an
// unresolvable dependency the cue.mod pin, and a #registry conflict the
// entry's key/import pairing. A refused credential wraps
// oerrors.ErrPermission; every other failure wraps oerrors.ErrValidation.
func BuildPlatformModule(ctx context.Context, dir, registry string) (*platform.Platform, error) {
	if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(PlatformModuleFileName))); err != nil {
		return nil, &oerrors.DetailError{
			Type:     platformModuleErrType,
			Message:  fmt.Sprintf("%s is not a platform module: %s not found", dir, PlatformModuleFileName),
			Location: dir,
			Hint:     "A platform module is a directory holding cue.mod/module.cue and a platform.cue package embedding core.#Platform; 'opm platform pull <dir>' captures a cluster's",
			Cause:    oerrors.ErrValidation,
		}
	}

	// The registry mapping is supplied once, at kernel construction; the
	// acquire verb takes no per-call override.
	k := NewKernel(registry)
	p, err := k.AcquirePlatformFromDir(ctx, dir)
	if err != nil {
		return nil, platformBuildError(dir, registry, err)
	}
	return p, nil
}

// platformBuildError wraps a loader/CUE failure for dir in a DetailError
// with a cause-specific hint. A registry that refused the credentials is a
// permission failure, not a verdict on the platform module: it wraps
// oerrors.ErrPermission, so a caller can give it the permission exit code.
// Every other failure wraps oerrors.ErrValidation.
func platformBuildError(dir, registry string, err error) error {
	class := oerrors.ErrValidation
	if cuemod.IsUnauthorized(err) {
		class = oerrors.ErrPermission
	}
	return &oerrors.DetailError{
		Type:     platformModuleErrType,
		Message:  err.Error(),
		Location: dir,
		Hint:     platformBuildHint(dir, registry, err),
		Cause:    &classedError{class: class, err: err},
	}
}

// platformBuildHint picks the remediation for a platform module build
// failure from the shape of the underlying error. The hints name no command
// to re-run: the caller decides what the user runs next. The one command a
// hint does name is the login a refused credential needs first. registry is
// the mapping the build resolved through.
func platformBuildHint(dir, registry string, err error) string {
	modFile := filepath.Join(dir, filepath.FromSlash(PlatformModuleFileName))
	classified := liberrors.Classify(err)
	var fetchErr *liberrors.FetchError
	var resolutionErr *liberrors.ResolutionError
	switch {
	case errors.Is(err, liberrors.ErrWrongKind), errors.Is(err, liberrors.ErrInvalidPackage):
		return "platform.cue must be a single package embedding core.#Platform"
	// A registry that refused the credentials (a 401, or a 403 that reaches
	// the library as a refusal): no other pin cures it, the user logs in.
	// The refused fetch may be any module of the dependency graph, so the
	// host is named only when every declared dependency routes to one.
	case cuemod.IsUnauthorized(err):
		return RegistryLoginHint(platformRegistryHost(dir, registry))
	// Any other failed registry interaction (an unpublished pin, an archive
	// blob 404, a registry that gives no response) and a dependency that
	// does not resolve (an import no module provides, an ambiguous import,
	// a dependency module file that does not parse) get
	// this hint. Both are read from the library's typed classification,
	// never from the message (enhancement 0021). A failed import that is neither,
	// such as a package-name mismatch, is a defect in the platform module's
	// own files and takes the default hint. The switch picks a hint, never an
	// exit code.
	case errors.As(classified, &fetchErr), errors.As(classified, &resolutionErr):
		return "Pin a published build in " + modFile + ", then try again"
	// An evaluation error at a path under #registry: the schema's
	// key-to-import binding, or another check on an entry. An entry the
	// library's shape check refuses carries no CUE path and takes the
	// default hint.
	case cueErrorUnder(err, registrySelector):
		return "Each #registry entry's key must equal the module path of the catalog it imports (#catalog); fix the entry named above in " + filepath.Join(dir, PlatformCUEFileName)
	default:
		return "Fix the platform module at " + dir + " (pins in " + modFile + "), then try again"
	}
}

// registrySelector is the first selector of a CUE error path inside a
// platform's registry.
const registrySelector = "#registry"

// fileHasImports reports whether the parsed CUE file contains any import
// declaration. The config file is data-only by contract (enhancement 0006).
func fileHasImports(f *ast.File) bool {
	for _, decl := range f.Decls {
		if _, ok := decl.(*ast.ImportDecl); ok {
			return true
		}
	}
	return false
}

// classedError is a platform build failure that also matches the sentinel of
// its class. The sentinel is not a second branch of the chain, so it is never
// read as a second problem.
type classedError struct{ class, err error }

func (e *classedError) Error() string        { return e.class.Error() + ": " + e.err.Error() }
func (e *classedError) Unwrap() error        { return e.err }
func (e *classedError) Is(target error) bool { return target == e.class }
