package cmd

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
)

const (
	shopWorker   = "/apis/apps/v1/namespaces/shop/deployments/worker"
	shopDatabase = "/apis/apps/v1/namespaces/shop/statefulsets/db"
	shopSettings = "/api/v1/namespaces/shop/configmaps/settings"
	shopSecret   = "/api/v1/namespaces/shop/secrets/login"
	shopScaler   = "/apis/autoscaling/v2/namespaces/shop/horizontalpodautoscalers/shop"
	shopProvider = "/apis/opmodel.dev/v1alpha1/transformerregistrations/shop-provider"

	memoryLimit = `.spec.template.spec.containers[name="web"].resources.limits.memory`
	// scaledTo3 is how a change of the replicas by hand is shown.
	scaledTo3 = ".spec.replicas  3 -> 2"
)

// forced is the move to the controller with --force.
var forced = append([]string{"--force"}, toController...)

// bothWays runs the move with and without --force, each on a cluster of its
// own that prepare has changed.
func bothWays(t *testing.T, prepare func(c *shopCluster), check func(t *testing.T, c *shopCluster, code int, said string)) {
	t.Helper()
	for name, args := range map[string][]string{"without force": toController, "with force": forced} {
		t.Run(name, func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerCLI)
			prepare(c)
			c.controller = then(c.applied)
			code, said := c.handoff(args...)
			check(t, c, code, said)
		})
	}
}

// checkLines are the lines of said that show a check, from its mark on.
func checkLines(said string) []string {
	var lines []string
	for line := range strings.Lines(said) {
		for _, mark := range []string{"[x] ", "[ ] "} {
			if at := strings.Index(line, mark); at >= 0 {
				lines = append(lines, strings.TrimSpace(line[at:]))
				break
			}
		}
	}
	return lines
}

// assertRefused asserts that a check stopped the move before the first write.
func (c *shopCluster) assertRefused(code int, said string) {
	c.t.Helper()
	assert.Equal(c.t, opmexit.ExitValidationError, code, said)
	c.assertNothingWritten(said)
}

func (c *shopCluster) assertNothingWritten(said string) {
	c.t.Helper()
	assert.Empty(c.t, c.writes, "nothing is written, and no write is tried")
	assert.Contains(c.t, strings.ToLower(said), "nothing was changed")
}

// assertMoved asserts that all checks ran, and the move after them.
func (c *shopCluster) assertMoved(code int, said string) {
	c.t.Helper()
	assert.Equal(c.t, 0, code, said)
	assert.Equal(c.t, movedSpec(), c.spec())
	assert.NotEmpty(c.t, checkLines(said), "the checks are shown: %s", said)
	assert.Len(c.t, c.app.asked, 1, "the app was built once")
}

func (c *shopCluster) scaleByHand() {
	c.byHand(shopDeployment, func(obj *unstructured.Unstructured) { set(c, obj, int64(3), "spec", "replicas") })
}

// limitByFiles is a memory limit that the module has no setting for.
func (c *shopCluster) limitByFiles() {
	c.byFiles(shopDeployment, func(obj *unstructured.Unstructured) {
		containers(c, obj)[0]["resources"] = object{"limits": object{"memory": "64Mi"}}
	})
}

// scalerByFiles is an object that only the files bring.
func (c *shopCluster) scalerByFiles() {
	scaler := rendered(shopScaler, "autoscaling/v2", "HorizontalPodAutoscaler")
	scaler["spec"] = object{"maxReplicas": 5,
		"scaleTargetRef": object{"apiVersion": "apps/v1", "kind": "Deployment", "name": "shop"}}
	c.addObject(shopScaler, scaler)
	c.app.drop(shopScaler)
	c.app.digest = "sha256:of-the-record"
}

func (c *shopCluster) addSettings(data object) {
	settings := rendered(shopSettings, "v1", "ConfigMap")
	settings["data"] = data
	c.addObject(shopSettings, settings)
}

func suspend(c *shopCluster)   { c.edit("spec", object{"suspend": true}) }
func fromLocal(c *shopCluster) { c.annotate(inventory.AnnotationSource, inventory.SourceLocal) }

func (c *shopCluster) annotate(key, value string) { c.at("metadata", "annotations")[key] = value }

