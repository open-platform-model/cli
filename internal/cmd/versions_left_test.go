package cmd

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/workflow/apply"
	"github.com/open-platform-model/cli/internal/workflow/render"
)

// leftOn is when somebody went back in leftBehind, as the record holds it.
const leftOn = "2026-12-29T14:15:31Z"

// leftBehind is a cluster in which shop had three versions and somebody went
// back from 3 to 2, which is revision 4.
func leftBehind(t *testing.T) *versionsCluster {
	t.Helper()
	c := newVersionsCluster(t)
	c.remembers(web(1), web(2), web(3))
	c.neverHealthy(3)
	c.goesBack(4, "2")
	c.entry(4)["appliedAt"] = leftOn
	return c
}

// goesBack runs the command, which gives revision number.
func (c *versionsCluster) goesBack(number int, args ...string) {
	c.t.Helper()
	code, said := c.rollback(args...)
	require.Equal(c.t, 0, code, said)
	c.assertRuns(exactOf(c.t, c.entry(number)["values"]))
	c.changes, c.app.dryRuns = nil, nil
}

func exactOf(t *testing.T, values any) object {
	t.Helper()
	out, ok := values.(object)
	require.True(t, ok, "%T", values)
	return out
}

// assertStopped asserts that an apply of the version of the revision left was
// refused before it asked or changed anything, and that it says what to do. runs
// is the revision that runs.
func (c *versionsCluster) assertStopped(before string, code int, said string, left, runs int) {
	c.t.Helper()
	assert.Equal(c.t, opmexit.ExitValidationError, code, said)
	assert.Regexp(c.t, fmt.Sprintf(`revision %d\b`, left), said)
	assert.Contains(c.t, said, "--allow-rolled-back")
	assert.Regexp(c.t, fmt.Sprintf(`opm instance history shop -n shop --revision %d\b`, runs), said)
	assert.Empty(c.t, c.app.dryRuns, "no object is tried")
	c.assertUntouched(before)
}

// A job applies the same files each night, and nobody reads what it says.
func TestApply_TheVersionThatWasLeft(t *testing.T) {
	c := leftBehind(t)
	before := c.snapshot()

	for range 2 {
		code, said := c.apply(c.files(web(3)), apply.Options{})

		c.assertStopped(before, code, said, 3, 4)
		assert.Contains(t, said, "2026-12-29 14:15", "when somebody went back")
	}
}

func TestApply_TheVersionThatWasLeftInADryRun(t *testing.T) {
	c := leftBehind(t)
	before := c.snapshot()
	_, forReal := c.apply(c.files(web(3)), apply.Options{})

	code, said := c.apply(c.files(web(3)), apply.Options{DryRun: true})

	c.assertStopped(before, code, said, 3, 4)
	assert.Equal(t, withoutWarnings(forReal), withoutWarnings(said))
}

// withoutWarnings is the output without what the checks of a real run warn of.
func withoutWarnings(said string) string {
	var kept strings.Builder
	for line := range strings.Lines(said) {
		if !strings.Contains(line, " WARN ") {
			kept.WriteString(line)
		}
	}
	return kept.String()
}

func TestApply_TheVersionThatWasLeftShowsNoValue(t *testing.T) {
	c := newVersionsCluster(t)
	c.remembers(object{"password": "hunter2"}, object{"password": "hunter3"})
	c.goesBack(3, "1")
	before := c.snapshot()

	code, said := c.apply(c.files(object{"password": "hunter3"}), apply.Options{})

	c.assertStopped(before, code, said, 2, 3)
	assert.NotContains(t, said, "hunter")
}

// Only the objects differ, so the broken version would come back.
func TestApply_TheVersionThatWasLeftWithANewerCatalog(t *testing.T) {
	c := leftBehind(t)
	before := c.snapshot()
	files := c.files(web(3))
	files.RenderDigest = "sha256:newer"
	files.Resources[0].SetAnnotations(map[string]string{"example.com/catalog": "v5.1.0"})

	code, said := c.apply(files, apply.Options{})

	c.assertStopped(before, code, said, 3, 4)
}

// The files can come back to the broken version later too. The message names
// what runs by then.
func TestApply_TheVersionThatWasLeftAfterAnotherOne(t *testing.T) {
	for name, another := range map[string]func(c *versionsCluster){
		"of this opm":  func(c *versionsCluster) { c.applied(false, web(5)) },
		"of opm 1.6.0": func(c *versionsCluster) { c.earlierRelease(web(5)) },
	} {
		t.Run(name, func(t *testing.T) {
			c := leftBehind(t)
			another(c)
			c.changes, c.app.dryRuns = nil, nil
			before := c.snapshot()

			code, said := c.apply(c.files(web(3)), apply.Options{})

			c.assertStopped(before, code, said, 3, 5)
			assert.Contains(t, said, "2026-12-29 14:15", "when somebody went back")
		})
	}
}

