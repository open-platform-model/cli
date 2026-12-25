package registrycmd

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/open-platform-model/cli/internal/dockercfg"
)

// fakeHelper puts docker-credential-desk on PATH; body is its shell script,
// with $store naming the file it may keep the credential in.
func fakeHelper(t *testing.T, body string) (store string) {
	t.Helper()
	bin := t.TempDir()
	store = filepath.Join(bin, "stored.json")
	require.NoError(t, os.WriteFile(filepath.Join(bin, "docker-credential-desk"),
		[]byte("#!/bin/sh\nstore='"+store+"'\n"+body+"\n"), 0o700))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return store
}

const (
	testUser   = "helper-user"
	testSecret = "s3cret-value"
)

const workingHelper = `case "$1" in
store) cat > "$store" ;;
get) cat >/dev/null; [ -f "$store" ] || { echo "credentials not found in native keychain"; exit 1; }; cat "$store" ;;
esac`

func helperConfig(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("DOCKER_CONFIG", dir)
	t.Setenv("DOCKER_AUTH_CONFIG", "")
	t.Setenv("XDG_RUNTIME_DIR", "")
	path := filepath.Join(dir, "config.json")
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
	return path
}

// With a credential store configured the helper gets the credential and the
// plain copy an earlier login wrote goes.
func TestLogin_WritesThroughTheHelper(t *testing.T) {
	host := basicAuthServer(t, testUser, testSecret).host
	store := fakeHelper(t, workingHelper)
	path := helperConfig(t, `{"credsStore":"desk","auths":{"`+host+`":{"auth":"dXNlcjpvbGQ="},"other.example":{"auth":"YTpi"}}}`)

	require.NoError(t, login(context.Background(), path, target{host: host, insecure: true}, testUser, testSecret))

	stored, err := os.ReadFile(store)
	require.NoError(t, err)
	assert.Contains(t, string(stored), testUser)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.NotContains(t, string(data), host, "no plain copy stays")
	assert.Contains(t, string(data), "other.example")
	assert.Contains(t, string(data), "credsStore")
}

func TestLogin_AHelperThatFailsIsNoSuccess(t *testing.T) {
	prev := dockercfg.HelperTimeout
	dockercfg.HelperTimeout = 500 * time.Millisecond
	t.Cleanup(func() { dockercfg.HelperTimeout = prev })
	cases := map[string]struct{ script, config, says string }{
		"missing":       {workingHelper, `{"credHelpers":{"HOST":"absent"}}`, "is not on PATH"},
		"fails":         {`cat; exit 1`, `{"credsStore":"desk"}`, "failed"},
		"hangs":         {`sleep 30`, `{"credHelpers":{"HOST":"desk"}}`, "did not answer"},
		"stores nought": {`cat >/dev/null; [ "$1" = store ] || { echo "credentials not found in native keychain"; exit 1; }`, `{"credsStore":"desk"}`, "reads back"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			host := basicAuthServer(t, testUser, testSecret).host
			fakeHelper(t, tc.script)
			body := tc.config
			body = strings.ReplaceAll(body, "HOST", host)
			path := helperConfig(t, body)

			err := login(context.Background(), path, target{host: host, insecure: true}, testUser, testSecret)

			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.says)
			assert.NotContains(t, err.Error(), testSecret)
			data, readErr := os.ReadFile(path)
			require.NoError(t, readErr)
			assert.Equal(t, body, string(data), "the file is untouched")
		})
	}
}

// A credsStore that is not installed gets the plain entry, which every reader
// falls back to.
func TestLogin_AMissingCredsStoreFallsBackToTheFile(t *testing.T) {
	host := basicAuthServer(t, testUser, testSecret).host
	path := helperConfig(t, `{"credsStore":"absent"}`)

	require.NoError(t, login(context.Background(), path, target{host: host, insecure: true}, testUser, testSecret))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(data), host)
	require.NoError(t, dockercfg.Verify(context.Background(), host, testUser, testSecret))
}
