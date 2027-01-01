package cmd

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/k8s/revisions"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/version"
)

// rollback runs `opm instance rollback shop <args> -n shop`. Standard output
// stays empty.
func (c *versionsCluster) rollback(args ...string) (code int, said string) {
	c.t.Helper()
	return c.opm(append([]string{"instance", "rollback", "shop", "-n", "shop"}, args...)...)
}

func (c *versionsCluster) assertRestored(number, from int) {
	c.t.Helper()
	assert.EqualValues(c.t, from, c.entry(number)["restoredFrom"])
}

func TestRollback_Flags(t *testing.T) {
	flags := findCommand(t, "instance rollback").Flags()
	for name, value := range map[string]string{"dry-run": "false", "timeout": "5m0s", "platform": "", "skip-unprovided": "false",
		"namespace": "", "kubeconfig": "", "context": ""} {
		f := flags.Lookup(name)
		require.NotNil(t, f, "--%s", name)
		assert.Equal(t, value, f.DefValue, "--%s", name)
	}
}

func TestRollback_ToAnEarlierValue(t *testing.T) {
	c := newVersionsCluster(t)
	c.remembers(object{"port": 80}, object{"port": 8080})
	start := time.Now().Add(-time.Second)

	code, said := c.rollback("1")

	require.Equal(t, 0, code, said)
	c.assertRuns(object{"port": 80})
	assert.Equal(t, inventory.OwnerCLI, c.at("spec")["owner"])
	c.requireNumbers(1, 2, 3)
	c.assertRestored(3, 1)
	assert.Equal(t, object{"port": int64(80)}, c.entry(3)["values"])
	assert.Equal(t, object{"path": shopModule, "version": "v1.2.0"}, c.entry(3)["module"])
	assert.WithinRange(t, timeOf(t, c.entry(3), "appliedAt"), start, time.Now().Add(time.Second))
	assert.Contains(t, c.entry(3), "healthyAt")
	for _, want := range []string{
		"from revision 2 to 1", "v1.2.0", "applied 2026-12-01", "healthy",
		"The contents of disks do not go back",
		"1 object changed, none created, none deleted",
		"revision 3",
	} {
		assert.Contains(t, said, want)
	}
}

// The new version is built as the CLI builds it, with the flags of the command.
func TestRollback_WhatTheVersionIsBuiltWith(t *testing.T) {
	c := newVersionsCluster(t)
	c.remembers(object{"port": 80}, object{"port": 8080})
	pins := []any{object{"path": "opmodel.dev/catalogs/opm@v4", "version": "v4.11.0"}}
	c.entry(1)["catalogs"] = pins
	dir := t.TempDir()

	code, said := c.rollback("1", "--platform", dir, "--skip-unprovided")

	require.Equal(t, 0, code, said)
	require.Len(t, c.asked, 1)
	asked := c.asked[0]
	assert.Equal(t, []revisions.Catalog{{Path: "opmodel.dev/catalogs/opm@v4", Version: "v4.11.0"}}, asked.Catalogs)
	assert.Equal(t, dir, asked.PlatformFlag)
	assert.True(t, asked.SkipUnprovided)
	assert.Contains(t, []string{"", opmlabels.ManagedByCLI}, asked.RuntimeName)
	assert.Equal(t, "shop", asked.Record.Name)
	assert.Equal(t, "shop", asked.Record.Namespace)

	code, said = c.rollback("2")

	require.Equal(t, 0, code, said)
	require.Len(t, c.asked, 2)
	assert.NotNil(t, c.asked[1].ClusterPlatform, "without --platform the cluster is asked for its Platform")
}

func TestRollback_AnotherModule(t *testing.T) {
	c := newVersionsCluster(t)
	c.remembers(object{"port": 80}, object{"port": 80})
	c.entry(1)["module"] = object{"path": "opmodel.dev/modules/old_app@v1", "version": "v1.0.3"}
	c.entry(1)["renderDigest"] = c.version("opmodel.dev/modules/old_app@v1", "v1.0.3", object{"port": 80}).RenderDigest

	code, said := c.rollback("1")

	require.Equal(t, 0, code, said)
	require.Len(t, c.asked, 1)
	path, release, _ := askedVersion(c.asked[0])
	assert.Equal(t, "opmodel.dev/modules/old_app@v1", path)
	assert.Equal(t, "v1.0.3", release)
	assert.Equal(t, object{"path": path, "version": release}, c.at("spec")["module"])
	assert.Equal(t, c.at("spec")["module"], c.entry(3)["module"])
}

