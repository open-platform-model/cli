package cmdutiltest

import (
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"cuelang.org/go/mod/modregistrytest"
	"github.com/stretchr/testify/require"

	"github.com/open-platform-model/cli/internal/config"
)

// ProbeModulePath is the module SecretRegistry serves, at v0.1.0. Its
// #config has a real core.#Secret beside plain fields.
const ProbeModulePath = "example.com/modules/e"

const secretModCue = `module: "example.com/modules/e@v0"
language: version: "v0.17.0"
source: kind: "self"
deps: {
	"opmodel.dev/catalogs/opm@v4": v: "v4.9.2"
	"opmodel.dev/core@v1": v: "v1.2.0"
}
`

var secretModule = map[string]string{
	"cue.mod/module.cue": secretModCue,
	"identity/identity.cue": `package identity

ModulePath: "example.com/modules/e@v0"
Version:    "0.1.0"
`,
	"module.cue": `package e

import (
	m "opmodel.dev/core@v1"
	res "opmodel.dev/catalogs/opm/resources/v1beta1"

	id "example.com/modules/e/identity"
)

m.#Module

metadata: {name: "e", modulePath: id.ModulePath, version: id.Version}

#config: {
	image: res.#Image & {
		repository: string | *"nginx"
		tag:        string | *"1.29"
		digest:     string | *""
	}
	replicas: int & >=1 & <=10 | *1
	mode:     "dev" | "prod" | *"dev"
	port:     int & >0 & <=65535 | *80
	host:     string
	password: m.#Secret & {$secretName: "app", $dataKey: "password"}
}

debugValues: {
	image: {repository: "nginx", tag: "1.29", digest: ""}
	replicas: 1
	mode:     "dev"
	port:     80
	host:     "a.example.com"
	password: value: "debug"
}
`,
	"components.cue": `package e

import (
	bp "opmodel.dev/catalogs/opm/blueprints/v1beta1"
)

#components: web: {
	bp.#StatelessWorkload

	metadata: name: "web"

	spec: statelessWorkload: {
		container: {
			name:  "web"
			image: #config.image
			env: {
				MODE: {name: "MODE", value: #config.mode}
				HOST: {name: "HOST", value: "\(#config.host):\(#config.port)"}
				PW: {name: "PW", value: "p-\(#config.password.value)"}
			}
		}
		scaling: count: #config.replicas
		restartPolicy: "Always"
		updateStrategy: {
			type: "RollingUpdate"
			rollingUpdate: {}
		}
	}
}
`,
}

// SecretRegistry serves the secret module and returns a registry mapping that
// also reaches core and the catalog. It skips the test when those cannot be
// fetched.
func SecretRegistry(t *testing.T) string {
	t.Helper()
	files := fstest.MapFS{}
	for name, content := range secretModule {
		files["example.com_modules_e_v0.1.0/"+name] = &fstest.MapFile{Data: []byte(content)}
	}
	reg, err := modregistrytest.New(files, "")
	require.NoError(t, err)
	t.Cleanup(reg.Close)
	mapping := "example.com=" + reg.Host() + "+insecure,opmodel.dev=ghcr.io/open-platform-model,registry.cue.works"
	if _, err := config.NewKernel(mapping).SchemaCache().Get(); err != nil {
		unavailable(t, err)
	}
	return mapping
}

// unavailable skips the test on a machine without the network. In CI it fails
// it: a run there must not pass without having checked that no secret is
// printed.
func unavailable(t skipper, err error) {
	t.Helper()
	if os.Getenv("CI") != "" {
		t.Fatalf("core schema unavailable (registry or cache): %v", err)
		return
	}
	t.Skipf("core schema unavailable (registry or cache): %v", err)
}

// skipper is what unavailable needs of a test.
type skipper interface {
	Helper()
	Fatalf(format string, args ...any)
	Skipf(format string, args ...any)
}

// WriteSecretModule writes the secret module into a directory and returns it.
func WriteSecretModule(t *testing.T) string {
	t.Helper()
	return writeTree(t, secretModule)
}

// WriteSecretInstance writes an instance package of the secret module whose
// values.cue holds values, the body of its values field.
func WriteSecretInstance(t *testing.T, values string) string {
	t.Helper()
	return writeTree(t, map[string]string{
		"cue.mod/module.cue": `module: "example.com/deploy/web@v0"
language: version: "v0.17.0"
deps: {
	"example.com/modules/e@v0": v: "v0.1.0"
	"opmodel.dev/catalogs/opm@v4": v: "v4.9.2"
	"opmodel.dev/core@v1": v: "v1.2.0"
}
`,
		"instance.cue": `package web

import (
	mi "opmodel.dev/core@v1"
	mod "example.com/modules/e@v0"
)

mi.#ModuleInstance

metadata: {name: "web", namespace: "default"}

#module: mod
`,
		"values.cue": "package web\n\nvalues: {\n" + values + "\n}\n",
	})
}

func writeTree(t *testing.T, content map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range content {
		path := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
		require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
	}
	return dir
}
