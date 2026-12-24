package cmd

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/open-platform-model/cli/internal/cmdutil/cmdutiltest"
	"github.com/open-platform-model/cli/internal/cuemod/cuemodtest"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
)

// secretWord and secretNumber stand for secrets: no command may print them.
const (
	secretWord   = "HUNTER2marker"
	secretNumber = "90210777"
)

// say runs the CLI against registry, keeping the module cache of the test, and
// returns the exit code, standard output and standard error together.
func say(t *testing.T, registry string, args ...string) (code int, printed string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("OPM_CONFIG", "")
	t.Setenv("OPM_REGISTRY", registry)
	t.Setenv("CUE_REGISTRY", "")
	t.Setenv("KUBECONFIG", os.DevNull)
	t.Setenv("OPM_NAMESPACE", "")
	kubernetes.ResetClient()
	t.Cleanup(kubernetes.ResetClient)

	said, err := os.CreateTemp(t.TempDir(), "said")
	require.NoError(t, err)
	stdout, stderr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = said, said
	code = func() int {
		defer func() {
			os.Stdout, os.Stderr = stdout, stderr
			output.SetupLogging(output.LogConfig{})
		}()
		return Run(args, io.MultiWriter(said))
	}()
	require.NoError(t, said.Close())
	data, err := os.ReadFile(said.Name())
	require.NoError(t, err)
	return code, string(data)
}

func assertNoSecret(t *testing.T, printed string) {
	t.Helper()
	assert.NotContains(t, printed, secretWord)
	assert.NotContains(t, printed, secretNumber)
}

const goodValues = "host: \"a.example.com\"\npassword: value: \"s3cret\""

// badSecrets are values that are refused and hold a secret, as the body of
// values in each format a file can have.
var badSecrets = []struct{ name, cue, yaml, json string }{
	{
		"a string where the secret is a group",
		`host: "a", password: "HUNTER2marker"`,
		"host: a\npassword: HUNTER2marker\n",
		`{"host": "a", "password": "HUNTER2marker"}`,
	},
	{
		"a number where the value is a string",
		`host: "a", password: value: 90210777`,
		"host: a\npassword:\n  value: 90210777\n",
		`{"host": "a", "password": {"value": 90210777}}`,
	},
	{
		"an unknown field beside the secret",
		`host: "a", password: {value: "HUNTER2marker", nosuch: "HUNTER2marker"}`,
		"host: a\npassword:\n  value: HUNTER2marker\n  nosuch: HUNTER2marker\n",
		`{"host": "a", "password": {"value": "HUNTER2marker", "nosuch": "HUNTER2marker"}}`,
	},
	{
		"a file that does not parse",
		`host: "a", password: value: "HUNTER2marker" HUNTER2marker`,
		"host: a\npassword: [HUNTER2marker\n",
		`{"host": "a", "password": HUNTER2marker}`,
	},
}

// instanceCommands are the commands that render an instance package.
func instanceCommands(t *testing.T) map[string][]string {
	t.Helper()
	dead := []string{"--kubeconfig", kubeconfig(t, "https://127.0.0.1:1")}
	return map[string][]string{
		"instance vet":   {"instance", "vet"},
		"instance build": {"instance", "build", "-o", "json"},
		"instance apply": append([]string{"instance", "apply"}, dead...),
		"instance diff":  append([]string{"instance", "diff"}, dead...),
	}
}

func TestNoSecretInAnyMessage(t *testing.T) {
	cuemodtest.ColdCache(t)
	registry := cmdutiltest.SecretRegistry(t)
	module := cmdutiltest.WriteSecretModule(t)
	good := cmdutiltest.WriteSecretInstance(t, goodValues)

	check := func(t *testing.T, args []string) {
		t.Helper()
		for _, verbose := range [][]string{nil, {"-v"}} {
			code, printed := say(t, registry, append(append([]string{}, args...), verbose...)...)
			assert.NotEqual(t, 0, code, printed)
			assert.Contains(t, printed, "issue", printed)
			assertNoSecret(t, printed)
		}
	}

	for _, bad := range badSecrets {
		for format, body := range map[string]string{
			"f.cue": "values: {" + bad.cue + "}\n", "f.yaml": bad.yaml, "f.json": bad.json,
		} {
			file := filepath.Join(t.TempDir(), format)
			require.NoError(t, os.WriteFile(file, []byte(body), 0o600))
			t.Run(bad.name+" "+format, func(t *testing.T) {
				// apply and diff take -f through the same render as these.
				for _, args := range [][]string{{"instance", "vet"}, {"instance", "build", "-o", "json"}} {
					t.Run(strings.Join(args[:2], " "), func(t *testing.T) { check(t, append(args, good, "-f", file)) })
				}
				for _, args := range [][]string{{"module", "vet"}, {"module", "build", "-o", "json"}} {
					t.Run(strings.Join(args[:2], " "), func(t *testing.T) { check(t, append(args, module, "-f", file)) })
				}
			})
		}
		t.Run(bad.name+" values.cue", func(t *testing.T) {
			dir := cmdutiltest.WriteSecretInstance(t, bad.cue)
			for name, args := range instanceCommands(t) {
				t.Run(name, func(t *testing.T) { check(t, append(args, dir)) })
			}
			// The commands that only read the instance's name load it too.
			t.Run("instance status", func(t *testing.T) { check(t, []string{"instance", "status", dir}) })
		})
	}

	t.Run("a values file that does not load is named", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "f.yaml")
		require.NoError(t, os.WriteFile(file, []byte("password: [HUNTER2marker\n"), 0o600))

		_, printed := say(t, registry, "instance", "vet", good, "-f", file)

		assert.Contains(t, printed, "does not load: 1 issue")
		assertNoSecret(t, printed)
	})

	t.Run("a platform that does not build", func(t *testing.T) {
		platform := files(t, map[string]string{"cue.mod/module.cue": demoModCue, "platform.cue": "package platform\n" + broken})

		code, printed := say(t, registry, "module", "build", module, "--platform", platform)

		assertFindings(t, code, printed)
		assert.Contains(t, printed, "building platform module")
	})

	t.Run("two different secrets", func(t *testing.T) {
		dir := cmdutiltest.WriteSecretInstance(t, `host: "a", password: value: "HUNTER2marker"`)
		file := filepath.Join(t.TempDir(), "f.cue")
		require.NoError(t, os.WriteFile(file, []byte(`values: password: value: "HUNTER2marker-other"`), 0o600))
		for name, args := range instanceCommands(t) {
			t.Run(name, func(t *testing.T) { check(t, append(args, dir, "-f", file)) })
		}
	})
}

