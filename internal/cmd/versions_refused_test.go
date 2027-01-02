package cmd

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/k8s/revisions"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/workflow/render"
)

const shopClaimName = "PersistentVolumeClaim/shop-data"

// waysBack are the ways to ask for revision 1 when it is the last healthy one.
var waysBack = map[string][]string{"with a number": {"1"}, "without a number": {}, "a dry run": {"1", "--dry-run"}, "a dry run without a number": {"--dry-run"}}

// assertRefused asserts that each way to revision 1 ends with a code, says all
// of says and changes nothing.
func (c *versionsCluster) assertRefused(want int, says ...string) {
	c.t.Helper()
	before := c.snapshot()
	for name, args := range waysBack {
		code, said := c.rollback(args...)

		assert.Equal(c.t, want, code, "%s: %s", name, said)
		for _, text := range says {
			assert.Contains(c.t, said, text, name)
		}
		c.assertUntouched(before)
	}
}

func TestRollback_AVersionWithAMemoryLimitInItsFiles(t *testing.T) {
	c := newVersionsCluster(t)
	c.remembersFiles(c.limited(web(1), "77Mi"), c.files(web(2)))
	c.wereChecked(revisions.PackageFields, revisions.Exact)
	second := "Service/shop-front .spec.ports"
	c.entry(1)["packageFields"] = []any{limitField, second}

	c.assertRefused(opmexit.ExitValidationError, "revision 1", "cannot be brought back", limitField, second, "from its files", "othing was changed")

	_, said := c.rollback("1")
	assert.NotContains(t, said, "77Mi")
}

func TestRollback_AVersionWithAModuleFromAFolder(t *testing.T) {
	c := newVersionsCluster(t)
	c.remembersFiles(local(c.files(web(1))), c.files(web(2)))
	c.wereChecked(revisions.LocalModule, revisions.Exact)

	c.assertRefused(opmexit.ExitValidationError, "revision 1", "cannot be brought back", "module came from files")
}

func TestRollback_AwayFromAMemoryLimit(t *testing.T) {
	c := newVersionsCluster(t)
	c.remembersFiles(c.files(web(1)), c.limited(web(1), "1Mi"))
	c.wereChecked(revisions.Exact, revisions.PackageFields)
	require.Equal(t, "1Mi", c.memoryOf())

	code, said := c.rollback()

	require.Equal(t, 0, code, said)
	assert.Contains(t, said, "from revision 2 to 1")
	assert.Empty(t, c.memoryOf())
	c.assertRuns(web(1))
	c.requireNumbers(1, 2, 3)
	c.assertRestored(3, 1)
	c.assertCheck(3, revisions.Exact)
	assert.Contains(t, c.entry(3), "healthyAt")
	assert.NotContains(t, said, cannotComeBack)
}

// What came back was built from the record alone.
func TestRollback_IsExact(t *testing.T) {
	for name, tc := range map[string]struct {
		checked []revisions.Restore
		to      string
		newest  int
	}{
		"a version that was checked":            {[]revisions.Restore{revisions.Exact, revisions.Exact}, "1", 3},
		"a version that nobody checked":         {nil, "1", 3},
		"what runs already, and nobody checked": {nil, "2", 2},
	} {
		t.Run(name, func(t *testing.T) {
			c := newVersionsCluster(t)
			c.remembers(web(1), web(2))
			c.wereChecked(tc.checked...)

			code, said := c.rollback(tc.to)

			require.Equal(t, 0, code, said)
			assert.Len(t, c.numbers(), tc.newest)
			c.assertCheck(tc.newest, revisions.Exact)
			assert.NotContains(t, said, "catalog")
		})
	}
}

// A newer catalog and a field of the files look the same then.
func TestRollback_AVersionThatNobodyCheckedGivesOtherObjects(t *testing.T) {
	c := newVersionsCluster(t)
	c.remembersFiles(c.limited(web(1), "77Mi"), c.files(web(2)))

	c.assertRefused(opmexit.ExitValidationError, "revision 1", "cannot be brought back", "same")
}

