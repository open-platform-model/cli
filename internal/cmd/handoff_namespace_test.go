package cmd

import (
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
)

// What the command says that a delete of the instance does with its objects.
var (
	deleteLeaves    = regexp.MustCompile(`\bleaves (its|the) objects running\b`)
	deleteRemoves   = regexp.MustCompile(`\bremoves (its|the) objects\b`)
	deleteMayRemove = regexp.MustCompile(`\bmay remove (its|the) objects\b`)
)

// reportsPrune makes the controller one that knows the annotations of a
// namespace and reports status.prune.
func (c *shopCluster) reportsPrune() {
	c.controllerIs("v1.8.0")
	version := c.objects[instanceCRDPath]["spec"].(object)["versions"].([]any)[0].(object)
	schema := version["schema"].(object)["openAPIV3Schema"].(object)["properties"].(object)
	schema["status"].(object)["properties"].(object)["prune"] = object{"type": "object"}
}

// namespaceSays sets an annotation of the namespace shop.
func (c *shopCluster) namespaceSays(annotation, value string) {
	meta := c.objects[shopNamespace]["metadata"].(object)
	if meta["annotations"] == nil {
		meta["annotations"] = object{}
	}
	meta["annotations"].(object)[annotation] = value
}

func (c *shopCluster) namespaceSaysNothing() {
	delete(c.objects[shopNamespace]["metadata"].(object), "annotations")
}

// decides is an apply of the controller that reports what a delete does.
func (c *shopCluster) decides(value bool, from string) func() {
	return func() {
		c.edit("status", object{"prune": object{"value": value, "from": from}})
		c.applied()
	}
}

// suspendedByNamespace is what the controller reports in a suspended namespace.
func (c *shopCluster) suspendedByNamespace() {
	c.report("Ready", "False", "Suspended", "the namespace shop is suspended")
}

// movedSpecWith is movedSpec with another spec.prune; nil is none.
func movedSpecWith(prune any) object {
	spec := movedSpec()
	delete(spec, "prune")
	if prune != nil {
		spec["prune"] = prune
	}
	return spec
}

// aboutADelete is what said tells about a delete of the instance.
func aboutADelete(said string) string {
	_, after, _ := strings.Cut(said, "A delete of the instance")
	text, _, _ := strings.Cut(after, "Back: ")
	return text
}

func assertDelete(t *testing.T, want *regexp.Regexp, said string) {
	t.Helper()
	text := aboutADelete(said)
	for _, answer := range []*regexp.Regexp{deleteLeaves, deleteRemoves, deleteMayRemove} {
		assert.Equal(t, answer == want, answer.MatchString(text), "%s in %q of: %s", answer, text, said)
	}
}

// The person suspended the namespace, so this holds for a controller that does
// not know the annotation too: an upgrade of it would suspend the app at once.
func TestHandoff_ASuspendedNamespaceStopsTheMove(t *testing.T) {
	for _, version := range []string{"v1.8.0", "v1.6.1"} {
		for name, args := range map[string][]string{
			"without force": toController, "with force": forced, "a dry run": append([]string{"--dry-run"}, toController...),
		} {
			t.Run(version+", "+name, func(t *testing.T) {
				c := newShopCluster(t, inventory.OwnerCLI)
				c.controllerIs(version)
				c.namespaceSays(opmlabels.AnnotationSuspend, "true")
				c.scaleByHand()
				c.controller = then(c.applied)
				before := clone(t, c.objects[shopPath])

				code, said := c.handoff(args...)

				c.assertRefused(code, said)
				assert.Equal(t, before, clone(t, c.objects[shopPath]))
				for _, s := range []string{"namespace shop", opmlabels.AnnotationSuspend, "kubectl annotate namespace shop opmodel.dev/suspend-"} {
					assert.Contains(t, marked(said, "[ ]"), s, said)
				}
				for _, other := range []string{"[x] the controller runs", scaledTo3} {
					assert.Contains(t, said, other, "the other checks are shown as well")
				}
			})
		}
	}
}