// The everyday mistakes read as one sentence each, with the user's own line,
// the same in every command.
func TestEverydayMistakes(t *testing.T) {
	cuemodtest.ColdCache(t)
	registry := cmdutiltest.SecretRegistry(t)
	module := cmdutiltest.WriteSecretModule(t)
	good := cmdutiltest.WriteSecretInstance(t, goodValues)

	for _, tc := range []struct{ name, value, says string }{
		{"wrong type", `replicas: "three"`, `values.replicas: got string "three", want int`},
		{"unknown field", `replcas: 3`, `values.replcas: the module has no field "replcas", did you mean "replicas"?`},
		{"out of bounds", `replicas: 50`, `values.replicas: 50 is out of bounds, want <=10`},
		{"not one of", `mode: "live"`, `values.mode: got string "live", want one of "dev", "prod"`},
		{"a string for a group", `image: "nginx:1.28"`, `values.image: got a string, want a group of fields: repository, tag`},
		{"nested", `image: tag: 1.28`, `values.image.tag: got float 1.28, want string`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Chdir(dir)
			require.NoError(t, os.WriteFile("f.cue", []byte("values: "+tc.value+"\n"), 0o600))
			commands := instanceCommands(t)
			commands["module vet"] = []string{"module", "vet"}
			commands["module build"] = []string{"module", "build"}
			commands["module apply"] = []string{"module", "apply", "--kubeconfig", kubeconfig(t, "https://127.0.0.1:1")}
			for name, args := range commands {
				target := good
				if strings.HasPrefix(name, "module") {
					target = module
				}
				code, printed := say(t, registry, append(append([]string{}, args...), target, "-f", "f.cue")...)

				assert.Equal(t, 2, code, "%s: %s", name, printed)
				assert.Contains(t, printed, tc.says, name)
				assert.Contains(t, printed, "> f.cue:1:", "%s names the user's file, from the working directory", name)
				assert.Equal(t, 1, strings.Count(printed, "> f.cue:1:"), "%s shows the line once: %s", name, printed)
				assert.LessOrEqual(t, strings.Count(printed, "> example.com/modules/e@v0.1.0 "), 1, "%s shows one place in a module", name)
				if tc.name == "wrong type" && strings.HasPrefix(name, "instance") {
					assert.Contains(t, printed, "> example.com/modules/e@v0.1.0 module.cue:", "%s names the place in the module", name)
				}
			}
		})
	}

	t.Run("a values file cannot override", func(t *testing.T) {
		dir := cmdutiltest.WriteSecretInstance(t, goodValues+"\nport: 80")
		file := filepath.Join(t.TempDir(), "f.cue")
		require.NoError(t, os.WriteFile(file, []byte("values: port: 81\n"), 0o600))

		_, printed := say(t, registry, "instance", "vet", dir, "-f", file)

		assert.Equal(t, 1, strings.Count(printed, "cannot override"), printed)
		assert.Contains(t, printed, "values.port: two different values: 81 and 80")
	})

	t.Run("an instance addressed by its directory", func(t *testing.T) {
		dir := cmdutiltest.WriteSecretInstance(t, goodValues+"\nreplcas: 3")

		code, printed := say(t, registry, "instance", "status", dir)

		assert.Equal(t, 2, code, printed)
		assert.Contains(t, printed, `loading instance`)
		assert.Contains(t, printed, `the module has no field "replcas"`)
		assert.Contains(t, printed, "values.cue:")
	})

	t.Run("a broken debug value of a module", func(t *testing.T) {
		dir := cmdutiltest.WriteSecretModule(t)
		name := filepath.Join(dir, "module.cue")
		data, err := os.ReadFile(name)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(name, []byte(strings.Replace(string(data), `password: value: "debug"`, `password: "HUNTER2marker"`, 1)), 0o600))
		for _, command := range []string{"vet", "build"} {
			code, printed := say(t, registry, "module", command, dir, "-v")
			assert.Equal(t, 2, code, printed)
			assert.Contains(t, printed, "values.password", command)
			assertNoSecret(t, printed)
		}
	})
}

