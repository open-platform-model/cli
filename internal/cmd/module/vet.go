package modulecmd

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/open-platform-model/cli/internal/findings"

	opmexit "github.com/open-platform-model/cli/internal/exit"

	"cuelang.org/go/cue"
	"github.com/charmbracelet/log"
	"github.com/spf13/cobra"

	"github.com/open-platform-model/library/opm/kernel"
	"github.com/open-platform-model/library/opm/module"

	"github.com/open-platform-model/cli/internal/cmdutil"
	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/output"
	"github.com/open-platform-model/cli/internal/publish"
	"github.com/open-platform-model/cli/internal/workflow/render"
)

// NewModuleVetCmd creates the module vet command.
func NewModuleVetCmd(cfg *config.GlobalConfig) *cobra.Command {
	var rf cmdutil.RenderFlags

	c := &cobra.Command{
		Use:   "vet [path]",
		Short: "Validate module without generating manifests",
		Long: `Validate an OPM module without generating manifests.

This command first verifies the module's identity and coordinates — the
identity package conforms to core's #IdentityPackage, metadata derives from
it, and cue.mod agrees with the declared module path — then validates the
module's #config contract using either the module's debugValues (default) or
explicit values files passed with -f/--values.

It then renders the module exactly as 'opm module build' does and reports
each rendered object without printing it, so vet and build reach the same
verdict. By default the render runs against a platform generated from the
module's own cue.mod/module.cue, one registry entry per catalog the module
pins, at the pinned version; the cluster is not read. Pass --platform <dir>
to render against a platform module instead.

When the identity Version is open, vet skips the render and exits 0 once
the identity and #config checks pass. Fill the Version with
'opm module version set <version>', or let 'opm module publish --version'
fill it.

Exit codes: 0 valid, 1 usage error, 2 broken input, validation failure,
render refusal, a platform that does not build or no registry configured,
3 the registry cannot be reached or fails, 4 the registry refused access,
5 a path or a module that does not exist.

Arguments:
  path    Path to module directory (default: current directory)

Examples:
  # Validate debugValues in current directory against the module's deps
  opm module vet

  # Validate module against explicit values
  opm module vet ./my-module -f prod-values.cue

  # Validate by merging multiple values files
  opm module vet ./my-module -f base.cue -f prod.cue

  # Validate against a platform module instead of the module's deps
  opm module vet ./my-module --platform ./pulled-platform`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return runVet(c.Context(), cfg, args, &rf)
		},
	}

	rf.AddTo(c)
	useModuleDepsPlatformHelp(c)
	addInstanceNameFlag(c, &rf)

	return c
}

func runVet(ctx context.Context, cfg *config.GlobalConfig, args []string, rf *cmdutil.RenderFlags) error {
	modulePath := cmdutil.ResolveModulePath(args)
	return runVetModuleOnly(ctx, cfg, modulePath, rf)
}