// Without this, the settings of today would run in the version of then.
func TestRollback_ARevisionWithoutValues(t *testing.T) {
	c := newVersionsCluster(t)
	c.remembers(object{}, object{"port": 8080})
	delete(c.entry(1), "values")

	code, said := c.rollback("1")

	require.Equal(t, 0, code, said)
	c.assertRuns(object{})
	c.requireNumbers(1, 2, 3)
}

func TestRollback_WhatTheNewerVersionAdded(t *testing.T) {
	c := newVersionsCluster(t)
	c.remembers(object{"port": 80}, object{"port": 80, "extras": true})

	code, said := c.rollback("1")

	require.Equal(t, 0, code, said)
	assert.Nil(t, c.objects[shopExtra])
	assert.NotNil(t, c.objects[shopClaim], "the data stays")
	assert.Contains(t, said, "shop-data")
	assert.Contains(t, said, "1 deleted")
	c.assertRuns(object{"port": 80})
}

func TestRollback_AndForwardAgain(t *testing.T) {
	c := newVersionsCluster(t)
	c.remembers(object{"port": 80}, object{"port": 8080})

	code, said := c.rollback("1")
	require.Equal(t, 0, code, said)
	code, said = c.rollback("2")
	require.Equal(t, 0, code, said)

	c.assertRuns(object{"port": 8080})
	c.requireNumbers(1, 2, 3, 4)
	c.assertRestored(3, 1)
	c.assertRestored(4, 2)
	assert.NotContains(t, c.entry(1), "restoredFrom")
	assert.NotContains(t, c.entry(2), "restoredFrom")
}

// Somebody can have changed the objects since, so they are applied all the same.
func TestRollback_ItRunsThatVersionAlready(t *testing.T) {
	for name, to := range map[string]string{"the newest": "3", "an equal one": "1"} {
		t.Run(name, func(t *testing.T) {
			c := newVersionsCluster(t)
			c.remembers(object{"port": 80}, object{"port": 8080}, object{"port": 80})
			delete(c.entry(3), "healthyAt")
			delete(c.objects, shopService)

			code, said := c.rollback(to)

			require.Equal(t, 0, code, said)
			c.assertRuns(object{"port": 80})
			c.requireNumbers(1, 2, 3)
			assert.NotContains(t, c.entry(3), "restoredFrom")
			assert.Contains(t, c.entry(3), "healthyAt")
		})
	}
}

func TestRollback_NotHealthyInTime(t *testing.T) {
	c := newVersionsCluster(t)
	c.remembers(object{"port": 80, "image": object{"tag": "1"}}, object{"port": 8080})
	c.down[shopDeployment] = true

	code, said := c.rollback("1", "--timeout", "1s")

	assert.Equal(t, opmexit.ExitGeneralError, code, said)
	assert.Contains(t, said, "Deployment")
	assert.Contains(t, said, "not healthy")
	c.assertRuns(object{"port": 80, "image": object{"tag": "1"}})
	c.requireNumbers(1, 2, 3)
	c.assertRestored(3, 1)
	assert.NotContains(t, c.entry(3), "healthyAt")
}

func TestRollback_ToAVersionThatWasNeverSeenHealthy(t *testing.T) {
	c := newVersionsCluster(t)
	c.remembers(object{"port": 80}, object{"port": 8080})
	delete(c.entry(1), "healthyAt")

	code, said := c.rollback("1")

	assert.Equal(t, 0, code, said)
	assert.Contains(t, said, "never seen healthy")
	c.assertRuns(object{"port": 80})
}

// The files of the instance hold the other version, so an apply of them would
// not finish the way back.
func TestRollback_StoppedInTheMiddle(t *testing.T) {
	for name, status := range map[string]int{
		"refused": http.StatusUnprocessableEntity, "denied": http.StatusForbidden, "no connection": cutOff,
	} {
		t.Run(name, func(t *testing.T) {
			c := newVersionsCluster(t)
			c.remembers(object{"port": 80, "image": object{"tag": "1"}}, object{"port": 8080, "image": object{"tag": "2"}})
			c.before = func(w change) int {
				if w.path == shopDeployment {
					return status
				}
				return 0
			}

			code, said := c.rollback("1")

			assert.Equal(t, opmexit.ExitGeneralError, code, said)
			c.assertFinishedByTheSameCommand(said)
		})
	}
}

