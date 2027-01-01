package cmd

import (
	"maps"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	cmdinstance "github.com/open-platform-model/cli/internal/cmd/instance"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/workflow/handoff"
)

const (
	shopJob = "/apis/batch/v1/namespaces/shop/jobs/migrate"

	// itsBack and givenAway are the first words of the two ends of a move.
	itsBack   = "The CLI looks after shop again"
	givenAway = "The controller looks after shop now"
)

// soon is far below the 30 seconds of --timeout in these tests, and far above
// what the steps of the controller take.
const soon = 20 * time.Second

// waits makes a wait of the command as short as a test needs it.
func waits(t *testing.T, wait *time.Duration, d time.Duration) {
	t.Helper()
	was := *wait
	*wait = d
	t.Cleanup(func() { *wait = was })
}

// assertTakenBack asserts that a failed move left the instance as it was, with
// the spec of want, and that the command says so.
func (c *shopCluster) assertTakenBack(want object, code int, said string) {
	c.t.Helper()
	assert.Equal(c.t, opmexit.ExitGeneralError, code, said)
	assert.Equal(c.t, want, c.spec())
	assert.NotContains(c.t, c.finalizers(), inventory.CleanupFinalizer)
	assert.Contains(c.t, said, itsBack)
	assert.NotContains(c.t, said, givenAway)
	c.assertOnlyTheRecordWritten()
}

// The limits that the other tests make shorter.
func TestHandoff_HowLongTheWayBackMayTake(t *testing.T) {
	assert.Equal(t, time.Minute, handoff.LetGoWait)
	assert.GreaterOrEqual(t, handoff.ReturnWait, 20*time.Second)
	assert.Equal(t, 15*time.Second, inventory.HandoverBlindWait)
	assert.Equal(t, 3*time.Second, cmdinstance.PruneAnswerWait)
}

// Whatever makes the move fail, the instance is as it was before, and the
// reason is the controller's own.
func TestHandoff_AFailedMoveIsTakenBack(t *testing.T) {
	for name, tc := range map[string]struct {
		before, step func(c *shopCluster)
		timeout      string
		says         []string
	}{
		"the controller gives up": {step: (*shopCluster).stalled, says: []string{"ResolutionFailed", "no version v1.2.0 of web_app"}},
		"an old success, then it gives up": {
			before: func(c *shopCluster) { c.report("Ready", "True", "ReconciliationSucceeded", "applied") },
			step:   (*shopCluster).stalled, says: []string{"ResolutionFailed"},
		},
		"suspended": {step: func(c *shopCluster) { c.report("Ready", "False", "Suspended", "spec.suspend is set") },
			says: []string{"Suspended", "spec.suspend is set"}},
		"an account that may only read": {step: (*shopCluster).mayOnlyRead, says: []string{"deployments.apps shop is forbidden"}},
		"the time is up":                {step: (*shopCluster).retrying, timeout: "2s", says: []string{"ApplyFailed", "services is forbidden"}},
	} {
		t.Run(name, func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerCLI)
			if tc.before != nil {
				tc.before(c)
			}
			before := c.spec()
			c.controller = then(c.silent, c.progressing, func() { tc.step(c) })
			timeout := tc.timeout
			if timeout == "" {
				timeout = "30s"
			}

			start := time.Now()
			code, said := c.handoff("--to", "controller", "--service-account", "shop-applier", "--timeout", timeout)

			c.assertTakenBack(before, code, said)
			for _, s := range tc.says {
				assert.Contains(t, said, s)
			}
			assert.Less(t, time.Since(start), soon)
			assert.Empty(t, c.controller, "the controller has let go")
		})
	}
}