func TestHandoff_ChecksComeBeforeTheFirstWrite(t *testing.T) {
	c := newShopCluster(t, inventory.OwnerCLI)
	c.controller = then(c.applied)
	checked := 0
	c.beforePatch = then(func() { checked = len(c.app.dryRuns) })

	code, said := c.handoff(toController...)

	c.assertMoved(code, said)
	assert.NotZero(t, checked, "the objects were compared before the write")
	assert.Len(t, c.app.dryRuns, checked, "and not after it")
	lines := checkLines(said)
	seen := map[string]bool{}
	for _, line := range lines {
		assert.True(t, strings.HasPrefix(line, "[x] "), line)
		assert.False(t, seen[line], "shown twice: %s", line)
		seen[line] = true
	}
	assert.Contains(t, strings.Join(lines, "\n"), "controller")
	assert.Contains(t, strings.Join(lines, "\n"), "registry")
}

// What the controller will build is decided by the ModuleInstance and by
// nothing that the user has on disk.
func TestHandoff_BuildsTheAppFromTheInstance(t *testing.T) {
	c := newShopCluster(t, inventory.OwnerCLI)
	c.controller = then(c.applied)

	code, said := c.handoff(toController...)

	c.assertMoved(code, said)
	require.Len(t, c.app.asked, 1)
	asked := c.app.asked[0]
	require.NotNil(t, asked.Record)
	assert.Equal(t, "opmodel.dev/modules/web_app@v1", asked.Record.ModulePath)
	assert.Equal(t, "v1.2.0", asked.Record.ModuleVersion)
	assert.Equal(t, "shop.example.com", asked.Record.SpecValues["host"])
	assert.Contains(t, []string{"", "v1.2.0"}, asked.ModuleVersion)
	assert.NotNil(t, asked.ClusterPlatform, "the controller builds with the Platform of the cluster")
	assert.NotNil(t, asked.Config)
	assert.NotNil(t, asked.K8sConfig)
}

func TestHandoff_ShowsAllReasonsAtOnce(t *testing.T) {
	c := newShopCluster(t, inventory.OwnerCLI)
	c.controller = then(c.applied)
	suspend(c)
	c.limitByFiles()
	c.scaleByHand()

	code, said := c.handoff(toController...)

	c.assertRefused(code, said)
	for _, s := range []string{"suspend", scaledTo3, memoryLimit} {
		assert.Contains(t, said, s)
	}
}

// A request that fails is no answer: the check has not passed.
func TestHandoff_ACheckWithoutAnAnswer(t *testing.T) {
	for name, tc := range map[string]struct {
		method, path  string
		failure, code int
		names         string
	}{
		"an object, no answer":      {http.MethodGet, shopService, cutOff, opmexit.ExitConnectivityError, "shop-front"},
		"an object, denied":         {http.MethodGet, shopService, http.StatusForbidden, opmexit.ExitPermissionDenied, "shop-front"},
		"a dry run, no answer":      {dryRunPatch, shopService, cutOff, opmexit.ExitConnectivityError, "shop-front"},
		"the controller, no answer": {http.MethodGet, controllerPath, cutOff, opmexit.ExitConnectivityError, "controller"},
	} {
		t.Run(name, func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerCLI)
			c.controller = then(c.applied)
			c.answer = func(method, path string) int {
				if method == tc.method && path == tc.path {
					return tc.failure
				}
				return 0
			}

			code, said := c.handoff(forced...)

			assert.Equal(t, tc.code, code, said)
			c.assertNothingWritten(said)
			assert.Contains(t, said, tc.names)
		})
	}
	t.Run("and another check refuses", func(t *testing.T) {
		c := newShopCluster(t, inventory.OwnerCLI)
		c.controller = then(c.applied)
		suspend(c)
		c.answer = func(method, path string) int {
			if method == http.MethodGet && path == shopService {
				return http.StatusForbidden
			}
			return 0
		}

		code, said := c.handoff(toController...)

		c.assertRefused(code, said)
		assert.Contains(t, said, "suspend")
		assert.Contains(t, said, "shop-front")
	})
}

