package cmd

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/open-platform-model/library/opm/k8s/revisions"

	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/platform"
	"github.com/open-platform-model/cli/internal/workflow/apply"
)

func TestApply_RemembersTheFirstVersion(t *testing.T) {
	c := newVersionsCluster(t)
	values := object{"port": 80, "image": object{"tag": "1.30.5"}}
	start := time.Now().Add(-time.Second)

	c.applied(false, values)

	c.requireNumbers(1)
	entry := c.entry(1)
	assert.Equal(t, object{"path": shopModule, "version": "v1.2.0"}, entry["module"])
	assert.Equal(t, exact(t, values), entry["values"])
	assert.Equal(t, c.files(values).RenderDigest, entry["renderDigest"])
	assert.WithinRange(t, timeOf(t, entry, "appliedAt"), start, time.Now().Add(time.Second))
	for _, field := range []string{"healthyAt", "restoredFrom", "catalogs", "restore", "packageFields"} {
		assert.NotContains(t, entry, field)
	}
}

func timeOf(t *testing.T, entry object, field string) time.Time {
	t.Helper()
	text, _ := entry[field].(string)
	at, err := time.Parse(time.RFC3339, text)
	require.NoError(t, err, "%s: %v", field, entry)
	return at
}

func TestApply_RemembersAChange(t *testing.T) {
	c := newVersionsCluster(t)
	c.applied(false, object{"port": 80}, object{"port": 8080})
	c.requireNumbers(1, 2)
	assert.Equal(t, object{"port": int64(80)}, c.entry(1)["values"])
	assert.Equal(t, object{"port": int64(8080)}, c.entry(2)["values"])

	code, said := c.apply(c.version(shopModule, "v1.3.0", object{"port": 8080}), apply.Options{})

	require.Equal(t, 0, code, said)
	c.requireNumbers(1, 2, 3)
	assert.Equal(t, object{"path": shopModule, "version": "v1.3.0"}, c.entry(3)["module"])
}

func TestApply_TheSameVersionAddsNone(t *testing.T) {
	c := newVersionsCluster(t)
	c.remembers(object{"port": 80}, object{"port": 8080})
	was := exact(t, c.at("status")["revisions"])

	c.applied(false, object{"port": 8080})

	assert.Equal(t, was, exact(t, c.at("status")["revisions"]))
}

// An instance from before the list gets its entry from any apply, and the next
// one that changes nothing adds none.
func TestApply_AnInstanceWithoutAListGetsItsEntry(t *testing.T) {
	c := newVersionsCluster(t)
	c.applied(false, object{"port": 80})
	delete(c.at("status"), "revisions")

	c.applied(false, object{"port": 80})
	c.requireNumbers(1)

	c.applied(false, object{"port": 80})
	c.requireNumbers(1)
}

func TestApply_RemembersTen(t *testing.T) {
	c := newVersionsCluster(t)
	for port := 8001; port <= 8012; port++ {
		c.applied(false, object{"port": port})
	}
	c.requireNumbers(3, 4, 5, 6, 7, 8, 9, 10, 11, 12)
}

// The record holds the new version then, so that is what runs, and a way back
// starts from it.
func TestApply_RemembersAVersionThatTheClusterRefusedMidway(t *testing.T) {
	c := newVersionsCluster(t)
	c.applied(false, object{"port": 80})
	c.before = func(w change) int {
		if w.path == shopDeployment {
			return http.StatusUnprocessableEntity
		}
		return 0
	}

	code, said := c.apply(c.files(object{"port": 8080}), apply.Options{})

	assert.Equal(t, 1, code, said)
	c.requireNumbers(1, 2)
	assert.Equal(t, object{"port": int64(8080)}, c.entry(2)["values"])
	assert.NotContains(t, c.entry(2), "healthyAt")

	c.before = nil
	c.applied(false, object{"port": 8080})
	c.requireNumbers(1, 2)
}

