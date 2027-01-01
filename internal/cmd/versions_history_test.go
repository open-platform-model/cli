package cmd

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/yaml"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
)

func (c *versionsCluster) history(args ...string) (code int, printed, said string) {
	c.t.Helper()
	return c.run(append([]string{"instance", "history", "shop", "-n", "shop"}, args...)...)
}

// lineOf is the line of a table that begins with the number.
func lineOf(t *testing.T, table, number string) string {
	t.Helper()
	for line := range strings.Lines(table) {
		if fields := strings.Fields(line); len(fields) > 0 && fields[0] == number {
			return strings.TrimSpace(line)
		}
	}
	require.Failf(t, "no such line", "%s in:\n%s", number, table)
	return ""
}

func TestHistory_Table(t *testing.T) {
	for _, format := range []string{"", "table", "wide"} {
		t.Run("-o "+format, func(t *testing.T) {
			c := newVersionsCluster(t)
			c.remembers(object{"image": object{"tag": "1.1"}}, object{"image": object{"tag": "1.1"}}, object{"image": object{"tag": "1.2"}})
			c.entry(1)["module"] = object{"path": shopModule, "version": "v1.1.0"}
			delete(c.entry(3), "healthyAt")
			args := []string{}
			if format != "" {
				args = append(args, "-o", format)
			}

			code, printed, said := c.history(args...)

			require.Equal(t, 0, code, said)
			first, second, third := lineOf(t, printed, "1"), lineOf(t, printed, "2"), lineOf(t, printed, "3")
			assert.Less(t, strings.Index(printed, first), strings.Index(printed, second), "oldest first")
			assert.Less(t, strings.Index(printed, second), strings.Index(printed, third), "oldest first")
			for line, holds := range map[string][]string{
				first:  {"v1.1.0", "2026-12-01", "yes"},
				second: {"v1.2.0", "2026-12-02", "yes", "version"},
				third:  {"v1.2.0", "2026-12-03", "no", "image.tag", "runs now"},
			} {
				for _, want := range holds {
					assert.Contains(t, line, want)
				}
			}
			assert.NotContains(t, first+second, "runs now")
			assert.NotContains(t, first+second, "image.tag")
			assert.NotContains(t, third, "version")
			assert.Empty(t, c.changes)
		})
	}
}

func TestHistory_WhatChanged(t *testing.T) {
	c := newVersionsCluster(t)
	c.remembers(
		object{"port": 80, "image": object{"tag": "1", "pull": "Always"}},
		object{"port": 80, "image": object{"tag": "1", "pull": "Always"}},
		object{"image": object{"tag": "2", "pull": "Always"}, "replicas": 3},
		object{"image": object{"tag": "2", "pull": "Always"}, "replicas": 3, "hosts": []any{"a"}},
		object{"image": object{"tag": "2", "pull": "Always"}, "replicas": 3, "hosts": []any{"b"}},
	)
	c.entry(1)["module"] = object{"path": "opmodel.dev/modules/old_app@v1", "version": "v1.2.0"}

	code, printed, said := c.history("-o", "json")

	require.Equal(t, 0, code, said)
	var got struct {
		Revisions []struct{ Changed []string }
	}
	require.NoError(t, json.Unmarshal([]byte(printed), &got), printed)
	require.Len(t, got.Revisions, 5)
	assert.Empty(t, got.Revisions[0].Changed)
	assert.Equal(t, []string{"module"}, got.Revisions[1].Changed)
	assert.ElementsMatch(t, []string{"port", "image.tag", "replicas"}, got.Revisions[2].Changed)
	assert.Equal(t, []string{"hosts"}, got.Revisions[3].Changed)
	assert.Equal(t, []string{"hosts"}, got.Revisions[4].Changed)
}

func TestHistory_ShowsNoValue(t *testing.T) {
	for _, format := range []string{"table", "wide", "yaml", "json"} {
		t.Run(format, func(t *testing.T) {
			c := newVersionsCluster(t)
			c.remembers(
				object{"password": "hunter2", "db": object{"token": "s3cret"}, "keys": []any{"first-key"}},
				object{"password": "hunter3", "db": object{"token": "s4cret"}, "keys": []any{"second-key"}})

			code, printed, said := c.history("-o", format)

			require.Equal(t, 0, code, said)
			for _, name := range []string{"password", "db.token", "keys"} {
				assert.Contains(t, printed, name)
			}
			for _, value := range []string{"hunter2", "hunter3", "s3cret", "s4cret", "first-key", "second-key"} {
				assert.NotContains(t, printed+said, value)
			}
		})
	}
}

func TestHistory_Structured(t *testing.T) {
	for format, parse := range map[string]func([]byte, *object) error{
		"json": func(data []byte, into *object) error { return json.Unmarshal(data, into) },
		"yaml": func(data []byte, into *object) error { return yaml.Unmarshal(data, into) },
	} {
		for _, owner := range []string{inventory.OwnerCLI, inventory.OwnerController} {
			t.Run(format+" "+owner, func(t *testing.T) {
				c := newVersionsCluster(t)
				c.remembers(object{"port": 80}, object{"port": 8080})
				delete(c.entry(2), "healthyAt")
				c.at("spec")["owner"] = owner

				code, printed, said := c.history("-o", format)

				require.Equal(t, 0, code, said)
				var got object
				require.NoError(t, parse([]byte(printed), &got), printed)
				assert.Equal(t, "shop", got["name"])
				assert.Equal(t, "shop", got["namespace"])
				assert.Equal(t, owner, got["owner"])
				list, _ := got["revisions"].([]any)
				require.Len(t, list, 2)
				first, second := list[0].(object), list[1].(object)
				assert.EqualValues(t, 1, first["revision"])
				assert.EqualValues(t, 2, second["revision"])
				assert.Equal(t, object{"path": shopModule, "version": "v1.2.0"}, first["module"])
				assert.Equal(t, "2026-12-01T16:40:02Z", first["appliedAt"])
				assert.Equal(t, "2026-12-01T16:41:31Z", first["healthyAt"])
				assert.NotContains(t, second, "healthyAt")
				assert.Equal(t, []any{"port"}, second["changed"])
				assert.Equal(t, false, first["current"])
				assert.Equal(t, true, second["current"])
			})
		}
	}
}