// For an instance that the controller has, the command only waits.
func TestHandoff_NoChecksWhenItIsThereAlready(t *testing.T) {
	c := newShopCluster(t, inventory.OwnerController)
	suspend(c)
	c.scaleByHand()
	c.controller = then(c.silent, c.applied)
	c.controllerBusy = true

	code, said := c.handoff("--to", "controller", "--timeout", "30s")

	assert.Equal(t, 0, code, said)
	assert.Empty(t, c.controller, "the report of the controller was awaited")
	assert.Empty(t, c.app.asked)
	assert.Empty(t, c.app.dryRuns)
	assert.Empty(t, checkLines(said))
}

func TestHandoff_ADifferenceStopsTheMove(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(c *shopCluster)
		says   []string
	}{
		"scaled": {(*shopCluster).scaleByHand, []string{"Deployment/shop", scaledTo3}},
		"another image": {func(c *shopCluster) {
			c.byHand(shopDeployment, func(obj *unstructured.Unstructured) { containers(c, obj)[0]["image"] = "web:2" })
		}, []string{"Deployment/shop", `.spec.template.spec.containers[name="web"].image  web:2 -> web:1`}},
		"a key is gone": {func(c *shopCluster) {
			c.addSettings(object{"MODE": "fast", "LEVEL": "info"})
			c.byHand(shopSettings, func(obj *unstructured.Unstructured) { unstructured.RemoveNestedField(obj.Object, "data", "MODE") })
		}, []string{"ConfigMap/settings", ".data.MODE"}},
		"two objects": {func(c *shopCluster) {
			c.scaleByHand()
			c.addSettings(object{"MODE": "fast"})
			c.byHand(shopSettings, func(obj *unstructured.Unstructured) { set(c, obj, "slow", "data", "MODE") })
		}, []string{scaledTo3, "ConfigMap/settings", ".data.MODE  slow -> fast"}},
		"an object is missing": {func(c *shopCluster) { delete(c.objects, shopService) },
			[]string{"Service/shop-front", "create"}},
		"the module has an object no longer": {func(c *shopCluster) {
			c.addSettings(object{"MODE": "fast"})
			c.app.drop(shopSettings)
		}, []string{"ConfigMap/settings", "delete"}},
		"the cluster may delete claims": {func(c *shopCluster) {
			c.edit("spec", object{"dataPolicy": "Delete"})
			c.add(shopClaims+"/data", "v1", "PersistentVolumeClaim", nil)
			c.app.drop(shopClaims + "/data")
		}, []string{"PersistentVolumeClaim/data", "delete"}},
		"a task that somebody deleted": {func(c *shopCluster) {
			c.add(shopJob, "batch/v1", "Job", object{"template": podTemplate("migrate:1")})
			delete(c.objects, shopJob)
		}, []string{"Job/migrate", "create"}},
	} {
		t.Run(name, func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerCLI)
			c.controller = then(c.applied)
			tc.change(c)

			code, said := c.handoff(toController...)

			c.assertRefused(code, said)
			for _, s := range append(tc.says, "--force") {
				assert.Contains(t, said, s)
			}
		})
		t.Run(name+", accepted", func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerCLI)
			tc.change(c)
			want := movedSpec()
			if policy := c.at("spec")["dataPolicy"]; policy != nil {
				want["dataPolicy"] = policy
			}
			c.controller = then(c.applied)

			code, said := c.handoff(forced...)

			assert.Equal(t, 0, code, said)
			assert.Equal(t, want, c.spec())
			for _, s := range append(tc.says, "accepted") {
				assert.Contains(t, said, s)
			}
		})
	}
}

