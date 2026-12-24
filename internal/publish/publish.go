// Package publish implements the identity-driven publish pipeline shared by
// `opm module publish` and `opm catalog publish` (enhancement 0011, slice
// cli-publish-pipeline).
//
// The pipeline derives every coordinate from what the artifact itself
// declares — decode the tree, read identity/identity.cue, unify it against
// core's #IdentityPackage, split metadata.modulePath into repository and
// major — and never edits the artifact to match a coordinate. What is
// published is exactly the committed tree (enhancement 0011). Every evaluable gate runs,
// refusals accumulate into one list, and the resolved plan prints before any
// push; --dry-run stops after the plan.
package publish

import (
	"fmt"
	"strings"

	"cuelang.org/go/cue"
	"cuelang.org/go/mod/modconfig"
	"cuelang.org/go/mod/modregistry"

	"github.com/open-platform-model/library/opm/kernel"

	"github.com/open-platform-model/cli/internal/cuemod"
)

// Kind names the artifact kind being published. The two entry points differ
// by exactly three predicates: where identity's package name matters, whether
// the package-name gate applies, and whether the local-override gate can be
// waived.
type Kind string

// The two artifact kinds the pipeline publishes.
const (
	KindModule  Kind = "module"
	KindCatalog Kind = "catalog"
)

// Options carries one publish invocation's inputs.
type Options struct {
	// Dir is the artifact tree's root directory (holds cue.mod/ and
	// identity/).
	Dir string

	// Kind selects the entry point's differences (package-name gate,
	// override-gate waiver).
	Kind Kind

	// Context is the CUE context every load and lookup runs in: the context
	// IdentitySchema and the gate schemas were built in, so the loaded
	// packages can unify with them.
	Context *cue.Context

	// Kernel is the invocation's kernel. The kernel-load gate acquires the
	// module tree through it (Kernel.AcquireModuleFromDir — the same verb
	// `opm module build` and the controller use), classifying a refusal by the
	// shape-gate sentinels the library's errors package declares. The caller
	// supplies the one kernel it already built for the invocation, carrying
	// the registry mapping; the gate constructs none of its own. Required by
	// Run and VetChecks.
	Kernel *kernel.Kernel

	// IdentitySchema is core's #IdentityPackage definition, resolved from the
	// kernel's schema cache. The identity package is validated by unifying
	// against it, so CUE produces the diagnostic (refusal 10).
	IdentitySchema cue.Value

	// MemberFQNGateSchema is core's #CatalogMemberFQNGate definition, resolved
	// beside IdentitySchema. Required for catalog publish; module publish
	// never reads it.
	MemberFQNGateSchema cue.Value

	// TraitOptionalGateSchema is core's #TraitOptionalGate definition,
	// resolved beside IdentitySchema. Required for catalog publish.
	TraitOptionalGateSchema cue.Value

	// Registry is the resolved CUE registry (flag > env > config). Empty
	// inherits the process environment.
	Registry string

	// VersionFlag is --version: fills an open identity Version or asserts a
	// concrete one, never overwrites. Empty means absent.
	VersionFlag string

	// SkipOverrideCheck waives the local-override gate. Module publish only;
	// it never changes resolution — replacements are ignored either way.
	SkipOverrideCheck bool
}

// requireInputs is the precondition Run and VetChecks share: without a
// Context nothing builds, without a Kernel the kernel-load gate cannot
// acquire, and without the IdentitySchema identity cannot be judged.
func (o Options) requireInputs() error {
	switch {
	case o.Context == nil:
		return fmt.Errorf("publish: Options.Context is required")
	case o.Kernel == nil:
		return fmt.Errorf("publish: Options.Kernel is required")
	case !o.IdentitySchema.Exists():
		return fmt.Errorf("publish: Options.IdentitySchema is required")
	}
	return nil
}

// IdentityFieldState classifies an identity field per the tristate of enhancement 0011.
type IdentityFieldState string

