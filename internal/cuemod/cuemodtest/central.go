package cuemodtest

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

// NoRegistry makes the test run with no registry configured: no OPM_REGISTRY
// and no CUE_REGISTRY, so CUE asks its central registry, which here answers
// that it holds nothing. No request leaves the process. It replaces
// http.DefaultTransport and sets the environment, so the test must not run
// in parallel.
func NoRegistry(t *testing.T) {
	t.Helper()
	t.Setenv("OPM_REGISTRY", "")
	t.Setenv("CUE_REGISTRY", "")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CUE_CONFIG_DIR", t.TempDir())
	t.Setenv("DOCKER_CONFIG", t.TempDir())
	ColdCache(t)

	prev := http.DefaultTransport
	http.DefaultTransport = holdsNothing{}
	t.Cleanup(func() { http.DefaultTransport = prev })
}

// holdsNothing answers every registry request the way a registry that does
// not hold the repository does.
type holdsNothing struct{}

func (holdsNothing) RoundTrip(req *http.Request) (*http.Response, error) {
	code := "NAME_UNKNOWN"
	if strings.Contains(req.URL.Path, "/manifests/") {
		code = "MANIFEST_UNKNOWN"
	}
	return &http.Response{
		StatusCode: http.StatusNotFound,
		Status:     "404 Not Found",
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(`{"errors":[{"code":"` + code + `","message":"not held"}]}`)),
		Request:    req,
	}, nil
}
