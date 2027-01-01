package render

import (
	"context"
	"fmt"
	"path"
	"path/filepath"
	"strings"

	opmexit "github.com/open-platform-model/cli/internal/exit"

	"cuelang.org/go/cue"

	"github.com/open-platform-model/library/opm/kernel"
	"github.com/open-platform-model/library/opm/module"

	"github.com/open-platform-model/cli/internal/cmdutil"
	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/output"
	"github.com/open-platform-model/cli/internal/platform"
	"github.com/open-platform-model/cli/pkg/loader"
)

// FromModule synthesizes an instance from a module (a local module-package
// directory, or a published module acquired from the registry when
// opts.Published is set) through kernel SynthesizeInstance and renders it
// through the same render path as
// FromInstanceFile (enhancement 0006; retires the CLI's synthetic-wrapper module and
// the last #ModuleRelease application — carried over from enhancement 0002). Values come from
// `-f` files when supplied, else from the module's `debugValues`.
func FromModule(ctx context.Context, opts ModuleOpts) (*Result, error) {
	if opts.Config == nil {
		return nil, &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: fmt.Errorf("configuration not loaded")}
	}
	if opts.K8sConfig == nil {
		return nil, &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: fmt.Errorf("kubernetes config not resolved")}
	}
	if err := checkModuleInput(opts); err != nil {
		return nil, err
	}

	namespace := opts.K8sConfig.Namespace.Value
	output.Debug("rendering from module", "module", opts.moduleLabel())

	k := config.NewKernel(opts.Config.Registry)

	src, err := acquireModule(ctx, k, opts)
	if err != nil {
		if opts.Published == nil {
			if rootErr := cmdutil.RequireModuleRoot(opts.ModulePath); rootErr != nil {
				return nil, rootErr
			}
		}
		if failed := cmdutil.FetchFailure(ctx, opts.Config, err, opts.fetched()...); failed != nil {
			return nil, failed
		}
		return nil, inputFailure(err, opts.Relocate)
	}
	mod := src.module

	// Without values of the caller's, the findings are about the module's
	// debugValues, and point into the module.
	relocate := RelocateFor(mod, src.valuesOrigin, src.dir(), len(opts.Values)+len(opts.ValuesFiles) > 0, opts.Relocate)

	values, err := moduleValues(k, src, opts)
	if err != nil {
		return nil, inputFailure(err, relocate)
	}

	modName, synthName, synthNamespace := syntheticIdentity(mod, opts, namespace)

	announce(opts, synthName, modName, synthNamespace)

	inst, err := k.SynthesizeInstance(ctx, kernel.InstanceInput{
		Module:    mod,
		Name:      synthName,
		Namespace: synthNamespace,
		Values:    values,
	})
	if err != nil {
		if failed := cmdutil.FetchFailure(ctx, opts.Config, err, opts.fetched()...); failed != nil {
			return nil, failed
		}
		printValidationError(err, relocate)
		return nil, &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: err, Printed: true}
	}

	deps, err := opts.fallbackDeps(src)
	if err != nil {
		printValidationError(err)
		return nil, &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: err, Printed: true}
	}

	// Platform resolution + acquisition only after synthesis validated the
	// values: cheap failures never hit the cluster or registry.
	env, err := opts.platformEnv(ctx, k, deps)
	if err != nil {
		return nil, err
	}
	env.skipUnprovided = opts.SkipUnprovided
	env.runtimeName = opts.RuntimeName
	env.keepDeps(deps, opts.depsKind(), func() (*platform.ModuleDeps, error) {
		return moduleDepsOf(mod.Source, src.moduleRoot)
	})

	// A local module directory is the main module, so render provenance is
	// local (enhancement 0006), and the directory is the module context (enhancement 0010): a
	// replaced dependency in its own cue.mod is worded from the kernel's rows
	// after the render. A published module's bytes come from the registry: no
	// local provenance, no module context.
	return renderInstance(ctx, env, inst, opts.K8sConfig, src.moduleRoot, src.local)
}

// announce says which instance is made up for the build. One that exists is
// not made up.
func announce(opts ModuleOpts, name, modName, namespace string) {
	if !opts.fromRecord {
		output.Info(fmt.Sprintf("Building synthetic instance %q for module %q", name, modName))
	}
	output.Debug("synthesizing the instance", "namespace", namespace)
}