// The three states an identity field can be in. Only concrete is publishable;
// open becomes publishable when --version fills it; absent is a malformed
// artifact (refusal 10 names it), never fillable.
const (
	StateConcrete IdentityFieldState = "concrete"
	StateOpen     IdentityFieldState = "open"
	StateAbsent   IdentityFieldState = "absent"
)

// IdentityField is one identity field's resolved state in the plan.
type IdentityField struct {
	// Name is the schema-fixed field name ("ModulePath", "Version").
	Name string
	// State is the tristate of enhancement 0011.
	State IdentityFieldState
	// Value is the concrete value, when State is concrete.
	Value string
	// Defaulted reports the value came from a CUE default — concrete, with
	// the default as its value (the committed, release-automation-owned
	// declaration).
	Defaulted bool
	// Filled reports --version is filling this open field on this invocation.
	Filled bool
	// Pos is the field's declaration position (file:line), when known.
	Pos string
}

// Replacement is one cue.mod/local-module.cue replaceWith entry, reported
// beside the registry version that supersedes it.
type Replacement struct {
	// Path is the replaced dependency's module path, major included.
	Path string
	// ReplaceWith is the local directory or fork the working tree points at.
	ReplaceWith string
	// PublishedVersion is the version cue.mod/module.cue pins — what the
	// published artifact will resolve instead. Empty when the dep is not
	// pinned.
	PublishedVersion string
}

// Plan is everything publish resolves before it pushes — 0011's #PublishPlan
// as data. Every field is derived from the artifact or supplied deliberately;
// nothing is invented.
type Plan struct {
	// DryRun words the verdict of a run that pushes nothing.
	DryRun bool

	Kind Kind
	Dir  string

	// ModuleName is the authored metadata.name, set by VetChecks when it is a
	// concrete string (empty otherwise) for vet's log prefix.
	ModuleName string

	// DeclaredPath is the artifact's own identity ModulePath — the complete
	// CUE module path including the major (read, never composed).
	DeclaredPath string
	// CueModPath is cue.mod/module.cue's module: line; CueModPos its position.
	CueModPath string
	CueModPos  string
	// RegistryRepo and Major are DeclaredPath split at "@".
	RegistryRepo string
	Major        string

	// Tag is what would be pushed ("v" + effective version); TagSource names
	// where the version came from.
	Tag       string
	TagSource string

	// Identity holds the per-field states.
	Identity []IdentityField

	// OverridePresent reports cue.mod/local-module.cue exists with
	// replacements; OverrideWaived that --skip-override-check waived the gate
	// (modules only). Replacements lists the entries either way.
	OverridePresent bool
	OverrideWaived  bool

	// KernelChecked reports that the kernel loader gate ran (msg 12); a
	// module whose identity is open or absent skips it, so the row is
	// omitted rather than misread as a pass. KernelAccepted is its verdict.
	KernelChecked  bool
	KernelAccepted bool
	Replacements   []Replacement

	// FillVersion, when non-empty, is the version --version fills into an open
	// Version (enhancement 0011). The uploaded identity/identity.cue holds it,
	// and Push writes it into the working tree once the push has succeeded.
	FillVersion string

	// LeftOut lists the symbolic links the publish does not upload and that
	// the artifact does not load through.
	LeftOut []SymLink
	// embedded holds the paths the artifact's embed attributes name.
	embedded map[string]bool

	// Files lists what the publish uploads, and TotalSize their sum in bytes.
	Files     []UploadFile
	TotalSize int64

	// zip is the upload itself, built once: the gates judge the files it was
	// made from and Push sends these bytes.
	zip []byte

	// RegistryChecked reports the already-published lookup completed. When
	// the registry was unreachable it stays false, and a refusal-free plan
	// renders INCOMPLETE rather than a GO the gates never finished earning.
	RegistryChecked bool

	// CatalogGates carries the catalog-only gates' per-gate outcome counts
	// (member/posture/compat). Zero-valued for modules.
	CatalogGates CatalogGateOutcomes

	// CompatChecked reports the compatibility walk completed (catalogs only).
	// A walk aborted mid-flight by a transport failure leaves it false, and a
	// refusal-free plan renders INCOMPLETE — no partial verdict (the
	// connectivity contract of enhancement 0010 extends to the member walk).
	CompatChecked bool

	// Refusals is the accumulated refusal list. Empty means GO.
	Refusals []Refusal

	// registryClient is the client the already-published lookup built,
	// carried so Push does not resolve registry configuration and
	// credentials a second time.
	registryClient *modregistry.Client

	// members is the enumerated member list (catalogs only), carried from the
	// local gates to the compatibility gate so the tree is walked once.
	members []Member

	// publishedVersions is what the already-published lookup enumerated,
	// carried so the predecessor scan does not repeat the round-trip.
	publishedVersions []string
}

