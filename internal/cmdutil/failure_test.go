package cmdutil

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/cuemod/cuemodtest"
)

func TestNamedIn(t *testing.T) {
	modules := []string{"example.com/dep@v0", "example.com/dep2@v0", "opmodel.dev/catalogs/opm@v4"}
	for _, tc := range []struct {
		text string
		want []string
	}{
		{"cannot fetch example.com/dep@v0.2.0: 403", []string{"example.com/dep@v0"}},
		{`cannot find package "example.com/dep2"`, []string{"example.com/dep2@v0"}},
		{"cannot find module providing package opmodel.dev/catalogs/opm/resources@v4", []string{"opmodel.dev/catalogs/opm@v4"}},
		{`Get "http://r/v2/example.com/dep/blobs/x": refused`, []string{"example.com/dep@v0"}},
		{`cannot find package "example.org/typo@v0"`, nil},
		{"my-example.com/dep-x is something else", nil},
	} {
		assert.Equal(t, tc.want, namedIn(errors.New(tc.text), modules), tc.text)
	}
}

// The failure that led to the question stays in the message of a refusal.
func TestDeniedError_KeepsTheCause(t *testing.T) {
	cuemodtest.ColdCache(t)
	t.Setenv("DOCKER_CONFIG", t.TempDir())
	cfg := &config.GlobalConfig{Registry: cuemodtest.StatusRegistry(t, http.StatusForbidden)}
	cause := errors.New("module.cue:3:8: cannot find package")

	err := DeniedError(context.Background(), cfg, cause, "example.com/dep@v0")

	require.Error(t, err)
	assert.ErrorIs(t, err, cause)
	assert.Contains(t, err.Error(), "module.cue:3:8: cannot find package")
	assert.Contains(t, err.Error(), "the registry refused access to example.com/dep@v0")
}

// With dependencies on several hosts the login hint names the one that
// refused, with +insecure for plain HTTP, and every host when it cannot tell.
func TestRefusingHosts(t *testing.T) {
	cuemodtest.ColdCache(t)
	t.Setenv("DOCKER_CONFIG", t.TempDir())
	refused, open := cuemodtest.StatusRegistry(t, http.StatusUnauthorized), cuemodtest.Registry(t)
	cfg := &config.GlobalConfig{Registry: "example.org=" + refused + ",example.com=" + open}
	modules := []string{"example.com/dep@v0", "example.org/private@v0"}

	assert.Equal(t, []string{refused}, refusingHosts(context.Background(), cfg, "example.org/private@v0.1.0", nil, modules),
		"the failing module is named")
	assert.Equal(t, []string{refused}, refusingHosts(context.Background(), cfg, "", nil, modules),
		"the dependency whose registry refuses")

	cfg.Registry = "example.org=" + open + ",example.com=" + cuemodtest.Registry(t)
	assert.Len(t, refusingHosts(context.Background(), cfg, "", nil, modules), 2, "nothing tells: both")
}
