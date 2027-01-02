package cmd

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/open-platform-model/library/opm/k8s/revisions"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/platform"
	"github.com/open-platform-model/cli/internal/workflow/apply"
	"github.com/open-platform-model/cli/internal/workflow/render"
)

// Why `opm instance rollback` without a number does not take a revision.
const (
	neverHealthy = "never seen healthy"
	wentBack     = "went back from"
	runsNow      = "runs now"
)

// assertPassedOver asserts that one line names the revision and the reason.
func assertPassedOver(t *testing.T, said string, number int, reason string) {
	t.Helper()
	assert.Regexp(t, fmt.Sprintf(`(?m)\b%d\b.*%s`, number, reason), said)
}

func TestRollback_ToTheLastHealthyOne(t *testing.T) {
	c := newVersionsCluster(t)
	c.remembers(web(1), web(2), web(3), web(4))
	c.neverHealthy(3, 4)
	before := c.snapshot()

	code, said := c.rollback("--dry-run")

	require.Equal(t, 0, code, said)
	assert.Contains(t, said, "from revision 4 to 2")
	assertPassedOver(t, said, 3, neverHealthy)
	c.assertUntouched(before)

	code, said = c.rollback()

	require.Equal(t, 0, code, said)
	assert.Contains(t, said, "from revision 4 to 2")
	assertPassedOver(t, said, 3, neverHealthy)
	assert.NotRegexp(t, `\b1\b.*(`+neverHealthy+`|`+wentBack+`)`, said, "1 is older than where it goes")
	c.assertRuns(web(2))
	c.requireNumbers(1, 2, 3, 4, 5)
	c.assertRestored(5, 2)
	assert.Contains(t, c.entry(5), "healthyAt")
}

// What goes wrong in the middle comes after the command said where it goes.
func TestRollback_SaysWhatItPassesOverBeforeTheFirstWrite(t *testing.T) {
	c := newVersionsCluster(t)
	c.remembers(web(1), web(2), web(3))
	c.neverHealthy(2, 3)
	c.before = func(change) int { return cutOff }

	code, said := c.rollback()

	assert.NotZero(t, code)
	assert.NotEmpty(t, c.changes, "it tried to write")
	assert.Contains(t, said, "from revision 3 to 1")
	assertPassedOver(t, said, 2, neverHealthy)
}

// An app that answers on the wrong port is healthy for Kubernetes, so the
// command must not go forward to it again.
func TestRollback_OnceMoreGoesFurtherBack(t *testing.T) {
	c := newVersionsCluster(t)
	c.remembers(web(1), web(2), web(3))

	code, said := c.rollback()
	require.Equal(t, 0, code, said)
	c.assertRuns(web(2))

	code, said = c.rollback()
	require.Equal(t, 0, code, said)
	c.assertRuns(web(1))
	assertPassedOver(t, said, 3, wentBack)
	assertPassedOver(t, said, 2, runsNow)
	c.requireNumbers(1, 2, 3, 4, 5)
	c.assertRestored(4, 2)
	c.assertRestored(5, 1)

	before := c.snapshot()
	c.changes = nil
	code, said = c.rollback()
	assert.Equal(t, opmexit.ExitValidationError, code, said)
	assertPassedOver(t, said, 2, wentBack)
	assertPassedOver(t, said, 3, wentBack)
	assertPassedOver(t, said, 1, runsNow)
	c.assertUntouched(before)
}

// The list keeps ten, and the good one is older than all of them.
func TestRollback_AfterTwelveBrokenVersions(t *testing.T) {
	c := newVersionsCluster(t)
	c.applied(true, web(1))
	c.down[shopDeployment] = true
	for number := 2; number <= 13; number++ {
		c.applied(false, web(number))
	}
	c.requireNumbers(1, 5, 6, 7, 8, 9, 10, 11, 12, 13)
	delete(c.down, shopDeployment)

	code, said := c.rollback()

	require.Equal(t, 0, code, said)
	assert.Contains(t, said, "from revision 13 to 1")
	c.assertRuns(web(1))
	c.assertRestored(14, 1)
}

func TestRollback_NoneWasSeenHealthy(t *testing.T) {
	c := newVersionsCluster(t)
	c.remembers(web(1), web(2), web(3))
	c.neverHealthy(1, 2, 3)
	before := c.snapshot()

	code, said := c.rollback()

	assert.Equal(t, opmexit.ExitValidationError, code, said)
	assertPassedOver(t, said, 1, neverHealthy)
	assertPassedOver(t, said, 2, neverHealthy)
	assert.Contains(t, said, "opm instance rollback shop", "the command with a number")
	c.assertUntouched(before)

	code, said = c.rollback("2")

	assert.Equal(t, 0, code, said)
	c.assertRuns(web(2))
}