func TestApply_ThatChangesNothingRemembersNothing(t *testing.T) {
	t.Run("a dry run", func(t *testing.T) {
		c := newVersionsCluster(t)
		c.remembers(object{"port": 80})
		before := c.snapshot()

		code, said := c.apply(c.files(object{"port": 8080}), apply.Options{DryRun: true})

		assert.Equal(t, 0, code, said)
		c.assertUntouched(before)
	})
	t.Run("refused before the first write", func(t *testing.T) {
		c := newVersionsCluster(t)
		c.remembers(object{"port": 80})
		before := c.snapshot()
		c.app.refuses = map[string]string{shopService: "spec.ports: Invalid value"}

		code, said := c.apply(c.files(object{"port": 8080}), apply.Options{})

		assert.Equal(t, 1, code, said)
		c.assertUntouched(before)
	})
}

// An earlier CLI sends its status document without the list. When the list is
// not in that document, that apply leaves it alone.
func TestApply_TheListIsARequestOfItsOwn(t *testing.T) {
	c := newVersionsCluster(t)

	c.applied(true, object{"port": 80}, object{"port": 8080})

	assert.NotEmpty(t, c.listWrites())
	for _, w := range c.listWrites() {
		assert.Equal(t, shopPath+"/status", w.path)
		assert.NotEqual(t, applyPatch, w.contentType)
		assert.NotContains(t, w.body, "inventory")
	}
}

// Who was faster wrote a condition, or the whole instance.
func TestApply_SomebodyWritesTheRecordBeforeTheList(t *testing.T) {
	once := func(c *versionsCluster, do func()) {
		c.before = func(w change) int {
			if w.isList() && do != nil {
				do()
				do = nil
			}
			return 0
		}
	}
	t.Run("a condition", func(t *testing.T) {
		c := newVersionsCluster(t)
		c.applied(false, object{"port": 80})
		conditions := []any{object{"type": "Ready", "status": "Unknown", "reason": "ManagedExternally"}}
		once(c, func() { c.somebody("status", object{"conditions": conditions}) })

		c.applied(false, object{"port": 8080})

		c.requireNumbers(1, 2)
		assert.Equal(t, conditions, c.at("status")["conditions"])
	})
	t.Run("another revision of this version", func(t *testing.T) {
		c := newVersionsCluster(t)
		c.applied(false, object{"port": 80})
		theirs := object{"revision": int64(2), "module": object{"path": shopModule, "version": "v1.2.0"}, "values": object{"port": int64(8080)},
			"appliedAt": "2026-12-14T16:40:02Z", "renderDigest": c.files(object{"port": 8080}).RenderDigest}
		once(c, func() {
			list, _ := c.at("status")["revisions"].([]any)
			c.somebody("status", object{"revisions": append(list, theirs)})
		})

		c.applied(false, object{"port": 8080})

		c.requireNumbers(1, 2)
		assert.Equal(t, theirs["appliedAt"], c.entry(2)["appliedAt"])
	})
	for name, theirs := range map[string]object{
		"other values":  {"values": object{"port": int64(9999)}},
		"no values":     {"values": nil},
		"another owner": {"owner": inventory.OwnerController},
		"another module": {
			"module": object{"path": shopModule, "version": "v1.9.0"}},
	} {
		t.Run(name, func(t *testing.T) {
			c := newVersionsCluster(t)
			c.remembers(object{"port": 80})
			was := exact(t, c.at("status")["revisions"])
			once(c, func() { c.somebody("spec", theirs) })

			_, said := c.apply(c.files(object{"port": 8080}), apply.Options{})

			require.NotEmpty(t, c.listWrites(), "the list was tried: %s", said)
			assert.Equal(t, was, exact(t, c.at("status")["revisions"]))
		})
	}
}

func TestApply_TheAnswerToTheListIsLost(t *testing.T) {
	c := newVersionsCluster(t)
	c.applied(false, object{"port": 80})
	lost := false
	c.before = func(w change) int {
		if w.isList() && !lost {
			lost = true
			return answerLost
		}
		return 0
	}

	c.applied(false, object{"port": 8080})

	assert.True(t, lost)
	c.requireNumbers(1, 2)
}