// assertFinishedByTheSameCommand asserts that a way back to revision 1 of two
// that ended with the output said can be finished, as it says.
func (c *versionsCluster) assertFinishedByTheSameCommand(said string) {
	c.t.Helper()
	assert.Contains(c.t, said, "opm instance rollback shop 1 -n shop")
	assert.NotContains(c.t, said, "run apply again")
	assert.NotContains(c.t, said, "opm instance apply")
	assert.NotContains(c.t, said, "context canceled")
	c.requireNumbers(1, 2, 3)
	c.assertRestored(3, 1)
	assert.NotContains(c.t, c.entry(3), "healthyAt")

	c.before = nil
	code, said := c.rollback("1")
	assert.Equal(c.t, 0, code, said)
	c.assertRuns(object{"port": 80, "image": object{"tag": "1"}})
	c.requireNumbers(1, 2, 3)
	assert.Contains(c.t, c.entry(3), "healthyAt")
}

// The trial run of every apply comes before the first write here too.
func TestRollback_TheTrialRunIsRefused(t *testing.T) {
	c := newVersionsCluster(t)
	c.remembers(object{"port": 80}, object{"port": 8080})
	c.app.refuses = map[string]string{shopService: "spec.ports: Invalid value"}
	before := c.snapshot()

	code, said := c.rollback("1")

	assert.Equal(t, opmexit.ExitGeneralError, code, said)
	assert.Contains(t, said, "shop-front")
	c.assertUntouched(before)
}

func TestRollback_RefusedBeforeAnyChange(t *testing.T) {
	for name, tc := range map[string]struct {
		prepare func(t *testing.T, c *versionsCluster)
		code    int
		says    []string
	}{
		"no such revision": {func(_ *testing.T, c *versionsCluster) {
			list, _ := c.at("status")["revisions"].([]any)
			c.at("status")["revisions"] = list[1:]
		}, opmexit.ExitNotFound, []string{"revision 1", "2", "3"}},
		"nothing is remembered": {func(_ *testing.T, c *versionsCluster) { delete(c.at("status"), "revisions") },
			opmexit.ExitNotFound, []string{"remembered"}},
		"no such instance": {func(_ *testing.T, c *versionsCluster) { delete(c.objects, shopPath) },
			opmexit.ExitNotFound, []string{"not found"}},
		"the controller has it": {func(_ *testing.T, c *versionsCluster) { c.at("spec")["owner"] = inventory.OwnerController },
			opmexit.ExitValidationError, []string{"controller"}},
		"it names no owner": {func(_ *testing.T, c *versionsCluster) { delete(c.at("spec"), "owner") },
			opmexit.ExitValidationError, []string{"controller"}},
		"the definition has no list": {func(_ *testing.T, c *versionsCluster) {
			c.knowsRevisions(false)
			delete(c.at("status"), "revisions")
		}, opmexit.ExitValidationError, []string{"opm controller install --crds-only"}},
		"an older CLI": {func(t *testing.T, _ *versionsCluster) {
			released := version.Version
			version.Version = "v1.5.3"
			t.Cleanup(func() { version.Version = released })
		}, opmexit.ExitValidationError, []string{"older than the cluster controller"}},
	} {
		t.Run(name, func(t *testing.T) {
			c := newVersionsCluster(t)
			c.remembers(object{"port": 80}, object{"port": 8080}, object{"port": 8081})
			tc.prepare(t, c)
			before := c.snapshot()

			code, said := c.rollback("1")

			assert.Equal(t, tc.code, code, said)
			for _, want := range tc.says {
				assert.Contains(t, said, want)
			}
			c.assertUntouched(before)
		})
	}
}

func TestRollback_NotANumberReadsNothing(t *testing.T) {
	for _, number := range []string{"two", "0", "-1", "1.5", ""} {
		t.Run(number, func(t *testing.T) {
			c := newVersionsCluster(t)

			code, said := c.opm("instance", "rollback", "-n", "shop", "--", "shop", number)

			assert.Equal(t, opmexit.ExitGeneralError, code, said)
			assert.Contains(t, said, "revision")
			assert.Zero(t, c.requests, "requests to the cluster")
		})
	}
}

