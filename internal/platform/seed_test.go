package platform

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/publish"
)

// pathLister answers one version listing per major-suffixed path.
type pathLister struct {
	versions map[string][]string
	errs     map[string]error
}

func (l pathLister) ModuleVersions(_ context.Context, modulePath string) ([]string, error) {
	return l.versions[modulePath], l.errs[modulePath]
}

const (
	cat4 = config.DefaultCatalogPath
	cat5 = config.Catalog5Path
)

func both() pathLister {
	return pathLister{versions: map[string][]string{
		cat4: {"v4.10.0", "v4.11.0", "v4.12.0-rc.1"},
		cat5: {"v5.0.0", "v5.1.0-rc.1"},
	}}
}

func TestResolveSeed(t *testing.T) {
	cases := []struct {
		name       string
		lister     pathLister
		prerelease bool
		want       []Entry
		leftOut    []string
	}{
		{name: "both majors", lister: both(), want: []Entry{
			{Path: cat4, Version: "4.11.0", Enable: true}, {Path: cat5, Version: "5.0.0", Enable: true}}},
		{name: "prerelease of each major", lister: both(), prerelease: true, want: []Entry{
			{Path: cat4, Version: "4.12.0-rc.1", Enable: true}, {Path: cat5, Version: "5.1.0-rc.1", Enable: true}}},
		{name: "a mirror that holds only catalog 4",
			lister:  pathLister{versions: map[string][]string{cat4: {"v4.11.0"}}},
			want:    []Entry{{Path: cat4, Version: "4.11.0", Enable: true}},
			leftOut: []string{cat5}},
		{name: "a mirror that holds only catalog 5",
			lister:  pathLister{versions: map[string][]string{cat5: {"v5.0.0"}}},
			want:    []Entry{{Path: cat5, Version: "5.0.0", Enable: true}},
			leftOut: []string{cat4}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			seed, err := resolveSeed(context.Background(), c.lister, "ghcr.io/example", c.prerelease)
			require.NoError(t, err)
			assert.Equal(t, c.want, seed.Entries)
			var paths []string
			for _, l := range seed.LeftOut {
				paths = append(paths, l.Path)
				assert.NotEmpty(t, l.Reason)
			}
			assert.Equal(t, c.leftOut, paths)
		})
	}
}

func TestResolveSeed_NoMajorRefusesNamingCatalog4(t *testing.T) {
	_, err := resolveSeed(context.Background(), pathLister{}, "ghcr.io/example", false)
	var refusal *RefusalError
	require.ErrorAs(t, err, &refusal)
	assert.Contains(t, refusal.Refusal.Headline, cat4)
	assert.Equal(t, cat4, refusal.Unserved())
}

// A listing that never answered judged nothing, so it is not "not published".
func TestResolveSeed_ListingFailureFails(t *testing.T) {
	l := both()
	l.errs = map[string]error{cat5: errors.New("dial tcp: connection refused")}
	_, err := resolveSeed(context.Background(), l, "ghcr.io/example", false)
	var conn *publish.ConnectivityError
	require.ErrorAs(t, err, &conn)
}

func TestSeedForController(t *testing.T) {
	seed, err := resolveSeed(context.Background(), both(), "ghcr.io/example", false)
	require.NoError(t, err)

	for _, v := range []string{"v1.5.0", "v1.6.0", "v2.0.0-beta.1", "v1.5.0-rc.1"} {
		got, err := seed.ForController(v)
		require.NoError(t, err, v)
		assert.Len(t, got.Entries, 2, v)
		assert.Empty(t, got.LeftOut, v)
	}

	got, err := seed.ForController("v1.4.2")
	require.NoError(t, err)
	assert.Equal(t, []Entry{{Path: cat4, Version: "4.11.0", Enable: true}}, got.Entries)
	require.Len(t, got.LeftOut, 1)
	assert.Equal(t, cat5, got.LeftOut[0].Path)
	assert.Contains(t, got.LeftOut[0].Reason, "1.5")
	assert.Contains(t, got.LeftOut[0].Reason, "v1.4.2")
	assert.Len(t, seed.Entries, 2, "the resolved seed is not changed")
}

// An older controller on a registry without catalog 4 has nothing to start on.
func TestSeedForController_NothingLeftRefuses(t *testing.T) {
	seed, err := resolveSeed(context.Background(), pathLister{versions: map[string][]string{cat5: {"v5.0.0"}}}, "ghcr.io/example", false)
	require.NoError(t, err)
	_, err = seed.ForController("v1.4.2")
	var refusal *RefusalError
	require.ErrorAs(t, err, &refusal)
	assert.Contains(t, refusal.Refusal.Headline, cat4)
}

// The warning about a left-out major says what is right for its reason, and
// never only to add it.
func TestSeedLeftOutAdvice(t *testing.T) {
	seed, err := resolveSeed(context.Background(), both(), "ghcr.io/example", false)
	require.NoError(t, err)
	old, err := seed.ForController("v1.4.2")
	require.NoError(t, err)
	require.Len(t, old.LeftOut, 1)
	assert.Contains(t, old.LeftOut[0].Advice, "Upgrade the controller to 1.5.0 or newer first")

	seed, err = resolveSeed(context.Background(), pathLister{versions: map[string][]string{cat4: {"v4.11.0"}}}, "ghcr.io/example", false)
	require.NoError(t, err)
	require.Len(t, seed.LeftOut, 1)
	advice := seed.LeftOut[0].Advice
	assert.Contains(t, advice, "Publish or mirror it to the registry first")
	assert.Contains(t, advice, "does not build")
	assert.NotContains(t, advice, "Upgrade the controller")

	// Both reasons: the older controller is named too.
	old, err = seed.ForController("v1.4.2")
	require.NoError(t, err)
	require.Len(t, old.LeftOut, 1)
	assert.Contains(t, old.LeftOut[0].Advice, "Publish or mirror it")
	assert.Contains(t, old.LeftOut[0].Advice, "Upgrade the controller to 1.5.0 or newer")
}

// Prerelease mode never loses a major that has a release: the major takes its
// newest release.
func TestResolveSeed_PrereleaseFallsBackToTheRelease(t *testing.T) {
	l := pathLister{versions: map[string][]string{cat4: {"v4.11.0"}, cat5: {"v5.0.0", "v5.1.0-beta.1"}}}
	seed, err := resolveSeed(context.Background(), l, "ghcr.io/example", true)
	require.NoError(t, err)
	assert.Equal(t, []Entry{{Path: cat4, Version: "4.11.0", Enable: true}, {Path: cat5, Version: "5.1.0-beta.1", Enable: true}}, seed.Entries)
	assert.Empty(t, seed.LeftOut)
}
