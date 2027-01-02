package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/yaml"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/k8s/revisions"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/platform"
	"github.com/open-platform-model/cli/internal/workflow/apply"
	"github.com/open-platform-model/cli/internal/workflow/render"
)

const (
	limitPath = `.spec.template.spec.containers[name="web"].resources.limits.memory`
	// limitField is how a revision names the memory limit of limited.
	limitField = "Deployment/shop " + limitPath

	// cannotComeBack is what an apply says of a version that only its files can
	// bring back.
	cannotComeBack = "cannot bring this version back"
	onlyFromFiles  = "only from its files"
	filesChanged   = "files of the instance"
)

// changed is result after its files also changed the object of a kind.
func (c *versionsCluster) changed(result *render.Result, kind string, change func(obj *unstructured.Unstructured)) *render.Result {
	c.t.Helper()
	found := false
	for _, obj := range result.Resources {
		if obj.GetKind() == kind {
			change(obj)
			found = true
		}
	}
	require.True(c.t, found, "no %s", kind)
	return c.digested(result)
}

// limited are the files of shop with values and a memory limit, for which the
// module has no setting.
func (c *versionsCluster) limited(values object, memory string) *render.Result {
	return c.changed(c.files(values), "Deployment", func(obj *unstructured.Unstructured) {
		containers, _, err := unstructured.NestedSlice(obj.Object, "spec", "template", "spec", "containers")
		require.NoError(c.t, err)
		containers[0].(object)["resources"] = object{"limits": object{"memory": memory}}
		require.NoError(c.t, unstructured.SetNestedSlice(obj.Object, containers, "spec", "template", "spec", "containers"))
	})
}

// newerCatalog is result as a newer catalog gives it.
func (c *versionsCluster) newerCatalog(result *render.Result) *render.Result {
	return c.changed(result, "Deployment", func(obj *unstructured.Unstructured) {
		annotations := obj.GetAnnotations()
		if annotations == nil {
			annotations = map[string]string{}
		}
		annotations["example.com/catalog"] = "v5.1.0"
		obj.SetAnnotations(annotations)
	})
}

// local is result from a module in a folder.
func local(result *render.Result) *render.Result {
	result.SourceLocal = true
	return result
}

// memoryOf is the memory limit in the cluster; "" for none.
func (c *versionsCluster) memoryOf() string {
	c.t.Helper()
	containers, _, err := unstructured.NestedSlice(c.unstructured(c.objects[shopDeployment]).Object, "spec", "template", "spec", "containers")
	require.NoError(c.t, err)
	memory, _, err := unstructured.NestedString(containers[0].(object), "resources", "limits", "memory")
	require.NoError(c.t, err)
	return memory
}

// assertCheck asserts what the revision says about its check.
func (c *versionsCluster) assertCheck(number int, want revisions.Restore, fields ...string) {
	c.t.Helper()
	entry := c.entry(number)
	if want == "" {
		assert.NotContains(c.t, entry, "restore")
	} else {
		assert.Equal(c.t, string(want), entry["restore"])
	}
	if len(fields) == 0 {
		assert.NotContains(c.t, entry, "packageFields")
		return
	}
	names := make([]any, 0, len(fields))
	for _, field := range fields {
		names = append(names, field)
	}
	assert.Equal(c.t, names, entry["packageFields"])
}

func failed(code int, text string) error {
	return &opmexit.ExitError{Code: code, Err: errors.New(text)}
}

func (c *versionsCluster) secondBuildFails(code int) {
	c.alone = func(context.Context, revisions.Revision) (*render.Result, error) {
		return nil, failed(code, "the registry said no")
	}
}

func TestApply_ChecksAVersionThatSetsOnlyValues(t *testing.T) {
	c := newCheckedCluster(t)
	pins := []revisions.Catalog{{Path: "opmodel.dev/catalogs/opm@v4", Version: "v4.11.0"}}
	files := c.files(web(1))
	files.Platform = platform.Resolution{Source: platform.SourceModuleDeps, DepsKind: platform.DepsInstance, Pins: pins}
	build := c.alone
	c.alone = func(ctx context.Context, version revisions.Revision) (*render.Result, error) {
		assert.Empty(t, c.changes, "the build comes before the first write")
		return build(ctx, version)
	}

	code, said := c.apply(files, apply.Options{})

	require.Equal(t, 0, code, said)
	c.requireNumbers(1)
	c.assertCheck(1, revisions.Exact)
	assert.NotContains(t, said, cannotComeBack)
	require.Len(t, c.second, 1)
	asked := c.second[0]
	assert.Equal(t, shopModule, asked.ModulePath)
	assert.Equal(t, "v1.2.0", asked.ModuleVersion)
	assert.JSONEq(t, `{"port":8001,"image":{"tag":"1.1"}}`, string(asked.Values))
	assert.Equal(t, pins, asked.Catalogs, "only what the revision holds")
}