// What the controller would leave as it is stops nobody.
func TestHandoff_WhatIsNoDifference(t *testing.T) {
	task := func(spec, status object) func(c *shopCluster) {
		return func(c *shopCluster) {
			spec["template"] = podTemplate("migrate:1")
			c.add(shopJob, "batch/v1", "Job", spec)
			if status == nil {
				delete(c.objects, shopJob)
				return
			}
			c.objects[shopJob]["status"] = status
		}
	}
	leftBehind := func(path, apiVersion, kind string) func(c *shopCluster) {
		return func(c *shopCluster) {
			c.add(path, apiVersion, kind, nil)
			c.app.drop(path)
		}
	}
	for name, prepare := range map[string]func(c *shopCluster){
		"nobody touched it": func(*shopCluster) {},
		"a normal form of the API server": func(c *shopCluster) {
			template := podTemplate("worker:1")
			template["spec"].(object)["containers"].([]any)[0].(object)["resources"] = object{
				"requests": object{"cpu": "1000m", "memory": "1024Mi"}}
			c.add(shopWorker, "apps/v1", "Deployment", object{"replicas": 1, "template": template})
		},
		"a variable, a sidecar and an annotation by hand": func(c *shopCluster) {
			c.byHand(shopDeployment, func(obj *unstructured.Unstructured) {
				containers(c, obj)[0]["env"] = []any{object{"name": "DEBUG", "value": "1"}}
				set(c, obj, append([]any{object{"name": "proxy", "image": "proxy:1"}}, containersAsAny(c, obj)...),
					"spec", "template", "spec", "containers")
				obj.SetAnnotations(map[string]string{"example.com/note": "by kim"})
			})
		},
		"a claim that the module no longer has": leftBehind(shopClaims+"/data", "v1", "PersistentVolumeClaim"),
		"a namespace that it no longer has":     leftBehind("/api/v1/namespaces/extra", "v1", "Namespace"),
		"a definition that it no longer has": leftBehind("/apis/apiextensions.k8s.io/v1/customresourcedefinitions/carts.example.com",
			"apiextensions.k8s.io/v1", "CustomResourceDefinition"),
		"a finished task": task(object{}, object{"conditions": []any{object{"type": "Complete", "status": "True"}}}),
		"a finished task that the cluster cleaned up": task(object{"ttlSecondsAfterFinished": 60}, nil),
	} {
		t.Run(name, func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerCLI)
			prepare(c)
			c.controller = then(c.applied)

			code, said := c.handoff(toController...)

			c.assertMoved(code, said)
			assert.NotEmpty(t, c.app.dryRuns, "the cluster was asked")
			for _, line := range checkLines(said) {
				assert.True(t, strings.HasPrefix(line, "[x] "), line)
			}
		})
	}
}

func containersAsAny(c *shopCluster, obj *unstructured.Unstructured) []any {
	list := containers(c, obj)
	all := make([]any, 0, len(list))
	for _, container := range list {
		all = append(all, container)
	}
	return all
}

// Whoever may read the objects and may not patch them can still move an
// instance, and sees what the build sets.
func TestHandoff_WithoutTheRightToSendADryRun(t *testing.T) {
	t.Run("nothing differs", func(t *testing.T) {
		c := newShopCluster(t, inventory.OwnerCLI)
		c.app.denied = true
		c.controller = then(c.applied)

		code, said := c.handoff(toController...)

		c.assertMoved(code, said)
		assert.Contains(t, said, "may not patch")
	})
	t.Run("scaled", func(t *testing.T) {
		c := newShopCluster(t, inventory.OwnerCLI)
		c.controller = then(c.applied)
		c.app.denied = true
		c.scaleByHand()

		code, said := c.handoff(toController...)

		c.assertRefused(code, said)
		assert.Contains(t, said, scaledTo3)
		assert.Contains(t, said, "may not patch")
	})
}

// The field of a Secret is named, its value is nowhere, in no form.
func TestHandoff_NeverPrintsTheValueOfASecret(t *testing.T) {
	const first, second = "Zmlyc3QtcGFzcw==", "c2Vjb25kLXBhc3M=" // first-pass, second-pass
	change := func(c *shopCluster) func(obj *unstructured.Unstructured) {
		return func(obj *unstructured.Unstructured) { set(c, obj, second, "data", "password") }
	}
	for name, prepare := range map[string]func(c *shopCluster){
		"changed by hand": func(c *shopCluster) { c.byHand(shopSecret, change(c)) },
		"without a dry run": func(c *shopCluster) {
			c.byHand(shopSecret, change(c))
			c.app.denied = true
		},
		"set by the files": func(c *shopCluster) { c.byFiles(shopSecret, change(c)) },
	} {
		t.Run(name, func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerCLI)
			c.controller = then(c.applied)
			secret := rendered(shopSecret, "v1", "Secret")
			secret["data"] = object{"password": first}
			c.addObject(shopSecret, secret)
			prepare(c)

			code, said := c.handoff(toController...)

			c.assertRefused(code, said)
			assert.Contains(t, said, "Secret/login")
			assert.Contains(t, said, ".data.password")
			for _, value := range []string{first, second, "first-pass", "second-pass"} {
				assert.NotContains(t, said, value)
			}
		})
	}
}

