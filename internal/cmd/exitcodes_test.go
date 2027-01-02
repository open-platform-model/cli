package cmd

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"cuelang.org/go/mod/modregistrytest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/open-platform-model/cli/internal/cuemod/cuemodtest"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
)

// The table in this file is the one answer of every command to the same
// failure: 2 broken input, 3 a registry or cluster that cannot be reached or
// fails, 4 access denied, 5 not found. Everything runs against local fakes: no
// cluster and no registry outside the process is asked.

// fakeRegistry holds the core schema, reduced to what the commands read of it
// before they judge their input, and one published module.
func fakeRegistry(t *testing.T) string {
	t.Helper()
	const lang = "language: version: \"v0.17.0\"\n"
	mod := "example.com_modules_web_app_v0.1.0"
	reg, err := modregistrytest.New(fstest.MapFS{
		"opmodel.dev_core_v1.2.0/cue.mod/module.cue": {Data: []byte("module: \"opmodel.dev/core@v1\"\n" + lang)},
		"opmodel.dev_core_v1.2.0/core.cue": {Data: []byte("package core\n\n" +
			"#IdentityPackage: {...}\n#CatalogMemberFQNGate: {...}\n#TraitOptionalGate: {...}\n")},
		mod + "/cue.mod/module.cue":                 {Data: []byte("module: \"example.com/modules/web_app@v0\"\n" + lang)},
		mod + "/module.cue":                         {Data: []byte("package web_app\n")},
		"example.com_dep_v0.2.0/cue.mod/module.cue": {Data: []byte("module: \"example.com/dep@v0\"\n" + lang)},
		"example.com_dep_v0.2.0/dep.cue":            {Data: []byte("package dep\n\nversion: \"v0.2.0\"\n")},
	}, "")
	require.NoError(t, err)
	t.Cleanup(reg.Close)
	return reg.Host() + "+insecure"
}

// files writes a tree into a fresh directory and returns it.
func files(t *testing.T, content map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range content {
		path := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
		require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
	}
	return dir
}

const demoModCue = "module: \"example.com/modules/demo@v0\"\nlanguage: version: \"v0.17.0\"\n"

// brokenModule does not parse: a brace is open.
func brokenModule(t *testing.T) string {
	t.Helper()
	return files(t, map[string]string{
		"cue.mod/module.cue":    demoModCue,
		"identity/identity.cue": "package identity\n",
		"module.cue":            "package demo\n\nkind: \"Module\"\nmetadata: {\n",
	})
}

func goodModule(t *testing.T) string {
	t.Helper()
	return files(t, map[string]string{
		"cue.mod/module.cue":    demoModCue,
		"identity/identity.cue": "package identity\n\nModulePath: \"example.com/modules/demo@v0\"\nVersion: \"0.1.0\"\n",
		"module.cue": "package demo\n\nkind: \"Module\"\n" +
			"metadata: {name: \"demo\", modulePath: \"example.com/modules/demo@v0\", version: \"0.1.0\"}\n#config: {}\ndebugValues: {}\n",
	})
}

// instance is an instance package that needs no registry.
func instance(t *testing.T) string {
	t.Helper()
	return files(t, map[string]string{
		"cue.mod/module.cue": "module: \"example.com/deploy/web@v0\"\nlanguage: version: \"v0.17.0\"\n",
		"instance.cue": "package web\n\nkind: \"ModuleInstance\"\nmetadata: {name: \"web\", namespace: \"default\"}\n" +
			"#module: {\n\tkind: \"Module\"\n\tmetadata: {name: \"web\", modulePath: \"example.com/modules/web@v0\", version: \"0.0.1\"}\n}\n",
	})
}

// apiServer is a fake API server that answers every request with status.
func apiServer(t *testing.T, status int) string {
	t.Helper()
	reason := map[int]string{401: "Unauthorized", 403: "Forbidden", 404: "NotFound"}[status]
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		fmt.Fprintf(w, `{"kind":"Status","apiVersion":"v1","status":"Failure","message":"%s","reason":"%s","code":%d}`,
			strings.ToLower(reason), reason, status)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// kubeconfig writes a kubeconfig that names server.
func kubeconfig(t *testing.T, server string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "kubeconfig")
	require.NoError(t, os.WriteFile(path, []byte(`apiVersion: v1
kind: Config
current-context: t
clusters: [{name: t, cluster: {server: "`+server+`"}}]
contexts: [{name: t, context: {cluster: t, user: t}}]
users: [{name: t, user: {}}]
`), 0o600))
	return path
}