func TestRollback_ThereIsNoEarlierVersion(t *testing.T) {
	c := newVersionsCluster(t)
	c.remembers(web(1))
	before := c.snapshot()

	code, said := c.rollback()

	assert.Equal(t, opmexit.ExitValidationError, code, said)
	assert.Contains(t, said, "no earlier version")
	c.assertUntouched(before)
}

// An instance that opm 1.6.0 applied and nobody since.
func TestRollback_NothingIsRememberedYetAndNoNumber(t *testing.T) {
	c := newVersionsCluster(t)
	c.earlierRelease(web(1))
	before := c.snapshot()

	code, said := c.rollback()

	assert.NotZero(t, code, said)
	assert.Contains(t, said, "remembered")
	c.assertUntouched(before)
}

// The way most people get here: the cluster refuses the new version midway.
func TestRollback_AfterAnApplyThatDidNotFinish(t *testing.T) {
	c := newVersionsCluster(t)
	c.applied(true, web(1), web(2))
	c.before = refusedMidway
	code, said := c.apply(c.files(web(3)), apply.Options{})
	require.Equal(t, opmexit.ExitGeneralError, code, said)
	c.before = nil

	code, said = c.rollback()

	require.Equal(t, 0, code, said)
	assert.Contains(t, said, "from revision 3 to 2")
	c.assertRuns(web(2))
	c.requireNumbers(1, 2, 3, 4)
	c.assertRestored(4, 2)
}

// The second try must not take the way back for the version that broke.
func TestRollback_StoppedInTheMiddleWithoutANumber(t *testing.T) {
	c := newVersionsCluster(t)
	c.remembers(web(1), web(2), web(3))
	c.neverHealthy(3)
	c.before = refusedMidway

	code, said := c.rollback()

	assert.Equal(t, opmexit.ExitGeneralError, code, said)
	assert.Contains(t, said, "opm instance rollback shop 2 -n shop", "what finishes it")
	c.assertFinishedWithoutANumber()
}

// assertFinishedWithoutANumber asserts that a way back from 3 to 2 was stopped,
// and that the same command finishes it.
func (c *versionsCluster) assertFinishedWithoutANumber() {
	c.t.Helper()
	c.requireNumbers(1, 2, 3, 4)
	c.assertRestored(4, 2)
	assert.NotContains(c.t, c.entry(4), "healthyAt")
	c.before = nil

	code, said := c.rollback()

	assert.Equal(c.t, 0, code, said)
	c.assertRuns(web(2))
	c.requireNumbers(1, 2, 3, 4)
	c.assertRestored(4, 2)
	assert.Contains(c.t, c.entry(4), "healthyAt")
}

// Nobody asked for an even earlier version, so that one needs its number.
func TestRollback_AfterAWayBackThatIsNotHealthy(t *testing.T) {
	c := newVersionsCluster(t)
	c.remembers(web(1), web(2), web(3))
	c.neverHealthy(3)
	c.down[shopDeployment] = true
	for range 2 {
		code, said := c.rollback("--timeout", "1s")
		require.Equal(t, opmexit.ExitGeneralError, code, said)
		assert.Contains(t, said, "To go further back, name a revision")
		c.assertRuns(web(2))
		c.requireNumbers(1, 2, 3, 4)
	}
	delete(c.down, shopDeployment)

	code, said := c.rollback("1")

	require.Equal(t, 0, code, said)
	c.assertRuns(web(1))
	c.assertRestored(5, 1)
}

// The command was stopped while it waited: everything was applied by then.
func TestRollback_StoppedWhileItWaitedWithoutANumber(t *testing.T) {
	c := newVersionsCluster(t)
	c.remembers(web(1), web(2), web(3))
	c.neverHealthy(3)
	c.down[shopDeployment] = true
	code, said := c.rollback("--timeout", "1s")
	require.Equal(t, opmexit.ExitGeneralError, code, said)
	delete(c.down, shopDeployment)

	c.assertFinishedWithoutANumber()
}

func TestRollback_TheValuesWereTooLarge(t *testing.T) {
	for name, args := range map[string][]string{"with a number": {"2"}, "without one": {}, "a dry run": {"2", "--dry-run"}} {
		t.Run(name, func(t *testing.T) {
			c := newVersionsCluster(t)
			c.remembers(web(1), web(2), web(3))
			c.neverHealthy(3)
			c.withoutValues(2)
			before := c.snapshot()

			code, said := c.rollback(args...)

			assert.Equal(t, opmexit.ExitValidationError, code, said)
			assert.Regexp(t, `revision 2\b`, said)
			assert.Contains(t, said, "too large")
			assert.Empty(t, c.asked, "nothing is built with the values of today")
			c.assertUntouched(before)
		})
	}
}