// The three fields go back in one request, so that nobody sees a half done
// way back. A field that was absent is null, which removes it.
func TestHandoff_TheReturnIsOneWrite(t *testing.T) {
	c := newShopCluster(t, inventory.OwnerCLI)
	c.controller = then(c.progressing, c.stalled)

	code, said := c.handoff(toController...)

	assert.Equal(t, opmexit.ExitGeneralError, code, said)
	require.Len(t, c.writes, 3, "the move, its return and the finalizer: %s", said)
	back := c.writes[1]
	assert.Equal(t, "application/merge-patch+json", back.contentType)
	assert.Equal(t, "opm-cli", back.fieldManager)
	assert.Equal(t, object{"owner": "cli", "serviceAccountName": nil, "prune": nil}, back.body["spec"])
	assert.Equal(t, object{"resourceVersion": back.before["metadata"].(object)["resourceVersion"]}, back.body["metadata"])
	conditions := c.writes[2].before["status"].(object)["conditions"].([]any)
	reasons := make([]any, 0, len(conditions))
	for _, condition := range conditions {
		reasons = append(reasons, condition.(object)["reason"])
	}
	assert.Contains(t, reasons, "ManagedExternally", "the finalizer goes after the controller has let go")
}

func TestHandoff_TheReturnGivesBackWhatTheInstanceSaid(t *testing.T) {
	for name, has := range map[string]object{
		"nothing":               nil,
		"another account":       {"serviceAccountName": "old-applier"},
		"the same account":      {"serviceAccountName": "shop-applier"},
		"prune is off":          {"prune": false},
		"prune is on":           {"prune": true},
		"an account, prune off": {"serviceAccountName": "old-applier", "prune": false},
		"other fields":          {"dataPolicy": "Delete", "rollout": object{"wait": true}},
	} {
		t.Run(name, func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerCLI)
			c.edit("spec", has)
			c.edit("metadata", object{"finalizers": []any{"example.com/keep-me"}})
			before := c.spec()
			c.controller = then(c.progressing, c.stalled)

			code, said := c.handoff(toController...)

			c.assertTakenBack(before, code, said)
			assert.Equal(t, []any{"example.com/keep-me"}, c.finalizers())
		})
	}
}

// A change of anything else is somebody's work, and stays.
func TestHandoff_TheReturnLeavesAChangeInTheMeantime(t *testing.T) {
	for name, change := range map[string]object{
		"the values": {"values": object{"replicas": 5.0}},
		"the module": {"module": object{"path": "opmodel.dev/modules/web_app@v1", "version": "v1.3.0"}},
	} {
		t.Run(name+" during the wait", func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerCLI)
			want := c.spec()
			maps.Copy(want, change)
			c.controller = then(c.progressing, func() { c.edit("spec", change) }, c.stalled)

			code, said := c.handoff(toController...)

			c.assertTakenBack(want, code, said)
		})
		t.Run(name+" just before the return", func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerCLI)
			want := c.spec()
			maps.Copy(want, change)
			c.controller = then(c.progressing, c.stalled)
			c.beforePatch = []func(){nil, func() { c.edit("spec", change) }}

			code, said := c.handoff(toController...)

			c.assertTakenBack(want, code, said)
		})
	}
	t.Run("the status, again and again", func(t *testing.T) {
		c := newShopCluster(t, inventory.OwnerCLI)
		before := c.spec()
		status := func() { c.report("Healthy", "True", "AllHealthy", "fine") }
		c.controller = then(c.progressing, c.stalled)
		c.beforePatch = []func(){nil, status, status, status}

		code, said := c.handoff(toController...)

		c.assertTakenBack(before, code, said)
	})
}

