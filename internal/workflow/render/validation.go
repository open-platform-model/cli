package render

import (
	"errors"
	"fmt"
	"strings"

	liberrors "github.com/open-platform-model/library/opm/errors"
	"github.com/open-platform-model/library/opm/k8s/object"
	"github.com/open-platform-model/library/opm/kernel"

	"github.com/open-platform-model/cli/internal/cmdutil"
	"github.com/open-platform-model/cli/internal/output"
	"github.com/open-platform-model/cli/internal/platform"
)

// renderFailedMsg is the header every render failure prints under.
const renderFailedMsg = "render failed"

// printValidationError prints a render failure in a user-friendly format.
//
// A *kernel.RenderError (the fail-closed gate after the build: a contract
// collision, unresolved demands, an over-subscribed provider contract,
// unmatched components, a not-routable platform no row explains, a failed
// pair) prints the kernel's message followed by the diagnostics rows it
// carries; a not-routable refusal carries no row, so its message is the
// whole output. A skew refusal (*liberrors.SkewError, before evaluation)
// prints the kernel's message verbatim: it already names the path and both
// versions. An older-core refusal (*liberrors.PlatformCoreTooOldError, before
// staging) prints verbatim too: the library's message names the platform,
// the missing field and the core release required. A missing-core refusal (*liberrors.ModuleCoreMissingError,
// a module that lists no core at the kernel's major, raised while the instance
// is synthesized) prints verbatim too, on one error line: the library's message
// names the module, the core path and the core paths the module lists. A duplicate-identity refusal (*object.DuplicateIdentitiesError,
// raised by the CLI from the library's helper after the render) is the
// library's message split at its first newline: the header under the
// render-failed header, the identity rows as details, so the CLI and the
// controller refuse the same module in the same words. Everything else goes
// through the shared validation funnel (grouped CUE positions, values schema
// failures, unresolved demands raised outside a render).
func printValidationError(err error) {
	if err == nil {
		return
	}
	var renderErr *kernel.RenderError
	if errors.As(err, &renderErr) {
		output.Error(fmt.Sprintf("%s: %s", renderFailedMsg, renderErr.Err))
		if details := formatRenderDiagnostics(renderErr.Diagnostics, output.IsVerbose()); details != "" {
			output.Details(details)
		}
		return
	}
	var skewErr *liberrors.SkewError
	if errors.As(err, &skewErr) {
		output.Error(fmt.Sprintf("%s: %s", renderFailedMsg, err))
		return
	}
	var tooOld *liberrors.PlatformCoreTooOldError
	if errors.As(err, &tooOld) {
		output.Error(fmt.Sprintf("%s: %s", renderFailedMsg, err))
		return
	}
	var missingCore *liberrors.ModuleCoreMissingError
	if errors.As(err, &missingCore) {
		output.Error(fmt.Sprintf("%s: %s", renderFailedMsg, missingCore))
		return
	}
	var dupErr *object.DuplicateIdentitiesError
	if errors.As(err, &dupErr) {
		// The type decides. The library's error exposes its header and its
		// identity rows only as one message, with no accessor for either, so
		// the message is cut at its first newline to lay it out. This is one
		// of the named text matches TestNoErrorTextMatch allows.
		header, rows, _ := strings.Cut(dupErr.Error(), "\n")
		output.Error(fmt.Sprintf("%s: %s", renderFailedMsg, header))
		if rows != "" {
			output.Details(rows)
		}
		return
	}
	cmdutil.PrintValidationError(renderFailedMsg, err)
}

// unprovidedHint is the remediation for a refusal with at least one
// unresolved demand the kernel marks unprovided: a provider-fulfilled
// contract nothing on the platform provides. It holds for every platform
// source.
const unprovidedHint = "a provider-fulfilled contract has no provider on this platform: install one, pass --platform <dir> with a platform that carries one, or pass --skip-unprovided to render the rest"

// Hints for a render refused against a platform generated from the render's
// own deps, where the fix is a pin or a platform rather than the module.
const (
	moduleDepsProviderHint    = "the module's own catalogs do not implement this contract; a provider-fulfilled contract comes from a platform: pass --platform <dir>"
	moduleDepsNoCatalogHint   = "the module pins no catalog under " + platform.CatalogPathPrefix + ": pin the catalogs it imports with 'opm module tidy', or pass --platform <dir>"
	instanceDepsProviderHint  = "the instance package's own catalogs do not implement this contract; a provider-fulfilled contract comes from a platform: pass --platform <dir>"
	instanceDepsNoCatalogHint = "the instance package pins no catalog under " + platform.CatalogPathPrefix + ": pin the catalogs its module imports with 'cue mod tidy' in the package directory, or pass --platform <dir>"
)