// runVetModuleOnly validates a module directory without an instance.cue.
// It loads the module CUE package with the resolved registry, runs the
// identity/coordinate checks (enhancement 0011), then resolves the values (-f
// files, else the debugValues field) as kernel sources exactly as `opm
// module build` does and validates them against #config through the
// kernel's layered validation. Once those pass it renders the synthesized
// instance as build does (renderVetModule), so vet and build agree on a
// verdict. When the identity Version is open it skips the render and logs
// renderSkippedOpenVersion, which says how to fill the Version. No cluster
// connection is required.
func runVetModuleOnly(ctx context.Context, cfg *config.GlobalConfig, modulePath string, rf *cmdutil.RenderFlags) error {
	if err := cmdutil.RequirePath("module directory", modulePath); err != nil {
		return err
	}
	if err := cmdutil.ValidateModuleInputPath(modulePath); err != nil {
		return &opmexit.ExitError{
			Code: opmexit.ExitGeneralError,
			Err:  err,
		}
	}

	k, identitySchema, err := identitySchemaForVet(cfg)
	if err != nil {
		return err
	}
	// Every load below builds in the runtime the schema lives in, so the
	// module's identity package unifies with #IdentityPackage exactly as it
	// did when the kernel handed out that context itself.
	cueCtx := identitySchema.Context() //nolint:staticcheck // SA1019: the deprecation's alternative (a fresh context, relying on cross-context unification) is a behavior change this migration deliberately avoids

	// Identity and coordinate checks run between module load and the values
	// stanza, so a module with no debugValues still reports coordinate drift.
	plan, mod, err := publish.VetChecks(ctx, publish.Options{
		Dir:            modulePath,
		Kind:           publish.KindModule,
		Context:        cueCtx,
		Kernel:         k,
		IdentitySchema: identitySchema,
		Registry:       cfg.Registry,
	})
	if err != nil {
		if failed := cmdutil.FetchFailure(ctx, cfg, err, cmdutil.Dependencies(modulePath)...); failed != nil {
			return failed
		}
		cmdutil.PrintValidationError("module does not load", err)
		return &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: err, Printed: true}
	}
	if len(plan.Refusals) > 0 {
		cmdutil.PrintRefusals(plan.Refusals)
		return &opmexit.ExitError{
			Code:    opmexit.ExitValidationError,
			Err:     fmt.Errorf("module identity checks failed"),
			Printed: true,
		}
	}

	// Derive a display name for log output: the authored metadata.name, else
	// the directory's base name.
	modName := plan.ModuleName
	if modName == "" {
		modName = filepath.Base(modulePath)
	}
	moduleLog := output.InstanceLogger(modName)

	moduleLog.Info(output.FormatVetCheck("Identity conforms to #IdentityPackage", "identity/identity.cue"))
	moduleLog.Info(output.FormatVetCheck("Coordinates agree", plan.DeclaredPath))
	version := identityVersion(plan)
	if version != nil && version.State == publish.StateConcrete {
		moduleLog.Info(output.FormatVetCheck("Version matches path major", version.Value))
	}

	// Resolve the values to validate against #config: -f files as
	// file-backed kernel sources, else debugValues as one source attributed
	// to the module's debugValues.
	sources, err := render.ResolveModuleValues(k, mod, modulePath, rf.Values)
	if err != nil {
		// Both are verdicts on the input: a -f file that does not parse, and
		// a module without debugValues. A -f file that does not exist is
		// exit 5.
		var exitErr *opmexit.ExitError
		if errors.As(err, &exitErr) {
			return exitErr
		}
		cmdutil.PrintValidationError("values cannot be read", err)
		return &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: err, Printed: true}
	}

	relocate := render.RelocateFor(mod, modulePath, modulePath, len(rf.Values) > 0, nil)
	if err := validateVetValues(k, mod, modName, sources, len(rf.Values) > 0, relocate); err != nil {
		return err
	}

	moduleLog.Info(output.FormatVetCheck("Values satisfy #config", vetValuesDetail(rf.Values)))
	moduleLog.Info(output.FormatCheckmark("Module config valid"))

	// The render needs a concrete identity Version (the library loader
	// requires one). An open Version is a valid authoring state that
	// publish --version fills, so vet stops here with exit 0 and claims no
	// render verdict.
	if version != nil && version.State == publish.StateOpen {
		moduleLog.Info(renderSkippedOpenVersion)
		return nil
	}

	return renderVetModule(ctx, cfg, modulePath, rf, moduleLog)
}

// renderVetModule renders the module's synthesized instance exactly as `opm
// module build` does, against --platform or the platform generated from the
// module's own deps, and reports the rendered objects without printing them.
// It runs only after the identity and #config checks passed, so a cheap
// failure never reaches the registry for the platform.
func renderVetModule(ctx context.Context, cfg *config.GlobalConfig, modulePath string, rf *cmdutil.RenderFlags, moduleLog *log.Logger) error {
	k8sConfig, err := config.ResolveKubernetes(config.ResolveKubernetesOptions{
		Config:        cfg,
		NamespaceFlag: rf.Namespace,
	})
	if err != nil {
		return &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: fmt.Errorf("resolving kubernetes config: %w", err)}
	}

	result, err := render.FromModule(ctx, render.ModuleOpts{
		ModulePath:     modulePath,
		ValuesFiles:    rf.Values,
		Name:           rf.InstanceName,
		Namespace:      configNamespace(k8sConfig),
		PlatformFlag:   rf.Platform, // else the module's own deps; never the cluster
		SkipUnprovided: rf.SkipUnprovided,
		K8sConfig:      k8sConfig,
		Config:         cfg,
	})
	if err != nil {
		return err
	}

	render.ShowOutput(result, render.ShowOutputOpts{Verbose: cfg.Flags.Verbose})

	// Per-object lines, skipped when --verbose already showed them.
	if !cfg.Flags.Verbose {
		for _, res := range result.Resources {
			moduleLog.Info(output.FormatResourceLine(res.GetKind(), res.GetNamespace(), res.GetName(), output.StatusValid))
		}
	}
	moduleLog.Info(output.FormatCheckmark(fmt.Sprintf("Module valid (%d resources)", result.ResourceCount())))
	return nil
}