func TestApply_ValuesAreKeptExactly(t *testing.T) {
	c := newVersionsCluster(t)
	values := object{"nothing": nil, "block": object{"nothing": nil, "empty": object{}}, "list": []any{nil, object{"a": nil}},
		"none": []any{}, "large": int64(9007199254740993), "off": false, "text": ""}

	c.applied(false, values)

	c.requireNumbers(1)
	assert.Equal(t, exact(t, values), c.entry(1)["values"])
}

// The app runs and its inventory is recorded, so the command does not fail.
func TestApply_TheListCannotBeWritten(t *testing.T) {
	for name, status := range map[string]int{"denied": http.StatusForbidden, "broken": http.StatusInternalServerError, "no answer": cutOff} {
		t.Run(name, func(t *testing.T) {
			c := newVersionsCluster(t)
			c.applied(false, object{"port": 80})
			c.before = func(w change) int {
				if w.isList() {
					return status
				}
				return 0
			}

			code, said := c.apply(c.files(object{"port": 8080, "password": "hunter2"}), apply.Options{Wait: true})

			assert.Equal(t, 0, code, said)
			assert.Contains(t, said, "not remembered")
			assert.NotContains(t, said, "hunter2")
			c.requireNumbers(1)
			assert.Equal(t, object{"port": int64(8080), "password": "hunter2"}, c.at("spec")["values"])
		})
	}
}

func TestApply_ADefinitionWithoutTheList(t *testing.T) {
	c := newVersionsCluster(t)
	c.knowsRevisions(false)

	code, said := c.apply(c.files(object{"port": 80}), apply.Options{Wait: true})

	assert.Equal(t, 0, code, said)
	assert.Equal(t, 1, strings.Count(said, "opm controller install --crds-only"), said)
	assert.Contains(t, said, "remembered")
	assert.Empty(t, c.listWrites())
}

// An earlier controller comes back with `opm controller install --version`.
// These are the options of that command.
func TestApply_TheControllerItselfIsNotRemembered(t *testing.T) {
	c := newVersionsCluster(t)

	code, said := c.apply(c.files(object{"port": 80}), apply.Options{SkipControllerCeiling: true, AfterCallerWrites: true, RefuseLetGo: true})

	assert.Equal(t, 0, code, said)
	assert.NotEmpty(t, c.changes)
	assert.Empty(t, c.listWrites())
	assert.NotContains(t, c.at("status"), "revisions")
}

// The list of an instance of the controller is the controller's.
func TestApply_AnInstanceOfTheControllerIsLeftToIt(t *testing.T) {
	c := newVersionsCluster(t)
	c.applied(false, object{"port": 80})
	delete(c.at("status"), "revisions")
	c.somebody("spec", object{"owner": inventory.OwnerController})
	c.changes = nil

	_, said := c.apply(c.files(object{"port": 8080}), apply.Options{Timeout: time.Second})

	assert.Equal(t, object{"port": int64(8080)}, c.at("spec")["values"], said)
	assert.Empty(t, c.listWrites())
}

func TestApply_SeenHealthyAfterTheWait(t *testing.T) {
	c := newVersionsCluster(t)
	start := time.Now().Add(-time.Second)

	c.applied(true, object{"port": 80})

	c.requireNumbers(1)
	assert.WithinRange(t, timeOf(t, c.entry(1), "healthyAt"), start, time.Now().Add(time.Second))

	t.Run("not when the wait failed", func(t *testing.T) {
		c.down[shopDeployment] = true

		code, said := c.apply(c.files(object{"port": 8080}), apply.Options{Wait: true, Timeout: time.Second})

		assert.Equal(t, 1, code, said)
		c.requireNumbers(1, 2)
		assert.NotContains(t, c.entry(2), "healthyAt")
	})
}