// A typing error suspends, as it does for the controller.
func TestHandoff_ASuspendValueThatIsNotAllowed(t *testing.T) {
	for _, value := range []string{"ture", "True", ""} {
		t.Run("value "+value, func(t *testing.T) {
			bothWays(t, func(c *shopCluster) {
				c.reportsPrune()
				c.namespaceSays(opmlabels.AnnotationSuspend, value)
			}, func(t *testing.T, c *shopCluster, code int, said string) {
				c.assertRefused(code, said)
				for _, s := range []string{opmlabels.AnnotationSuspend, `"` + value + `"`, `"true"`, `"false"`} {
					assert.Contains(t, marked(said, "[ ]"), s, said)
				}
			})
		})
	}
}

func TestHandoff_ANamespaceThatSaysItIsNotSuspended(t *testing.T) {
	c := newShopCluster(t, inventory.OwnerCLI)
	c.reportsPrune()
	c.namespaceSays(opmlabels.AnnotationSuspend, "false")
	c.controller = then(c.decides(true, inventory.PruneFromSpec))

	code, said := c.handoff(toController...)

	c.assertMoved(code, said)
	assert.Empty(t, marked(said, "[!]"), said)
	assert.Empty(t, marked(said, "[ ]"), said)
}

// Whoever has rights in one namespace only may often not read the Namespace.
// The controller knows its annotations, and has the last word.
func TestHandoff_ACallerWhoMayNotReadTheNamespace(t *testing.T) {
	prepare := func(t *testing.T) *shopCluster {
		c := newShopCluster(t, inventory.OwnerCLI)
		c.reportsPrune()
		c.reading(shopNamespace, http.StatusForbidden)
		return c
	}
	assertWarns := func(t *testing.T, said string) {
		t.Helper()
		assert.Contains(t, marked(said, "[!]"), "namespace", said)
	}
	t.Run("it says nothing", func(t *testing.T) {
		c := prepare(t)
		c.controller = then(c.decides(true, inventory.PruneFromSpec))

		code, said := c.handoff(toController...)

		c.assertMoved(code, said)
		assertWarns(t, said)
		assertDelete(t, deleteRemoves, said)
	})
	t.Run("it protects its objects", func(t *testing.T) {
		c := prepare(t)
		c.namespaceSays(opmlabels.AnnotationPrune, "false")
		c.controller = then(c.decides(false, inventory.PruneFromNamespace))

		code, said := c.handoff(toController...)

		c.assertMoved(code, said)
		assertWarns(t, said)
		assertDelete(t, deleteLeaves, said)
		assert.Contains(t, aboutADelete(said), opmlabels.AnnotationPrune)
	})
	t.Run("it is suspended", func(t *testing.T) {
		c := prepare(t)
		c.namespaceSays(opmlabels.AnnotationSuspend, "true")
		before := c.spec()
		c.controller = then(c.progressing, c.suspendedByNamespace)

		code, said := c.handoff(toController...)

		c.assertTakenBack(before, code, said)
		assertWarns(t, said)
		assert.Contains(t, said, "the namespace shop is suspended")
	})
}

// A request that fails is no answer, and --force does not stand in for one.
func TestHandoff_TheReadOfTheNamespaceGetsNoAnswer(t *testing.T) {
	for name, tc := range map[string]struct{ failure, code int }{
		"no answer":                {cutOff, opmexit.ExitConnectivityError},
		"the cluster has an error": {http.StatusInternalServerError, opmexit.ExitGeneralError},
	} {
		t.Run(name, func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerCLI)
			c.reading(shopNamespace, tc.failure)
			c.controller = then(c.applied)

			code, said := c.handoff(forced...)

			assert.Equal(t, tc.code, code, said)
			c.assertNothingWritten(said)
			assert.Contains(t, marked(said, "[ ]"), "namespace", said)
		})
	}
}