func TestRollback_AVersionThatCannotBeBuilt(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		code int
		says []string
	}{
		"the catalog is gone": {failed(opmexit.ExitNotFound, "the registry does not hold opmodel.dev/catalogs/opm@v4.9.0"), opmexit.ExitValidationError,
			[]string{"revision 1", "cannot be brought back", "opmodel.dev/catalogs/opm@v4.9.0"}},
		"the platform has no such catalog": {failed(opmexit.ExitValidationError, "the platform has no opmodel.dev/catalogs/opm@v4"), opmexit.ExitValidationError,
			[]string{"revision 1", "cannot be brought back", "opmodel.dev/catalogs/opm@v4"}},
		"why is printed already": {&opmexit.ExitError{Code: opmexit.ExitValidationError, Err: fmt.Errorf("no such field"), Printed: true},
			opmexit.ExitValidationError, []string{"revision 1", "cannot be brought back"}},
		"no answer": {failed(opmexit.ExitConnectivityError, "cannot reach the registry"), opmexit.ExitConnectivityError, []string{"cannot reach the registry"}},
		"denied":    {failed(opmexit.ExitPermissionDenied, "the registry refused the credentials"), opmexit.ExitPermissionDenied, []string{"credentials"}},
	} {
		t.Run(name, func(t *testing.T) {
			c := newVersionsCluster(t)
			c.remembers(web(1), web(2))
			c.wereChecked(revisions.Exact, revisions.Exact)
			c.restored = func(render.RecordOpts, *render.Result) (*render.Result, error) { return nil, tc.err }

			c.assertRefused(tc.code, tc.says...)
		})
	}
}

func TestRollback_WithAnotherCatalog(t *testing.T) {
	prepare := func(t *testing.T) *versionsCluster {
		c := newVersionsCluster(t)
		c.remembers(web(1), web(2))
		c.wereChecked(revisions.Exact, revisions.Exact)
		c.restored = func(_ render.RecordOpts, built *render.Result) (*render.Result, error) {
			return c.newerCatalog(built), nil
		}
		return c
	}
	t.Run("for real", func(t *testing.T) {
		c := prepare(t)

		code, said := c.rollback()

		require.Equal(t, 0, code, said)
		assert.Contains(t, said, "catalog")
		c.assertRuns(web(1))
		c.requireNumbers(1, 2, 3)
		c.assertCheck(3, revisions.Exact)
		assert.Equal(t, c.newerCatalog(c.files(web(1))).RenderDigest, c.entry(3)["renderDigest"])
	})
	t.Run("a dry run", func(t *testing.T) {
		c := prepare(t)
		before := c.snapshot()

		code, said := c.rollback("--dry-run")

		require.Equal(t, 0, code, said)
		assert.Contains(t, said, "catalog")
		c.assertUntouched(before)
	})
	t.Run("said before the first write", func(t *testing.T) {
		c := prepare(t)
		c.before = func(change) int { return cutOff }

		code, said := c.rollback()

		assert.NotZero(t, code)
		assert.NotEmpty(t, c.changes, "it tried to write")
		assert.Contains(t, said, "catalog")
	})
}

// marked is result with the keep annotation on its object of a kind.
func (c *versionsCluster) marked(result *render.Result, kind, value string) *render.Result {
	c.t.Helper()
	return c.changed(result, kind, func(obj *unstructured.Unstructured) {
		obj.SetAnnotations(map[string]string{opmlabels.AnnotationKeep: value})
	})
}

// extras are the values of a version that also has a ConfigMap and a claim.
func extras(number int) object {
	values := web(number)
	values["extras"] = true
	return values
}