// isolate gives the CLI a home of its own, against registry and no cluster.
func isolate(t *testing.T, registry string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("DOCKER_CONFIG", t.TempDir())
	t.Setenv("CUE_CONFIG_DIR", t.TempDir())
	t.Setenv("OPM_CONFIG", "")
	t.Setenv("OPM_REGISTRY", registry)
	t.Setenv("CUE_REGISTRY", "")
	t.Setenv("KUBECONFIG", os.DevNull)
	t.Setenv("OPM_KUBECONFIG", "")
	t.Setenv("OPM_CONTEXT", "")
	t.Setenv("OPM_NAMESPACE", "")
	cuemodtest.ColdCache(t)
	kubernetes.ResetClient()
	t.Cleanup(kubernetes.ResetClient)
}

// run executes the CLI with a home of its own against registry and returns
// the exit code and everything it printed.
func run(t *testing.T, registry string, args ...string) (code int, printed string) {
	t.Helper()
	isolate(t, registry)

	said, err := os.CreateTemp(t.TempDir(), "said")
	require.NoError(t, err)
	stdout, stderr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = said, said
	code = func() int {
		defer func() {
			os.Stdout, os.Stderr = stdout, stderr
			output.SetupLogging(output.LogConfig{})
		}()
		return Run(args, said)
	}()
	require.NoError(t, said.Close())
	data, err := os.ReadFile(said.Name())
	require.NoError(t, err)
	return code, string(data)
}

type exitCase struct {
	name     string
	registry func(t *testing.T) string
	args     func(t *testing.T) []string
	want     int
	says     []string
}

func runExitCases(t *testing.T, cases []exitCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			registry := tc.registry(t)
			code, said := run(t, registry, tc.args(t)...)
			assert.Equal(t, tc.want, code, said)
			for _, s := range tc.says {
				assert.Contains(t, said, s)
			}
		})
	}
}

func fixed(args ...string) func(*testing.T) []string {
	return func(*testing.T) []string { return args }
}

func on(dir func(*testing.T) string, before []string, after ...string) func(*testing.T) []string {
	return func(t *testing.T) []string {
		return append(append(append([]string{}, before...), dir(t)), after...)
	}
}

func words(s string) []string { return strings.Fields(s) }

func TestExitCodes_BrokenInput(t *testing.T) {
	const where = "module.cue:"
	brokenValues := func(t *testing.T) string {
		return filepath.Join(files(t, map[string]string{"bad.cue": "values: {\n"}), "bad.cue")
	}
	cases := make([]exitCase, 0, 16)
	for _, command := range []string{"module vet", "module build", "module eval", "module publish", "module apply"} {
		args := on(brokenModule, words(command))
		if command == "module apply" {
			args = func(t *testing.T) []string {
				return []string{"module", "apply", brokenModule(t), "--kubeconfig", kubeconfig(t, "https://127.0.0.1:1")}
			}
		}
		cases = append(cases, exitCase{command, fakeRegistry, args, opmexit.ExitValidationError, []string{where}})
	}
	cases = append(cases,
		exitCase{"catalog publish", fakeRegistry, on(brokenModule, words("catalog publish")), opmexit.ExitValidationError, []string{where}},
		exitCase{"module vet -f", fakeRegistry, func(t *testing.T) []string {
			return []string{"module", "vet", goodModule(t), "-f", brokenValues(t)}
		}, opmexit.ExitValidationError, []string{"bad.cue"}},
		exitCase{"platform check", fakeRegistry, func(t *testing.T) []string {
			return []string{"platform", "check", files(t, map[string]string{"platform.cue": "package platform\n"})}
		}, opmexit.ExitValidationError, []string{"not a platform module"}},
	)
	for _, command := range []string{"instance vet", "instance build"} {
		cases = append(cases, exitCase{command, fakeRegistry, on(brokenInstance, words(command)), opmexit.ExitValidationError, []string{"instance.cue:"}})
	}
	for _, command := range []string{"instance apply", "instance diff"} {
		cases = append(cases, exitCase{command, fakeRegistry, func(t *testing.T) []string {
			return append(words(command), brokenInstance(t), "--kubeconfig", kubeconfig(t, "https://127.0.0.1:1"))
		}, opmexit.ExitValidationError, []string{"instance.cue:"}})
	}
	runExitCases(t, cases)
}