func TestHandoff_TheNamespaceIsSuspendedDuringTheMove(t *testing.T) {
	c := newShopCluster(t, inventory.OwnerCLI)
	c.reportsPrune()
	before := c.spec()
	c.controller = then(c.progressing, func() {
		c.namespaceSays(opmlabels.AnnotationSuspend, "true")
		c.suspendedByNamespace()
	})

	start := time.Now()
	code, said := c.handoff(toController...)

	c.assertTakenBack(before, code, said)
	assert.Contains(t, said, "the namespace shop is suspended")
	assert.Less(t, time.Since(start), soon)
}

// An app can leave whatever the namespace says, and when nobody can read it.
func TestHandoff_OutOfANamespaceWithAnAnnotation(t *testing.T) {
	for name, prepare := range map[string]func(c *shopCluster){
		"suspended":                       func(c *shopCluster) { c.namespaceSays(opmlabels.AnnotationSuspend, "true") },
		"suspended by a wrong value":      func(c *shopCluster) { c.namespaceSays(opmlabels.AnnotationSuspend, "ture") },
		"its objects stay":                func(c *shopCluster) { c.namespaceSays(opmlabels.AnnotationPrune, "false") },
		"its objects go":                  func(c *shopCluster) { c.namespaceSays(opmlabels.AnnotationPrune, "true") },
		"the caller may not read it":      func(c *shopCluster) { c.reading(shopNamespace, http.StatusForbidden) },
		"the read of it ends in an error": func(c *shopCluster) { c.reading(shopNamespace, http.StatusInternalServerError) },
		"suspended, as it reported":       func(c *shopCluster) { c.namespaceSays(opmlabels.AnnotationSuspend, "true"); c.suspendedByNamespace() },
	} {
		t.Run(name, func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerController)
			c.reportsPrune()
			prepare(c)
			c.controller = then(c.silent, c.letGo)

			code, said := c.handoff("--to", "cli", "--timeout", "30s")

			assert.Equal(t, 0, code, said)
			assert.Equal(t, inventory.OwnerCLI, c.spec()["owner"])
			assert.Equal(t, []any{"example.com/keep-me"}, c.finalizers())
			c.assertOnlyTheRecordWritten()
		})
	}
}

func TestHandoff_OutOfANamespaceWhoseObjectsGoWithoutAController(t *testing.T) {
	c := newShopCluster(t, inventory.OwnerController)
	c.reportsPrune()
	c.namespaceSays(opmlabels.AnnotationPrune, "true")
	delete(c.objects, controllerPath)
	workload, service := clone(t, c.objects[shopDeployment]), clone(t, c.objects[shopService])

	code, said := c.handoff("--to", "cli")

	assert.Equal(t, 0, code, said)
	assert.Equal(t, inventory.OwnerCLI, c.spec()["owner"])
	c.assertOnlyTheRecordWritten()
	assert.Equal(t, workload, clone(t, c.objects[shopDeployment]))
	assert.Equal(t, service, clone(t, c.objects[shopService]))
}

// The namespace has said already what a delete does. What the instance says
// stays as well.
func TestHandoff_TheMoveLeavesPruneToTheNamespace(t *testing.T) {
	for name, tc := range map[string]struct {
		mark  string
		prune any
	}{
		"it says yes":                          {"true", nil},
		"it says no":                           {"false", nil},
		"it has a wrong value":                 {"ture", nil},
		"it says no, and the instance yes":     {"false", true},
		"it says yes, and the instance no":     {"true", false},
		"a wrong value, and the instance says": {"ture", true},
	} {
		t.Run(name, func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerCLI)
			c.reportsPrune()
			c.namespaceSays(opmlabels.AnnotationPrune, tc.mark)
			if tc.prune != nil {
				c.edit("spec", object{"prune": tc.prune})
			}
			c.controller = then(c.applied)

			code, said := c.handoff(toController...)

			assert.Equal(t, 0, code, said)
			assert.Equal(t, movedSpecWith(tc.prune), c.spec())
			require.Len(t, c.writes, 1, said)
			assert.Equal(t, object{"owner": "controller", "serviceAccountName": "shop-applier"}, c.writes[0].body["spec"])
		})
	}
}