// The next apply of the CLI would bring these fields back, and the controller
// never would, so nothing accepts them.
func TestHandoff_FieldsOfTheFilesStopTheMove(t *testing.T) {
	for name, tc := range map[string]struct {
		prepare   func(c *shopCluster)
		says, not []string
	}{
		"a memory limit": {(*shopCluster).limitByFiles, []string{"Deployment/shop", memoryLimit}, []string{"64Mi"}},
		"another value": {func(c *shopCluster) {
			c.byFiles(shopDeployment, func(obj *unstructured.Unstructured) { containers(c, obj)[0]["image"] = "web:of-the-files" })
		}, []string{"Deployment/shop", `.spec.template.spec.containers[name="web"].image`}, []string{"web:of-the-files"}},
		"a whole object": {(*shopCluster).scalerByFiles, []string{"HorizontalPodAutoscaler/shop"}, nil},
		"beside a normal form": {func(c *shopCluster) {
			template := podTemplate("worker:1")
			template["spec"].(object)["containers"].([]any)[0].(object)["resources"] = object{"requests": object{"cpu": "1000m"}}
			c.add(shopWorker, "apps/v1", "Deployment", object{"replicas": 1, "template": template})
			c.limitByFiles()
		}, []string{memoryLimit}, []string{"Deployment/worker"}},
	} {
		t.Run(name, func(t *testing.T) {
			bothWays(t, tc.prepare, func(t *testing.T, c *shopCluster, code int, said string) {
				c.assertRefused(code, said)
				for _, s := range append(tc.says, "opm instance apply") {
					assert.Contains(t, said, s)
				}
				for _, s := range tc.not {
					assert.NotContains(t, said, s)
				}
			})
		})
	}
}

// --force accepts the one and not the other.
func TestHandoff_FieldsOfTheFilesAndAChangeByHand(t *testing.T) {
	bothWays(t, func(c *shopCluster) {
		c.limitByFiles()
		c.scaleByHand()
	}, func(t *testing.T, c *shopCluster, code int, said string) {
		c.assertRefused(code, said)
		assert.Equal(t, 1, strings.Count(said, memoryLimit), said)
		assert.Equal(t, 1, strings.Count(said, ".spec.replicas"), said)
		assert.Contains(t, said, scaledTo3)
	})
}

func TestHandoff_NamesTheMarkKeepFirst(t *testing.T) {
	c := newShopCluster(t, inventory.OwnerCLI)
	c.controller = then(c.applied)
	c.limitByFiles()
	c.byFiles(shopService, func(obj *unstructured.Unstructured) {
		obj.SetAnnotations(map[string]string{"opmodel.dev/keep": "true", "example.com/a": "b"})
	})

	code, said := c.handoff(toController...)

	c.assertRefused(code, said)
	keep := strings.Index(said, "opmodel.dev/keep")
	require.GreaterOrEqual(t, keep, 0, said)
	for _, other := range []string{memoryLimit, "example.com/a"} {
		at := strings.Index(said, other)
		require.GreaterOrEqual(t, at, 0, said)
		assert.Less(t, keep, at, said)
	}
}

// The last apply was this very build, so the files added nothing to it,
// whatever the managed fields say.
func TestHandoff_TheBuildIsTheLastApply(t *testing.T) {
	prepare := func(c *shopCluster) {
		c.limitByFiles()
		c.app.digest = "sha256:a"
	}
	t.Run("a difference", func(t *testing.T) {
		c := newShopCluster(t, inventory.OwnerCLI)
		c.controller = then(c.applied)
		prepare(c)

		code, said := c.handoff(toController...)

		c.assertRefused(code, said)
		assert.Contains(t, said, "--force")
	})
	t.Run("accepted", func(t *testing.T) {
		c := newShopCluster(t, inventory.OwnerCLI)
		prepare(c)
		c.controller = then(c.applied)

		code, said := c.handoff(forced...)

		c.assertMoved(code, said)
	})
}