// Whoever changed what the move wrote has the last word, and a new instance of
// the same name is none of this command's business.
func TestHandoff_NothingIsTakenBackOverSomebodyElse(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(c *shopCluster)
		says   string
	}{
		"the owner":   {func(c *shopCluster) { c.edit("spec", object{"owner": "cli"}) }, "owner"},
		"the account": {func(c *shopCluster) { c.edit("spec", object{"serviceAccountName": "other-applier"}) }, "other-applier"},
		"prune":       {func(c *shopCluster) { c.edit("spec", object{"prune": false}) }, "prune"},
		"it is being deleted": {func(c *shopCluster) {
			c.edit("metadata", object{"deletionTimestamp": "2027-01-01T00:00:00Z"})
		}, "deleted"},
		"it is gone":         {func(c *shopCluster) { delete(c.objects, shopPath) }, "deleted"},
		"it was created new": {func(c *shopCluster) { c.edit("metadata", object{"uid": "uid-second"}) }, "deleted"},
	} {
		check := func(t *testing.T, c *shopCluster) (said string) {
			t.Helper()
			start := time.Now()
			code, said := c.handoff(toController...)

			assert.Equal(t, opmexit.ExitGeneralError, code, said)
			assert.Contains(t, said, tc.says)
			assert.NotContains(t, said, itsBack)
			assert.NotContains(t, said, givenAway)
			assert.Len(t, c.landed(), 1, "the move itself")
			assert.Less(t, time.Since(start), soon)
			return said
		}
		t.Run(name+" during the wait", func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerCLI)
			c.controller = then(c.progressing, func() {
				tc.change(c)
				if c.objects[shopPath] != nil {
					c.stalled()
				}
			})

			check(t, c)

			assert.Len(t, c.writes, 1, "no other write was tried")
		})
		t.Run(name+" just before the return", func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerCLI)
			c.controller = then(c.progressing, c.stalled)
			c.beforePatch = []func(){nil, func() { tc.change(c) }}

			said := check(t, c)

			assert.Len(t, c.writes, 2, "the return was tried once")
			assert.Contains(t, said, "ResolutionFailed", "why it was to go back")
		})
	}
}

// Somebody gives it to the controller again while the command waits for the
// controller to let go: the finalizer is the controller's then.
func TestHandoff_SomebodyMovesItAgainDuringTheReturn(t *testing.T) {
	c := newShopCluster(t, inventory.OwnerCLI)
	c.controller = then(c.progressing, c.stalled)
	c.onReturn = then(c.silent, func() { c.edit("spec", object{"owner": "controller"}) })

	code, said := c.handoff(toController...)

	assert.Equal(t, opmexit.ExitGeneralError, code, said)
	assert.Len(t, c.writes, 2, "the move and its return")
	assert.Equal(t, "controller", c.spec()["owner"])
	assert.Contains(t, c.finalizers(), inventory.CleanupFinalizer)
	assert.NotContains(t, said, itsBack)
}

// The controller had it before this run, which knows no values from before.
func TestHandoff_ASecondRunTakesNothingBack(t *testing.T) {
	c := newShopCluster(t, inventory.OwnerController)
	c.edit("spec", nil) // the controller has not seen this generation
	c.controller = then(c.retrying)
	c.controllerBusy = true

	code, said := c.handoff("--to", "controller", "--timeout", "1s")

	assert.Equal(t, opmexit.ExitGeneralError, code, said)
	assert.Contains(t, said, "services is forbidden")
	assert.Contains(t, said, wayBack)
	assert.Empty(t, c.writes)
}

// The instance as it was can be moved again, when the reason is gone. What the
// controller said of the first move is no answer to the second.
func TestHandoff_MovesAfterAFailedMove(t *testing.T) {
	c := newShopCluster(t, inventory.OwnerCLI)
	before := c.spec()
	c.controller = then(c.progressing, c.stalled)
	code, said := c.handoff(toController...)
	c.assertTakenBack(before, code, said)

	c.controller = then(c.silent, c.progressing, c.applied)
	code, said = c.handoff(toController...)

	assert.Equal(t, 0, code, said)
	assert.Equal(t, movedSpec(), c.spec())
}