// markedByFiles is a cluster whose version 1 has the claim without a mark, and
// whose version 2 has it with a mark that only its files set.
func markedByFiles(t *testing.T) *versionsCluster {
	t.Helper()
	c := newVersionsCluster(t)
	c.remembersFiles(c.files(extras(1)), c.marked(c.files(extras(2)), "PersistentVolumeClaim", "true"))
	c.wereChecked(revisions.Exact, revisions.PackageFields)
	c.entry(2)["packageFields"] = []any{shopClaimName + " " + keepPath}
	require.Equal(t, "true", c.markOf(shopClaim))
	return c
}

func TestRollback_AMarkThatOnlyTheFilesSet(t *testing.T) {
	c := markedByFiles(t)

	c.assertRefused(opmexit.ExitValidationError, shopClaimName, "opmodel.dev/keep", "othing was changed")

	assert.Equal(t, "true", c.markOf(shopClaim))
}

// Nobody can tell then whose mark it is.
func TestRollback_AMarkWhenTheRunningVersionCannotBeBuilt(t *testing.T) {
	c := markedByFiles(t)
	c.restored = func(opts render.RecordOpts, built *render.Result) (*render.Result, error) {
		if _, _, values := askedVersion(opts); fmt.Sprint(values["port"]) == fmt.Sprint(extras(2)["port"]) {
			return nil, failed(opmexit.ExitNotFound, "the registry does not hold it")
		}
		return built, nil
	}
	before := c.snapshot()

	code, said := c.rollback()

	assert.NotZero(t, code, said)
	assert.Contains(t, said, shopClaimName)
	c.assertUntouched(before)
}

// The earlier version never had the mark, so nothing of it gets lost.
func TestRollback_AMarkThatTheNewerModuleBrought(t *testing.T) {
	c := newVersionsCluster(t)
	newer := c.marked(c.version(shopModule, "v1.3.0", extras(2)), "PersistentVolumeClaim", "true")
	c.remembersFiles(c.files(extras(1)), newer)
	c.wereChecked(revisions.Exact, revisions.Exact)
	c.restored = func(_ render.RecordOpts, built *render.Result) (*render.Result, error) {
		if built.Module.Version == "v1.3.0" {
			return c.marked(built, "PersistentVolumeClaim", "true"), nil
		}
		return built, nil
	}
	before := c.snapshot()

	code, said := c.rollback("--dry-run")

	require.Equal(t, 0, code, said)
	assert.Contains(t, lineWith(said, shopClaimName), "opmodel.dev/keep", said)
	c.assertUntouched(before)

	code, said = c.rollback()

	require.Equal(t, 0, code, said)
	assert.Contains(t, lineWith(said, shopClaimName), "opmodel.dev/keep", said)
	c.assertRuns(extras(1))
	require.NotNil(t, c.objects[shopClaim])
	assert.Empty(t, c.markOf(shopClaim))
}

// lineWith is the first line of said that holds text and speaks of the keep
// mark; "" when there is none.
func lineWith(said, text string) string {
	for line := range strings.Lines(said) {
		if strings.Contains(line, text) && strings.Contains(line, "opmodel.dev/keep") {
			return line
		}
	}
	return ""
}