func brokenInstance(t *testing.T) string {
	t.Helper()
	return files(t, map[string]string{
		"cue.mod/module.cue": demoModCue,
		"instance.cue":       "package web\n\nkind: \"ModuleInstance\"\nmetadata: {\n",
	})
}

func TestExitCodes_PathNotFound(t *testing.T) {
	missing := func(t *testing.T) string { return filepath.Join(t.TempDir(), "nothere") }
	cases := make([]exitCase, 0, 20)
	for _, command := range []string{
		"module vet", "module build", "module eval", "module publish", "module apply", "module tidy",
		"catalog publish", "catalog tidy", "instance vet", "instance build", "instance apply", "instance diff",
		"instance status", "platform check",
	} {
		cases = append(cases, exitCase{command, fakeRegistry, on(missing, words(command)), opmexit.ExitNotFound, []string{"nothere"}})
	}
	cases = append(cases,
		exitCase{"module version set", fakeRegistry, on(missing, words("module version set 1.0.0")), opmexit.ExitNotFound, []string{"nothere"}},
	)
	for _, command := range []string{"module vet", "module build"} {
		cases = append(cases, exitCase{command + " -f", fakeRegistry, func(t *testing.T) []string {
			return append(words(command), goodModule(t), "-f", missing(t))
		}, opmexit.ExitNotFound, []string{"values file", "nothere"}})
	}
	runExitCases(t, cases)
}

// registryCommands are the commands that ask a registry for a module before
// anything else can fail.
func registryCommands() map[string]func(*testing.T) []string {
	newDir := func(t *testing.T) string { return filepath.Join(t.TempDir(), "new") }
	return map[string]func(*testing.T) []string{
		"module build":   fixed("module", "build", "example.com/modules/web_app"),
		"module vet":     on(goodModule, words("module vet")),
		"module publish": on(goodModule, words("module publish"), "--dry-run"),
		"module init": func(t *testing.T) []string {
			return []string{"module", "init", "example.com/modules/new@v0", "--dir", newDir(t)}
		},
		"instance init": func(t *testing.T) []string {
			return []string{"instance", "init", "web", "example.com/modules/web_app", "-n", "default", "--dir", newDir(t)}
		},
		"catalog registry check": fixed("catalog", "registry", "check", "example.com/modules/web_app@v0.1.0"),
		"controller install": func(t *testing.T) []string {
			return []string{"controller", "install", "--kubeconfig", kubeconfig(t, "https://127.0.0.1:1")}
		},
	}
}

func TestExitCodes_Registry(t *testing.T) {
	status := func(code int) func(*testing.T) string {
		return func(t *testing.T) string { return cuemodtest.StatusRegistry(t, code) }
	}
	cases := make([]exitCase, 0, 3*len(registryCommands()))
	for name, args := range registryCommands() {
		cases = append(cases,
			exitCase{name + " unreachable", func(*testing.T) string { return cuemodtest.UnreachableRegistry }, args,
				opmexit.ExitConnectivityError, nil},
			exitCase{name + " 401", status(http.StatusUnauthorized), args,
				opmexit.ExitPermissionDenied, []string{"opm registry login"}},
			exitCase{name + " 403", status(http.StatusForbidden), args,
				opmexit.ExitPermissionDenied, []string{"opm registry login"}},
		)
	}
	runExitCases(t, cases)
}

func TestExitCodes_NotPublished(t *testing.T) {
	runExitCases(t, []exitCase{
		{"module build", fakeRegistry, fixed("module", "build", "example.com/modules/none"), opmexit.ExitNotFound, []string{"no published version"}},
		{"module build --version", fakeRegistry, fixed("module", "build", "example.com/modules/web_app", "--version", "9.9.9"), opmexit.ExitNotFound, []string{"9.9.9"}},
		{"module init", fakeRegistry, func(t *testing.T) []string {
			return []string{"module", "init", "example.com/modules/new@v0", "-t", "example.com/templates/none", "--dir", filepath.Join(t.TempDir(), "new")}
		}, opmexit.ExitNotFound, []string{"no published version"}},
		{"instance init", fakeRegistry, func(t *testing.T) []string {
			return []string{"instance", "init", "web", "example.com/modules/none", "-n", "default", "--dir", filepath.Join(t.TempDir(), "new")}
		}, opmexit.ExitNotFound, []string{"no published version"}},
		{"catalog registry check", fakeRegistry, fixed("catalog", "registry", "check", "example.com/modules/web_app@v9.9.9"), opmexit.ExitNotFound, nil},
	})
}