// The writes arrive and their answers do not.
func TestHandoff_TheAnswerToTheWriteIsLost(t *testing.T) {
	t.Run("the move ends well", func(t *testing.T) {
		c := newShopCluster(t, inventory.OwnerCLI)
		c.loseAnswers = 1
		c.controller = then(c.progressing, c.applied)

		code, said := c.handoff(toController...)

		assert.Equal(t, 0, code, said)
		assert.Equal(t, movedSpec(), c.spec())
		assert.Len(t, c.landed(), 1)
	})
	for name, tc := range map[string]struct{ answers, reads int }{
		"of the move":                          {1, 0},
		"of the move, and the next reads fail": {1, 2},
		"of each write":                        {3, 0},
	} {
		t.Run(name, func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerCLI)
			before := c.spec()
			c.loseAnswers = tc.answers
			c.failReadsAfterTheWrite(tc.reads, http.StatusInternalServerError)
			c.controller = then(c.progressing, c.stalled)

			code, said := c.handoff(toController...)

			c.assertTakenBack(before, code, said)
			assert.Contains(t, said, "ResolutionFailed")
			assert.Len(t, c.landed(), 3, "the move, its return and the finalizer, each once")
		})
	}
}

// The connection is away for longer than a few quick tries, and comes back.
func TestHandoff_TheConnectionComesBack(t *testing.T) {
	for name, failure := range map[string]int{"500": http.StatusInternalServerError, "no answer": cutOff} {
		t.Run(name, func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerCLI)
			before := c.spec()
			var back time.Time
			c.answer = func(_, _ string) int {
				if time.Now().Before(back) {
					return failure
				}
				return 0
			}
			c.controller = then(c.progressing, func() {
				c.stalled()
				back = time.Now().Add(4 * time.Second)
			})

			code, said := c.handoff(toController...)

			c.assertTakenBack(before, code, said)
			assert.Contains(t, said, "ResolutionFailed")
			assert.False(t, time.Now().Before(back))
		})
	}
}

// Nobody can tell who has the instance, and the command does not pretend to.
func TestHandoff_TheClusterIsNotReachableAnyMore(t *testing.T) {
	for name, lost := range map[string]int{"after the move": 0, "with the answer to the move": 1} {
		t.Run(name, func(t *testing.T) {
			waits(t, &handoff.ReturnWait, 2*time.Second)
			c := newShopCluster(t, inventory.OwnerCLI)
			c.loseAnswers = lost
			c.answer = func(_, _ string) int {
				if len(c.writes) > 0 {
					return cutOff
				}
				return 0
			}

			start := time.Now()
			code, said := c.handoff("--to", "controller", "--service-account", "shop-applier", "--timeout", "1s")

			assert.Equal(t, opmexit.ExitConnectivityError, code, said)
			assert.Regexp(t, "(can|may) still (be with|have)", said)
			assert.Contains(t, said, wayBack)
			assert.NotContains(t, said, itsBack)
			assert.GreaterOrEqual(t, time.Since(start), 2*time.Second, "it was tried again")
			assert.Less(t, time.Since(start), 2*soon) // client-go repeats a read for 10 seconds by itself
			assert.Len(t, c.landed(), 1)
		})
	}
}

// A policy, a webhook or a right that is gone since refuses a write of the
// return: both reasons are named, and what finishes it.
func TestHandoff_TheReturnIsRefused(t *testing.T) {
	for name, tc := range map[string]struct {
		landed int
		owner  string
	}{
		"the owner":     {1, "controller"},
		"the finalizer": {2, "cli"},
	} {
		t.Run(name, func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerCLI)
			c.answer = func(method, _ string) int {
				if method == http.MethodPatch && len(c.writes) >= tc.landed {
					return http.StatusForbidden
				}
				return 0
			}
			c.controller = then(c.progressing, c.stalled)

			start := time.Now()
			code, said := c.handoff(toController...)

			assert.Equal(t, opmexit.ExitGeneralError, code, said)
			for _, s := range []string{"no version v1.2.0 of web_app", "no changes this week", wayBack} {
				assert.Contains(t, said, s)
			}
			assert.Len(t, c.landed(), tc.landed)
			assert.Equal(t, tc.owner, c.spec()["owner"])
			assert.Contains(t, c.finalizers(), inventory.CleanupFinalizer)
			assert.Less(t, time.Since(start), soon)
		})
	}
}