// Go reports whether every gate passed.
func (p *Plan) Go() bool { return len(p.Refusals) == 0 }

// refuse appends a refusal to the plan.
func (p *Plan) refuse(r Refusal) { p.Refusals = append(p.Refusals, r) }

// ConnectivityError reports the registry could not be reached for a lookup or
// a push. It is not a refusal: the artifact was never judged. Commands map it
// to ExitConnectivityError (3).
type ConnectivityError struct {
	// Op names the registry operation that failed.
	Op  string
	Err error
}

func (e *ConnectivityError) Error() string {
	return fmt.Sprintf("registry unreachable: %s: %v", e.Op, e.Err)
}

func (e *ConnectivityError) Unwrap() error { return e.Err }

// RegistryError reports a registry lookup, fetch or push that failed for a
// reason other than getting no response: the registry answered with a
// failure, or the operation failed on the way to it. It is not a
// *ConnectivityError, and like one it is not a refusal: the artifact was
// never judged.
type RegistryError struct {
	// Op names the registry operation that failed.
	Op string
	// Unauthorized is true when the registry refused the caller (401 or
	// 403): the credentials are missing, wrong, or may not do this.
	Unauthorized bool
	// Host is the registry host the operation was routed to, in the form
	// `opm registry login` takes (with +insecure for plain HTTP), or "" when
	// it is not known.
	Host string
	Err  error
}

func (e *RegistryError) Error() string {
	if e.Unauthorized {
		return fmt.Sprintf("registry refused the credentials (authentication or permission): %s: %v", e.Op, e.Err)
	}
	return fmt.Sprintf("registry operation failed: %s: %v", e.Op, e.Err)
}

func (e *RegistryError) Unwrap() error { return e.Err }

// RegistryFailure names a failed registry operation by its cause, from the
// library's typed classification: no response at all is a
// *ConnectivityError, and everything else is a *RegistryError, marked
// Unauthorized for a 401 or 403 answer and carrying host. The cause stays
// wrapped and in the message. A refusal by the token endpoint of a registry
// that hands out bearer tokens is a refusal like any other.
func RegistryFailure(op, host string, err error) error {
	if cuemod.IsConnectivityError(err) {
		return &ConnectivityError{Op: op, Err: err}
	}
	return &RegistryError{Op: op, Unauthorized: cuemod.IsUnauthorized(err), Host: host, Err: err}
}

// RegistryHost names the host the registry mapping (CUE_REGISTRY syntax;
// empty reads CUE_REGISTRY from the environment) routes modulePath to, in
// the form `opm registry login` takes: the host, with +insecure when it is
// served over plain HTTP. It returns "" when the mapping does not resolve.
func RegistryHost(registry, modulePath string) string {
	resolver, err := modconfig.NewResolver(&modconfig.Config{CUERegistry: registry})
	if err != nil {
		return ""
	}
	base, _, _ := strings.Cut(modulePath, "@")
	loc, ok := resolver.ResolveToLocation(base, "v0.0.0")
	if !ok || loc.Host == "" {
		return ""
	}
	if loc.Insecure {
		return loc.Host + "+insecure"
	}
	return loc.Host
}

// NeverPublished reports whether the registry listed no version of the path.
func (p *Plan) NeverPublished() bool { return len(p.publishedVersions) == 0 }