func TestExitCodes_CorruptDownload(t *testing.T) {
	corrupt := func(t *testing.T) string { return cuemodtest.CorruptBlobs(t, fakeRegistry(t)) }
	says := []string{"corrupt"}
	runExitCases(t, []exitCase{
		{"module build", corrupt, fixed("module", "build", "example.com/modules/web_app"), opmexit.ExitConnectivityError, says},
		{"module vet", corrupt, on(goodModule, words("module vet")), opmexit.ExitConnectivityError, says},
		{"instance init", corrupt, func(t *testing.T) []string {
			return []string{"instance", "init", "web", "example.com/modules/web_app", "-n", "default", "--dir", filepath.Join(t.TempDir(), "new")}
		}, opmexit.ExitConnectivityError, says},
		{"catalog registry check", corrupt, fixed("catalog", "registry", "check", "example.com/modules/web_app@v0.1.0"), opmexit.ExitConnectivityError, says},
	})
}

// clusterCommands are the commands that ask the cluster.
func clusterCommands() map[string]func(*testing.T) []string {
	return map[string]func(*testing.T) []string{
		"instance apply":       on(instance, words("instance apply")),
		"instance diff":        on(instance, words("instance diff")),
		"instance delete":      fixed("instance", "delete", "web", "-n", "default", "--yes"),
		"instance handoff":     fixed("instance", "handoff", "web", "-n", "default", "--to", "controller"),
		"instance history":     fixed("instance", "history", "web", "-n", "default"),
		"instance rollback":    fixed("instance", "rollback", "web", "1", "-n", "default"),
		"instance status":      fixed("instance", "status", "web", "-n", "default"),
		"instance tree":        fixed("instance", "tree", "web", "-n", "default"),
		"instance events":      fixed("instance", "events", "web", "-n", "default"),
		"instance list":        fixed("instance", "list", "-n", "default"),
		"platform check":       fixed("platform", "check"),
		"platform pull":        func(t *testing.T) []string { return []string{"platform", "pull", filepath.Join(t.TempDir(), "p")} },
		"controller uninstall": fixed("controller", "uninstall"),
		"controller install":   fixed("controller", "install", "--crds-only"),
	}
}

func TestExitCodes_Cluster(t *testing.T) {
	cases := make([]exitCase, 0, 3*len(clusterCommands()))
	for name, args := range clusterCommands() {
		for _, c := range []struct {
			failure string
			server  func(*testing.T) string
			want    int
			says    []string
		}{
			{"unreachable", func(*testing.T) string { return "https://127.0.0.1:1" }, opmexit.ExitConnectivityError, []string{"cannot reach the cluster at https://127.0.0.1:1: connection refused", kubernetes.UnreachableHint}},
			{"401", func(t *testing.T) string { return apiServer(t, http.StatusUnauthorized) }, opmexit.ExitPermissionDenied, nil},
			{"403", func(t *testing.T) string { return apiServer(t, http.StatusForbidden) }, opmexit.ExitPermissionDenied, nil},
		} {
			if c.failure == "403" && (name == "instance apply" || name == "instance diff") {
				// A refused Platform read is not the failure of these two:
				// they go on with the instance's own pins.
				continue
			}
			cases = append(cases, exitCase{name + " " + c.failure, fakeRegistry, func(t *testing.T) []string {
				return append(args(t), "--kubeconfig", kubeconfig(t, c.server(t)))
			}, c.want, c.says})
		}
	}
	runExitCases(t, cases)
}

func TestExitCodes_InstanceNotFound(t *testing.T) {
	cases := make([]exitCase, 0, 7)
	for _, name := range []string{"instance delete", "instance handoff", "instance history", "instance rollback", "instance status", "instance tree", "instance events"} {
		args := clusterCommands()[name]
		cases = append(cases, exitCase{name, fakeRegistry, func(t *testing.T) []string {
			return append(args(t), "--kubeconfig", kubeconfig(t, apiServer(t, http.StatusNotFound)))
		}, opmexit.ExitNotFound, []string{"not found"}})
	}
	runExitCases(t, cases)
}