// The way back of a move that did not set spec.prune sets none either.
func TestHandoff_AFailedMoveInAProtectedNamespace(t *testing.T) {
	c := newShopCluster(t, inventory.OwnerCLI)
	c.reportsPrune()
	c.namespaceSays(opmlabels.AnnotationPrune, "false")
	before := c.spec()
	c.controller = then(c.progressing, c.stalled)

	code, said := c.handoff(toController...)

	c.assertTakenBack(before, code, said)
}

func TestHandoff_TheRightToDeleteInANamespaceWithAnAnnotation(t *testing.T) {
	prepare := func(t *testing.T, mark string, spec object) *shopCluster {
		c := newRightsCluster(t)
		c.reportsPrune()
		c.namespaceSays(opmlabels.AnnotationPrune, mark)
		c.edit("spec", spec)
		c.allow(shopApplier, "shop", may(except(six, "delete"), deployments, "services")...)
		return c
	}
	for name, spec := range map[string]object{"prune not set": nil, "prune on": {"prune": true}} {
		for _, mark := range []string{"false", "ture"} {
			t.Run(name+", the objects stay by "+mark, func(t *testing.T) {
				c := prepare(t, mark, spec)

				code, file, said := c.handoffRights(toController...)

				assert.Equal(t, 0, code, said)
				assert.Equal(t, inventory.OwnerController, c.spec()["owner"])
				assertMissing(t, marked(said, "[!]"), deployments, "delete")
				assert.NotEmpty(t, file, "the warning names a repair")
			})
		}
		t.Run(name+", the objects go", func(t *testing.T) {
			c := prepare(t, "true", spec)

			file, said := c.refusedRights(toController...)

			assertMissing(t, marked(said, "[ ]"), deployments, "delete")
			c.assertGives(file, toController...)
		})
	}
	t.Run("the caller may not read the namespace", func(t *testing.T) {
		c := prepare(t, "false", nil)
		c.reading(shopNamespace, http.StatusForbidden)

		_, said := c.refusedRights(toController...)

		assertMissing(t, marked(said, "[ ]"), deployments, "delete")
	})
}

func TestHandoff_WhatTheModuleNoLongerHasInANamespaceWithAnAnnotation(t *testing.T) {
	prepare := func(t *testing.T, mark string, spec object) *shopCluster {
		c := newShopCluster(t, inventory.OwnerCLI)
		c.reportsPrune()
		c.namespaceSays(opmlabels.AnnotationPrune, mark)
		c.edit("spec", spec)
		c.addSettings(object{"MODE": "fast"})
		c.app.drop(shopSettings)
		c.controller = then(c.applied)
		return c
	}
	for name, spec := range map[string]object{"prune not set": nil, "prune on": {"prune": true}} {
		for _, mark := range []string{"false", "ture"} {
			t.Run(name+", the objects stay by "+mark, func(t *testing.T) {
				c := prepare(t, mark, spec)

				code, said := c.handoff(toController...)

				assert.Equal(t, 0, code, said)
				assert.Equal(t, movedSpecWith(spec["prune"]), c.spec())
				assert.NotContains(t, said, "would delete it")
			})
		}
		t.Run(name+", the objects go", func(t *testing.T) {
			c := prepare(t, "true", spec)

			code, said := c.handoff(toController...)

			c.assertRefused(code, said)
			assert.Contains(t, said, "ConfigMap/settings  the controller would delete it")
		})
	}
}

// The controller writes its answer about a delete a moment after its success.
func TestHandoff_WaitsForTheAnswerAboutADelete(t *testing.T) {
	c := newShopCluster(t, inventory.OwnerCLI)
	c.reportsPrune()
	c.namespaceSays(opmlabels.AnnotationPrune, "true")
	c.controller = then(c.applied, c.silent, c.decides(true, inventory.PruneFromNamespace))

	code, said := c.handoff(toController...)

	assert.Equal(t, 0, code, said)
	assert.Regexp(t, deleteRemoves, aboutADelete(said))
	assert.Empty(t, c.controller)
}

