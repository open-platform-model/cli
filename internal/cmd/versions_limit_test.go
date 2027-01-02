package cmd

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/workflow/apply"
)

// The record of opm 1.6.0 holds the version that runs, until the first apply
// after the update writes over it.
func TestApply_RemembersTheVersionFromBeforeTheUpdate(t *testing.T) {
	for name, healthy := range map[string]bool{"healthy": true, "not healthy": false} {
		t.Run(name, func(t *testing.T) {
			c := newVersionsCluster(t)
			c.down[shopDeployment] = !healthy
			c.earlierRelease(web(1))
			c.down[shopDeployment] = false
			start := time.Now().Add(-time.Second)

			c.applied(false, web(2))

			c.requireNumbers(1, 2)
			first, second := c.entry(1), c.entry(2)
			assert.Equal(t, object{"path": shopModule, "version": "v1.2.0"}, first["module"])
			assert.Equal(t, exact(t, web(1)), first["values"])
			assert.Equal(t, earlierApply, first["appliedAt"])
			assert.Equal(t, c.files(web(1)).RenderDigest, first["renderDigest"])
			assert.NotContains(t, first, "restoredFrom")
			if healthy {
				assert.WithinRange(t, timeOf(t, first, "healthyAt"), start, time.Now().Add(time.Second))
			} else {
				assert.NotContains(t, first, "healthyAt")
			}
			assert.Equal(t, exact(t, web(2)), second["values"])
			assert.WithinRange(t, timeOf(t, second, "appliedAt"), start, time.Now().Add(time.Second))
			assert.NotContains(t, second, "healthyAt")
		})
	}
}

// The first change after the update is the one that breaks the app.
func TestApply_TheFirstChangeAfterTheUpdateIsRefusedMidway(t *testing.T) {
	c := newVersionsCluster(t)
	c.earlierRelease(web(1))
	c.before = refusedMidway

	code, said := c.apply(c.files(web(2)), apply.Options{})

	assert.Equal(t, opmexit.ExitGeneralError, code, said)
	c.requireNumbers(1, 2)
	assert.Equal(t, exact(t, web(1)), c.entry(1)["values"])
	assert.Contains(t, c.entry(1), "healthyAt")
	assert.Equal(t, exact(t, web(2)), c.entry(2)["values"])
}

func TestApply_AnEarlierReleaseAppliedInBetween(t *testing.T) {
	t.Run("another value than both", func(t *testing.T) {
		c := newVersionsCluster(t)
		c.remembers(web(1), web(2))
		c.neverHealthy(2)
		c.earlierRelease(web(3))

		c.applied(false, web(4))

		c.requireNumbers(1, 2, 3, 4)
		assert.Equal(t, exact(t, web(3)), c.entry(3)["values"])
		assert.Equal(t, earlierApply, c.entry(3)["appliedAt"])
		assert.Contains(t, c.entry(3), "healthyAt", "that is what ran")
		assert.NotContains(t, c.entry(2), "healthyAt", "that did not run any more")
		assert.Equal(t, exact(t, web(4)), c.entry(4)["values"])
	})
	t.Run("a value from before", func(t *testing.T) {
		c := newVersionsCluster(t)
		c.remembers(web(1), web(2))
		c.earlierRelease(web(1))

		c.applied(false, web(3))

		c.requireNumbers(1, 2, 3, 4)
		assert.Equal(t, exact(t, web(1)), c.entry(3)["values"])
		assert.Equal(t, exact(t, web(3)), c.entry(4)["values"])
	})
	t.Run("the same files again", func(t *testing.T) {
		c := newVersionsCluster(t)
		c.remembers(web(1), web(2))
		c.earlierRelease(web(3))

		c.applied(false, web(3))

		c.requireNumbers(1, 2, 3)
		assert.Equal(t, earlierApply, c.entry(3)["appliedAt"])
	})
	t.Run("the version of the newest revision", func(t *testing.T) {
		c := newVersionsCluster(t)
		c.remembers(web(1), web(2))
		c.earlierRelease(web(2))

		c.applied(false, web(3))

		c.requireNumbers(1, 2, 3)
		assert.Equal(t, "2026-12-02T16:40:02Z", c.entry(2)["appliedAt"])
	})
}

func TestApply_TheSameFilesAfterTheUpdate(t *testing.T) {
	c := newVersionsCluster(t)
	c.earlierRelease(web(1))

	c.applied(false, web(1))

	c.requireNumbers(1)
	assert.Equal(t, earlierApply, c.entry(1)["appliedAt"])
}

