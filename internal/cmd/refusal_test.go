package cmd

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"cuelabs.dev/go/oci/ociregistry/ocimem"
	"cuelang.org/go/mod/modregistrytest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/open-platform-model/cli/internal/cuemod/cuemodtest"
	opmexit "github.com/open-platform-model/cli/internal/exit"
)

// publishable is a module that passes every publish gate against fakeRegistry.
func publishable(t *testing.T) string {
	t.Helper()
	return files(t, map[string]string{
		"cue.mod/module.cue":    demoModCue + "source: kind: \"self\"\n",
		"identity/identity.cue": "package identity\n\nModulePath: \"example.com/modules/demo@v0\"\nVersion: \"0.1.0\"\n",
		"module.cue": "package demo\n\nkind: \"Module\"\n" +
			"metadata: {name: \"demo\", modulePath: \"example.com/modules/demo@v0\", version: \"0.1.0\"}\n",
	})
}

// refusingTags answers 403 to the tag list of repo, as some registries do for
// a path nothing was ever published under, and forwards everything else.
func refusingTags(repo string) cuemodtest.Answer {
	return func(r *http.Request) int {
		if strings.HasPrefix(r.URL.Path, "/v2/"+repo+"/tags/") {
			return http.StatusForbidden
		}
		return 0
	}
}

func TestFirstPublishWithARefusedListingIsAWarning(t *testing.T) {
	for _, dryRun := range []bool{true, false} {
		t.Run(fmt.Sprintf("dry run %t", dryRun), func(t *testing.T) {
			// The module goes to a registry of its own that accepts a push.
			store, err := modregistrytest.NewServer(ocimem.NewWithConfig(&ocimem.Config{ImmutableTags: true}), nil)
			require.NoError(t, err)
			t.Cleanup(store.Close)
			target := cuemodtest.Fronted(t, store.Host()+"+insecure", refusingTags("example.com/modules/demo"))
			registry := "example.com=" + target + "," + fakeRegistry(t)
			args := []string{"module", "publish", publishable(t)}
			if dryRun {
				args = append(args, "--dry-run")
			}

			code, said := run(t, registry, args...)

			assert.Equal(t, opmexit.ExitSuccess, code, said)
			assert.Contains(t, said, "could not check whether this version exists")
		})
	}
}

// A refusal of a dependency that the failure does not name says nothing about
// it: the broken import keeps its line and its exit code.
func TestRefusedDependencyThatIsNotNamedDoesNotHideTheError(t *testing.T) {
	for _, command := range []string{"module vet", "module build"} {
		t.Run(command, func(t *testing.T) {
			registry := cuemodtest.Fronted(t, fakeRegistry(t), refusingTags("example.com/dep"))
			dir := files(t, map[string]string{
				"cue.mod/module.cue":    demoModCue + "deps: \"example.com/dep@v0\": v: \"v0.2.0\"\n",
				"identity/identity.cue": "package identity\n",
				"module.cue":            "package demo\n\nimport x \"example.org/typo@v0\"\n\nv: x.v\n",
			})

			code, said := run(t, registry, append(words(command), dir)...)

			assert.Equal(t, opmexit.ExitValidationError, code, said)
			assert.Contains(t, said, "module.cue:3")
			assert.NotContains(t, said, "refused access")
		})
	}
}

// limited answers 403 with the words of a rate limit.
func limited(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"errors":[{"code":"DENIED","message":"You have exceeded a secondary rate limit"}]}`)
	}))
	t.Cleanup(srv.Close)
	return strings.TrimPrefix(srv.URL, "http://") + "+insecure"
}

func TestRateLimitIsNotALoginProblem(t *testing.T) {
	for name, args := range registryCommands() {
		if name == "module publish" || name == "module vet" {
			continue
		}
		t.Run(name, func(t *testing.T) {
			code, said := run(t, limited(t), args(t)...)

			assert.Equal(t, opmexit.ExitConnectivityError, code, said)
			assert.Contains(t, said, "try again later")
			assert.Contains(t, said, "secondary rate limit")
			assert.NotContains(t, said, "opm registry login")
		})
	}
}

// platformServer answers the cluster Platform with one subscription.
func platformServer(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"apiVersion":"opmodel.dev/v1alpha1","kind":"Platform","metadata":{"name":"cluster","generation":1},`+
			`"spec":{"type":"kubernetes","registry":{"example.com/dep@v0":{"version":"0.2.0"}}}}`)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// The same refusal gives 4 and the login command in every command.
