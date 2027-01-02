package render

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/open-platform-model/cli/internal/findings"

	opmexit "github.com/open-platform-model/cli/internal/exit"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/kernel"
	libplatform "github.com/open-platform-model/library/opm/platform"

	"github.com/open-platform-model/cli/internal/cmdutil"
	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/output"
	"github.com/open-platform-model/cli/internal/platform"
)

// RuntimeName is the runtime identity the CLI injects into every kernel
// render that makes no other choice (#context.#runtimeName): the library's
// managed-by value for the cli, the
// peer of the controller's opmlabels.ManagedByController.
const RuntimeName = opmlabels.ManagedByCLI

// The per-invocation kernel itself is constructed by config.NewKernel; this
// file holds the render environment built on top of it.

// renderEnv is the prepared per-invocation render environment: the kernel,
// the acquired (source-carrying) platform with its provenance, the skew
// policy the render runs under, and the caller's --skip-unprovided switch.
type renderEnv struct {
	kernel         *kernel.Kernel
	platform       *libplatform.Platform
	resolution     platform.Resolution
	skew           kernel.SkewPolicy
	skipUnprovided bool

	// deps are the pins of the module or instance package that renders,
	// whatever the platform source; nil when they cannot be read. A refusal
	// hint reads them.
	deps     *platform.ModuleDeps
	depsKind platform.DepsKind

	// runtimeName, when non-empty, replaces RuntimeName in the kernel's
	// render input (chosen by InstanceFileOpts.RuntimeName, which refuses an
	// empty choice, so empty here means no chooser was given).
	runtimeName string
}

// keepDeps records the pins for the refusal hint. Under --platform the render
// did not read them, so read does, for the hint alone: a failure takes the
// hint away, not the render.
func (e *renderEnv) keepDeps(deps *platform.ModuleDeps, kind platform.DepsKind, read func() (*platform.ModuleDeps, error)) {
	if deps == nil {
		if read, err := read(); err == nil {
			deps = read
		}
	}
	e.deps, e.depsKind = deps, kind
}

// resolvePlatformEnv resolves the platform by precedence (--platform, the
// cluster Platform when sel.Cluster is set, then the render's own deps when
// sel.Deps is set), acquires the resolved module directory on the given
// kernel and reports provenance. It runs AFTER the instance is loaded and
// its values validated, so cheap validation failures surface before any
// platform/registry work. sel carries the command's sources; the config path
// and registry come from cfg. An unparseable committed module file is the
// render's validation failure, every other generation failure a general one.
//
// Acquisition is the build: a bad pin, a key-to-import mismatch or an
// unpublished catalog fails here naming the entry or dependency, identically
// for every source (enhancement 0019).
func resolvePlatformEnv(ctx context.Context, k *kernel.Kernel, cfg *config.GlobalConfig, sel platform.ResolveOptions) (*renderEnv, error) {
	if sel.PlatformFlag != "" {
		if err := cmdutil.RequirePath("platform directory", sel.PlatformFlag); err != nil {
			return nil, err
		}
	}
	res, err := findPlatform(ctx, cfg, sel)
	if err != nil {
		return nil, err
	}
	_, skewNote := skewPolicyFor(res, cfg)
	output.Info(res.Describe() + skewNote)
	return acquirePlatformEnv(ctx, k, cfg, res)
}

// findPlatform finds the platform of sel, and says nothing.
func findPlatform(ctx context.Context, cfg *config.GlobalConfig, sel platform.ResolveOptions) (platform.Resolution, error) {
	sel.ConfigPath = cfg.ConfigPath
	sel.Registry = cfg.Registry
	_, res, err := platform.Resolve(ctx, sel)
	if err != nil {
		return platform.Resolution{}, platformResolveError(ctx, cfg, sel, err)
	}
	return res, nil
}

// acquirePlatformEnv acquires the platform that res found.
func acquirePlatformEnv(ctx context.Context, k *kernel.Kernel, cfg *config.GlobalConfig, res platform.Resolution) (*renderEnv, error) {
	skew, _ := skewPolicyFor(res, cfg)
	p, err := k.AcquirePlatformFromDir(ctx, res.Dir)
	if err != nil {
		if failed := cmdutil.FetchFailure(ctx, cfg, err, cmdutil.Dependencies(res.Dir)...); failed != nil {
			return nil, failed
		}
		return nil, &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: findings.Wrap(fmt.Sprintf("building platform module %s (source %s)", res.Dir, res.Source), err)}
	}

	return &renderEnv{kernel: k, platform: p, resolution: res, skew: skew}, nil
}

// clusterSkewRefuse is the Platform CR's spec.skewPolicy value that refuses
// (the controller's SkewPolicyRefuse); anything else, including unset, warns.
const clusterSkewRefuse = "Refuse"

// skewPolicyFor chooses the kernel's skew policy (enhancement 0019): when the
// cluster Platform CR is the source its spec.skewPolicy wins, so CLI and
// controller judge the same platform the same way; otherwise the config file's
// skewPolicy applies. Absent means warn on both. The returned note is
// appended to the provenance line: it names a refuse policy and its source,
// and names the CR as the policy's source when it overrode a config key
// that would have refused. A platform generated from the module's own deps
// pins every path at least at the render's own version, so skew cannot
// arise: the policy is not applied and not named.
func skewPolicyFor(res platform.Resolution, cfg *config.GlobalConfig) (policy kernel.SkewPolicy, note string) {
	if res.Source == platform.SourceModuleDeps {
		return kernel.SkewWarn, ""
	}
	if res.Source == platform.SourceClusterCR {
		if res.SkewPolicy == clusterSkewRefuse {
			return kernel.SkewRefuse, ", skew policy: refuse (cluster Platform)"
		}
		if cfg.SkewPolicy == config.SkewPolicyRefuse {
			return kernel.SkewWarn, ", skew policy: warn (cluster Platform overrides config skewPolicy)"
		}
		return kernel.SkewWarn, ""
	}
	if cfg.SkewPolicy == config.SkewPolicyRefuse {
		return kernel.SkewRefuse, ", skew policy: refuse (config)"
	}
	return kernel.SkewWarn, ""
}

// platformResolveError maps a failed platform resolution to its exit code: a
// cluster read by its cause (3, 4), a source that is not there 5, a registry
// failure as every load, and a platform that is broken 2.
func platformResolveError(ctx context.Context, cfg *config.GlobalConfig, sel platform.ResolveOptions, err error) error {
	switch {
	case errors.Is(err, platform.ErrClusterRead):
		return &opmexit.ExitError{Code: cmdutil.ExitCodeFromK8sError(err), Err: err}
	case errors.Is(err, platform.ErrNoPlatformSource), errors.Is(err, platform.ErrNoClusterPlatform), errors.Is(err, os.ErrNotExist):
		return &opmexit.ExitError{Code: opmexit.ExitNotFound, Err: err}
	}
	paths := platform.ModulesOf(err)
	if sel.PlatformFlag != "" {
		paths = cmdutil.Dependencies(sel.PlatformFlag)
	}
	if failed := cmdutil.FetchFailure(ctx, cfg, err, paths...); failed != nil {
		return failed
	}
	return &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: err}
}