func TestApply_AMemoryLimitInTheFiles(t *testing.T) {
	c := newCheckedCluster(t)

	code, said := c.apply(c.limited(web(1), "77Mi"), apply.Options{Wait: true})

	require.Equal(t, 0, code, said)
	assert.Equal(t, "77Mi", c.memoryOf())
	c.requireNumbers(1)
	c.assertCheck(1, revisions.PackageFields, limitField)
	assert.Contains(t, c.entry(1), "healthyAt")
	assert.NotContains(t, fmt.Sprint(c.entry(1)), "77Mi")
	assert.Equal(t, 1, strings.Count(said, cannotComeBack), said)
	assert.Contains(t, said, "opm instance rollback")
	assert.Contains(t, said, limitPath)
	assert.NotContains(t, said, "77Mi")
}

func TestApply_OnlyTheMemoryLimitChanges(t *testing.T) {
	c := newCheckedCluster(t)
	succeeds := func(files *render.Result) {
		t.Helper()
		code, said := c.apply(files, apply.Options{})
		require.Equal(t, 0, code, said)
	}

	succeeds(c.limited(web(1), "64Mi"))
	succeeds(c.limited(web(1), "77Mi"))
	c.requireNumbers(1, 2)
	c.assertCheck(1, revisions.PackageFields, limitField)
	c.assertCheck(2, revisions.PackageFields, limitField)
	assert.NotEqual(t, c.entry(1)["renderDigest"], c.entry(2)["renderDigest"])

	c.second = nil
	succeeds(c.limited(web(1), "77Mi"))
	c.requireNumbers(1, 2)
	assert.Empty(t, c.second, "nothing changed")

	succeeds(c.files(web(1)))
	c.requireNumbers(1, 2, 3)
	c.assertCheck(3, revisions.Exact)
}

// What the files take away has no name, and is missed all the same.
func TestApply_AnObjectThatTheFilesTakeAway(t *testing.T) {
	c := newCheckedCluster(t)
	files := c.files(web(1))
	files.Resources = files.Resources[:1]

	code, said := c.apply(c.digested(files), apply.Options{})

	require.Equal(t, 0, code, said)
	c.assertCheck(1, revisions.PackageFields)
	assert.Equal(t, 1, strings.Count(said, cannotComeBack), said)
}

func TestApply_AModuleFromAFolder(t *testing.T) {
	c := newCheckedCluster(t)

	code, said := c.apply(local(c.files(web(1))), apply.Options{})

	require.Equal(t, 0, code, said)
	c.requireNumbers(1)
	c.assertCheck(1, revisions.LocalModule)
	assert.Empty(t, c.second)
	assert.Equal(t, 1, strings.Count(said, cannotComeBack), said)

	// The next one has the same version and values.
	code, said = c.apply(local(c.newerCatalog(c.files(web(1)))), apply.Options{})

	require.Equal(t, 0, code, said)
	c.requireNumbers(1, 2)
	c.assertCheck(2, revisions.LocalModule)
	assert.Empty(t, c.second)
}

func TestApply_TheRegistryDoesNotHoldTheModule(t *testing.T) {
	c := newCheckedCluster(t)
	c.secondBuildFails(opmexit.ExitNotFound)

	code, said := c.apply(c.files(web(1)), apply.Options{})

	require.Equal(t, 0, code, said)
	c.assertCheck(1, revisions.LocalModule)
	assert.Equal(t, 1, strings.Count(said, cannotComeBack), said)
}

