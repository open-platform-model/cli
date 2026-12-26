package cmd

import (
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	opmexit "github.com/open-platform-model/cli/internal/exit"
)

// damaged is a registry in front of the one at mapping that answers every
// request for the dependency's manifest and content with answer.
func damaged(t *testing.T, mapping string, answer http.HandlerFunc) string {
	t.Helper()
	upstream, err := url.Parse("http://" + strings.TrimSuffix(mapping, "+insecure"))
	require.NoError(t, err)
	proxy := httputil.NewSingleHostReverseProxy(upstream)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/v2/example.com/dep/manifests/") || strings.HasPrefix(r.URL.Path, "/v2/example.com/dep/blobs/") {
			answer(w, r)
			return
		}
		proxy.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return strings.TrimPrefix(srv.URL, "http://") + "+insecure"
}

// A registry that cuts the connection or answers with a web page is a registry
// failure in every command, not a wrong import.
func TestCutAndForeignRegistryAnswers(t *testing.T) {
	answers := map[string]http.HandlerFunc{
		"cut connection": func(w http.ResponseWriter, _ *http.Request) {
			conn, buf, err := http.NewResponseController(w).Hijack()
			if err != nil {
				return
			}
			_, _ = buf.WriteString("HTTP/1.1 200 OK\r\nContent-Type: application/vnd.oci.image.manifest.v1+json\r\nContent-Length: 500\r\n\r\n{\"sch")
			_ = buf.Flush()
			_ = conn.Close()
		},
		"web page": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html><body>sign in</body></html>"))
		},
	}
	commands := map[string]func(t *testing.T) []string{
		"module vet": func(t *testing.T) []string {
			return []string{"module", "vet", withDep(t)}
		},
		"module build": func(t *testing.T) []string {
			return []string{"module", "build", withDep(t)}
		},
		"instance build": func(t *testing.T) []string {
			return []string{"instance", "build", "--offline", withDepInstance(t)}
		},
		"instance vet": func(t *testing.T) []string {
			return []string{"instance", "vet", "--offline", withDepInstance(t)}
		},
	}
	for kind, answer := range answers {
		for command, args := range commands {
			t.Run(command+" "+kind, func(t *testing.T) {
				code, said := run(t, damaged(t, fakeRegistry(t), answer), args(t)...)

				assert.Equal(t, opmexit.ExitConnectivityError, code, said)
				assert.NotContains(t, said, "check the import path")
				assert.Contains(t, said, "example.com/dep")
			})
		}
	}
}

func withDep(t *testing.T) string {
	t.Helper()
	return files(t, map[string]string{
		"cue.mod/module.cue":    demoModCue + "deps: \"example.com/dep@v0\": v: \"v0.2.0\"\n",
		"identity/identity.cue": "package identity\n\nModulePath: \"example.com/modules/demo@v0\"\nVersion: \"0.1.0\"\n",
		"module.cue":            "package demo\n\nimport x \"example.com/dep@v0\"\n\nv: x.version\n",
	})
}

func withDepInstance(t *testing.T) string {
	t.Helper()
	return files(t, map[string]string{
		"cue.mod/module.cue": "module: \"example.com/deploy/web@v0\"\nlanguage: version: \"v0.17.0\"\ndeps: \"example.com/dep@v0\": v: \"v0.2.0\"\n",
		"instance.cue": "package web\n\nimport x \"example.com/dep@v0\"\n\nv: x.version\nkind: \"ModuleInstance\"\n" +
			"metadata: {name: \"web\", namespace: \"default\"}\n",
	})
}