// Nobody can tell then what runs: the objects can be of both versions.
func TestHistory_NoneRunsWhenTheRecordHoldsAnotherVersion(t *testing.T) {
	for name, prepare := range map[string]func(c *versionsCluster){
		"an apply that did not finish": func(c *versionsCluster) { c.earlierReleaseRefused(object{"port": 9999}) },
		"the controller has not applied it yet": func(c *versionsCluster) {
			c.somebody("spec", object{"owner": inventory.OwnerController, "values": object{"port": int64(9999)}})
		},
	} {
		t.Run(name, func(t *testing.T) {
			c := newVersionsCluster(t)
			c.remembers(object{"port": 80}, object{"port": 8080})
			prepare(c)

			code, printed, said := c.history()

			require.Equal(t, 0, code, said)
			assert.Contains(t, lineOf(t, printed, "2"), "port")
			assert.NotContains(t, printed, "runs now")
		})
	}
}

func TestHistory_NothingRememberedYet(t *testing.T) {
	c := newVersionsCluster(t)
	c.applied(false, object{"port": 80})
	delete(c.at("status"), "revisions")

	code, printed, said := c.history()
	assert.Equal(t, 0, code, said)
	assert.Contains(t, printed+said, "remembered")

	code, printed, said = c.history("-o", "json")
	assert.Equal(t, 0, code, said)
	var got object
	require.NoError(t, json.Unmarshal([]byte(printed), &got), printed)
	assert.Equal(t, []any{}, got["revisions"])
}

func TestHistory_ADefinitionWithoutTheList(t *testing.T) {
	c := newVersionsCluster(t)
	c.knowsRevisions(false)
	c.applied(false, object{"port": 80})

	code, printed, said := c.history()

	assert.Equal(t, opmexit.ExitValidationError, code, said)
	assert.Contains(t, said, "opm controller install --crds-only")
	assert.Empty(t, printed)
}

func TestHistory_NoSuchInstance(t *testing.T) {
	c := newVersionsCluster(t)

	code, _, said := c.history()

	assert.Equal(t, opmexit.ExitNotFound, code, said)
	assert.Contains(t, said, "not found")
}

func TestHistory_TheRecordCannotBeRead(t *testing.T) {
	c := newVersionsCluster(t)
	c.remembers(object{"port": 80})
	c.answer = func(_, path string) int {
		if path == shopPath {
			return http.StatusForbidden
		}
		return 0
	}

	code, printed, said := c.history()

	assert.Equal(t, opmexit.ExitPermissionDenied, code, said)
	assert.Empty(t, printed)
}

func TestHistory_OneRevision(t *testing.T) {
	values := object{"port": 80, "image": object{"tag": "1.30"}, "large": int64(9007199254740993), "nothing": nil}
	c := newVersionsCluster(t)
	c.remembers(object{"port": 79}, values, object{"port": 8080})

	t.Run("as a values file", func(t *testing.T) {
		code, printed, said := c.history("--revision", "2", "-o", "yaml")

		require.Equal(t, 0, code, said)
		data, err := yaml.YAMLToJSON([]byte(printed))
		require.NoError(t, err, printed)
		want, err := json.Marshal(object{"values": values})
		require.NoError(t, err)
		assert.Equal(t, string(want), string(data), "exactly, with nothing beside the values")
	})
	t.Run("as JSON", func(t *testing.T) {
		code, printed, said := c.history("--revision", "2", "-o", "json")

		require.Equal(t, 0, code, said)
		var got object
		require.NoError(t, json.Unmarshal([]byte(printed), &got), printed)
		assert.EqualValues(t, 2, got["revision"])
		assert.Equal(t, object{"path": shopModule, "version": "v1.2.0"}, got["module"])
		assert.Contains(t, printed, "9007199254740993")
		shown, _ := got["values"].(object)
		assert.Equal(t, object{"tag": "1.30"}, shown["image"])
		assert.Contains(t, shown, "nothing")
	})
	t.Run("for a reader", func(t *testing.T) {
		code, printed, said := c.history("--revision", "2")

		require.Equal(t, 0, code, said)
		assert.Contains(t, printed, "v1.2.0")
		assert.Contains(t, printed, "1.30")
		assert.NotContains(t, printed, "8080", "another revision")
	})
	t.Run("one that is not there", func(t *testing.T) {
		code, printed, said := c.history("--revision", "9", "-o", "yaml")

		assert.Equal(t, opmexit.ExitNotFound, code, said)
		for _, number := range []string{"9", "1", "2", "3"} {
			assert.Contains(t, said, number)
		}
		assert.Empty(t, printed)
	})
}

func TestHistory_AnotherFormatReadsNothing(t *testing.T) {
	c := newVersionsCluster(t)

	code, _, said := c.history("-o", "csv")

	assert.Equal(t, opmexit.ExitGeneralError, code, said)
	assert.Contains(t, said, "csv")
	assert.Zero(t, c.requests)
}
