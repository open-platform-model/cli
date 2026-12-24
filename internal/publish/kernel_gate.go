package publish

import (
	"context"
	"errors"

	liberrors "github.com/open-platform-model/library/opm/errors"
)

// gateKernelLoad (msg 12) acquires a module tree through the kernel's module
// acquire — the same verb `opm module build` and the controller use — and
// turns a refusal into a publish refusal carrying the kernel's own error.
// Publish must not judge a module loadable by any test the kernel does not
// apply (enhancement 0011: publish never judges an artifact differently from
// a consumer). Modules only: a catalog is acquired by a platform's import,
// not loaded as a module.
//
// up is the staged upload, or nil to load the tree where it is (vet).
//
// Skipped when an identity field is open or absent: those trees are already
// refused (or filled by --version) by the identity gates, and the loader
// would name the same missing value a second time. One cause, one refusal.
// gateUploadLoads covers the upload of a filled one.
func gateKernelLoad(ctx context.Context, p *Plan, opts Options, up *upload) {
	if p.Kind != KindModule {
		return
	}
	for _, f := range p.Identity {
		if f.State != StateConcrete {
			return
		}
	}
	p.KernelChecked = true
	dir := p.Dir
	if up != nil {
		dir = up.dir
	}
	_, err := opts.Kernel.AcquireModuleFromDir(ctx, dir)
	if up != nil && err != nil {
		err = up.relative(err)
	}
	if err == nil {
		p.KernelAccepted = true
		return
	}
	p.refuse(Refusal{
		Headline: "the kernel would refuse to load this module",
		Evidence: [][]string{{"loader", err.Error()}},
		Consequence: "opm module build and the controller load modules through this loader; a\n" +
			"published tag would be unloadable everywhere it is consumed.",
		Action: kernelLoadAction(err),
	})
}

// kernelLoadAction maps the loader's sentinel to the runnable fix.
func kernelLoadAction(err error) string {
	switch {
	case errors.Is(err, liberrors.ErrMissingRequiredField):
		return "Make the field a concrete literal in identity/identity.cue and reference it\n" +
			"from metadata (see opm module vet)"
	case errors.Is(err, liberrors.ErrWrongKind):
		return "Publish the artifact with its own command: opm catalog publish for a catalog"
	case errors.Is(err, liberrors.ErrInvalidPackage):
		return "Fix the package layout: exactly one CUE package at the module root"
	default:
		return "Fix the loader error above and re-run: opm module publish --dry-run"
	}
}