// Most people apply without --wait. The moment before the next version is the
// last one at which anybody can tell.
func TestApply_SeenHealthyBeforeTheNextVersion(t *testing.T) {
	for name, tc := range map[string]struct {
		prepare func(c *versionsCluster)
		healthy bool
	}{
		"healthy": {func(*versionsCluster) {}, true},
		"not ready": {func(c *versionsCluster) {
			nested(c.objects[shopDeployment], "status")["readyReplicas"] = 0
			nested(c.objects[shopDeployment], "status")["availableReplicas"] = 0
		}, false},
		"deleted by hand": {func(c *versionsCluster) { delete(c.objects, shopService) }, false},
	} {
		t.Run(name, func(t *testing.T) {
			c := newVersionsCluster(t)
			c.applied(false, object{"port": 80})
			c.requireNumbers(1)
			assert.NotContains(t, c.entry(1), "healthyAt")
			tc.prepare(c)

			c.applied(false, object{"port": 8080})

			c.requireNumbers(1, 2)
			assert.NotContains(t, c.entry(2), "healthyAt")
			if tc.healthy {
				assert.Contains(t, c.entry(1), "healthyAt")
				return
			}
			assert.NotContains(t, c.entry(1), "healthyAt")
		})
	}
}

// The time says when a version was first seen healthy.
func TestApply_SeenHealthyAgainKeepsTheTime(t *testing.T) {
	c := newVersionsCluster(t)
	c.remembers(object{"port": 80})

	c.applied(true, object{"port": 80}, object{"port": 8080})

	c.requireNumbers(1, 2)
	assert.Equal(t, "2026-12-01T16:41:31Z", c.entry(1)["healthyAt"])
}

// An apply reads each object several times. Some of those reads may fail
// without an end to the apply, and the look at the health is one of them.
func TestApply_AnObjectThatCannotBeReadIsNotSeenHealthy(t *testing.T) {
	unmarked := 0
	for failing := 1; ; failing++ {
		c := newVersionsCluster(t)
		c.applied(false, object{"port": 80})
		reads := 0
		c.answer = func(method, path string) int {
			if method != http.MethodGet || path != shopDeployment {
				return 0
			}
			reads++
			if reads == failing {
				return http.StatusForbidden
			}
			return 0
		}

		code, _ := c.apply(c.files(object{"port": 8080}), apply.Options{})

		if reads < failing {
			break
		}
		if code == 0 {
			c.requireNumbers(1, 2)
			if _, marked := c.entry(1)["healthyAt"]; !marked {
				unmarked++
			}
		}
	}
	assert.Positive(t, unmarked, "no failed read left the version unmarked")
}

// Without a Platform the catalogs come from the files of the instance, and
// those can be gone when somebody goes back.
func TestApply_NotesTheCatalogs(t *testing.T) {
	for name, tc := range map[string]struct {
		platform platform.Resolution
		want     any
	}{
		"no Platform in the cluster": {platform.Resolution{
			Source: platform.SourceModuleDeps, DepsKind: platform.DepsInstance, Catalogs: []string{"opmodel.dev/catalogs/opm@v4 v4.11.0"},
			Pins: []revisions.Catalog{{Path: "opmodel.dev/catalogs/opm@v4", Version: "v4.11.0"}},
		}, []any{object{"path": "opmodel.dev/catalogs/opm@v4", "version": "v4.11.0"}}},
		"the Platform of the cluster": {platform.Resolution{Source: platform.SourceClusterCR, Location: "cluster"}, nil},
		"--platform":                  {platform.Resolution{Source: platform.SourceFlagDir, Location: "./p"}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			c := newVersionsCluster(t)
			result := c.files(object{"port": 80})
			result.Platform = tc.platform

			code, said := c.apply(result, apply.Options{})

			require.Equal(t, 0, code, said)
			c.requireNumbers(1)
			assert.Equal(t, tc.want, c.entry(1)["catalogs"])
		})
	}
}