// --force lifts none of these.
func TestHandoff_AMoveThatCannotEndWell(t *testing.T) {
	deployment := func(spec, status object) func(c *shopCluster) {
		return func(c *shopCluster) {
			c.objects[controllerPath]["spec"] = spec
			c.objects[controllerPath]["status"] = status
		}
	}
	for name, tc := range map[string]struct {
		prepare func(c *shopCluster)
		says    []string
	}{
		"the controller is scaled to zero": {deployment(object{"replicas": 0}, object{}),
			[]string{"kubectl -n opm-system scale deploy opm-controller-manager --replicas=1"}},
		"no pod of it is ready": {deployment(object{"replicas": 1}, object{}), []string{"opm-controller-manager", "ready"}},
		"no controller": {func(c *shopCluster) {
			delete(c.objects, controllerPath)
			delete(c.objects, platformPath)
		}, []string{"opm controller install"}},
		"no controller any more": {func(c *shopCluster) { delete(c.objects, controllerPath) }, []string{"opm controller install"}},
		"suspended":              {suspend, []string{"spec.suspend"}},
		"an apply that did not finish": {func(c *shopCluster) {
			delete(c.at("status"), "lastAppliedRenderDigest")
			delete(c.at("status"), "lastAppliedConfigDigest")
		}, []string{"did not finish", "opm instance apply"}},
	} {
		t.Run(name, func(t *testing.T) {
			bothWays(t, tc.prepare, func(t *testing.T, c *shopCluster, code int, said string) {
				c.assertRefused(code, said)
				for _, s := range tc.says {
					assert.Contains(t, said, s)
				}
			})
		})
	}
}

// Whoever has rights in one namespace only cannot see a controller.
func TestHandoff_MovesWhenNobodyCanTellWhetherAControllerRuns(t *testing.T) {
	c := newShopCluster(t, inventory.OwnerCLI)
	c.controller = then(c.applied)
	c.answer = func(_, path string) int {
		if path == controllerPath {
			return http.StatusForbidden
		}
		return 0
	}

	code, said := c.handoff(toController...)

	c.assertMoved(code, said)
	assert.Contains(t, said, "whether a controller runs")
}

func TestHandoff_AModuleFromLocalFiles(t *testing.T) {
	bothWays(t, fromLocal, func(t *testing.T, c *shopCluster, code int, said string) {
		c.assertRefused(code, said)
		assert.Contains(t, said, "publish")
		assert.Empty(t, c.app.asked, "nothing is built")
	})
}

// The code of a build that fails says whether anybody can tell: the registry
// does not have it or the values do not fit, or there was no answer.
func TestHandoff_AnAppThatCannotBeBuilt(t *testing.T) {
	for name, tc := range map[string]struct{ failure, code int }{
		"the registry does not have it": {opmexit.ExitNotFound, opmexit.ExitValidationError},
		"the values do not fit":         {opmexit.ExitValidationError, opmexit.ExitValidationError},
		"the registry does not answer":  {opmexit.ExitConnectivityError, opmexit.ExitConnectivityError},
		"the registry says no":          {opmexit.ExitPermissionDenied, opmexit.ExitPermissionDenied},
	} {
		t.Run(name, func(t *testing.T) {
			bothWays(t, func(c *shopCluster) {
				c.app.err = &opmexit.ExitError{Code: tc.failure, Err: errors.New("web_app v1.2.0: the reason of the build")}
			}, func(t *testing.T, c *shopCluster, code int, said string) {
				assert.Equal(t, tc.code, code, said)
				c.assertNothingWritten(said)
				assert.Contains(t, said, "the reason of the build")
			})
		})
	}
}

// The live app has its data on the claim of a claim template, and the build
// names another claim.
func TestHandoff_AnotherDisk(t *testing.T) {
	bothWays(t, func(c *shopCluster) {
		template := podTemplate("db:1")
		c.add(shopDatabase, "apps/v1", "StatefulSet", object{"serviceName": "db", "template": template,
			"volumeClaimTemplates": []any{object{"metadata": object{"name": "data"}}}})
		c.add(shopClaims+"/data-db-0", "v1", "PersistentVolumeClaim", nil)
		c.app.drop(shopClaims + "/data-db-0")

		moved := podTemplate("db:1")
		moved["spec"].(object)["volumes"] = []any{object{"name": "data", "persistentVolumeClaim": object{"claimName": "shop-db-data"}}}
		database := rendered(shopDatabase, "apps/v1", "StatefulSet")
		database["spec"] = object{"serviceName": "db", "template": moved}
		c.app.give(shopDatabase, database)
		c.app.give(shopClaims+"/shop-db-data", rendered(shopClaims+"/shop-db-data", "v1", "PersistentVolumeClaim"))
	}, func(t *testing.T, c *shopCluster, code int, said string) {
		c.assertRefused(code, said)
		for _, s := range []string{"another disk than the one that holds the data", "data-db-0", "shop-db-data"} {
			assert.Contains(t, said, s)
		}
	})
}