// refusalHint is the remediation a render refusal gets beside the kernel's
// verdict, or "" when there is none. A --platform directory pinning a core
// older than a field the kernel reads names the directory and the re-pin
// command; a generated platform pins the verified core, so no other source
// gets that hint. An unresolved demand the kernel marks unprovided names the
// three ways out, whatever the platform source.
// A contract collision gets no hint, checked first: the unresolved rows are
// read against an inventory the collision distorts (a colliding key has no
// defining catalog), so a provider hint would misdirect, and the collision
// row already names the fix.
// Otherwise, against a platform generated from the render's own deps (a
// module's or an instance package's), an unresolved demand names the
// provider-fulfilled route through --platform, and an unmatched component
// under a platform with no catalog names the missing pin and the tidy
// command for the kind.
func refusalHint(err error, res platform.Resolution) string {
	var collision *liberrors.ContractCollisionsError
	if errors.As(err, &collision) {
		return ""
	}
	var tooOld *liberrors.PlatformCoreTooOldError
	if errors.As(err, &tooOld) {
		if res.Source == platform.SourceFlagDir {
			return platform.CoreRepinHint(res.Dir)
		}
		return ""
	}
	var unresolved *liberrors.UnresolvedDemandsError
	isUnresolved := errors.As(err, &unresolved)
	if isUnresolved && anyUnprovided(unresolved.Demands) {
		return unprovidedHint
	}
	if res.Source != platform.SourceModuleDeps {
		return ""
	}
	providerHint, noCatalogHint := moduleDepsProviderHint, moduleDepsNoCatalogHint
	if res.DepsKind == platform.DepsInstance {
		providerHint, noCatalogHint = instanceDepsProviderHint, instanceDepsNoCatalogHint
	}
	if isUnresolved {
		return providerHint
	}
	var unmatched *liberrors.UnmatchedComponentsError
	if len(res.Catalogs) == 0 && errors.As(err, &unmatched) {
		return noCatalogHint
	}
	return ""
}

// anyUnprovided reports whether any demand is one --skip-unprovided would
// have skipped.
func anyUnprovided(demands []liberrors.UnresolvedDemand) bool {
	for i := range demands {
		if demands[i].Unprovided {
			return true
		}
	}
	return false
}

// formatRenderDiagnostics renders the refusing rows of a render's
// diagnostics as one block, in the existing validation-output style: first
// each colliding contract key with the registry entries defining it (its
// fix comes before any other, and every other row is read against the
// inventory it distorts), then each unresolved demand with its same-base alternatives, each unmatched
// component, each over-subscribed contract key with the catalogs competing
// for it, and each matched pair whose transformer output failed. Rows that
// did not refuse (matched pairs, unhandled traits, version rows) are not
// repeated here.
//
// In verbose mode each unmatched component is followed by the verdict on
// every candidate transformer the build evaluated for it — the required
// labels the predicate found missing, or the primitive FQNs the always-unify
// rung conflicted at — the evidence the kernel now carries on the rows. The
// default output keeps its one line per component.
func formatRenderDiagnostics(d kernel.RenderDiagnostics, verbose bool) string {
	var b strings.Builder
	for _, c := range d.Collisions {
		fmt.Fprintf(&b, "contract %q: defined by more than one enabled registry entry: %s\n", c.Key, strings.Join(c.Catalogs, ", "))
	}
	if len(d.Unresolved) > 0 {
		b.WriteString(cmdutil.FormatUnresolvedDemands(d.Unresolved))
		b.WriteString("\n")
	}
	for _, comp := range d.Unmatched {
		fmt.Fprintf(&b, "component %q: no transformer matched\n", comp.Component)
		if !verbose {
			continue
		}
		for _, v := range comp.Candidates {
			if v.Matched {
				continue
			}
			fmt.Fprintf(&b, "  candidate %q did not match: %s\n", v.Transformer, candidateReason(d.Unify, comp.Component, v))
		}
	}
	for _, o := range d.OverSubscribed {
		fmt.Fprintf(&b, "contract %q: provided by more than one enabled catalog: %s\n", o.Key, strings.Join(o.Catalogs, ", "))
	}
	for _, p := range d.FailedPairs {
		fmt.Fprintf(&b, "component %q: transformer %s failed\n", p.Component, p.Transformer)
	}
	return strings.TrimRight(b.String(), "\n")
}

// candidateReason words why one candidate was refused for a component: the
// labels the predicate rung found missing or divergent, else the primitive
// FQNs its unify refusal (looked up on the diagnostics' Unify rows, which the
// candidate verdict does not repeat) conflicted at.
func candidateReason(unify []liberrors.UnifyRefusal, component string, v liberrors.CandidateVerdict) string {
	if len(v.MissingLabels) > 0 {
		return "missing labels " + strings.Join(v.MissingLabels, ", ")
	}
	for _, u := range unify {
		if u.Component == component && u.Transformer == v.Transformer && len(u.Conflicts) > 0 {
			return "bodies conflict at " + strings.Join(u.Conflicts, ", ")
		}
	}
	return "bodies do not unify"
}
