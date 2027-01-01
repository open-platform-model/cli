package render

import (
	"context"

	"github.com/open-platform-model/cli/internal/findings"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/library/opm/k8s/revisions"
	"github.com/open-platform-model/library/opm/kernel"
	"github.com/open-platform-model/library/opm/module"

	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/modref"
	"github.com/open-platform-model/cli/internal/platform"
)

// Result is the output of the shared render workflow.
type Result struct {
	Resources []*unstructured.Unstructured
	// Instance is the acquired instance's metadata as the kernel decoded it,
	// the library's type; only Namespace may differ, when the --namespace
	// flag or env override applied. Was: Release (enhancement 0002).
	Instance module.InstanceMetadata
	// Module is the embedded module's metadata, the library's type, decoded
	// from the instance package (the canonical spec.module reference is
	// derived from it by CanonicalModuleRef).
	Module module.ModuleMetadata

	// Pairs are the matched (component, transformer) pairs the render
	// evaluated, in build order — the kernel's diagnostics, shown by the
	// transformer-match output.
	Pairs []kernel.RenderPair

	// Warnings are the render's advisory facts, worded by the CLI from the
	// kernel's diagnostics rows (formatAdvisories): unhandled optional traits
	// and, under the warn skew policy, catalog version skew. Non-empty is
	// not failure; every entry is shown to the user.
	Warnings []string

	// Platform is the resolved platform-source provenance (enhancement 0006).
	Platform platform.Resolution

	// RenderDigest is the library's shared render digest
	// (opm/k8s/inventory.RenderDigest) over the render's single export. It
	// leaves the managed-by value out, so the CLI and the controller digest one
	// render equally (enhancement 0012). Written verbatim to
	// status.lastAppliedRenderDigest so a future ownership transfer has a
	// recorded value to verify against (enhancement 0006).
	RenderDigest string

	// Values is the single unified values blob the render consumed, decoded to
	// a JSON-shaped map. The apply workflow writes it verbatim to the
	// ModuleInstance CR's spec.values (enhancement 0006). Nil when the
	// instance carries no values or they could not be decoded.
	Values map[string]any

	// ValuesError is set when a value cannot be recorded exactly. Values is
	// then nil, and an apply refuses before any write.
	ValuesError error

	// SourceLocal is the render-provenance signal (enhancement 0006): true
	// when the module bytes did not come from pure registry resolution — the
	// main module is a local directory, or its cue.mod/local-module.cue carries
	// a replaceWith. The apply workflow stamps
	// module-instance.opmodel.dev/source: local on the CR accordingly.
	SourceLocal bool

	// RequiredContracts is the instance's contract demand as the kernel
	// reports it, sorted and deduplicated. The apply workflow records it on
	// the ModuleInstance, where the controller counts who needs a provider.
	RequiredContracts []string

	// Skipped is every demand the kernel skipped under --skip-unprovided,
	// in build order (the kernel's rows, taken whole). Empty without the
	// flag. The apply workflow records them on the ModuleInstance.
	Skipped []kernel.SkippedDemand
}

func (r *Result) HasWarnings() bool {
	return len(r.Warnings) > 0
}

func (r *Result) ResourceCount() int {
	return len(r.Resources)
}

type InstanceFileOpts struct {
	// InstanceFilePath names the instance: a .cue file or its package
	// directory.
	InstanceFilePath string

	// ModuleCommand is the module command a module package is pointed at
	// when one is given in place of an instance ("opm module build" for
	// instance build). Empty points at the module command group.
	ModuleCommand string

	// ValuesFiles are -f files layered onto the instance package as kernel
	// values sources, in order.
	ValuesFiles []string

	// PlatformFlag is the --platform platform module directory (enhancement 0006;
	// highest platform-source precedence).
	PlatformFlag string
	// ClusterPlatform reads the cluster Platform CR. nil skips the cluster:
	// the render resolves --platform, else the instance package's own deps.
	ClusterPlatform platform.ClusterPlatformGetter
	// ClusterOptional makes any cluster read failure warn and fall back to
	// the deps instead of failing the render (instance build and vet).
	ClusterOptional bool

	// SkipUnprovided is --skip-unprovided: the kernel's switch to skip
	// provider-fulfilled demands nothing on the platform provides.
	SkipUnprovided bool

	// RuntimeName, when set, chooses the runtime name the kernel stamps as
	// the managed-by label. It is called with the instance's name and
	// namespace after the acquire and the namespace check, before the
	// platform is resolved; an error fails the render as a general error.
	// nil keeps the package's RuntimeName. A chooser that returns an empty
	// name without an error is refused as a general error.
	RuntimeName func(ctx context.Context, name, namespace string) (string, error)

	K8sConfig *config.ResolvedKubernetesConfig
	Config    *config.GlobalConfig
}

// ModuleOpts configures rendering a module through the synthesis path (no
// instance.cue on disk): a local module-package directory (ModulePath) or a
// published module resolved from the registry (Published).
type ModuleOpts struct {
	// Relocate, when set, moves the findings of a failed render to where the
	// values came from.
	Relocate findings.Relocate

	// ModulePath is the directory containing the user's module CUE package.
	// Unused when Published is set.
	ModulePath string

	// Published, when set, is the resolved published module to acquire from
	// the registry instead of a local directory.
	Published *modref.Resolution

	// ValuesFiles, when non-empty, override the module's debugValues.
	ValuesFiles []string

	// Values, when non-empty, are the values sources used instead of
	// ValuesFiles and debugValues, checked against #config before synthesis
	// like -f files. Controller install hands its merged values here.
	Values []kernel.Source

	// Namespace, when set, is the synthetic instance's namespace, taking
	// precedence over the --namespace flag and the environment.
	Namespace string

	// DepsOnly renders against the module's own dependency pins only: no
	// --platform and no cluster Platform read, whatever PlatformFlag and
	// ClusterPlatform hold. Controller install sets it, so repairing the
	// controller never depends on the Platform it serves.
	DepsOnly bool

	// Name overrides the synthetic metadata.name. Empty falls back to
	// "<module.metadata.name>-debug".
	Name string

	// RuntimeName, when set, is the managed-by value of the objects instead
	// of the package's RuntimeName.
	RuntimeName string

	// fromRecord says that the instance exists, so it is not called synthetic.
	fromRecord bool

	// sameAs is a build whose platform this one takes, in place of looking for
	// one.
	sameAs *Result

	// catalogs, when there are any, are what the render falls back to instead
	// of the pins of the module.
	catalogs []revisions.Catalog

	// PlatformFlag is the --platform platform module directory (enhancement 0006;
	// highest platform-source precedence).
	PlatformFlag string
	// ClusterPlatform reads the cluster Platform CR. nil (module build and
	// vet) skips the cluster: the render resolves --platform, else the
	// module's own deps. module apply sets it, and falls back to the deps
	// when the cluster has no readable Platform.
	ClusterPlatform platform.ClusterPlatformGetter

	// SkipUnprovided is --skip-unprovided: the kernel's switch to skip
	// provider-fulfilled demands nothing on the platform provides.
	SkipUnprovided bool

	K8sConfig *config.ResolvedKubernetesConfig
	Config    *config.GlobalConfig
}

type ShowOutputOpts struct {
	Verbose bool
}
