package publish

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"cuelang.org/go/mod/modconfig"
	"cuelang.org/go/mod/modregistry"
	"cuelang.org/go/mod/module"
	"golang.org/x/mod/semver"

	"github.com/open-platform-model/library/opm/helper/registryhttp"

	"github.com/open-platform-model/cli/internal/cueedit"
)

// NewRegistryClient builds a module-registry client through the same resolver
// chain reads use: modconfig routes by CUE registry syntax and layers Docker
// and Podman credentials under CUE's logins.json, so push and pull share one
// path (enhancement 0011). No os.Setenv — the resolved registry rides the config struct.
func NewRegistryClient(registry string) (*modregistry.Client, error) {
	resolver, err := modconfig.NewResolver(&modconfig.Config{CUERegistry: registry, Transport: registryhttp.Transport()})
	if err != nil {
		return nil, fmt.Errorf("resolving registry configuration: %w", err)
	}
	return modregistry.NewClientWithResolver(resolver), nil
}

// gateAlreadyPublished is refusal 8 of enhancement 0011: a published tag names fixed bytes
// permanently, so publishing over one is refused — no flag or mode turns it
// into a success. A failed lookup is not a refusal, because the artifact was
// never judged: an unreachable registry is a *ConnectivityError, and a
// registry that answered with a failure is a *RegistryError (RegistryFailure).
func gateAlreadyPublished(ctx context.Context, p *Plan, opts Options) error {
	if p.DeclaredPath == "" || p.Tag == "" {
		return nil
	}
	client, err := NewRegistryClient(opts.Registry)
	if err != nil {
		return err
	}
	versions, err := client.ModuleVersions(ctx, p.DeclaredPath)
	if err != nil {
		return RegistryFailure(fmt.Sprintf("listing published versions of %s", p.DeclaredPath), RegistryHost(opts.Registry, p.DeclaredPath), err)
	}
	p.RegistryChecked = true
	p.registryClient = client
	p.publishedVersions = versions
	for _, v := range versions {
		if v != p.Tag {
			continue
		}
		p.refuse(Refusal{
			Headline:    fmt.Sprintf("%s already holds %s", p.DeclaredPath, p.Tag),
			Consequence: "A published tag names fixed bytes permanently. Publishing cannot replace\nit, and this command will not silently do nothing.",
			Action:      fmt.Sprintf("Bump and retry:  opm %s version set %s%s", p.Kind, nextPatch(p.Tag), dirArgument(opts.Dir)),
		})
		return nil
	}
	return nil
}

// Push publishes the plan: put the zip that Run built and judged through
// CUE's own module machinery, then write a pending --version fill into the
// working tree (enhancement 0011), so a failed push changes nothing. Callers
// invoke it only on a GO plan outside --dry-run. A failed push is named by
// RegistryFailure.
func Push(ctx context.Context, opts Options, p *Plan) error {
	if !p.Go() {
		return fmt.Errorf("internal error: push invoked on a refused plan")
	}
	if p.zip == nil {
		return errNoUpload
	}

	mv, err := module.NewVersion(p.DeclaredPath, p.Tag)
	if err != nil {
		return fmt.Errorf("forming module version from %s and %s: %w", p.DeclaredPath, p.Tag, err)
	}

	client := p.registryClient
	if client == nil {
		if client, err = NewRegistryClient(opts.Registry); err != nil {
			return err
		}
	}
	if err := client.PutModule(ctx, mv, bytes.NewReader(p.zip), int64(len(p.zip))); err != nil {
		return RegistryFailure(fmt.Sprintf("pushing %s:%s", p.RegistryRepo, p.Tag), RegistryHost(opts.Registry, p.DeclaredPath), err)
	}

	if p.FillVersion != "" {
		if _, err := cueedit.SetIdentityVersion(p.Dir, p.FillVersion); err != nil {
			return fmt.Errorf("%s:%s is published, but the version could not be written into identity/identity.cue: %w", p.RegistryRepo, p.Tag, err)
		}
	}
	return nil
}

// nextPatch suggests the patch bump after tag for refusal 8's action.
func nextPatch(tag string) string {
	if !semver.IsValid(tag) {
		return "<next-version>"
	}
	var major, minor, patch int
	if _, err := fmt.Sscanf(semver.Canonical(tag), "v%d.%d.%d", &major, &minor, &patch); err != nil {
		return "<next-version>"
	}
	return fmt.Sprintf("%d.%d.%d", major, minor, patch+1)
}

// dirArgument is the directory to add to a command of a hint, "" for the
// current one.
func dirArgument(dir string) string {
	if dir == "" || dir == "." {
		return ""
	}
	if strings.ContainsAny(dir, " \t'\"$\\") {
		return " '" + strings.ReplaceAll(dir, "'", `'\''`) + "'"
	}
	return " " + dir
}