// Nobody knows then, and the next apply tries again.
func TestApply_TheSecondBuildFails(t *testing.T) {
	for _, status := range []int{opmexit.ExitGeneralError, opmexit.ExitValidationError, opmexit.ExitConnectivityError, opmexit.ExitPermissionDenied} {
		t.Run(fmt.Sprintf("exit code %d", status), func(t *testing.T) {
			c := newCheckedCluster(t)
			works := c.alone
			c.secondBuildFails(status)

			code, said := c.apply(c.files(web(1)), apply.Options{})

			require.Equal(t, 0, code, said)
			c.assertRuns(web(1))
			c.requireNumbers(1)
			c.assertCheck(1, "")
			assert.NotContains(t, said, cannotComeBack)
			assert.Contains(t, said, "opm instance rollback")
			assert.NotContains(t, said, "--allow-rolled-back")

			c.alone = works
			c.applied(false, web(1))
			c.requireNumbers(1)
			c.assertCheck(1, revisions.Exact)
		})
	}
}

func TestApply_TheSameFilesAreNotCheckedAgain(t *testing.T) {
	c := newCheckedCluster(t)
	c.remembers(web(1), web(2))
	c.wereChecked(revisions.Exact, revisions.Exact)
	was := exact(t, c.at("status")["revisions"])

	c.applied(false, web(2))

	assert.Empty(t, c.second)
	assert.Equal(t, was, exact(t, c.at("status")["revisions"]))
}

// An earlier release wrote the revision.
func TestApply_TheSameFilesThatNobodyChecked(t *testing.T) {
	c := newCheckedCluster(t)
	c.remembersFiles(c.files(web(1)), c.limited(web(2), "77Mi"))

	code, said := c.apply(c.limited(web(2), "77Mi"), apply.Options{})

	require.Equal(t, 0, code, said)
	assert.Len(t, c.second, 1)
	c.requireNumbers(1, 2)
	c.assertCheck(1, "")
	c.assertCheck(2, revisions.PackageFields, limitField)
}

func TestApply_ANewerCatalogAloneIsChecked(t *testing.T) {
	c := newCheckedCluster(t)
	c.remembers(web(1))
	c.wereChecked(revisions.Exact)
	c.alone = func(_ context.Context, version revisions.Revision) (*render.Result, error) {
		return c.newerCatalog(c.plain(version)), nil
	}
	files := c.newerCatalog(c.files(web(1)))

	code, said := c.apply(files, apply.Options{})

	require.Equal(t, 0, code, said)
	assert.Len(t, c.second, 1)
	c.requireNumbers(1)
	c.assertCheck(1, revisions.Exact)
	assert.Equal(t, files.RenderDigest, c.entry(1)["renderDigest"])
}

func TestApply_WhatIsNotRememberedIsNotChecked(t *testing.T) {
	for name, tc := range map[string]struct {
		prepare func(c *versionsCluster)
		opts    apply.Options
	}{
		"the limit is 0":         {func(c *versionsCluster) { c.keeps(0) }, apply.Options{}},
		"a dry run":              {func(*versionsCluster) {}, apply.Options{DryRun: true}},
		"the controller's own":   {func(*versionsCluster) {}, apply.Options{SkipControllerCeiling: true, AfterCallerWrites: true, RefuseLetGo: true}},
		"no list in the cluster": {func(c *versionsCluster) { c.knowsRevisions(false) }, apply.Options{}},
		"the controller has it": {func(c *versionsCluster) { c.somebody("spec", object{"owner": inventory.OwnerController}) },
			apply.Options{Timeout: time.Second}},
	} {
		t.Run(name, func(t *testing.T) {
			c := newCheckedCluster(t)
			c.remembers(web(1))
			tc.prepare(c)

			_, said := c.apply(c.limited(web(2), "77Mi"), tc.opts)

			assert.Empty(t, c.second, said)
			assert.NotContains(t, said, cannotComeBack)
		})
	}
}

// A mark that gets lost costs the most, so it is the first one.
func TestApply_MoreFieldsThanFit(t *testing.T) {
	c := newCheckedCluster(t)
	files := c.changed(c.files(web(1)), "Deployment", func(obj *unstructured.Unstructured) {
		annotations := map[string]string{opmlabels.AnnotationKeep: "true"}
		for i := range 24 {
			annotations[fmt.Sprintf("example.com/a%02d", i)] = "hunter2"
		}
		obj.SetAnnotations(annotations)
	})

	code, said := c.apply(files, apply.Options{})

	require.Equal(t, 0, code, said)
	assert.Equal(t, "PackageFields", c.entry(1)["restore"])
	names, _ := c.entry(1)["packageFields"].([]any)
	require.Len(t, names, 20)
	assert.Equal(t, "Deployment/shop "+keepPath, names[0])
	assert.NotContains(t, fmt.Sprint(names)+said, "hunter2")
}