// The objects can be of two versions then, so the record says nothing certain.
func TestApply_TheLastApplyBeforeTheUpdateDidNotFinish(t *testing.T) {
	t.Run("without a list", func(t *testing.T) {
		c := newVersionsCluster(t)
		c.earlierRelease(web(1))
		c.earlierReleaseRefused(web(2))

		c.applied(false, web(3))

		c.requireNumbers(1)
		assert.Equal(t, exact(t, web(3)), c.entry(1)["values"])
	})
	t.Run("with one", func(t *testing.T) {
		c := newVersionsCluster(t)
		c.remembers(web(1), web(2))
		c.earlierReleaseRefused(web(3))

		c.applied(false, web(4))

		c.requireNumbers(1, 2, 3)
		assert.Equal(t, exact(t, web(4)), c.entry(3)["values"])
	})
}

// A value that somebody wrote into the record never ran.
func TestApply_SomebodyEditedTheRecord(t *testing.T) {
	for name, prepare := range map[string]func(c *versionsCluster){
		"without a list": func(c *versionsCluster) { c.earlierRelease(web(1)) },
		"with one":       func(c *versionsCluster) { c.remembers(web(1)) },
	} {
		t.Run(name, func(t *testing.T) {
			c := newVersionsCluster(t)
			prepare(c)
			had := len(c.revisions())
			c.somebody("spec", object{"values": exact(t, web(9))})

			c.applied(false, web(2))

			assert.Len(t, c.revisions(), had+1)
			assert.Equal(t, exact(t, web(2)), c.entry(had + 1)["values"])
		})
	}
}

// The record holds the new version by the time of the second try.
func TestApply_TheAnswerToBothVersionsIsLost(t *testing.T) {
	c := newVersionsCluster(t)
	c.earlierRelease(web(1))
	lost := false
	c.before = func(w change) int {
		if w.isList() && !lost {
			lost = true
			return answerLost
		}
		return 0
	}

	c.applied(false, web(2))

	assert.True(t, lost)
	c.requireNumbers(1, 2)
	assert.Equal(t, exact(t, web(1)), c.entry(1)["values"])
	assert.Equal(t, exact(t, web(2)), c.entry(2)["values"])
}

func TestApply_KeepsTheLimitOfTheInstance(t *testing.T) {
	for name, tc := range map[string]struct {
		limit   int64
		applied int
		want    []int
	}{
		"three":           {3, 5, []int{3, 4, 5}},
		"more than usual": {50, 12, []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}},
	} {
		t.Run(name, func(t *testing.T) {
			c := newVersionsCluster(t)
			c.applied(true, web(1))
			c.keeps(tc.limit)

			for number := 2; number <= tc.applied; number++ {
				c.applied(true, web(number))
			}

			c.requireNumbers(tc.want...)
			assert.EqualValues(t, tc.limit, c.at("spec")["revisionHistoryLimit"])
			for _, w := range c.changes {
				assert.NotContains(t, w.body, "revisionHistoryLimit", "the field is the user's")
			}
		})
	}
	t.Run("a lower one, and the same files", func(t *testing.T) {
		c := newVersionsCluster(t)
		c.remembers(web(1), web(2), web(3), web(4), web(5))
		c.keeps(3)

		c.applied(false, web(5))

		c.requireNumbers(3, 4, 5)
	})
}

func TestApply_RememberingIsTurnedOff(t *testing.T) {
	c := newVersionsCluster(t)
	c.remembers(object{"password": "hunter2"}, object{"password": "hunter3"})
	c.keeps(0)

	c.applied(false, object{"password": "hunter3"})

	assert.Empty(t, c.revisions())
	assert.NotContains(t, c.snapshot(), "hunter2")
	assert.EqualValues(t, 0, c.at("spec")["revisionHistoryLimit"])

	c.applied(true, object{"password": "hunter4"})

	assert.Empty(t, c.revisions())
	assert.NotContains(t, c.snapshot(), "hunter3")
}

func TestHistory_RememberingIsTurnedOff(t *testing.T) {
	c := newVersionsCluster(t)
	c.applied(false, web(1))
	c.keeps(0)
	c.at("status")["revisions"] = []any{}

	code, printed, said := c.history()
	assert.Equal(t, 0, code, said)
	assert.Contains(t, printed+said, "turned off")

	code, printed, said = c.history("-o", "json")
	assert.Equal(t, 0, code, said)
	var got object
	require.NoError(t, json.Unmarshal([]byte(printed), &got), printed)
	assert.Equal(t, []any{}, got["revisions"])
}

// large are values above what the list keeps. No test prints them.
func large() object {
	return object{"port": 80, "page": strings.Repeat("x", 300*1024)}
}