// checkModuleInput checks a local module directory before anything is loaded.
// A published module has none.
func checkModuleInput(opts ModuleOpts) error {
	if opts.PlatformFlag != "" {
		if err := cmdutil.RequirePath("platform directory", opts.PlatformFlag); err != nil {
			return err
		}
	}
	if opts.Published != nil {
		return nil
	}
	if opts.ModulePath == "" {
		return &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: fmt.Errorf("module path is required")}
	}
	if err := cmdutil.RequirePath("module directory", opts.ModulePath); err != nil {
		return err
	}
	if err := cmdutil.ValidateModuleInputPath(opts.ModulePath); err != nil {
		return &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: err}
	}
	return nil
}

// moduleValues returns the values sources of a module render: the caller's
// Values, else -f files, else debugValues. -f files and caller-supplied
// sources are checked against #config before synthesis, so a conflict or a
// violation is attributed to the source it came from and a cheap failure
// never reaches the synthesized build. debugValues are left to the build
// itself.
func moduleValues(k *kernel.Kernel, src *acquiredModule, opts ModuleOpts) ([]kernel.Source, error) {
	values := opts.Values
	if len(values) == 0 {
		var err error
		values, err = ResolveModuleValues(k, src.module, src.valuesOrigin, opts.ValuesFiles)
		if err != nil {
			return nil, err
		}
		if len(opts.ValuesFiles) > 0 {
			WarnIgnoredFields(k, values...)
		}
	}
	if len(opts.ValuesFiles) > 0 || len(opts.Values) > 0 {
		if err := validateValuesFiles(k, src.module.ConfigSchema(), values); err != nil {
			return nil, err
		}
	}
	return values, nil
}

// fallbackDeps is what the render falls back to without --platform, after the
// cluster Platform: the catalogs of an earlier version, else the module's own
// deps, read from the acquired source. Nil with --platform.
func (o ModuleOpts) fallbackDeps(src *acquiredModule) (*platform.ModuleDeps, error) {
	switch {
	case o.PlatformFlag != "" && !o.DepsOnly:
		return nil, nil
	case len(o.catalogs) > 0:
		return platform.RevisionDeps(o.catalogs)
	}
	return moduleDepsOf(src.module.Source, src.moduleRoot)
}

// depsKind names whose catalogs the render falls back to.
func (o ModuleOpts) depsKind() platform.DepsKind {
	if len(o.catalogs) > 0 {
		return platform.DepsRevision
	}
	return platform.DepsModule
}

// platformOptions is where the render's platform comes from: --platform,
// then the cluster Platform, then deps. DepsOnly keeps only deps, so neither
// the flag nor the cluster is consulted.
func (o ModuleOpts) platformOptions(deps *platform.ModuleDeps) platform.ResolveOptions {
	if o.DepsOnly {
		return platform.ResolveOptions{Deps: deps, DepsKind: o.depsKind()}
	}
	return platform.ResolveOptions{
		PlatformFlag: o.PlatformFlag,
		Cluster:      o.ClusterPlatform,
		Deps:         deps,
		DepsKind:     o.depsKind(),
	}
}

// platformEnv is the platform of the build that this one has to match, else the
// one that platformOptions finds.
func (o ModuleOpts) platformEnv(ctx context.Context, k *kernel.Kernel, deps *platform.ModuleDeps) (*renderEnv, error) {
	if o.sameAs != nil {
		return acquirePlatformEnv(ctx, k, o.Config, o.sameAs.Platform)
	}
	return resolvePlatformEnv(ctx, k, o.Config, o.platformOptions(deps))
}

// moduleLabel names the module for logs: the directory, or
// "<path>@<version>" for a published module.
func (o ModuleOpts) moduleLabel() string {
	if p := o.Published; p != nil {
		return p.Path + "@" + p.Version
	}
	return o.ModulePath
}

// acquiredModule is a module acquired for synthesis, with what the rest of
// the pipeline needs to know about where it came from.
type acquiredModule struct {
	module *module.Module
	// valuesOrigin prefixes the debugValues source's origin: the module
	// directory, or "<path>@<version>" for a published module.
	valuesOrigin string
	// moduleRoot is the local module context, "" for a published module.
	moduleRoot string
	// local marks a module read from disk (local render provenance).
	local bool
}