// The controller may still be at work, so its finalizer stays.
func TestHandoff_TheControllerDoesNotLetGoAfterAFailedMove(t *testing.T) {
	waits(t, &handoff.LetGoWait, time.Second)
	c := newShopCluster(t, inventory.OwnerCLI)
	before := c.spec()
	c.controller = then(c.progressing, c.stalled)
	c.onReturn = then(c.silent)

	start := time.Now()
	code, said := c.handoff(toController...)

	assert.Equal(t, opmexit.ExitGeneralError, code, said)
	assert.Less(t, time.Since(start), soon, "--timeout has no say in it")
	assert.Equal(t, before, c.spec())
	assert.Contains(t, c.finalizers(), inventory.CleanupFinalizer)
	assert.Contains(t, said, "ResolutionFailed")
	assert.Contains(t, said, "may still be")
	assert.Contains(t, said, wayBack)

	c.controller = then(c.letGo)
	code, said = c.handoff("--to", "cli", "--timeout", "30s")
	assert.Equal(t, 0, code, said)
	assert.Equal(t, before, c.spec())
	assert.Empty(t, c.finalizers())
}

// --timeout is used up when the time was the reason. The controller gets time
// of its own to let go.
func TestHandoff_TheControllerMayLetGoAfterTheTimeout(t *testing.T) {
	c := newShopCluster(t, inventory.OwnerCLI)
	before := c.spec()
	c.controller = then(c.progressing)
	c.onReturn = nil
	for range 12 { // one for each read, of which there are five in a second
		c.onReturn = append(c.onReturn, c.silent)
	}
	c.onReturn = append(c.onReturn, c.letGo)

	code, said := c.handoff("--to", "controller", "--timeout", "1s")

	c.assertTakenBack(before, code, said)
	assert.Empty(t, c.controller, "the acknowledgement was awaited")
}

// The controller that should have taken the instance is the one that is gone.
func TestHandoff_TakenBackWithoutAController(t *testing.T) {
	waits(t, &inventory.HandoverBlindWait, time.Second)
	waits(t, &inventory.HandoverGrace, time.Second)
	for name, step := range map[string]func(c *shopCluster){
		"it never answered": func(*shopCluster) {},
		"removed":           func(c *shopCluster) { c.progressing(); delete(c.objects, controllerPath) },
		"scaled to zero":    func(c *shopCluster) { c.progressing(); c.objects[controllerPath]["spec"] = object{"replicas": 0} },
		"no pod is ready": func(c *shopCluster) {
			c.progressing()
			c.objects[controllerPath]["status"] = object{"readyReplicas": 0}
		},
		"nobody can tell": func(c *shopCluster) {
			c.progressing()
			c.answer = func(_, path string) int {
				if path == controllerPath {
					return http.StatusForbidden
				}
				return 0
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerCLI)
			before := c.spec()
			c.controller = then(func() { step(c) })
			c.onReturn = then(c.silent)

			start := time.Now()
			code, said := c.handoff("--to", "controller", "--service-account", "shop-applier", "--timeout", "2s")

			c.assertTakenBack(before, code, said)
			assert.Less(t, time.Since(start), soon)
		})
	}
}

