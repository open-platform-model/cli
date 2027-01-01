package cmd

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	"github.com/open-platform-model/cli/internal/inventory"
)

const (
	keepPath     = ".metadata.annotations.opmodel.dev/keep"
	settingsMark = "ConfigMap/settings  " + keepPath

	shopData       = shopClaims + "/data"
	shopDefinition = "/apis/apiextensions.k8s.io/v1/customresourcedefinitions/carts.example.com"
)

// brief and briefForced are the move to the controller, which gives up after a
// short time.
var (
	brief       = []string{"--to", "controller", "--service-account", "shop-applier", "--timeout", "3s"}
	briefForced = append([]string{"--force"}, brief...)
)

// controllerIs sets the version that the controller reports; empty is none.
func (c *shopCluster) controllerIs(version string) {
	c.objects[platformPath]["status"] = object{}
	if version != "" {
		c.objects[platformPath]["status"] = object{"controllerVersion": version}
	}
}

// settingsWith adds the ConfigMap "settings", to which the module gives the
// keep annotation with the value keep; empty is without one.
func (c *shopCluster) settingsWith(keep string) {
	settings := rendered(shopSettings, "v1", "ConfigMap")
	settings["data"] = object{"MODE": "fast"}
	if keep != "" {
		settings["metadata"].(object)["annotations"] = object{opmlabels.AnnotationKeep: keep}
	}
	c.addObject(shopSettings, settings)
}

func keepIt(obj *unstructured.Unstructured) {
	obj.SetAnnotations(map[string]string{opmlabels.AnnotationKeep: "true"})
}

// markOf is the keep annotation of the object at path in the cluster.
func (c *shopCluster) markOf(path string) string {
	return c.unstructured(c.objects[path]).GetAnnotations()[opmlabels.AnnotationKeep]
}

// leftOut is an apply that reports success and takes the objects at paths off
// the list of the instance. It writes nothing to them.
func (c *shopCluster) leftOut(paths ...string) {
	gone := make([]string, 0, len(paths))
	for _, path := range paths {
		obj := c.unstructured(c.objects[path])
		gone = append(gone, obj.GetKind()+"/"+obj.GetName())
	}
	c.recordEntries(slices.DeleteFunc(slices.Clone(c.entries()), func(e any) bool {
		entry, ok := e.(object)
		return ok && slices.Contains(gone, fmt.Sprintf("%s/%s", entry["kind"], entry["name"]))
	})...)
	c.appliedBut(paths...)
}

// warnings are the checks in said that only warn, each with its lines.
func warnings(said string) string {
	var found []string
	warns := false
	for line := range strings.Lines(said) {
		switch {
		case strings.Contains(line, "[!] "):
			warns = true
		case strings.Contains(line, "[x] "), strings.Contains(line, "[ ] "), !strings.Contains(line, "      "):
			warns = false
		}
		if warns {
			found = append(found, line)
		}
	}
	return strings.Join(found, "")
}

// The controller leaves a mark that somebody set by hand, whatever the module
// says, so the move loses nothing.
func TestHandoff_AMarkSetByHandIsNoDifference(t *testing.T) {
	for name, tc := range map[string]struct {
		module string
		denied bool
	}{
		"the module says false":                 {module: "false"},
		"the module has a wrong value":          {module: "ture"},
		"the module has none":                   {module: ""},
		"without the right to send a dry run":   {module: "false", denied: true},
		"the module keeps it by the same value": {module: "true"},
	} {
		t.Run(name, func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerCLI)
			c.controllerIs("v1.8.0")
			c.settingsWith(tc.module)
			c.byHand(shopSettings, keepIt)
			c.app.denied = tc.denied
			c.controller = then(c.applied)

			code, said := c.handoff(brief...)

			c.assertMoved(code, said)
			assert.NotContains(t, said, keepPath)
			c.assertOnlyTheRecordWritten()
			assert.Equal(t, "true", c.markOf(shopSettings))
		})
	}
}

// What else changed on the same object is still a difference.
func TestHandoff_AnotherChangeBesideAMarkSetByHand(t *testing.T) {
	c := newShopCluster(t, inventory.OwnerCLI)
	c.controllerIs("v1.8.0")
	c.settingsWith("false")
	c.byHand(shopSettings, func(obj *unstructured.Unstructured) {
		keepIt(obj)
		set(c, obj, "slow", "data", "MODE")
	})
	c.controller = then(c.applied)

	code, said := c.handoff(brief...)

	c.assertRefused(code, said)
	assert.Contains(t, said, ".data.MODE  slow -> fast")
	assert.NotContains(t, said, keepPath)
}