// Only the version that comes back needs its values.
func TestRollback_FromAVersionWithoutItsValues(t *testing.T) {
	c := newVersionsCluster(t)
	c.remembers(web(1), web(2), web(3))
	c.neverHealthy(3)
	c.withoutValues(3)

	code, said := c.rollback()

	require.Equal(t, 0, code, said)
	assert.Contains(t, said, "from revision 3 to 2")
	c.assertRuns(web(2))
	c.requireNumbers(1, 2, 3, 4)
	assert.Equal(t, "TooLarge", c.entry(3)["restore"])
}

// The whole way of somebody who updates opm and breaks the app right after.
func TestRollback_OfTheFirstChangeAfterTheUpdate(t *testing.T) {
	c := newVersionsCluster(t)
	c.earlierRelease(web(1))
	c.applied(false, web(2))

	code, said := c.rollback()

	require.Equal(t, 0, code, said)
	c.assertRuns(web(1))
	c.requireNumbers(1, 2, 3)
	c.assertRestored(3, 1)
}

// The earlier release noted no catalogs, and the module names older ones than the
// files did.
func TestRollback_OfTheFirstChangeWithTheCatalogsOfTheFiles(t *testing.T) {
	pins := []revisions.Catalog{{Path: "opmodel.dev/catalogs/opm@v4", Version: "v4.11.0"}}
	prepare := func(t *testing.T, noted []revisions.Catalog) *versionsCluster {
		c := newVersionsCluster(t)
		c.earlierRelease(web(1))
		next := c.files(web(2))
		next.Platform = platform.Resolution{Source: platform.SourceModuleDeps, Pins: noted}
		code, said := c.apply(next, apply.Options{})
		require.Equal(t, 0, code, said)
		c.changes, c.app.dryRuns = nil, nil
		c.restored = func(opts render.RecordOpts, built *render.Result) (*render.Result, error) {
			built.Platform = platform.Resolution{Source: platform.SourceModuleDeps, Pins: opts.Catalogs}
			if slices.Equal(opts.Catalogs, pins) {
				return built, nil
			}
			return c.newerCatalog(built), nil
		}
		return c
	}
	t.Run("they give the same objects", func(t *testing.T) {
		c := prepare(t, pins)

		code, said := c.rollback()

		require.Equal(t, 0, code, said)
		c.assertRuns(web(1))
		assert.Len(t, c.asked, 1)
		assert.Equal(t, c.entry(1)["renderDigest"], c.entry(3)["renderDigest"])
	})
	t.Run("they give other objects", func(t *testing.T) {
		other := []revisions.Catalog{{Path: "opmodel.dev/catalogs/opm@v4", Version: "v4.12.0"}}
		prepare(t, other).assertRefused(opmexit.ExitValidationError, "revision 1", "cannot be brought back", "same")
	})
	t.Run("they give nothing, and those of the module the same", func(t *testing.T) {
		c := prepare(t, []revisions.Catalog{{Path: "opmodel.dev/catalogs/opm@v5", Version: "v5.0.0"}})
		c.restored = func(opts render.RecordOpts, built *render.Result) (*render.Result, error) {
			if len(opts.Catalogs) > 0 {
				return nil, errors.New("no such catalog")
			}
			return built, nil
		}

		code, said := c.rollback()

		require.Equal(t, 0, code, said)
		c.assertRuns(web(1))
	})
}

// What runs is the version of the earlier release, and that is in no list yet.
func TestRollback_AnEarlierReleaseAppliedLast(t *testing.T) {
	c := newVersionsCluster(t)
	c.remembers(web(1), web(2))
	c.earlierRelease(web(3))

	code, said := c.rollback()

	require.Equal(t, 0, code, said)
	assert.Contains(t, said, "from revision 3 to 2")
	c.assertRuns(web(2))
	c.requireNumbers(1, 2, 3, 4)
	assert.Equal(t, exact(t, web(3)), c.entry(3)["values"])
	assert.NotContains(t, c.entry(3), "restoredFrom")
	c.assertRestored(4, 2)
}

// The objects are of two versions then, and 2 is the last one that worked.
func TestRollback_AnEarlierReleaseWasRefusedMidway(t *testing.T) {
	c := newVersionsCluster(t)
	c.remembers(web(1), web(2))
	c.earlierReleaseRefused(web(3))

	code, said := c.rollback()

	require.Equal(t, 0, code, said)
	assert.Contains(t, said, "to revision 2")
	c.assertRuns(web(2))
	assert.Contains(t, c.entry(2), "healthyAt")
}

func TestRollback_RememberingIsTurnedOff(t *testing.T) {
	for name, args := range map[string][]string{"without a number": {}, "with one": {"1"}} {
		t.Run(name, func(t *testing.T) {
			c := newVersionsCluster(t)
			c.applied(false, web(1))
			c.keeps(0)
			c.at("status")["revisions"] = []any{}
			c.changes = nil
			before := c.snapshot()

			code, said := c.rollback(args...)

			assert.Equal(t, opmexit.ExitNotFound, code, said)
			assert.Contains(t, said, "turned off")
			c.assertUntouched(before)
		})
	}
}