// What the controller did before it failed stays, and is told.
func TestHandoff_CountsWhatAFailedMoveDidToTheObjects(t *testing.T) {
	const added = "/api/v1/namespaces/shop/configmaps/added"
	restarts := func(c *shopCluster) {
		c.objects[shopDeployment]["spec"] = object{"replicas": 2, "template": podTemplate("web:2")}
	}
	for name, tc := range map[string]struct {
		step func(c *shopCluster)
		says []string
	}{
		"one restarted": {restarts, []string{"1 restarted"}},
		"one of each": {func(c *shopCluster) {
			restarts(c)
			c.add(added, "v1", "ConfigMap", nil)
			delete(c.objects, shopService)
		}, []string{"1 restarted", "1 created", "1 deleted"}},
		"one replaced": {func(c *shopCluster) {
			c.objects[shopDeployment]["metadata"].(object)["uid"] = "uid-second"
		}, []string{"1 replaced"}},
	} {
		t.Run(name, func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerCLI)
			before := c.spec()
			c.controller = then(c.progressing, func() { tc.step(c); c.stalled() })

			code, said := c.handoff(toController...)

			c.assertTakenBack(before, code, said)
			for _, s := range tc.says {
				assert.Contains(t, said, s)
			}
		})
	}
}

// Ready=True says that the controller had nothing to do. Only the label that
// it writes on each object says that it can change them.
func TestHandoff_WaitsUntilTheObjectsNameTheController(t *testing.T) {
	job := func(status object) func(c *shopCluster) {
		return func(c *shopCluster) {
			c.add(shopJob, "batch/v1", "Job", object{"template": podTemplate("migrate:1")})
			c.objects[shopJob]["status"] = status
		}
	}
	ended := func(kind string) object {
		return object{"conditions": []any{object{"type": kind, "status": "True"}}}
	}
	named := func(value string) func(c *shopCluster) {
		return func(c *shopCluster) {
			c.objects[shopService]["metadata"].(object)["labels"].(object)[opmlabels.ManagedBy] = value
		}
	}
	for name, tc := range map[string]struct {
		before func(c *shopCluster)
		behind string
		follow bool
	}{
		"the label follows later":          {nil, shopService, true},
		"a Job that still runs":            {job(object{"active": 1}), shopJob, true},
		"a finished Job":                   {job(ended("Complete")), shopJob, false},
		"a Job that failed":                {job(ended("Failed")), shopJob, false},
		"it never named the CLI":           {named("Helm"), shopService, false},
		"it has the label of an early OPM": {named(opmlabels.ManagedByLegacy), shopService, false},
	} {
		t.Run(name, func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerCLI)
			if tc.before != nil {
				tc.before(c)
			}
			c.controller = then(c.progressing, func() { c.appliedBut(tc.behind) })
			if tc.follow {
				c.controller = append(c.controller, c.silent, c.applied)
			}

			// Another name in the label is a change by hand, which is not the
			// point here.
			code, said := c.handoff(append([]string{"--force"}, toController...)...)

			assert.Equal(t, 0, code, said)
			assert.Empty(t, c.controller, "the command waited for the last report")
			assert.Equal(t, movedSpec(), c.spec())
		})
	}
}

func TestHandoff_AnObjectNamesTheCLIUntilTheTimeIsUp(t *testing.T) {
	c := newShopCluster(t, inventory.OwnerCLI)
	before := c.spec()
	c.controller = then(c.progressing, func() { c.appliedBut(shopService) })

	code, said := c.handoff("--to", "controller", "--timeout", "2s")

	c.assertTakenBack(before, code, said)
	assert.Contains(t, said, "shop-front", "the object that the controller did not take over")
}

// A controller says at once that the cluster refuses it the objects for good,
// by a missing right or a policy. It tries again by itself, so it is not
// stalled, and the command does not wait for that.
func TestHandoff_NotTakenOverGoesBackAtOnce(t *testing.T) {
	c := newShopCluster(t, inventory.OwnerCLI)
	before := c.spec()
	c.controller = then(c.progressing, func() {
		c.hold()
		c.report("Ready", "False", "NotTakenOver", "a policy does not accept Deployment/shop")
	})
	began := time.Now()

	code, said := c.handoff("--to", "controller", "--timeout", "60s")

	c.assertTakenBack(before, code, said)
	assert.Contains(t, said, "a policy does not accept Deployment/shop")
	assert.Less(t, time.Since(began), 30*time.Second)
}

