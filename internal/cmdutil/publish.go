package cmdutil

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"cuelang.org/go/cue"
	"github.com/spf13/cobra"

	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/cuemod"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/output"
	"github.com/open-platform-model/cli/internal/publish"
	oerrors "github.com/open-platform-model/cli/pkg/errors"
)

// PublishFlags holds the flags shared by `opm module publish` and
// `opm catalog publish`.
type PublishFlags struct {
	// Version fills an open identity Version or asserts a concrete one
	// (never overwrites — refusal 5).
	Version string
	// DryRun stops after the plan; every gate still runs, including the
	// already-published lookup.
	DryRun bool
	// SkipOverrideCheck waives the local-override gate. Module publish only;
	// catalog publish never registers it.
	SkipOverrideCheck bool
}

// AddTo registers the shared publish flags on the given command.
func (f *PublishFlags) AddTo(cmd *cobra.Command) {
	cmd.Flags().StringVar(&f.Version, "version", "",
		"Fill an open identity Version, or assert the declared one")
	cmd.Flags().BoolVar(&f.DryRun, "dry-run", false,
		"Print the resolved plan and stop; all gates run, nothing is pushed")
}

// RunPublish is the shared body of both publish commands: resolve core's
// #IdentityPackage from the kernel schema cache, compute the plan, print it,
// print any refusals through the validation funnel, and push on GO outside
// --dry-run. Exit codes: refusal 2 (and a core schema that cannot be loaded
// because no registry is configured), failed registry operation 3, refused
// registry credential 4, unexpected 1.
func RunPublish(cmd *cobra.Command, cfg *config.GlobalConfig, kind publish.Kind, args []string, flags *PublishFlags) error {
	dir := ResolveModulePath(args)
	if err := RequirePath(string(kind)+" directory", dir); err != nil {
		return err
	}

	k := config.NewKernel(cfg.Registry)
	schemaVal, err := k.SchemaCache().Get()
	if err != nil {
		return CoreSchemaError(cfg, err)
	}
	identitySchema := schemaVal.LookupPath(cue.MakePath(cue.Def("IdentityPackage")))
	if !identitySchema.Exists() {
		return &opmexit.ExitError{
			Code: opmexit.ExitGeneralError,
			Err:  fmt.Errorf("resolved core schema (%s) does not define #IdentityPackage; publish requires opmodel.dev/core v1.2.0 or later; check that the registry serves it", k.SchemaCache().ResolvedVersion()),
		}
	}

	// The pipeline builds every package in the runtime the identity and gate
	// schemas live in — the schema value's own — so they unify exactly as
	// they did when the kernel handed out that context itself.
	opts := publish.Options{
		Dir:               dir,
		Kind:              kind,
		Context:           schemaVal.Context(), //nolint:staticcheck // SA1019: the deprecation's alternative (a fresh context, relying on cross-context unification) is a behavior change this migration deliberately avoids
		Kernel:            k,
		IdentitySchema:    identitySchema,
		Registry:          cfg.Registry,
		VersionFlag:       flags.Version,
		SkipOverrideCheck: flags.SkipOverrideCheck,
	}

	// The catalog gates' schemas (enhancement 0011), resolved beside #IdentityPackage from
	// the same schema build. Catalog-only: module publish never reads them.
	if kind == publish.KindCatalog {
		for _, s := range []struct {
			name string
			dst  *cue.Value
		}{
			{"CatalogMemberFQNGate", &opts.MemberFQNGateSchema},
			{"TraitOptionalGate", &opts.TraitOptionalGateSchema},
		} {
			def := schemaVal.LookupPath(cue.MakePath(cue.Def(s.name)))
			if !def.Exists() {
				return &opmexit.ExitError{
					Code: opmexit.ExitGeneralError,
					Err:  fmt.Errorf("resolved core schema (%s) does not define #%s; catalog publish requires opmodel.dev/core v1.2.0 or later; check that the registry serves it", k.SchemaCache().ResolvedVersion(), s.name),
				}
			}
			*s.dst = def
		}
	}

	plan, runErr := publish.Run(cmd.Context(), opts)

	// The plan prints on every invocation before any push — it is the dry
	// run's whole output and the real run's preamble. That holds even when
	// the registry was unreachable (runErr non-nil with a plan): every
	// locally-derived refusal is already on the plan, and hiding it behind
	// the connectivity error would bury the problems the author can fix
	// right now.
	if plan != nil {
		plan.DryRun = flags.DryRun
		fmt.Fprint(cmd.OutOrStdout(), plan.Render())
		if len(plan.LeftOut) > 0 {
			output.Warn("symbolic links are not uploaded", "paths", strings.Join(plan.LeftOutPaths(), ", "))
		}
		if !plan.Go() {
			PrintRefusals(plan.Refusals)
		}
		if failed := refusalFetchFailure(cmd.Context(), cfg, dir, plan.Refusals); failed != nil {
			return failed
		}
	}
	if runErr != nil {
		return publishError(runErr)
	}

	if err := planVerdict(cmd.Context(), cfg, plan); err != nil {
		return err
	}

	if flags.DryRun {
		return nil
	}

	if err := publish.Push(cmd.Context(), opts, plan); err != nil {
		return publishError(err)
	}
	output.Info(output.FormatCheckmark(fmt.Sprintf("Published %s:%s", plan.RegistryRepo, plan.Tag)))
	return nil
}