// A controller that does not know the mark writes the value of the module over
// it, and a delete then takes the object.
func TestHandoff_AnOldControllerWritesOverAMarkSetByHand(t *testing.T) {
	old := func(t *testing.T) *shopCluster {
		c := newShopCluster(t, inventory.OwnerCLI)
		c.controllerIs("v1.6.1")
		c.settingsWith("false")
		c.byHand(shopSettings, keepIt)
		c.controller = then(c.applied)
		return c
	}
	t.Run("without force", func(t *testing.T) {
		c := old(t)

		code, said := c.handoff(brief...)

		c.assertRefused(code, said)
		assert.Contains(t, said, settingsMark+"  true -> false")
		assert.Contains(t, said, "--force")
	})
	t.Run("with force", func(t *testing.T) {
		c := old(t)

		code, said := c.handoff(briefForced...)

		c.assertMoved(code, said)
		assert.Contains(t, said, settingsMark+"  true -> false")
		assert.Contains(t, said, "accepted")
	})
}

// The module no longer has the object. The controller keeps it for its mark,
// whoever set that, and takes it off its list, so nobody looks after it then.
func TestHandoff_AMarkedObjectThatTheModuleNoLongerHas(t *testing.T) {
	for name, tc := range map[string]struct {
		path    string
		prepare func(c *shopCluster)
	}{
		"marked by hand": {shopSettings, func(c *shopCluster) {
			c.settingsWith("")
			c.byHand(shopSettings, keepIt)
		}},
		"marked by an earlier version of the module": {shopSettings, func(c *shopCluster) { c.settingsWith("true") }},
		"a claim, and the cluster may delete claims": {shopData, func(c *shopCluster) {
			c.edit("spec", object{"dataPolicy": "Delete"})
			c.add(shopData, "v1", "PersistentVolumeClaim", nil)
			c.byHand(shopData, keepIt)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerCLI)
			c.controllerIs("v1.8.0")
			tc.prepare(c)
			c.app.drop(tc.path)
			c.controller = then(func() { c.leftOut(tc.path) })
			kind, name := c.unstructured(c.objects[tc.path]).GetKind(), c.unstructured(c.objects[tc.path]).GetName()

			code, promised := c.handoff(append([]string{"--dry-run"}, brief...)...)
			assert.Equal(t, 0, code, promised)
			c.assertNothingWritten(promised)

			code, said := c.handoff(brief...)

			assert.Equal(t, 0, code, said)
			assert.Equal(t, inventory.OwnerController, c.spec()["owner"])
			for _, out := range []string{promised, said} {
				assert.NotContains(t, out, "would delete it")
				warning := warnings(out)
				assert.Contains(t, warning, kind+"/"+name, out)
				assert.Regexp(t, `(?i)\b(stays?|keeps?|kept)\b`, warning)
				assert.Regexp(t, `(?i)\b(track|tracks|tracked)\b`, warning)
			}
			assert.Equal(t, opmlabels.ManagedByCLI, c.unstructured(c.objects[tc.path]).GetLabels()[opmlabels.ManagedBy],
				"the controller wrote nothing to it")
		})
	}
}

// Nobody knows that an unknown controller keeps the object, and an old one
// does not.
func TestHandoff_AnOldControllerDeletesAMarkedObject(t *testing.T) {
	for name, version := range map[string]string{"an old one": "v1.6.1", "no version": ""} {
		for how, args := range map[string][]string{"without force": brief, "with force": briefForced} {
			t.Run(name+", "+how, func(t *testing.T) {
				c := newShopCluster(t, inventory.OwnerCLI)
				c.controllerIs(version)
				c.settingsWith("")
				c.byHand(shopSettings, keepIt)
				c.app.drop(shopSettings)
				c.controller = then(func() {
					c.leftOut(shopSettings)
					delete(c.objects, shopSettings)
				})

				code, said := c.handoff(args...)

				assert.Contains(t, said, "ConfigMap/settings  the controller would delete it")
				if how == "with force" {
					c.assertMoved(code, said)
					assert.Contains(t, said, "accepted")
					return
				}
				c.assertRefused(code, said)
				assert.Contains(t, said, "--force")
			})
		}
	}
}