// Only a refused drift check of this move says that the account may not
// change the objects.
func TestHandoff_OtherReportsOnDriftEndNoMove(t *testing.T) {
	t.Run("from before the move", func(t *testing.T) {
		c := newShopCluster(t, inventory.OwnerCLI)
		c.report("Drifted", "Unknown", "DriftCheckForbidden", "deployments.apps shop is forbidden")
		c.controller = then(c.progressing, c.applied)

		code, said := c.handoff(toController...)

		assert.Equal(t, 0, code, said)
	})
	for reason, status := range map[string]string{"DriftDetected": "True", "ImpersonationFailed": "Unknown"} {
		t.Run(reason, func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerCLI)
			c.controller = then(c.progressing, func() {
				c.report("Drifted", status, reason, "1 resource(s)")
				c.applied()
			})

			code, said := c.handoff(toController...)

			assert.Equal(t, 0, code, said)
			assert.Equal(t, movedSpec(), c.spec())
		})
	}
}

// A controller that is installed and does not start has nothing under way.
func TestHandoff_ToCLIWithAControllerThatDoesNotStart(t *testing.T) {
	for name, status := range map[string]object{
		"none is ready": {"replicas": 1, "unavailableReplicas": 1}, "zero are ready": {"readyReplicas": 0}, "no status": nil,
	} {
		t.Run(name, func(t *testing.T) {
			waits(t, &inventory.HandoverBlindWait, time.Second)
			c := newShopCluster(t, inventory.OwnerController)
			c.objects[controllerPath]["status"] = status

			start := time.Now()
			code, said := c.handoff("--to", "cli", "--timeout", "30s")

			assert.Equal(t, 0, code, said)
			assert.Less(t, time.Since(start), soon)
			assert.Equal(t, "cli", c.spec()["owner"])
			assert.Equal(t, []any{"example.com/keep-me"}, c.finalizers())
			assert.Contains(t, said, "ready", "a warning says what was not known")
		})
	}
}

// A controller that restarts at this moment is one that runs.
func TestHandoff_ToCLIWithAControllerThatStartsDuringTheWait(t *testing.T) {
	waits(t, &inventory.HandoverBlindWait, 2*time.Second)
	c := newShopCluster(t, inventory.OwnerController)
	c.objects[controllerPath]["status"] = object{"readyReplicas": 0}
	c.controller = then(c.silent, func() { c.objects[controllerPath]["status"] = object{"readyReplicas": 1} })
	for range 15 { // one for each read, of which there are five in a second
		c.controller = append(c.controller, c.silent)
	}
	c.controller = append(c.controller, c.letGo)

	code, said := c.handoff("--to", "cli", "--timeout", "30s")

	assert.Equal(t, 0, code, said)
	assert.Empty(t, c.controller, "the acknowledgement was awaited")
	assert.Equal(t, []any{"example.com/keep-me"}, c.finalizers())
}

// Whoever watches sees why the controller does not get on, before the time is
// up, and each reason once.
func TestHandoff_TellsOfAFailedTryDuringTheWait(t *testing.T) {
	c := newShopCluster(t, inventory.OwnerCLI)
	c.controller = then(c.progressing, c.retrying, c.retrying, c.applied)

	code, said := c.handoff(toController...)

	assert.Equal(t, 0, code, said)
	assert.Equal(t, 1, strings.Count(said, "services is forbidden"), said)
}

// A report from before the move is no answer to it, and is not shown as one.
func TestHandoff_AnOldReportIsNotTheLastWord(t *testing.T) {
	waits(t, &inventory.HandoverGrace, time.Second)
	c := newShopCluster(t, inventory.OwnerCLI)
	before := c.spec()
	c.report("Ready", "Unknown", "ManagedExternally", "not mine")

	code, said := c.handoff("--to", "controller", "--timeout", "1s")

	c.assertTakenBack(before, code, said)
	assert.NotContains(t, said, "ManagedExternally")
	assert.Contains(t, said, "reported nothing")
}