// A secret written without quotes is read by CUE as a name, and no command
// prints that name.
func TestNoSecretWrittenWithoutQuotes(t *testing.T) {
	cuemodtest.ColdCache(t)
	registry := cmdutiltest.SecretRegistry(t)
	module := cmdutiltest.WriteSecretModule(t)
	good := cmdutiltest.WriteSecretInstance(t, goodValues)

	// The names of the cases hold no marker: they become folder names.
	for name, written := range map[string]string{
		"a word": secretWord, "a selector": "abc." + secretWord, "a field of a group": "{}." + secretWord, "words with a dash": "a-" + secretWord,
	} {
		t.Run(name, func(t *testing.T) {
			dir := cmdutiltest.WriteSecretInstance(t, `host: "a", password: value: `+written)
			file := filepath.Join(t.TempDir(), "f.cue")
			require.NoError(t, os.WriteFile(file, []byte("values: password: value: "+written+"\n"), 0o600))
			debug := cmdutiltest.WriteSecretModule(t)
			name := filepath.Join(debug, "module.cue")
			data, err := os.ReadFile(name)
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(name, []byte(strings.Replace(string(data), `password: value: "debug"`, "password: value: "+written, 1)), 0o600))

			runs := [][]string{
				{"instance", "vet", dir}, {"instance", "build", dir}, {"instance", "status", dir},
				{"instance", "vet", good, "-f", file}, {"instance", "build", good, "-f", file},
				{"module", "vet", module, "-f", file}, {"module", "build", module, "-f", file},
				{"module", "vet", debug}, {"module", "build", debug}, {"module", "eval", debug},
				{"module", "publish", debug, "--dry-run"},
			}
			for _, args := range runs {
				code, printed := say(t, registry, append(args, "-v")...)
				if args[1] == "eval" && code == 0 {
					continue // eval prints the module it was asked for
				}
				if args[1] != "eval" && args[1] != "publish" {
					assert.Contains(t, printed, "issue", "%v: %s", args, printed)
				}
				assert.NotContains(t, printed, secretWord, "%v", args)
			}
		})
	}
}

// A mistake in a module's debugValues points at the field in module.cue, not at
// a file that does not exist.
func TestDebugValuesPointIntoTheModule(t *testing.T) {
	cuemodtest.ColdCache(t)
	registry := cmdutiltest.SecretRegistry(t)
	dir := cmdutiltest.WriteSecretModule(t)
	name := filepath.Join(dir, "module.cue")
	data, err := os.ReadFile(name)
	require.NoError(t, err)
	source := strings.Replace(string(data), "replicas: 1\n\tmode:", "replicas: 50\n\tmode:", 1)
	require.NotEqual(t, string(data), source)
	require.NoError(t, os.WriteFile(name, []byte(source), 0o600))
	before, _, found := strings.Cut(source, "replicas: 50")
	require.True(t, found)
	line := 1 + strings.Count(before, "\n")
	t.Chdir(dir)

	for _, args := range [][]string{
		{"module", "vet"}, {"module", "build"},
		{"module", "apply", "--kubeconfig", kubeconfig(t, "https://127.0.0.1:1")},
	} {
		code, printed := say(t, registry, args...)

		assert.Equal(t, 2, code, "%v: %s", args, printed)
		assert.Contains(t, printed, "values.replicas: 50 is out of bounds", "%v", args)
		assert.Contains(t, printed, fmt.Sprintf("> module.cue:%d:", line), "%v", args)
		assert.NotContains(t, printed, "debugValues:", "%v", args)
	}
}

// A name that #config gets wrong is the author's to see.
func TestAMistakeInTheSchemaNamesTheWord(t *testing.T) {
	cuemodtest.ColdCache(t)
	registry := cmdutiltest.SecretRegistry(t)
	dir := cmdutiltest.WriteSecretModule(t)
	name := filepath.Join(dir, "module.cue")
	data, err := os.ReadFile(name)
	require.NoError(t, err)
	source := strings.Replace(string(data), "replicas: int & >=1 & <=10 | *1", "replicas: itn & >=1", 1)
	require.NotEqual(t, string(data), source)
	require.NoError(t, os.WriteFile(name, []byte(source), 0o600))

	for _, args := range [][]string{{"module", "vet", dir}, {"module", "build", dir}} {
		code, printed := say(t, registry, args...)

		assert.Equal(t, 2, code, "%v: %s", args, printed)
		assert.Contains(t, printed, `reference "itn" not found`, "%v", args)
	}
}
