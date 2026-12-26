package platform

import (
	"context"
	"errors"
	"fmt"

	"golang.org/x/mod/semver"

	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/publish"
)

// seedCatalogs are the catalogs a new cluster Platform starts on, one per
// major of the first-party catalog. The majors serve one Platform side by
// side: catalog 4 for the modules that exist, catalog 5 for new ones.
var seedCatalogs = []struct {
	path string
	// minController is the first controller MAJOR.MINOR that may get the
	// catalog; empty for any controller. An older controller does not refuse
	// a new version that starts an app on an empty disk, which catalog 5 can.
	minController string
}{
	{path: config.DefaultCatalogPath},
	{path: config.Catalog5Path, minController: "v1.5"},
}

// Seed is what `opm controller install` puts in a new cluster Platform.
type Seed struct {
	// Entries are the subscriptions, one per catalog major.
	Entries []Entry
	// LeftOut are the majors that are not in Entries.
	LeftOut []LeftOut

	// refusals are the judged refusals of the majors no version was selected
	// for, by path.
	refusals map[string]*RefusalError
}

// LeftOut is a catalog major that a Platform does not start on, and why.
type LeftOut struct {
	Path   string
	Reason string
}

// ResolveSeed resolves the newest published release, or with prerelease the
// newest prerelease, of each catalog major a new Platform starts on. A major
// with nothing to select is left out; when no major has a version the error
// is the *RefusalError of the first. A listing that never completes fails.
func ResolveSeed(ctx context.Context, registry string, prerelease bool) (Seed, error) {
	client, err := publish.NewRegistryClient(registry)
	if err != nil {
		return Seed{}, err
	}
	return resolveSeed(ctx, client, registry, prerelease)
}

// resolveSeed is ResolveSeed over an already-built lister.
func resolveSeed(ctx context.Context, lister versionLister, registry string, prerelease bool) (Seed, error) {
	seed := Seed{refusals: map[string]*RefusalError{}}
	for _, c := range seedCatalogs {
		version, err := resolveCatalogVersion(ctx, lister, registry, c.path, prerelease)
		var refusal *RefusalError
		switch {
		case errors.As(err, &refusal):
			seed.refusals[c.path] = refusal
			seed.LeftOut = append(seed.LeftOut, LeftOut{Path: c.path, Reason: fmt.Sprintf("%s (registry %s)", refusal.Refusal.Headline, registry)})
		case err != nil:
			return Seed{}, err
		default:
			seed.Entries = append(seed.Entries, Entry{Path: c.path, Version: version, Enable: true})
		}
	}
	if len(seed.Entries) == 0 {
		return Seed{}, seed.refusals[seedCatalogs[0].path]
	}
	return seed, nil
}

// ForController returns the seed without the catalogs that the controller
// version to be installed is too old for. When nothing remains the error is
// the refusal of the first major that had no version.
func (s Seed) ForController(version string) (Seed, error) {
	minimum := map[string]string{}
	for _, c := range seedCatalogs {
		minimum[c.path] = c.minController
	}
	out := Seed{LeftOut: append([]LeftOut(nil), s.LeftOut...), refusals: s.refusals}
	for _, e := range s.Entries {
		if m := minimum[e.Path]; m != "" && semver.Compare(semver.MajorMinor(version), m) < 0 {
			out.LeftOut = append(out.LeftOut, LeftOut{Path: e.Path, Reason: fmt.Sprintf(
				"it needs controller %s or newer, and this install deploys %s", m[1:], version)})
			continue
		}
		out.Entries = append(out.Entries, e)
	}
	if len(out.Entries) == 0 {
		for _, c := range seedCatalogs {
			if r := s.refusals[c.path]; r != nil {
				return Seed{}, r
			}
		}
		return Seed{}, fmt.Errorf("no catalog fits controller %s", version)
	}
	return out, nil
}