// validateVetValues checks the resolved sources against the module's
// #config through the kernel. Values files need a #config to be checked
// against; build refuses the same input, so vet does too rather than
// reporting a vacuous pass. The kernel unifies the sources in stack order,
// walks disallowed fields, and asserts concreteness on the merged value, so
// a stack whose base leaves a field open for an override to fill passes
// here as it does in build; an incomplete merge is a #config violation at
// its position, printed as the grouped block and returned framed with the
// module name.
func validateVetValues(k *kernel.Kernel, mod *module.Module, modName string, sources []kernel.Source, hasValuesFiles bool, relocate findings.Relocate) error {
	configSchema := mod.ConfigSchema()
	if hasValuesFiles && !configSchema.Exists() {
		return &opmexit.ExitError{
			Code: opmexit.ExitValidationError,
			Err:  fmt.Errorf("module does not define #config; values files cannot be validated"),
		}
	}
	if cfgErr := k.ValidateConfigDetailed(configSchema, sources); cfgErr != nil {
		err := fmt.Errorf("module %q: values do not satisfy #config: %w", modName, cfgErr)
		cmdutil.PrintRelocated("values do not satisfy #config", err, relocate)
		return &opmexit.ExitError{
			Code:    opmexit.ExitValidationError,
			Err:     err,
			Printed: true,
		}
	}
	return nil
}

// identitySchemaForVet builds the per-invocation kernel — the kernel-load
// gate acquires through it, and its schema cache carries the resolved
// registry — and resolves core's #IdentityPackage from that cache. The CUE
// context every load shares is the schema value's own
// (identitySchema.Context()).
func identitySchemaForVet(cfg *config.GlobalConfig) (*kernel.Kernel, cue.Value, error) {
	k := config.NewKernel(cfg.Registry)
	schemaVal, err := k.SchemaCache().Get()
	if err != nil {
		// A registry round-trip, classified as publish classifies it: not a
		// verdict on the module.
		return nil, cue.Value{}, cmdutil.CoreSchemaError(cfg, err)
	}
	identitySchema := schemaVal.LookupPath(cue.MakePath(cue.Def("IdentityPackage")))
	if !identitySchema.Exists() {
		return nil, cue.Value{}, &opmexit.ExitError{
			Code: opmexit.ExitGeneralError,
			Err:  fmt.Errorf("resolved core schema (%s) does not define #IdentityPackage; vet requires opmodel.dev/core v1.2.0 or later; check that the registry serves it", k.SchemaCache().ResolvedVersion()),
		}
	}
	return k, identitySchema, nil
}

// vetValuesDetail names the values source for the "Values satisfy #config"
// line: the -f basenames joined by ", ", else debugValues.
func vetValuesDetail(valuesFiles []string) string {
	if len(valuesFiles) == 0 {
		return "debugValues"
	}
	basenames := make([]string, 0, len(valuesFiles))
	for _, valuesFile := range valuesFiles {
		basenames = append(basenames, filepath.Base(valuesFile))
	}
	return strings.Join(basenames, ", ")
}

// renderSkippedOpenVersion is the vet line for a module whose identity
// Version is open: why the render did not run, and the two ways to fill it.
const renderSkippedOpenVersion = "Render skipped: identity Version is open. Fill it with opm module version set <version>, or let opm module publish --version fill it."

// identityVersion returns the plan's identity Version field, or nil when the
// plan carries none.
func identityVersion(plan *publish.Plan) *publish.IdentityField {
	for i := range plan.Identity {
		if plan.Identity[i].Name == "Version" {
			return &plan.Identity[i]
		}
	}
	return nil
}