func TestRefusedRegistryIsDeniedInEveryCommand(t *testing.T) {
	refusingDep := func(t *testing.T) string {
		u, err := url.Parse("http://" + strings.TrimSuffix(cuemodtest.Registry(t), "+insecure"))
		require.NoError(t, err)
		proxy := httputil.NewSingleHostReverseProxy(u)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/v2/example.com/dep/") {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			proxy.ServeHTTP(w, r)
		}))
		t.Cleanup(srv.Close)
		return strings.TrimPrefix(srv.URL, "http://") + "+insecure"
	}
	instanceUsingDep := func(t *testing.T) string {
		return files(t, map[string]string{
			"cue.mod/module.cue": "module: \"example.com/deploy/web@v0\"\nlanguage: version: \"v0.17.0\"\n" +
				"deps: \"example.com/dep@v0\": v: \"v0.2.0\"\n",
			"instance.cue": "package web\n\nimport d \"example.com/dep@v0\"\n\nv: d.version\n",
		})
	}
	runExitCases(t, []exitCase{
		{"instance status of a directory", refusingDep, func(t *testing.T) []string {
			return []string{"instance", "status", instanceUsingDep(t)}
		}, opmexit.ExitPermissionDenied, []string{"opm registry login"}},
		{"instance status of a file", refusingDep, func(t *testing.T) []string {
			return []string{"instance", "status", filepath.Join(instanceUsingDep(t), "instance.cue")}
		}, opmexit.ExitPermissionDenied, []string{"opm registry login"}},
		{"platform pull", refusingDep, func(t *testing.T) []string {
			return []string{"platform", "pull", filepath.Join(t.TempDir(), "p"), "--kubeconfig", kubeconfig(t, platformServer(t))}
		}, opmexit.ExitPermissionDenied, []string{"opm registry login"}},
		{"platform check", refusingDep, func(t *testing.T) []string {
			return []string{"platform", "check", "--kubeconfig", kubeconfig(t, platformServer(t))}
		}, opmexit.ExitPermissionDenied, []string{"opm registry login"}},
	})
}

func TestMissingPlatformDirectoryIsNotFoundInEveryCommand(t *testing.T) {
	missing := func(t *testing.T) string { return filepath.Join(t.TempDir(), "nothere") }
	var cases []exitCase
	for _, command := range []string{"instance vet", "instance build", "instance apply", "instance diff"} {
		cases = append(cases, exitCase{command, fakeRegistry, func(t *testing.T) []string {
			args := append(words(command), instance(t), "--platform", missing(t))
			if command == "instance apply" || command == "instance diff" {
				args = append(args, "--kubeconfig", kubeconfig(t, apiServer(t, http.StatusNotFound)))
			}
			return args
		}, opmexit.ExitNotFound, []string{"nothere"}})
	}
	cases = append(cases,
		exitCase{"module vet", fakeRegistry, func(t *testing.T) []string {
			return []string{"module", "vet", goodModule(t), "--platform", missing(t)}
		}, opmexit.ExitNotFound, []string{"nothere"}},
		exitCase{"module build", fakeRegistry, func(t *testing.T) []string {
			return []string{"module", "build", goodModule(t), "--platform", missing(t)}
		}, opmexit.ExitNotFound, []string{"nothere"}},
	)
	runExitCases(t, cases)
}