// A policy or a webhook denies one object of the app.
func TestHandoff_TheClusterRefusesAnObject(t *testing.T) {
	const reason = "services may have no port 80"
	for name, prepare := range map[string]func(c *shopCluster){
		"as not valid": func(c *shopCluster) { c.app.refuses = map[string]string{shopService: reason} },
		"by a policy": func(c *shopCluster) {
			c.answer = func(method, path string) int {
				if method == dryRunPatch && path == shopService {
					return http.StatusForbidden
				}
				return 0
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			bothWays(t, prepare, func(t *testing.T, c *shopCluster, code int, said string) {
				c.assertRefused(code, said)
				assert.Contains(t, said, "Service/shop-front")
				if c.answer == nil {
					assert.Contains(t, said, reason)
				} else {
					assert.Contains(t, said, "etcd or a policy said no")
				}
			})
		})
	}
}

// Git would write the owner back.
func TestHandoff_ToCLIWhatGitWrites(t *testing.T) {
	flux := func(c *shopCluster) {
		c.at("metadata", "labels")["kustomize.toolkit.fluxcd.io/name"] = "apps"
		c.at("metadata", "labels")["kustomize.toolkit.fluxcd.io/namespace"] = "flux-system"
	}
	argo := func(c *shopCluster) {
		c.annotate("argocd.argoproj.io/tracking-id", "apps:opmodel.dev/ModuleInstance:shop/shop")
	}
	for name, prepare := range map[string]func(c *shopCluster){"Flux": flux, "Argo CD": argo} {
		t.Run(name, func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerController)
			prepare(c)

			code, said := c.handoff("--to", "cli", "--force", "--timeout", "1s")

			c.assertRefused(code, said)
			assert.Contains(t, said, name)
			assert.Contains(t, said, "in Git")
			assert.Contains(t, said, "owner")
		})
	}
	t.Run("the CLI has it already", func(t *testing.T) {
		c := newShopCluster(t, inventory.OwnerCLI)
		flux(c)
		c.edit("metadata", object{"finalizers": []any{inventory.CleanupFinalizer}})
		c.letGo()

		code, said := c.handoff("--to", "cli", "--timeout", "30s")

		assert.Equal(t, 0, code, said)
		assert.Empty(t, c.finalizers(), "what an interrupted move left is finished")
	})
}

func TestHandoff_ToCLIAProvider(t *testing.T) {
	c := newShopCluster(t, inventory.OwnerController)
	c.addObject(shopProvider, rendered(shopProvider, "opmodel.dev/v1alpha1", "TransformerRegistration"))

	code, said := c.handoff("--to", "cli", "--force", "--timeout", "1s")

	c.assertRefused(code, said)
	assert.Contains(t, said, "shop-provider")
}

func TestHandoff_TheInstanceOfTheControllerStays(t *testing.T) {
	const path = "/apis/opmodel.dev/v1alpha1/namespaces/opm-system/moduleinstances/opm-controller"
	for to, owner := range map[string]string{"controller": inventory.OwnerCLI, "cli": inventory.OwnerController} {
		for name, more := range map[string][]string{"": nil, ", forced": {"--force"}, ", dry run": {"--dry-run"}} {
			t.Run("to "+to+name, func(t *testing.T) {
				c := newShopCluster(t, owner)
				suspend(c)
				own := clone(t, c.objects[shopPath])
				meta, ok := own["metadata"].(object)
				require.True(t, ok)
				meta["name"], meta["namespace"] = "opm-controller", "opm-system"
				c.objects[path] = own

				code, said := c.opm(append([]string{"instance", "handoff", "opm-controller", "-n", "opm-system", "--to", to, "--timeout", "1s"}, more...)...)

				c.assertRefused(code, said)
				assert.NotContains(t, said, "suspend", "no other check runs")
				assert.Empty(t, c.app.asked)
				assert.Empty(t, c.app.dryRuns)
			})
		}
	}
}