// The build takes seconds, and somebody else can apply in them.
func TestRollback_TheRecordChangesDuringTheBuild(t *testing.T) {
	t.Run("another version", func(t *testing.T) {
		c := newVersionsCluster(t)
		c.remembers(object{"port": 80}, object{"port": 8080})
		before := ""
		c.building = func() {
			list, _ := c.at("status")["revisions"].([]any)
			c.somebody("spec", object{"values": object{"port": int64(9999)}})
			c.somebody("status", object{"revisions": append(list, object{
				"revision": int64(3), "module": object{"path": shopModule, "version": "v1.2.0"}, "values": object{"port": int64(9999)},
				"appliedAt": "2026-12-14T16:40:02Z", "renderDigest": "sha256:theirs"})})
			before = c.snapshot()
		}

		code, said := c.rollback("1")

		assert.Equal(t, opmexit.ExitGeneralError, code, said)
		assert.Contains(t, said, "revision 3")
		require.NotEmpty(t, before, "the version was built")
		c.assertUntouched(before)
	})
	t.Run("only a condition", func(t *testing.T) {
		c := newVersionsCluster(t)
		c.remembers(object{"port": 80}, object{"port": 8080})
		c.building = func() {
			c.somebody("status", object{"conditions": []any{object{"type": "Ready", "status": "Unknown"}}})
		}

		code, said := c.rollback("1")

		assert.Equal(t, 0, code, said)
		c.requireNumbers(1, 2, 3)
	})
}

func TestRollback_TheControllerTakesItDuringTheBuild(t *testing.T) {
	for _, dryRun := range []bool{false, true} {
		c := newVersionsCluster(t)
		c.remembers(object{"port": 80}, object{"port": 8080})
		before := ""
		c.building = func() {
			c.somebody("spec", object{"owner": inventory.OwnerController})
			before = c.snapshot()
		}
		args := []string{"1"}
		if dryRun {
			args = append(args, "--dry-run")
		}

		code, said := c.rollback(args...)

		assert.Equal(t, opmexit.ExitValidationError, code, said)
		assert.Contains(t, said, "controller")
		require.NotEmpty(t, before, "the version was built")
		c.assertUntouched(before)
	}
}

// The app runs, so the command says so and does not name a revision that there
// is not.
func TestRollback_TheListCannotBeWritten(t *testing.T) {
	c := newVersionsCluster(t)
	c.remembers(object{"port": 80}, object{"port": 8080})
	c.before = func(w change) int {
		if w.isList() {
			return http.StatusForbidden
		}
		return 0
	}

	code, said := c.rollback("1")

	assert.Equal(t, 0, code, said)
	c.assertRuns(object{"port": 80})
	c.requireNumbers(1, 2)
	assert.Contains(t, said, "not remembered")
	assert.NotContains(t, said, "revision 3")
}

func TestRollback_DryRun(t *testing.T) {
	c := newVersionsCluster(t)
	c.remembers(object{"port": 80}, object{"port": 8080, "extras": true})
	before := c.snapshot()
	c.app.dryRuns = nil

	code, said := c.rollback("1", "--dry-run")

	assert.Equal(t, 0, code, said)
	assert.Contains(t, said, "from revision 2 to 1")
	assert.Contains(t, said, "shop-extra", "what would be deleted")
	assert.ElementsMatch(t, []string{shopDeployment, shopService}, c.app.dryRuns)
	c.assertUntouched(before)

	t.Run("that the cluster refuses", func(t *testing.T) {
		c.app.refuses = map[string]string{shopService: "spec.ports: Invalid value"}

		code, said := c.rollback("1", "--dry-run")

		assert.Equal(t, opmexit.ExitGeneralError, code, said)
		c.assertUntouched(before)
	})
}

func TestRollback_ShowsNoValue(t *testing.T) {
	first, second := object{"password": "hunter2", "port": 80}, object{"password": "hunter3", "port": 8080}
	for name, args := range map[string][]string{"for real": {"1"}, "a dry run": {"1", "--dry-run"}, "without a number": {}, "no such revision": {"9"}} {
		t.Run(name, func(t *testing.T) {
			c := newVersionsCluster(t)
			c.remembers(first, second)

			code, said := c.rollback(args...)

			if name != "no such revision" {
				assert.Equal(t, 0, code, said)
				assert.Contains(t, said, "from revision 2 to 1")
			} else {
				assert.Equal(t, opmexit.ExitNotFound, code, said)
			}
			assert.NotContains(t, said, "hunter")
		})
	}
}