func hasValues(entry object) bool {
	_, there := entry["values"]
	return there
}

func TestApply_ValuesThatAreTooLargeToKeep(t *testing.T) {
	c := newVersionsCluster(t)

	code, said := c.apply(c.files(large()), apply.Options{Wait: true})

	assert.Equal(t, 0, code)
	assert.Equal(t, 1, strings.Count(said, "too large"), "said once")
	assert.NotContains(t, said, "xxxx")
	c.requireNumbers(1)
	assert.Equal(t, "TooLarge", c.entry(1)["restore"])
	assert.False(t, hasValues(c.entry(1)))
	assert.Contains(t, c.entry(1), "healthyAt")
	assert.Len(t, c.at("spec")["values"].(object)["page"], 300*1024, "the record holds them as before")

	t.Run("the same files again", func(t *testing.T) {
		code, said := c.apply(c.files(large()), apply.Options{})

		assert.Equal(t, 0, code)
		assert.Equal(t, 1, strings.Count(said, "too large"), "said once")
		c.requireNumbers(1)
	})
	t.Run("then small ones", func(t *testing.T) {
		code, said := c.apply(c.files(web(2)), apply.Options{})

		assert.Equal(t, 0, code)
		assert.NotContains(t, said, "too large")
		c.requireNumbers(1, 2)
		assert.Equal(t, exact(t, web(2)), c.entry(2)["values"])
	})
}

// Without its values the record cannot be compared with the entry, but it is
// still the version that ran.
func TestApply_ALargeVersionIsSeenHealthyBeforeTheNextOne(t *testing.T) {
	c := newVersionsCluster(t)
	c.applied(false, large())
	c.requireNumbers(1)
	assert.NotContains(t, c.entry(1), "healthyAt")

	c.applied(false, web(2))

	c.requireNumbers(1, 2)
	assert.Contains(t, c.entry(1), "healthyAt")
}

func TestHistory_AVersionWithoutItsValues(t *testing.T) {
	c := newVersionsCluster(t)
	c.remembers(web(1), web(2), web(3))
	c.withoutValues(2)

	for _, format := range []string{"table", "wide"} {
		t.Run(format, func(t *testing.T) {
			code, printed, said := c.history("-o", format)

			require.Equal(t, 0, code, said)
			assert.Regexp(t, `values.*not kept`, lineOf(t, printed, "2"))
			assert.NotContains(t, lineOf(t, printed, "1"), "not kept")
			assert.NotContains(t, lineOf(t, printed, "3"), "not kept")
		})
	}
	t.Run("json", func(t *testing.T) {
		code, printed, said := c.history("-o", "json")

		require.Equal(t, 0, code, said)
		var got struct{ Revisions []object }
		require.NoError(t, json.Unmarshal([]byte(printed), &got), printed)
		require.Len(t, got.Revisions, 3)
		assert.Equal(t, "TooLarge", got.Revisions[1]["restore"])
	})
	for _, format := range []string{"table", "yaml", "json"} {
		t.Run("--revision -o "+format, func(t *testing.T) {
			code, printed, said := c.history("--revision", "2", "-o", format)

			assert.Equal(t, opmexit.ExitValidationError, code, said)
			assert.Contains(t, said, "too large")
			assert.Empty(t, printed, "no values file")
		})
	}
}

// The version that runs now is without its values, and still runs now.
func TestHistory_ThatVersionRunsNow(t *testing.T) {
	c := newVersionsCluster(t)
	c.remembers(web(1), web(2))
	c.withoutValues(2)

	code, printed, said := c.history()

	require.Equal(t, 0, code, said)
	assert.Contains(t, lineOf(t, printed, "2"), "runs now")
	assert.NotRegexp(t, `(?m)^\s*3\b`, printed)
}

// The number is the one that the next apply gives it.
func TestHistory_AnEarlierReleaseAppliedLast(t *testing.T) {
	c := newVersionsCluster(t)
	c.remembers(object{"port": 80}, object{"port": 8080})
	c.earlierRelease(object{"port": 8081})
	before := c.snapshot()

	code, printed, said := c.history()

	require.Equal(t, 0, code, said)
	third := lineOf(t, printed, "3")
	for _, want := range []string{"v1.2.0", "2026-12-20", "port", "runs now"} {
		assert.Contains(t, third, want)
	}
	assert.NotContains(t, lineOf(t, printed, "2"), "runs now")

	code, printed, said = c.history("--revision", "3", "-o", "yaml")

	require.Equal(t, 0, code, said)
	assert.Contains(t, printed, "8081")
	c.assertUntouched(before)
}