// The CLI never registers a provider, so the registration is missing before
// each move.
func TestHandoff_AProviderGoesToTheController(t *testing.T) {
	provider := func(t *testing.T) (c *shopCluster, registers func()) {
		c = newShopCluster(t, inventory.OwnerCLI)
		registration := rendered(shopProvider, "opmodel.dev/v1alpha1", "TransformerRegistration")
		c.app.give(shopProvider, registration)
		return c, func() {
			c.hold()
			c.addObject(shopProvider, registration)
		}
	}
	t.Run("it is registered", func(t *testing.T) {
		c, registers := provider(t)
		c.controller = then(registers, c.applied)

		code, said := c.handoff(toController...)

		c.assertMoved(code, said)
		assert.Contains(t, said, "shop-provider")
	})
	t.Run("the move fails after it", func(t *testing.T) {
		c, registers := provider(t)
		before := c.spec()
		c.controller = then(registers, c.stalled)

		code, said := c.handoff(toController...)

		c.assertTakenBack(before, code, said)
		assert.Regexp(t, "shop-provider.* stays|stays.*shop-provider", said)
	})
}

// The dry run says what the move does, and does nothing.
func TestHandoff_DryRunPromisesWhatTheMoveKeeps(t *testing.T) {
	deleted := func(c *shopCluster) {
		c.edit("metadata", object{"deletionTimestamp": "2027-01-01T00:00:00Z", "finalizers": []any{inventory.CleanupFinalizer}})
	}
	for name, tc := range map[string]struct {
		owner   string
		prepare func(c *shopCluster)
		args    []string
		code    int
	}{
		"to the controller":          {inventory.OwnerCLI, nil, toController, 0},
		"scaled by hand":             {inventory.OwnerCLI, (*shopCluster).scaleByHand, toController, 2},
		"scaled by hand, accepted":   {inventory.OwnerCLI, (*shopCluster).scaleByHand, forced, 0},
		"fields of the files":        {inventory.OwnerCLI, (*shopCluster).limitByFiles, forced, 2},
		"suspended":                  {inventory.OwnerCLI, suspend, toController, 2},
		"from local files":           {inventory.OwnerCLI, fromLocal, toController, 2},
		"being deleted":              {inventory.OwnerCLI, deleted, toController, 2},
		"there with another account": {inventory.OwnerController, nil, toController, 2},
		"to the CLI":                 {inventory.OwnerController, nil, []string{"--to", "cli", "--timeout", "30s"}, 0},
		"to the CLI, a provider": {inventory.OwnerController, func(c *shopCluster) {
			c.addObject(shopProvider, rendered(shopProvider, "opmodel.dev/v1alpha1", "TransformerRegistration"))
		}, []string{"--to", "cli", "--timeout", "30s"}, 2},
	} {
		t.Run(name, func(t *testing.T) {
			c := newShopCluster(t, tc.owner)
			if tc.prepare != nil {
				tc.prepare(c)
			}
			if tc.owner == inventory.OwnerCLI {
				c.controller = then(c.applied)
			} else {
				c.controller = then(c.letGo)
			}

			code, promised := c.handoff(append([]string{"--dry-run"}, tc.args...)...)

			assert.Equal(t, tc.code, code, promised)
			c.assertNothingWritten(promised)
			assert.Len(t, c.controller, 1, "the command waited for nothing")

			code, said := c.handoff(tc.args...)
			assert.Equal(t, tc.code, code, said)
			assert.Equal(t, checkLines(said), checkLines(promised))
		})
	}
}

func TestHandoff_DryRunWhenItIsThereAlready(t *testing.T) {
	for to, owner := range map[string]string{"controller": inventory.OwnerController, "cli": inventory.OwnerCLI} {
		t.Run(to, func(t *testing.T) {
			c := newShopCluster(t, owner)
			c.edit("metadata", object{"finalizers": []any{inventory.CleanupFinalizer}})
			c.edit("spec", nil) // the controller has not seen this generation

			start := time.Now()
			code, said := c.handoff("--to", to, "--dry-run", "--timeout", "30s")

			assert.Equal(t, 0, code, said)
			assert.Contains(t, said, "already")
			assert.Empty(t, c.writes, "the finalizer stays too")
			assert.Less(t, time.Since(start), 10*time.Second, "it does not wait")
			assert.Empty(t, c.app.asked)
		})
	}
}