func TestRollback_AMarkThatStays(t *testing.T) {
	writesFalse := func(c *versionsCluster, values object) *render.Result {
		return c.marked(c.files(values), "PersistentVolumeClaim", "false")
	}
	for name, tc := range map[string]struct {
		prepare func(c *versionsCluster)
		path    string
	}{
		"set by hand, and the earlier version writes false": {func(c *versionsCluster) {
			c.remembersFiles(writesFalse(c, extras(1)), writesFalse(c, extras(2)))
			c.wereChecked(revisions.Exact, revisions.Exact)
			c.restored = func(_ render.RecordOpts, built *render.Result) (*render.Result, error) {
				return c.marked(built, "PersistentVolumeClaim", "false"), nil
			}
			c.byHand(shopClaim, keepIt)
		}, shopClaim},
		"set by hand, and no version sets one": {func(c *versionsCluster) {
			c.remembers(extras(1), extras(2))
			c.wereChecked(revisions.Exact, revisions.Exact)
			c.byHand(shopClaim, keepIt)
		}, shopClaim},
		"on an object that the earlier version does not have": {func(c *versionsCluster) {
			c.remembersFiles(c.files(web(1)), c.marked(c.files(extras(2)), "ConfigMap", "true"))
			c.wereChecked(revisions.Exact, revisions.PackageFields)
		}, shopExtra},
		"the earlier version sets it too": {func(c *versionsCluster) {
			c.remembersFiles(c.marked(c.files(extras(1)), "PersistentVolumeClaim", "true"), c.marked(c.files(extras(2)), "PersistentVolumeClaim", "true"))
			c.wereChecked(revisions.Exact, revisions.Exact)
			c.restored = func(_ render.RecordOpts, built *render.Result) (*render.Result, error) {
				return c.marked(built, "PersistentVolumeClaim", "true"), nil
			}
		}, shopClaim},
	} {
		t.Run(name, func(t *testing.T) {
			c := newVersionsCluster(t)
			tc.prepare(c)
			require.Equal(t, "true", c.markOf(tc.path))

			code, said := c.rollback()

			require.Equal(t, 0, code, said)
			require.NotNil(t, c.objects[tc.path], said)
			assert.Equal(t, "true", c.markOf(tc.path))
			c.requireNumbers(1, 2, 3)
		})
	}
}

func TestRollback_AnObjectWhoseMarkCannotBeRead(t *testing.T) {
	for name, tc := range map[string]struct{ status, code int }{
		"denied":    {http.StatusForbidden, opmexit.ExitPermissionDenied},
		"no answer": {cutOff, opmexit.ExitConnectivityError},
	} {
		t.Run(name, func(t *testing.T) {
			c := newVersionsCluster(t)
			c.remembers(extras(1), extras(2))
			c.wereChecked(revisions.Exact, revisions.Exact)
			c.answer = func(method, path string) int {
				if method == http.MethodGet && path == shopClaim {
					return tc.status
				}
				return 0
			}

			c.assertRefused(tc.code, "shop-data")
		})
	}
}

func TestRollback_ARecordThatAnotherProgramWrites(t *testing.T) {
	for writer, mark := range map[string]string{"Flux": "kustomize.toolkit.fluxcd.io/name", "Argo CD": "argocd.argoproj.io/instance"} {
		t.Run(writer, func(t *testing.T) {
			c := newVersionsCluster(t)
			c.remembers(web(1), web(2))
			c.wereChecked(revisions.Exact, revisions.Exact)
			c.at("metadata", "labels")[mark] = "apps"

			c.assertRefused(opmexit.ExitValidationError, writer, "Git", "othing was changed")
		})
	}
}

// An earlier controller comes back in a way of its own, and nobody remembers
// its versions.
func TestRollback_TheControllerItself(t *testing.T) {
	const path = "/apis/opmodel.dev/v1alpha1/namespaces/opm-system/moduleinstances/opm-controller"
	for name, remembered := range map[string]bool{"without a list": false, "with a list": true} {
		t.Run(name, func(t *testing.T) {
			c := newVersionsCluster(t)
			c.remembers(web(1), web(2))
			own := clone(t, c.objects[shopPath])
			nested(own, "metadata")["name"], nested(own, "metadata")["namespace"] = "opm-controller", "opm-system"
			if !remembered {
				delete(nested(own, "status"), "revisions")
			}
			c.objects[path] = own
			before := c.snapshot()

			for _, args := range [][]string{{}, {"1"}, {"1", "--dry-run"}} {
				code, said := c.opm(append([]string{"instance", "rollback", "opm-controller", "-n", "opm-system"}, args...)...)

				assert.Equal(t, opmexit.ExitValidationError, code, said)
				assert.Contains(t, said, "opm controller install --version")
				c.assertUntouched(before)
			}
		})
	}
}