func TestApply_AVersionThatIsTooLargeStaysSo(t *testing.T) {
	c := newCheckedCluster(t)

	code, said := c.apply(c.limited(large(), "77Mi"), apply.Options{})

	require.Equal(t, 0, code)
	c.assertCheck(1, revisions.TooLarge)
	assert.Equal(t, 1, strings.Count(said, cannotComeBack)+strings.Count(said, "cannot bring it back"), "said once")
}

// The values are the same then, and the record has no digest of an apply that
// did not finish.
func TestApply_AMemoryLimitThatTheClusterRefusedMidway(t *testing.T) {
	c := newCheckedCluster(t)
	c.remembers(web(1))
	c.wereChecked(revisions.Exact)
	c.before = refusedMidway
	// The Service comes before the Deployment, and changes too.
	files := c.changed(c.limited(web(1), "77Mi"), "Service", func(obj *unstructured.Unstructured) {
		obj.SetAnnotations(map[string]string{"example.com/team": "shop"})
	})

	code, said := c.apply(files, apply.Options{})

	assert.Equal(t, opmexit.ExitGeneralError, code, said)
	c.requireNumbers(1, 2)
	c.assertCheck(1, revisions.Exact)
	assert.Equal(t, "PackageFields", c.entry(2)["restore"])

	c.before = nil
	code, said = c.rollback()
	require.Equal(t, 0, code, said)
	c.assertRuns(web(1))
	c.requireNumbers(1, 2, 3)
	c.assertRestored(3, 1)
}

// repairs are files that changed after a way back, beside the values.
func repairs(c *versionsCluster) map[string]*render.Result {
	return map[string]*render.Result{"a memory limit": c.limited(web(3), "77Mi"), "a module from a folder": local(c.newerCatalog(c.files(web(3))))}
}

func TestApply_TheRepairIsNoValue(t *testing.T) {
	for _, name := range []string{"a memory limit", "a module from a folder"} {
		for _, dryRun := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, dry run %t", name, dryRun), func(t *testing.T) {
				c := leftBehind(t)
				c.wereChecked(revisions.Exact, revisions.Exact, revisions.Exact, revisions.Exact)
				c.alone = func(_ context.Context, version revisions.Revision) (*render.Result, error) {
					return c.plain(version), nil
				}

				code, said := c.apply(repairs(c)[name], apply.Options{DryRun: dryRun})

				require.Equal(t, 0, code, said)
				assert.NotContains(t, said, "--allow-rolled-back")
				if dryRun {
					c.requireNumbers(1, 2, 3, 4)
					return
				}
				c.requireNumbers(1, 2, 3, 4, 5)
				assert.NotContains(t, c.entry(5), "restoredFrom")
			})
		}
	}
}

func TestApply_TheMemoryLimitThatWasLeft(t *testing.T) {
	// Only the limit differs between what runs and what was left.
	prepare := func(t *testing.T) *versionsCluster {
		c := newCheckedCluster(t)
		c.remembersFiles(c.files(web(1)), c.limited(web(1), "1Mi"))
		c.wereChecked(revisions.Exact, revisions.PackageFields)
		c.neverHealthy(2)
		c.goesBack(3)
		c.second = nil
		return c
	}
	for _, dryRun := range []bool{false, true} {
		t.Run(fmt.Sprintf("the same files, dry run %t", dryRun), func(t *testing.T) {
			c := prepare(t)
			before := c.snapshot()

			code, said := c.apply(c.limited(web(1), "1Mi"), apply.Options{DryRun: dryRun})

			c.assertStopped(before, code, said, 2, 3)
			assert.NotContains(t, said, "1Mi")
		})
	}
	t.Run("another limit", func(t *testing.T) {
		c := prepare(t)

		code, said := c.apply(c.limited(web(1), "77Mi"), apply.Options{})

		require.Equal(t, 0, code, said)
		assert.Equal(t, "77Mi", c.memoryOf())
		c.requireNumbers(1, 2, 3, 4)
	})
	t.Run("no limit any more", func(t *testing.T) {
		c := prepare(t)

		code, said := c.apply(c.files(web(1)), apply.Options{})

		require.Equal(t, 0, code, said)
		c.requireNumbers(1, 2, 3)
	})
}