// A controller that is older than the annotation follows spec.prune alone, so
// what it deletes is shown before.
func TestHandoff_AnOldControllerDoesNotFollowTheNamespace(t *testing.T) {
	for version, tc := range map[string]struct {
		prune   any
		deletes bool
	}{"v1.7.0": {true, true}, "": {true, true}, "v1.7.1": {nil, false}, "v1.8.0": {true, false}} {
		t.Run("controller "+version, func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerCLI)
			c.controllerIs(version)
			c.namespaceSays(opmlabels.AnnotationPrune, "false")
			if tc.prune != nil {
				c.edit("spec", object{"prune": tc.prune})
			}
			c.addSettings(object{"MODE": "fast"})
			c.app.drop(shopSettings)
			c.controller = then(c.applied)

			code, said := c.handoff(toController...)

			if tc.deletes {
				c.assertRefused(code, said)
				assert.Contains(t, said, "ConfigMap/settings  the controller would delete it")
				return
			}
			assert.Equal(t, 0, code, said)
			assert.NotContains(t, said, "would delete it")
		})
	}
}

// The end of a move says what a delete will do and what decides it. What the
// controller has not looked at is no promise.
func TestHandoff_SaysWhatDecidesADelete(t *testing.T) {
	const yes, no, wrong = "true", "false", "ture"
	annotation := []string{opmlabels.AnnotationPrune, "namespace shop"}
	namespace, spec, byDefault := inventory.PruneFromNamespace, inventory.PruneFromSpec, inventory.PruneFromDefault
	for name, tc := range map[string]struct {
		// mark is the annotation before the move; empty is none.
		mark  string
		prune any
		// old is a controller without status.prune.
		old  bool
		step func(c *shopCluster)
		want *regexp.Regexp
		says []string
	}{
		"the namespace protects": {mark: no,
			step: func(c *shopCluster) { c.decides(false, namespace)() }, want: deleteLeaves, says: annotation},
		"the namespace protects what the instance would delete": {mark: no, prune: true,
			step: func(c *shopCluster) { c.decides(false, namespace)() }, want: deleteLeaves, says: annotation},
		"the namespace protects by a wrong value": {mark: wrong,
			step: func(c *shopCluster) { c.decides(false, namespace)() }, want: deleteLeaves, says: annotation},
		"the namespace says that they go": {mark: yes,
			step: func(c *shopCluster) { c.decides(true, namespace)() }, want: deleteRemoves, says: annotation},
		"the instance says that they go": {
			step: func(c *shopCluster) { c.decides(true, spec)() }, want: deleteRemoves, says: []string{"spec.prune"}},
		"the instance says that they stay": {mark: yes, prune: false,
			step: func(c *shopCluster) { c.decides(false, spec)() }, want: deleteLeaves, says: []string{"spec.prune"}},
		"the default, after the annotation was taken off": {mark: no,
			step: func(c *shopCluster) { c.namespaceSaysNothing(); c.decides(false, byDefault)() },
			want: deleteLeaves, says: []string{"default"}},
		"the default deletes, after the annotation was taken off": {mark: yes,
			step: func(c *shopCluster) { c.namespaceSaysNothing(); c.decides(true, byDefault)() },
			want: deleteRemoves, says: []string{"default"}},

		"the controller says it a moment later": {
			step: func(c *shopCluster) { c.applied(); c.controller = then(c.applied, c.decides(true, spec)) },
			want: deleteRemoves, says: []string{"spec.prune"}},
		"the controller has not said it": {step: (*shopCluster).applied,
			want: deleteMayRemove, says: []string{"not looked at the last change"}},
		"the controller has not said it, and the namespace protects": {mark: no, step: (*shopCluster).applied,
			want: deleteMayRemove, says: []string{"not looked at the last change"}},
		"the controller has not said it, and the instance keeps": {prune: false, step: (*shopCluster).applied,
			want: deleteLeaves, says: []string{"spec.prune"}},

		"the annotation changed to yes": {mark: no,
			step: func(c *shopCluster) {
				c.decides(false, namespace)()
				c.namespaceSays(opmlabels.AnnotationPrune, yes)
			}, want: deleteMayRemove},
		"the annotation changed to no": {mark: yes,
			step: func(c *shopCluster) {
				c.decides(true, namespace)()
				c.namespaceSays(opmlabels.AnnotationPrune, no)
			}, want: deleteMayRemove},
		"the annotation was taken off": {mark: no,
			step: func(c *shopCluster) { c.decides(false, namespace)(); c.namespaceSaysNothing() }, want: deleteMayRemove},
		"the annotation was set": {
			step: func(c *shopCluster) {
				c.decides(true, spec)()
				c.namespaceSays(opmlabels.AnnotationPrune, no)
			}, want: deleteMayRemove},

		"an older controller, the namespace says yes": {mark: yes, old: true, step: (*shopCluster).applied,
			want: deleteLeaves, says: []string{"spec.prune is not set"}},
		"an older controller, nobody said anything": {old: true, step: (*shopCluster).applied,
			want: deleteRemoves, says: []string{"spec.prune"}},
	} {
		t.Run(name, func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerCLI)
			if !tc.old {
				c.reportsPrune()
			}
			if tc.mark != "" {
				c.namespaceSays(opmlabels.AnnotationPrune, tc.mark)
			}
			if tc.prune != nil {
				c.edit("spec", object{"prune": tc.prune})
			}
			c.controller = then(c.progressing, func() { tc.step(c) })

			code, said := c.handoff(toController...)

			assert.Equal(t, 0, code, said)
			assertDelete(t, tc.want, said)
			for _, s := range tc.says {
				assert.Contains(t, aboutADelete(said), s, said)
			}
		})
	}
}