func TestApply_AnythingElseThanTheVersionThatWasLeft(t *testing.T) {
	oneValue := web(3)
	oneValue["port"] = 80

	for name, tc := range map[string]struct {
		next    func(c *versionsCluster) *render.Result
		numbers []int
	}{
		"one value is another one": {
			func(c *versionsCluster) *render.Result { return c.files(oneValue) }, []int{1, 2, 3, 4, 5}},
		"another release of the module": {
			func(c *versionsCluster) *render.Result { return c.version(shopModule, "v1.3.0", web(3)) }, []int{1, 2, 3, 4, 5}},
		"the version that came back": {
			func(c *versionsCluster) *render.Result { return c.files(web(2)) }, []int{1, 2, 3, 4}},
		"one that nobody went back from": {
			func(c *versionsCluster) *render.Result { return c.files(web(1)) }, []int{1, 2, 3, 4, 5}},
	} {
		for _, allowed := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, allowed %t", name, allowed), func(t *testing.T) {
				c := leftBehind(t)
				next := tc.next(c)

				code, said := c.apply(next, apply.Options{AllowRolledBack: allowed})

				require.Equal(t, 0, code, said)
				c.requireNumbers(tc.numbers...)
				assert.Equal(t, exact(t, next.Values), c.at("spec")["values"])
				assert.Equal(t, next.Module.Version, c.at("spec", "module")["version"])
				assert.NotContains(t, said, "--allow-rolled-back")
			})
		}
	}
}

func TestApply_AnEarlierVersionWhenNobodyWentBack(t *testing.T) {
	for number := 1; number <= 2; number++ {
		c := newVersionsCluster(t)
		c.remembers(web(1), web(2), web(3))

		code, said := c.apply(c.files(web(number)), apply.Options{})

		require.Equal(t, 0, code, said)
		c.assertRuns(web(number))
		c.requireNumbers(1, 2, 3, 4)
	}
}

// opm 1.6.0 does not know the stop. What it applied runs, so to apply that again
// breaks nothing.
func TestApply_AnEarlierReleaseAppliedTheVersionThatWasLeft(t *testing.T) {
	c := leftBehind(t)
	c.earlierRelease(web(3))

	code, said := c.apply(c.files(web(3)), apply.Options{})

	require.Equal(t, 0, code, said)
	c.assertRuns(web(3))
}

func TestApply_AllowRolledBack(t *testing.T) {
	c := leftBehind(t)
	before := c.snapshot()
	code, said := c.apply(c.files(web(3)), apply.Options{})
	c.assertStopped(before, code, said, 3, 4)

	code, said = c.apply(c.files(web(3)), apply.Options{DryRun: true, AllowRolledBack: true})
	require.Equal(t, 0, code, said)
	c.assertUntouched(before)

	code, said = c.apply(c.files(web(3)), apply.Options{AllowRolledBack: true})
	require.Equal(t, 0, code, said)
	c.assertRuns(web(3))
	c.requireNumbers(1, 2, 3, 4, 5)
	assert.NotContains(t, c.entry(5), "restoredFrom")

	code, said = c.apply(c.files(web(3)), apply.Options{})
	require.Equal(t, 0, code, said)
	c.assertRuns(web(3))
	c.requireNumbers(1, 2, 3, 4, 5)

	// Left once more.
	c.goesBack(6, "2")
	before = c.snapshot()
	code, said = c.apply(c.files(web(3)), apply.Options{})
	c.assertStopped(before, code, said, 5, 6)
}

// The command only writes the record of such an instance, and the controller
// applies what stands there.
func TestApply_TheVersionThatWasLeftOfTheController(t *testing.T) {
	prepare := func(t *testing.T) (c *versionsCluster, before string) {
		c = leftBehind(t)
		c.somebody("spec", object{"owner": inventory.OwnerController})
		before = c.snapshot()
		return c, before
	}
	for _, dryRun := range []bool{false, true} {
		t.Run(fmt.Sprintf("dry run %t", dryRun), func(t *testing.T) {
			c, before := prepare(t)

			code, said := c.apply(c.files(web(3)), apply.Options{DryRun: dryRun, Timeout: time.Second})

			c.assertStopped(before, code, said, 3, 4)
			assert.Contains(t, said, "2026-12-29 14:15", "when somebody went back")
		})
	}
	// Nobody plays the controller here, so the wait for it runs out.
	for name, tc := range map[string]struct {
		values object
		opts   apply.Options
	}{
		"allowed":                    {web(3), apply.Options{AllowRolledBack: true, Timeout: time.Second}},
		"a change in the files":      {web(5), apply.Options{Timeout: time.Second}},
		"the version that came back": {web(2), apply.Options{Timeout: time.Second}},
	} {
		t.Run(name, func(t *testing.T) {
			c, _ := prepare(t)

			_, said := c.apply(c.files(tc.values), tc.opts)

			assert.NotEmpty(t, c.changes, said)
			assert.Equal(t, exact(t, tc.values), c.at("spec")["values"])
			assert.Equal(t, inventory.OwnerController, c.at("spec")["owner"])
			assert.NotContains(t, said, "--allow-rolled-back")
		})
	}
}