// dir is the module's own directory, "" for a published module.
func (a *acquiredModule) dir() string {
	if !a.local {
		return ""
	}
	return a.valuesOrigin
}

// acquireModule acquires the module through the kernel's shape gate, from
// the registry when opts.Published is set, else from the local directory.
// Either way the acquire stages the module's source tree, so synthesis builds
// the instance package inside the module's own root and its cue.mod drives
// transitive resolution; for a local directory that includes any
// local-module.cue replaceWith (enhancement 0006).
func acquireModule(ctx context.Context, k *kernel.Kernel, opts ModuleOpts) (*acquiredModule, error) {
	if p := opts.Published; p != nil {
		mod, err := k.AcquireModuleFromRegistry(ctx, p.Import(), p.Version)
		if err != nil {
			return nil, err
		}
		return &acquiredModule{module: mod, valuesOrigin: opts.moduleLabel()}, nil
	}
	mod, err := k.AcquireModuleFromDir(ctx, opts.ModulePath)
	if err != nil {
		return nil, err
	}
	return &acquiredModule{
		module:       mod,
		valuesOrigin: opts.ModulePath,
		moduleRoot:   moduleContextRoot(opts.ModulePath),
		local:        true,
	}, nil
}

// moduleDepsOf reads what a module-deps platform is generated from out of
// the acquired module's source: the committed cue.mod/module.cue from the
// overlay, and the replacements of the local module context at moduleRoot.
// A module with no local context (moduleRoot "", a published module) carries
// no replacements.
func moduleDepsOf(src *module.Source, moduleRoot string) (*platform.ModuleDeps, error) {
	if src == nil || src.Root == "" {
		return nil, fmt.Errorf("module carries no source tree to read its dependency pins from")
	}
	name := filepath.Join(src.Root, "cue.mod", "module.cue")
	data, ok := src.Overlay[name]
	if !ok {
		return nil, fmt.Errorf("module source carries no %s", name)
	}
	replacements, err := loader.LocalReplacements(moduleRoot)
	if err != nil {
		return nil, err
	}
	return &platform.ModuleDeps{
		ModFile:      data,
		ModFileName:  name,
		Replacements: replacements,
		ModuleRoot:   moduleRoot,
	}, nil
}

// defaultNamespace is the synthetic-instance namespace when no
// --namespace/env override is given.
const defaultNamespace = "default"

// syntheticIdentity derives the synthetic instance identity: caller-supplied
// name or "<module.metadata.name>-debug" with every "_" hyphenated (a module
// name is a CUE package name, "my_app"; an instance name is a DNS label);
// namespace from --namespace/env override, else "default".
func syntheticIdentity(mod *module.Module, opts ModuleOpts, namespace string) (modName, synthName, synthNamespace string) {
	if mod.Metadata != nil {
		modName = mod.Metadata.Name
	}
	if modName == "" {
		if opts.Published != nil {
			modName = path.Base(opts.Published.Path)
		} else {
			modName = filepath.Base(opts.ModulePath)
		}
	}
	synthName = opts.Name
	if synthName == "" {
		synthName = strings.ReplaceAll(modName, "_", "-") + "-debug"
	}
	synthNamespace = defaultNamespace
	switch s := opts.K8sConfig.Namespace.Source; {
	case opts.Namespace != "":
		synthNamespace = opts.Namespace
	case s == config.SourceFlag || s == config.SourceEnv:
		synthNamespace = namespace
	}
	return modName, synthName, synthNamespace
}

// validateValuesFiles checks -f sources against a module's #config through
// the kernel's layered validation, which reports schema violations and merge
// conflicts at their source positions. A module without #config cannot
// validate values files.
func validateValuesFiles(k *kernel.Kernel, configSchema cue.Value, sources []kernel.Source) error {
	if !configSchema.Exists() {
		return fmt.Errorf("module does not define #config; values files cannot be validated")
	}
	return k.ValidateConfigDetailed(configSchema, sources)
}

// fetched lists the module paths that loading this module may fetch.
func (o ModuleOpts) fetched() []string {
	if o.Published != nil {
		return []string{o.Published.Path}
	}
	return cmdutil.Dependencies(o.ModulePath)
}