func TestHandoff_SaysWhatDecidesADeleteWhenItIsThereAlready(t *testing.T) {
	c := newShopCluster(t, inventory.OwnerController)
	c.reportsPrune()
	c.namespaceSays(opmlabels.AnnotationPrune, "false")
	c.edit("spec", object{"prune": true})
	c.decides(false, inventory.PruneFromNamespace)()

	code, said := c.handoff("--to", "controller", "--timeout", "30s")

	assert.Equal(t, 0, code, said)
	assertDelete(t, deleteLeaves, said)
	assert.Contains(t, aboutADelete(said), opmlabels.AnnotationPrune)
	assert.Empty(t, c.writes)
}

// The move is done by then. What the controller reported still counts.
func TestHandoff_TheNamespaceCannotBeReadAfterTheMove(t *testing.T) {
	for name, failure := range map[string]int{"denied": http.StatusForbidden, "an error": http.StatusInternalServerError} {
		t.Run(name, func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerCLI)
			c.reportsPrune()
			c.namespaceSays(opmlabels.AnnotationPrune, "false")
			c.answer = func(_, path string) int {
				if path == shopNamespace && len(c.writes) > 0 {
					return failure
				}
				return 0
			}
			c.controller = then(c.decides(false, inventory.PruneFromNamespace))

			code, said := c.handoff(toController...)

			assert.Equal(t, 0, code, said)
			assert.Equal(t, movedSpecWith(nil), c.spec())
			assertDelete(t, deleteLeaves, said)
		})
	}
}

// A delete leaves what is marked, so the answer for the other objects is not
// the whole one.
func TestHandoff_SaysThatADeleteLeavesAMarkedObject(t *testing.T) {
	stays := regexp.MustCompile(`(?i)\b(stays?|keeps?|kept)\b`)
	mark := regexp.MustCompile(`(?i)\bmarked\b|opmodel\.dev/keep`)
	for name, keep := range map[string]string{"one is marked": "true", "none is marked": ""} {
		t.Run(name, func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerCLI)
			c.reportsPrune()
			c.settingsWith(keep)
			c.controller = then(c.decides(true, inventory.PruneFromSpec))

			code, said := c.handoff(toController...)

			c.assertMoved(code, said)
			assertDelete(t, deleteRemoves, said)
			if keep == "" {
				assert.NotRegexp(t, mark, aboutADelete(said))
				return
			}
			assert.Regexp(t, mark, aboutADelete(said))
			assert.Regexp(t, stays, aboutADelete(said))
		})
	}
}