// The values are those of the version that was left, and its limit is gone.
func TestApply_TheFilesNoLongerSetWhatTheyDid(t *testing.T) {
	c := newCheckedCluster(t)
	c.remembersFiles(c.files(web(1)), c.limited(web(2), "1Mi"))
	c.wereChecked(revisions.Exact, revisions.PackageFields)
	c.goesBack(3, "1")

	code, said := c.apply(c.files(web(2)), apply.Options{})

	require.Equal(t, 0, code, said)
	c.assertRuns(web(2))
	c.requireNumbers(1, 2, 3, 4)
	c.assertCheck(4, revisions.Exact)
}

// Other objects alone are no change of the files.
func TestApply_TheVersionThatWasLeftGivesOtherObjects(t *testing.T) {
	for name, second := range map[string]func(c *versionsCluster) func(context.Context, revisions.Revision) (*render.Result, error){
		"because of a newer catalog": func(c *versionsCluster) func(context.Context, revisions.Revision) (*render.Result, error) {
			return func(_ context.Context, version revisions.Revision) (*render.Result, error) {
				return c.newerCatalog(c.plain(version)), nil
			}
		},
		"and nobody can tell why": func(*versionsCluster) func(context.Context, revisions.Revision) (*render.Result, error) {
			return func(context.Context, revisions.Revision) (*render.Result, error) {
				return nil, failed(opmexit.ExitConnectivityError, "cannot reach the registry")
			}
		},
	} {
		for _, dryRun := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, dry run %t", name, dryRun), func(t *testing.T) {
				c := leftBehind(t)
				c.wereChecked(revisions.Exact, revisions.Exact, revisions.Exact, revisions.Exact)
				c.alone = second(c)
				before := c.snapshot()

				code, said := c.apply(c.newerCatalog(c.files(web(3))), apply.Options{DryRun: dryRun})

				c.assertStopped(before, code, said, 3, 4)
			})
		}
	}
}

func TestHistory_WhatOnlyTheFilesCanBringBack(t *testing.T) {
	prepare := func(t *testing.T) *versionsCluster {
		c := newVersionsCluster(t)
		c.remembersFiles(c.files(web(1)), c.limited(web(1), "77Mi"), c.files(web(1)), local(c.files(web(2))))
		c.wereChecked(revisions.Exact, revisions.PackageFields, revisions.Exact, revisions.LocalModule)
		return c
	}
	for _, format := range []string{"table", "wide"} {
		t.Run(format, func(t *testing.T) {
			c := prepare(t)

			code, printed, said := c.history("-o", format)

			require.Equal(t, 0, code, said)
			for number, only := range map[string]bool{"1": false, "2": true, "3": false, "4": true} {
				line := lineOf(t, printed, number)
				if only {
					assert.Contains(t, line, onlyFromFiles)
				} else {
					assert.NotContains(t, line, onlyFromFiles)
				}
			}
			assert.NotContains(t, lineOf(t, printed, "1"), filesChanged)
			assert.Contains(t, lineOf(t, printed, "2"), filesChanged)
			assert.Contains(t, lineOf(t, printed, "3"), filesChanged, "the limit is gone")
			assert.Contains(t, lineOf(t, printed, "4"), "image.tag")
			assert.NotContains(t, printed+said, "77Mi")
		})
	}
	for format, parse := range map[string]func(data []byte, into any) error{
		"json": json.Unmarshal,
		"yaml": func(data []byte, into any) error { return yaml.Unmarshal(data, into) },
	} {
		t.Run(format, func(t *testing.T) {
			c := prepare(t)

			code, printed, said := c.history("-o", format)

			require.Equal(t, 0, code, said)
			var got struct {
				Revisions []struct {
					Restore       string   `json:"restore"`
					PackageFields []string `json:"packageFields"`
					Changed       []string `json:"changed"`
				} `json:"revisions"`
			}
			require.NoError(t, parse([]byte(printed), &got), printed)
			require.Len(t, got.Revisions, 4)
			for i, want := range []revisions.Restore{revisions.Exact, revisions.PackageFields, revisions.Exact, revisions.LocalModule} {
				assert.Equal(t, string(want), got.Revisions[i].Restore)
			}
			assert.Empty(t, got.Revisions[0].PackageFields)
			assert.Equal(t, []string{limitField}, got.Revisions[1].PackageFields)
			assert.Equal(t, []string{filesChanged}, got.Revisions[1].Changed)
			assert.Equal(t, []string{filesChanged}, got.Revisions[2].Changed)
			assert.NotContains(t, printed, "77Mi")
		})
	}
}