// planVerdict is the error of a plan that may not be pushed: a refused one, or
// one whose registry does not let its history be read.
func planVerdict(ctx context.Context, cfg *config.GlobalConfig, plan *publish.Plan) error {
	if !plan.Go() {
		n := len(plan.Refusals)
		noun := "refusal"
		if n != 1 {
			noun = "refusals"
		}
		return &opmexit.ExitError{
			Code:    opmexit.ExitValidationError,
			Err:     fmt.Errorf("publish refused: %d %s", n, noun),
			Printed: true,
		}
	}
	// A registry that refuses to list a path answers like one that holds
	// nothing, which some registries also do for a path that was never
	// published. So it is said, and the push gives the real answer.
	if plan.RegistryChecked && plan.NeverPublished() && config.RegistryConfigured(cfg.Registry) {
		if listing := publish.ProbeListing(ctx, cfg.Registry, plan.DeclaredPath); listing.Refused {
			output.Warn("could not check whether this version exists: the registry refused to list the path; the push gives the answer",
				"path", plan.DeclaredPath, "answer", listing.Answer)
		}
	}
	return nil
}

// refusalFetchFailure is FetchFailure for the first refusal that a registry is
// the cause of: the tree did not load because a dependency could not be
// fetched, so the artifact was not judged.
func refusalFetchFailure(ctx context.Context, cfg *config.GlobalConfig, dir string, refusals []publish.Refusal) error {
	for _, r := range refusals {
		if failed := FetchFailure(ctx, cfg, r.Err, Dependencies(dir)...); failed != nil {
			return failed
		}
	}
	return nil
}

// PrintRefusals routes each refusal through the standard validation-error
// funnel: CUE-carrying refusals (load failures, identity non-conformance)
// through the grouped path that preserves file:line, drafted messages as
// ValidationError with aligned-column details. Shared by publish and the
// vet checks.
func PrintRefusals(refusals []publish.Refusal) {
	for _, r := range refusals {
		if r.Err != nil {
			PrintValidationError(r.Headline, r.Err)
			continue
		}
		PrintValidationError("refused", &oerrors.ValidationError{
			Message: r.Headline,
			Details: r.Details(),
		})
	}
}

// CoreSchemaError maps a failed core schema fetch to its exit code, for every
// command that fetches the schema before it can judge anything: no registry
// configured is 2, a registry that refused the credentials (401 or 403) is 4
// with the login hint, and any other failed registry operation is 3. The
// schema fetch is a registry round-trip like the lookup and the push: its
// failure is a registry failure, not a verdict on the artifact.
func CoreSchemaError(cfg *config.GlobalConfig, err error) error {
	if noReg := NoRegistryError(cfg, "loading core schema", err); noReg != nil {
		return noReg
	}
	if cuemod.IsCorruptDownload(err) || cuemod.IsFetchNotFound(err) {
		if failed := FetchFailure(context.Background(), cfg, err, coreModulePath); failed != nil {
			return failed
		}
	}
	return publishError(publish.RegistryFailure("loading core schema", publish.RegistryHost(cfg.Registry, coreModulePath), err))
}

// coreModulePath is the module the core schema is fetched from; the registry
// mapping routes it to the host a refused schema fetch names.
const coreModulePath = "opmodel.dev/core"

// publishError maps pipeline errors to exit codes. A registry that refused
// the caller (a *publish.RegistryError marked Unauthorized: a 401 or 403) is
// a permission failure, exit 4, and gains the login hint. Any other failed
// registry operation is exit 3, whether the registry gave no response
// (*publish.ConnectivityError) or answered with another failure
// (*publish.RegistryError). In none of them was the artifact judged.
// Anything else is unexpected (1).
func publishError(err error) error {
	if cuemod.IsCorruptDownload(err) {
		return &opmexit.ExitError{Code: opmexit.ExitConnectivityError, Err: fmt.Errorf("%s\n  %w", corruptDownload, err)}
	}
	var regErr *publish.RegistryError
	if errors.As(err, &regErr) {
		if regErr.Unauthorized && cuemod.IsRateLimited(err) {
			return &opmexit.ExitError{Code: opmexit.ExitConnectivityError, Err: fmt.Errorf("%s: %w", rateLimited, err)}
		}
		if regErr.Unauthorized {
			return &opmexit.ExitError{
				Code: opmexit.ExitPermissionDenied,
				Err:  fmt.Errorf("%w\n  %s", err, config.RegistryLoginHint(regErr.Host)),
			}
		}
		return &opmexit.ExitError{Code: opmexit.ExitConnectivityError, Err: err}
	}
	var connErr *publish.ConnectivityError
	if errors.As(err, &connErr) {
		return &opmexit.ExitError{Code: opmexit.ExitConnectivityError, Err: err}
	}
	return &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: err}
}

// PublishError is the exit error of a registry operation that failed, as
// publish words and codes it, and nil for any other error.
func PublishError(err error) error {
	var regErr *publish.RegistryError
	var connErr *publish.ConnectivityError
	if !errors.As(err, &regErr) && !errors.As(err, &connErr) {
		return nil
	}
	return publishError(err)
}