// Only the CLI holds the mark, so the apply of the controller takes it off.
// Nothing accepts that.
func TestHandoff_AMarkOfTheFilesStopsTheMove(t *testing.T) {
	for _, version := range []string{"v1.8.0", "v1.6.1"} {
		for name, module := range map[string]string{"the module sets none": "", "the module says false": "false"} {
			t.Run(version+", "+name, func(t *testing.T) {
				bothWays(t, func(c *shopCluster) {
					c.controllerIs(version)
					c.limitByFiles()
					c.settingsWith(module)
					c.byFiles(shopSettings, keepIt)
				}, func(t *testing.T, c *shopCluster, code int, said string) {
					c.assertRefused(code, said)
					assert.Equal(t, 1, strings.Count(said, settingsMark), said)
					assert.Less(t, strings.Index(said, settingsMark), strings.Index(said, memoryLimit), "the mark comes first: %s", said)
				})
			})
		}
	}
}

// The mark stays without the files, because somebody else holds it too.
func TestHandoff_AMarkOfTheFilesThatSomebodyAlsoSetByHand(t *testing.T) {
	both := func(c *shopCluster, module string) {
		c.controllerIs("v1.8.0")
		c.settingsWith(module)
		c.byHand(shopSettings, keepIt)
		c.byFiles(shopSettings, keepIt)
	}
	for name, module := range map[string]string{"the module sets none": "", "the module says false": "false"} {
		t.Run(name, func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerCLI)
			both(c, module)
			c.controller = then(c.applied)

			code, said := c.handoff(brief...)

			c.assertMoved(code, said)
			assert.NotContains(t, said, keepPath)
			c.assertOnlyTheRecordWritten()
			assert.Equal(t, "true", c.markOf(shopSettings))
		})
		t.Run(name+", beside a limit of the files", func(t *testing.T) {
			bothWays(t, func(c *shopCluster) {
				both(c, module)
				c.limitByFiles()
			}, func(t *testing.T, c *shopCluster, code int, said string) {
				c.assertRefused(code, said)
				assert.Contains(t, said, memoryLimit)
				assert.NotContains(t, said, keepPath)
			})
		})
	}
}

// An object that only the files bring is refused as a whole, marked or not:
// the next apply of the files would bring it back.
func TestHandoff_AMarkedObjectThatOnlyTheFilesBring(t *testing.T) {
	bothWays(t, func(c *shopCluster) {
		c.controllerIs("v1.8.0")
		c.scalerByFiles()
		c.byHand(shopScaler, keepIt)
	}, func(t *testing.T, c *shopCluster, code int, said string) {
		c.assertRefused(code, said)
		assert.Contains(t, said, "HorizontalPodAutoscaler/shop")
	})
}

// The controller writes nothing to what it takes off its list, so these
// objects name the CLI for ever.
func TestHandoff_DoesNotWaitForWhatTheControllerLeavesOut(t *testing.T) {
	for name, tc := range map[string]struct{ path, apiVersion, kind string }{
		"a claim":      {shopData, "v1", "PersistentVolumeClaim"},
		"a definition": {shopDefinition, "apiextensions.k8s.io/v1", "CustomResourceDefinition"},
	} {
		t.Run(name, func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerCLI)
			c.add(tc.path, tc.apiVersion, tc.kind, nil)
			c.app.drop(tc.path)
			c.controller = then(c.progressing, func() { c.leftOut(tc.path) })

			code, said := c.handoff(brief...)

			c.assertMoved(code, said)
			assert.Empty(t, c.controller)
		})
	}
}

// The list decides for each object: one that it has is still waited for.
func TestHandoff_WaitsForTheObjectsThatTheControllerLists(t *testing.T) {
	c := newShopCluster(t, inventory.OwnerCLI)
	c.add(shopData, "v1", "PersistentVolumeClaim", nil)
	c.app.drop(shopData)
	c.controller = then(c.progressing, func() {
		c.leftOut(shopData)
		c.objects[shopService]["metadata"].(object)["labels"].(object)[opmlabels.ManagedBy] = opmlabels.ManagedByCLI
	}, c.silent, func() { c.appliedBut(shopData) })

	code, said := c.handoff("--to", "controller", "--service-account", "shop-applier", "--timeout", "10s")

	c.assertMoved(code, said)
	assert.Empty(t, c.controller, "the command waited until the Service named the controller")
}