// Both commands ask, and both hand the flag on.
func TestApply_TheCommandsStop(t *testing.T) {
	c := newFilesCluster(t, inventory.OwnerCLI, nil)
	good := c.build()
	c.writeFile("values.cue", "package instance\n\nvalues: replicas: 5\n")
	left := c.build()
	entry := func(number int, of *render.Result) object {
		return object{"revision": number, "module": c.at("spec")["module"], "values": of.Values,
			"appliedAt": leftOn, "healthyAt": leftOn, "renderDigest": of.RenderDigest}
	}
	back := entry(3, good)
	back["restoredFrom"] = 1
	c.edit("spec", object{"values": good.Values})
	c.edit("status", object{"revisions": []any{entry(1, good), entry(2, left), back}})
	_, version, _ := strings.Cut(fmt.Sprint(c.at("spec", "module")["version"]), "v")
	values := filepath.Join(files(t, map[string]string{"more.cue": "replicas: 5\n"}), "more.cue")

	for name, args := range map[string][]string{
		"instance apply": {"instance", "apply", c.dir, "--dry-run"},
		"module apply": {"module", "apply", strings.TrimSuffix(frontModule, "@v0"), "--version", version,
			"--name", "shop", "-n", "shop", "-f", values, "--dry-run"},
	} {
		t.Run(name, func(t *testing.T) {
			code, _, said := c.run(args...)

			assert.Equal(t, opmexit.ExitValidationError, code, said)
			assert.Regexp(t, `revision 2\b`, said)
			assert.Contains(t, said, "--allow-rolled-back")

			code, _, said = c.run(append(args, "--allow-rolled-back")...)

			assert.Equal(t, 0, code, said)
			assert.Empty(t, c.writes)
		})
	}
}

func TestApply_AllowRolledBackInTheHelp(t *testing.T) {
	for _, path := range []string{"instance apply", "module apply"} {
		t.Run(path, func(t *testing.T) {
			command := findCommand(t, path)
			f := command.Flags().Lookup("allow-rolled-back")

			require.NotNil(t, f)
			assert.Equal(t, "false", f.DefValue)
			assert.Contains(t, command.Long, "--allow-rolled-back", "the help says when apply stops")
		})
	}
}

// saysThatAnApplyStops is the line of the output about the next apply; "" when
// there is none.
func saysThatAnApplyStops(said string) string {
	for line := range strings.Lines(said) {
		if strings.Contains(line, "stops") {
			return line
		}
	}
	return ""
}

func TestRollback_SaysThatAnApplyOfWhatItLeftStops(t *testing.T) {
	c := newVersionsCluster(t)
	c.remembers(web(1), web(2), web(3), web(4))

	code, said := c.rollback("2")

	require.Equal(t, 0, code, said)
	line := saysThatAnApplyStops(said)
	assert.Contains(t, line, "apply", said)
	assert.Regexp(t, `revision 4\b`, line, said)

	// And it does.
	c.changes, c.app.dryRuns = nil, nil
	before := c.snapshot()
	code, said = c.apply(c.files(web(4)), apply.Options{})
	c.assertStopped(before, code, said, 4, 5)
}

// Nothing was left then, or the command did not do what was asked.
func TestRollback_DoesNotSayThatAnApplyStops(t *testing.T) {
	for name, tc := range map[string]struct {
		args []string
		down bool
		code int
	}{
		"the version runs already":          {args: []string{"3"}},
		"an equal one runs already":         {args: []string{"1"}},
		"a dry run":                         {args: []string{"2", "--dry-run"}},
		"what came back is not healthy yet": {args: []string{"2", "--timeout", "1s"}, down: true, code: opmexit.ExitGeneralError},
	} {
		t.Run(name, func(t *testing.T) {
			c := newVersionsCluster(t)
			c.remembers(web(1), web(2), web(1))
			c.down[shopDeployment] = tc.down

			code, said := c.rollback(tc.args...)

			require.Equal(t, tc.code, code, said)
			assert.Empty(t, saysThatAnApplyStops(said))
		})
	}
}

// Whoever names a version wants it, also one that was left.
func TestRollback_ForwardAgainToWhatWasLeft(t *testing.T) {
	c := leftBehind(t)

	c.goesBack(5, "3")

	c.assertRuns(web(3))
	c.assertRestored(5, 3)
	c.applied(false, web(3))
	c.requireNumbers(1, 2, 3, 4, 5)

	// What it left then is the version that had come back.
	c.changes, c.app.dryRuns = nil, nil
	before := c.snapshot()
	code, said := c.apply(c.files(web(2)), apply.Options{})
	c.assertStopped(before, code, said, 4, 5)
}

func TestRollback_TheHelpDoesNotPromiseTheOldReturn(t *testing.T) {
	help := strings.Join(strings.Fields(findCommand(t, "instance rollback").Long), " ")

	assert.NotContains(t, help, "brings their version back")
	assert.Contains(t, help, "stops")
}
