package cmd

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/version"
)

// toController moves shop with an account and time enough.
var toController = []string{"--to", "controller", "--service-account", "shop-applier", "--timeout", "30s"}

const wayBack = "opm instance handoff shop -n shop --to cli"

// movedSpec is the spec of shop after a move to the controller.
func movedSpec() object {
	return object{
		"owner": "controller", "serviceAccountName": "shop-applier", "prune": true,
		"module": object{"path": "opmodel.dev/modules/web_app@v1", "version": "v1.2.0"},
		"values": object{"replicas": 2.0, "host": "shop.example.com"},
	}
}

// then is the controller's steps, in order.
func then(steps ...func()) []func() { return steps }

func TestHandoff_Flags(t *testing.T) {
	flags := findCommand(t, "instance handoff").Flags()
	for name, value := range map[string]string{"to": "", "service-account": "", "timeout": "5m0s", "namespace": "", "kubeconfig": "", "context": ""} {
		f := flags.Lookup(name)
		require.NotNil(t, f, "--%s", name)
		assert.Equal(t, value, f.DefValue, "--%s", name)
	}
}

// A usage error is found before anything is asked of the cluster.
func TestHandoff_UsageErrorsReadNothing(t *testing.T) {
	for name, tc := range map[string]struct {
		args []string
		says []string
	}{
		"no target":              {nil, []string{"--to", "controller", "cli"}},
		"an empty target":        {[]string{"--to", ""}, []string{"--to", "controller", "cli"}},
		"another target":         {[]string{"--to", "flux"}, []string{"flux", "controller", "cli"}},
		"an account for the CLI": {[]string{"--to", "cli", "--service-account", "shop-applier"}, []string{"--service-account", "--to controller"}},
	} {
		t.Run(name, func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerCLI)

			code, said := c.handoff(tc.args...)

			assert.Equal(t, opmexit.ExitGeneralError, code, said)
			for _, s := range tc.says {
				assert.Contains(t, said, s)
			}
			assert.Zero(t, c.requests, "requests to the cluster")
		})
	}
}

// Nothing is changed for an instance that is on its way out, nor by a CLI
// that is older than the controller.
func TestHandoff_Refusals(t *testing.T) {
	for _, direction := range []struct{ to, owner string }{
		{"controller", inventory.OwnerCLI}, {"cli", inventory.OwnerController},
	} {
		t.Run("being deleted, to "+direction.to, func(t *testing.T) {
			c := newShopCluster(t, direction.owner)
			c.edit("metadata", object{"deletionTimestamp": "2027-01-01T00:00:00Z", "finalizers": []any{inventory.CleanupFinalizer}})

			code, said := c.handoff("--to", direction.to, "--timeout", "1s")

			assert.Equal(t, opmexit.ExitValidationError, code, said)
			assert.Contains(t, said, "being deleted")
			assert.Empty(t, c.writes)
		})
		t.Run("an older CLI, to "+direction.to, func(t *testing.T) {
			released := version.Version
			version.Version = "v1.5.3"
			t.Cleanup(func() { version.Version = released })
			c := newShopCluster(t, direction.owner)

			code, said := c.handoff("--to", direction.to, "--timeout", "1s")

			assert.Equal(t, opmexit.ExitValidationError, code, said)
			assert.Contains(t, said, "older than the cluster controller")
			assert.Empty(t, c.writes)
		})
	}
}

// The instance is named by its UUID too, as for the other commands.
func TestHandoff_ByUUID(t *testing.T) {
	c := newShopCluster(t, inventory.OwnerCLI)
	c.controller = then(c.applied)

	code, said := c.opm(append([]string{"instance", "handoff", shopUUID, "-n", "shop"}, toController...)...)

	assert.Equal(t, 0, code, said)
	assert.Equal(t, movedSpec(), c.spec())
	assert.Contains(t, said, wayBack)
}

// Owner, account and prune are one request that carries the version that was
// read, and the rest of the instance stays as it is.
func TestHandoff_ToControllerIsOneWrite(t *testing.T) {
	c := newShopCluster(t, inventory.OwnerCLI)
	c.controller = then(c.progressing, c.applied)

	code, said := c.handoff(toController...)

	require.Equal(t, 0, code, said)
	assert.Contains(t, said, "The controller looks after shop now")
	assert.Equal(t, movedSpec(), c.spec())
	c.assertOnlyTheRecordWritten()
	require.Len(t, c.writes, 1)
	write := c.writes[0]
	assert.Equal(t, "application/merge-patch+json", write.contentType, "an apply document would lose the fields at the next apply")
	assert.Equal(t, "opm-cli", write.fieldManager)
	assert.Equal(t, object{"owner": "controller", "serviceAccountName": "shop-applier", "prune": true}, write.body["spec"])
	assert.Equal(t, object{"resourceVersion": "100"}, write.body["metadata"])
}

func TestHandoff_ToControllerKeepsWhatTheInstanceSays(t *testing.T) {
	account := []string{"--service-account", "shop-applier"}
	for name, tc := range map[string]struct {
		has  object
		args []string
		want object
	}{
		"prune is off":                 {object{"prune": false}, account, object{"prune": false, "serviceAccountName": "shop-applier"}},
		"prune is on":                  {object{"prune": true}, account, object{"prune": true, "serviceAccountName": "shop-applier"}},
		"no flag, no account":          {nil, nil, object{"prune": true}},
		"no flag, an account":          {object{"serviceAccountName": "old"}, nil, object{"prune": true, "serviceAccountName": "old"}},
		"the flag, another account":    {object{"serviceAccountName": "old"}, account, object{"prune": true, "serviceAccountName": "shop-applier"}},
		"other fields of the instance": {object{"dataPolicy": "Delete", "rollout": object{"wait": true}}, nil, object{"prune": true, "dataPolicy": "Delete", "rollout": object{"wait": true}}},
	} {
		t.Run(name, func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerCLI)
			c.edit("spec", tc.has)
			c.controller = then(c.applied)
			want := c.spec()
			want["owner"] = "controller"
			for field, value := range tc.want {
				want[field] = value
			}

			code, said := c.handoff(append([]string{"--to", "controller", "--timeout", "30s"}, tc.args...)...)

			assert.Equal(t, 0, code, said)
			assert.Equal(t, want, c.spec())
		})
	}
}

// What was read no longer holds when the write arrives.
func TestHandoff_TheInstanceChangedBeforeTheWrite(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(c *shopCluster)
		says   string
	}{
		"the values": {func(c *shopCluster) { c.edit("spec", object{"values": object{"replicas": 5}}) }, "changed"},
		"the owner":  {func(c *shopCluster) { c.edit("spec", object{"owner": "controller"}) }, "changed"},
		"the inventory": {func(c *shopCluster) {
			c.edit("status", object{"inventory": object{"revision": 2, "digest": "sha256:two", "count": 0, "entries": []any{}}})
		}, "changed"},
		"it is being deleted": {func(c *shopCluster) {
			c.edit("metadata", object{"deletionTimestamp": "2027-01-01T00:00:00Z", "finalizers": []any{"example.com/keep-me"}})
		}, "deleted"},
		"it is another instance": {func(c *shopCluster) { c.edit("metadata", object{"uid": "uid-second"}) }, ""},
		"it is gone":             {func(c *shopCluster) { delete(c.objects, shopPath) }, ""},
	} {
		t.Run(name, func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerCLI)
			c.beforePatch = then(func() { tc.change(c) })

			code, said := c.handoff(toController...)

			assert.NotEqual(t, 0, code, said)
			if tc.says != "" {
				assert.Equal(t, opmexit.ExitGeneralError, code, said)
				assert.Contains(t, said, tc.says)
			}
			assert.NotEmpty(t, c.writes, "the write was tried")
			assert.Empty(t, c.landed(), "and nothing was written over the change")
		})
	}
}

// The controller writes conditions at any time; that is no reason to stop.
func TestHandoff_OnlyTheStatusChangedBeforeTheWrite(t *testing.T) {
	c := newShopCluster(t, inventory.OwnerCLI)
	c.controller = then(c.applied)
	status := func() { c.report("Healthy", "True", "AllHealthy", "fine") }
	c.beforePatch = then(status, status)

	code, said := c.handoff(toController...)

	assert.Equal(t, 0, code, said)
	assert.Equal(t, movedSpec(), c.spec())
	assert.Len(t, c.landed(), 1)
}

func TestHandoff_ConflictsWithoutEnd(t *testing.T) {
	c := newShopCluster(t, inventory.OwnerCLI)
	for range 1000 {
		c.beforePatch = append(c.beforePatch, func() { c.report("Healthy", "True", "AllHealthy", "fine") })
	}

	code, said := c.handoff(toController...)

	assert.Equal(t, opmexit.ExitGeneralError, code, said)
	assert.Empty(t, c.landed())
	assert.Greater(t, len(c.writes), 1, "a conflict of the status is tried again")
	assert.Less(t, len(c.writes), 50, "and not for ever")
}

// A policy, a webhook or a missing right refuses the write.
func TestHandoff_TheWriteIsDenied(t *testing.T) {
	for _, direction := range []struct{ to, owner string }{
		{"controller", inventory.OwnerCLI}, {"cli", inventory.OwnerController},
	} {
		t.Run("to "+direction.to, func(t *testing.T) {
			c := newShopCluster(t, direction.owner)
			before := c.spec()
			c.answer = func(method, _ string) int {
				if method == http.MethodPatch {
					return http.StatusForbidden
				}
				return 0
			}

			code, said := c.handoff("--to", direction.to, "--timeout", "1s")

			assert.Equal(t, opmexit.ExitPermissionDenied, code, said)
			assert.Contains(t, said, "no changes this week", "the cluster's own reason")
			assert.Len(t, c.writes, 1)
			assert.Equal(t, before, c.spec())
		})
	}
}

// The write arrives and its answer does not. The command may not say that
// nothing was changed, and running it again ends well.
func TestHandoff_TheAnswerToTheWriteIsLost(t *testing.T) {
	t.Run("to controller", func(t *testing.T) {
		c := newShopCluster(t, inventory.OwnerCLI)
		c.loseAnswers = 1

		code, said := c.handoff("--to", "controller", "--service-account", "shop-applier", "--timeout", "1s")

		require.Len(t, c.landed(), 1, said)
		assert.NotEqual(t, 0, code, "the controller has not answered: %s", said)
		assert.NotContains(t, strings.ToLower(said), "nothing was changed")

		c.controller = then(c.applied)
		c.controllerBusy = true
		code, said = c.handoff(toController...)
		assert.Equal(t, 0, code, said)
		assert.Equal(t, movedSpec(), c.spec())
	})
	t.Run("to cli", func(t *testing.T) {
		c := newShopCluster(t, inventory.OwnerController)
		c.loseAnswers = 1
		c.controller = then(c.letGo)

		code, said := c.handoff("--to", "cli", "--timeout", "30s")

		require.NotEmpty(t, c.landed(), said)
		if code != 0 {
			assert.NotContains(t, strings.ToLower(said), "nothing was changed")
		}
		code, said = c.handoff("--to", "cli", "--timeout", "30s")
		assert.Equal(t, 0, code, said)
		assert.Equal(t, "cli", c.spec()["owner"])
		assert.NotContains(t, c.finalizers(), inventory.CleanupFinalizer)
	})
}

// Each way that the wait for the controller ends well.
func TestHandoff_WaitsUntilTheControllerHasAppliedIt(t *testing.T) {
	for name, tc := range map[string]struct {
		before func(c *shopCluster)
		steps  func(c *shopCluster) []func()
	}{
		"it works and is done": {nil, func(c *shopCluster) []func() { return then(c.silent, c.progressing, c.applied) }},
		"a first try fails":    {nil, func(c *shopCluster) []func() { return then(c.progressing, c.retrying, c.applied) }},
		"stalled before the move": {func(c *shopCluster) { c.stalled() }, func(c *shopCluster) []func() {
			return then(c.silent, c.progressing, c.applied)
		}},
		"suspended before the move": {func(c *shopCluster) { c.report("Ready", "False", "Suspended", "spec.suspend") },
			func(c *shopCluster) []func() { return then(c.silent, c.applied) }},
		"the instance is not healthy": {nil, func(c *shopCluster) []func() {
			return then(func() { c.applied(); c.report("Healthy", "False", "Degraded", "0 of 2 pods") })
		}},
	} {
		t.Run(name, func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerCLI)
			if tc.before != nil {
				tc.before(c)
			}
			c.controller = tc.steps(c)

			code, said := c.handoff(toController...)

			assert.Equal(t, 0, code, said)
			assert.Empty(t, c.controller, "the command waited for the last report")
			assert.Equal(t, "controller", c.spec()["owner"])
		})
	}
}

// A read that fails is no answer: neither "gone" nor "applied".
func TestHandoff_AFailedReadIsTriedAgain(t *testing.T) {
	for name, failure := range map[string]int{"500": http.StatusInternalServerError, "no answer": cutOff} {
		t.Run(name, func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerCLI)
			c.controller = then(c.applied)
			left := c.failReadsAfterTheWrite(2, failure)

			code, said := c.handoff(toController...)

			assert.Equal(t, 0, code, said)
			assert.Zero(t, *left)
			assert.Equal(t, movedSpec(), c.spec())
		})
	}
}

// On the way back a failed read never lets the finalizer go unacknowledged,
// and never reads as "no such instance". Whether the command tries again or
// stops, it ends well when it is run again.
func TestHandoff_AFailedReadOnTheWayBack(t *testing.T) {
	for name, failure := range map[string]int{"500": http.StatusInternalServerError, "no answer": cutOff} {
		t.Run(name, func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerController)
			c.controller = then(c.progressing, c.letGo)
			c.failReadsAfterTheWrite(2, failure)

			code, said := c.handoff("--to", "cli", "--timeout", "30s")

			require.NotEmpty(t, c.landed(), said)
			assert.NotEqual(t, opmexit.ExitNotFound, code, said)
			if code != 0 {
				assert.Contains(t, c.finalizers(), inventory.CleanupFinalizer)
			}
			c.answer = nil
			code, said = c.handoff("--to", "cli", "--timeout", "30s")
			assert.Equal(t, 0, code, said)
			assert.Equal(t, "cli", c.spec()["owner"])
			assert.Equal(t, []any{"example.com/keep-me"}, c.finalizers())
			assert.Empty(t, c.controller, "the acknowledgement was awaited")
		})
	}
}

// Each way that the wait ends without the controller having applied it. A
// short wait is far from the 30 seconds of --timeout.
func TestHandoff_TheWaitEndsEarly(t *testing.T) {
	for name, tc := range map[string]struct {
		step func(c *shopCluster)
		says []string
	}{
		"the controller gives up": {func(c *shopCluster) { c.stalled() }, []string{"ResolutionFailed", "no version v1.2.0 of web_app"}},
		"suspended": {func(c *shopCluster) { c.report("Ready", "False", "Suspended", "spec.suspend is set") },
			[]string{"Suspended", "spec.suspend is set"}},
		"an old success, then it gives up": {func(c *shopCluster) {
			// Ready=True of the generation before the move is no success.
			c.stalled()
		}, []string{"ResolutionFailed"}},
		"somebody takes it": {func(c *shopCluster) { c.edit("spec", object{"owner": "cli"}) }, []string{"owner"}},
		"it is being deleted": {func(c *shopCluster) {
			c.edit("metadata", object{"deletionTimestamp": "2027-01-01T00:00:00Z", "finalizers": []any{"example.com/keep-me"}})
		}, []string{"deleted"}},
		"it is gone": {func(c *shopCluster) { delete(c.objects, shopPath) }, []string{"shop"}},
	} {
		t.Run(name, func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerCLI)
			if strings.HasPrefix(name, "an old success") {
				c.report("Ready", "True", "ReconciliationSucceeded", "applied")
			}
			c.controller = then(c.silent, c.progressing, func() { tc.step(c) })

			start := time.Now()
			code, said := c.handoff(toController...)

			assert.Equal(t, opmexit.ExitGeneralError, code, said)
			for _, s := range tc.says {
				assert.Contains(t, said, s)
			}
			assert.Less(t, time.Since(start), 20*time.Second)
			assert.NotEmpty(t, c.landed())
			assert.NotContains(t, said, "The controller looks after shop now")
		})
	}
}

// Whoever changed the owner has the last word.
func TestHandoff_WritesNothingAfterSomebodyElseTookIt(t *testing.T) {
	c := newShopCluster(t, inventory.OwnerCLI)
	c.controller = then(c.progressing, func() { c.edit("spec", object{"owner": "cli"}) })

	code, said := c.handoff(toController...)

	assert.Equal(t, opmexit.ExitGeneralError, code, said)
	assert.Len(t, c.writes, 1, "the move itself")
	assert.Equal(t, "cli", c.spec()["owner"])
}

func TestHandoff_TheTimeIsUp(t *testing.T) {
	c := newShopCluster(t, inventory.OwnerCLI)
	c.controller = then(c.retrying)

	start := time.Now()
	code, said := c.handoff("--to", "controller", "--timeout", "1s")

	assert.Equal(t, opmexit.ExitGeneralError, code, said)
	assert.Contains(t, said, "ApplyFailed")
	assert.Contains(t, said, "services is forbidden", "what the controller said last")
	assert.NotEmpty(t, c.landed())
	assert.Less(t, time.Since(start), 20*time.Second)
}

// What the controller changes on a healthy instance is who manages the
// objects, and it may scale one: no pod restarts for that.
func TestHandoff_SaysThatNothingHappenedToTheObjects(t *testing.T) {
	c := newShopCluster(t, inventory.OwnerCLI)
	c.controller = then(c.progressing, func() {
		c.objects[shopDeployment]["spec"] = object{"replicas": 3, "template": podTemplate("web:1")}
		c.applied()
	})

	code, said := c.handoff(toController...)

	require.Equal(t, 0, code, said)
	for _, s := range []string{"2 objects", "none created", "none deleted", "none restarted", wayBack} {
		assert.Contains(t, said, s)
	}
}

func TestHandoff_CountsWhatHappenedToTheObjects(t *testing.T) {
	const (
		stateful = "/apis/apps/v1/namespaces/shop/statefulsets/db"
		leaves   = "/api/v1/namespaces/shop/configmaps/leaves"
		renewed  = "/api/v1/namespaces/shop/configmaps/renewed"
		absent   = "/api/v1/namespaces/shop/configmaps/absent"
	)
	c := newShopCluster(t, inventory.OwnerCLI)
	c.add(stateful, "apps/v1", "StatefulSet", object{"replicas": 1, "template": podTemplate("db:1")})
	c.add(leaves, "v1", "ConfigMap", nil)
	c.add(renewed, "v1", "ConfigMap", nil)
	c.add(absent, "v1", "ConfigMap", nil)
	recreated := c.objects[absent]
	delete(c.objects, absent) // recorded, and not in the cluster
	c.controller = then(c.progressing, func() {
		c.objects[shopDeployment]["spec"] = object{"replicas": 2, "template": podTemplate("web:2")}
		c.objects[stateful]["spec"] = object{"replicas": 1, "template": podTemplate("db:2")}
		c.objects[renewed]["metadata"].(object)["uid"] = "uid-second"
		c.objects[absent] = recreated
		delete(c.objects, leaves)
		var kept []any
		for _, entry := range c.entries() {
			if entry.(object)["name"] != "leaves" {
				kept = append(kept, entry)
			}
		}
		c.recordEntries(kept...)
		c.applied()
	})

	code, said := c.handoff(toController...)

	require.Equal(t, 0, code, said)
	for _, s := range []string{"5 objects", "1 created", "1 deleted", "1 replaced", "2 restarted"} {
		assert.Contains(t, said, s)
	}
}

// An object that cannot be read is named. It is not called deleted or
// created, and the move is done.
func TestHandoff_AnObjectThatCannotBeRead(t *testing.T) {
	for name, tc := range map[string]struct {
		failure   int
		afterOnly bool
	}{
		"no right to read it":        {http.StatusForbidden, false},
		"the read fails after it":    {http.StatusInternalServerError, true},
		"the connection is lost":     {cutOff, true},
		"the right is gone after it": {http.StatusForbidden, true},
	} {
		t.Run(name, func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerCLI)
			c.controller = then(c.applied)
			c.answer = func(_, path string) int {
				if path == shopService && (!tc.afterOnly || len(c.writes) > 0) {
					return tc.failure
				}
				return 0
			}

			code, said := c.handoff(toController...)

			assert.Equal(t, 0, code, said)
			assert.Equal(t, movedSpec(), c.spec())
			assert.Contains(t, said, "shop-front")
			assert.NotContains(t, said, "1 deleted")
			assert.NotContains(t, said, "1 created")
		})
	}
}

func TestHandoff_SaysWhatADeleteWillDo(t *testing.T) {
	for name, tc := range map[string]struct {
		spec object
		says string
	}{
		"prune was turned on": {nil, "removes its objects"},
		"prune is off":        {object{"prune": false}, "leaves its objects running"},
	} {
		t.Run(name, func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerCLI)
			c.edit("spec", tc.spec)
			c.controller = then(c.applied)

			code, said := c.handoff(toController...)

			assert.Equal(t, 0, code, said)
			assert.Contains(t, said, tc.says)
		})
	}
}

func TestHandoff_ToCLI(t *testing.T) {
	c := newShopCluster(t, inventory.OwnerController)
	c.edit("spec", object{"serviceAccountName": "shop-applier", "prune": true})
	c.controller = then(c.silent, c.progressing, c.letGo)
	want := c.spec()
	want["owner"] = "cli"

	code, said := c.handoff("--to", "cli", "--timeout", "30s")

	require.Equal(t, 0, code, said)
	assert.Contains(t, said, "The CLI looks after shop again")
	assert.Equal(t, want, c.spec(), "account and prune stay")
	assert.Equal(t, []any{"example.com/keep-me"}, c.finalizers())
	c.assertOnlyTheRecordWritten()
	require.Len(t, c.writes, 2)
	assert.Equal(t, object{"owner": "cli"}, c.writes[0].body["spec"])
	assert.NotEmpty(t, c.writes[0].body["metadata"], "the write carries the version that was read")
	assert.Empty(t, c.controller, "the finalizer goes after the acknowledgement")
	conditions, ok := c.writes[1].before["status"].(object)["conditions"].([]any)
	require.True(t, ok)
	assert.Equal(t, "ManagedExternally", conditions[0].(object)["reason"])
}

// A controller that is gone or switched off cannot answer, and a delete must
// not hang on its finalizer later.
func TestHandoff_ToCLIWithoutAController(t *testing.T) {
	for name, remove := range map[string]func(c *shopCluster){
		"removed":        func(c *shopCluster) { delete(c.objects, controllerPath) },
		"scaled to zero": func(c *shopCluster) { c.objects[controllerPath]["spec"] = object{"replicas": 0} },
	} {
		t.Run(name, func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerController)
			remove(c)

			start := time.Now()
			code, said := c.handoff("--to", "cli")

			assert.Equal(t, 0, code, said)
			assert.Equal(t, "cli", c.spec()["owner"])
			assert.Equal(t, []any{"example.com/keep-me"}, c.finalizers())
			assert.Less(t, time.Since(start), 20*time.Second)
		})
	}
}

// An apply of the controller may still be under way, so its finalizer stays.
func TestHandoff_ToCLIWithoutAnAnswer(t *testing.T) {
	c := newShopCluster(t, inventory.OwnerController)
	c.controller = then(c.progressing)

	code, said := c.handoff("--to", "cli", "--timeout", "1s")

	assert.Equal(t, opmexit.ExitGeneralError, code, said)
	assert.Equal(t, "cli", c.spec()["owner"])
	assert.Contains(t, c.finalizers(), inventory.CleanupFinalizer)
	assert.Contains(t, said, "CLI")
	assert.Contains(t, said, "may still be")
	assert.Contains(t, said, wayBack, "the same command goes on from there")
	assert.NotContains(t, said, "nothing was deleted", "the words of a delete")

	c.controller = then(c.letGo)
	code, said = c.handoff("--to", "cli", "--timeout", "30s")
	assert.Equal(t, 0, code, said)
	assert.Equal(t, []any{"example.com/keep-me"}, c.finalizers())
}

// The finalizer is the controller's as soon as the instance is.
func TestHandoff_TheOwnerChangesOnTheWayBack(t *testing.T) {
	takes := func(c *shopCluster) func() {
		return func() { c.edit("spec", object{"owner": "controller"}) }
	}
	t.Run("during the wait", func(t *testing.T) {
		c := newShopCluster(t, inventory.OwnerController)
		c.controller = then(c.progressing, takes(c))

		code, said := c.handoff("--to", "cli", "--timeout", "30s")

		assert.Equal(t, opmexit.ExitGeneralError, code, said)
		assert.Len(t, c.writes, 1)
		assert.Contains(t, c.finalizers(), inventory.CleanupFinalizer)
	})
	t.Run("just before the finalizer goes", func(t *testing.T) {
		c := newShopCluster(t, inventory.OwnerController)
		c.controller = then(c.letGo)
		c.beforePatch = []func(){nil, takes(c)}

		code, said := c.handoff("--to", "cli", "--timeout", "30s")

		assert.Equal(t, opmexit.ExitGeneralError, code, said)
		assert.Len(t, c.landed(), 1, "the owner")
		assert.Contains(t, c.finalizers(), inventory.CleanupFinalizer)
	})
	t.Run("only the status changes just before", func(t *testing.T) {
		c := newShopCluster(t, inventory.OwnerController)
		c.controller = then(c.letGo)
		c.beforePatch = []func(){nil, func() { c.report("Healthy", "True", "AllHealthy", "fine") }}

		code, said := c.handoff("--to", "cli", "--timeout", "30s")

		assert.Equal(t, 0, code, said)
		assert.Equal(t, []any{"example.com/keep-me"}, c.finalizers())
	})
}

func TestHandoff_TheCLIHasItAlready(t *testing.T) {
	c := newShopCluster(t, inventory.OwnerCLI)

	code, said := c.handoff("--to", "cli")

	assert.Equal(t, 0, code, said)
	assert.Contains(t, said, "already")
	assert.Empty(t, c.writes)
}

// An interrupted way back left the finalizer.
func TestHandoff_FinishesAnInterruptedWayBack(t *testing.T) {
	c := newShopCluster(t, inventory.OwnerCLI)
	c.edit("metadata", object{"finalizers": []any{inventory.CleanupFinalizer}})
	c.report("Ready", "True", "ReconciliationSucceeded", "applied")
	c.edit("spec", nil) // the write of the owner that the controller has not seen
	c.controller = then(c.silent, c.letGo)
	c.controllerBusy = true

	code, said := c.handoff("--to", "cli", "--timeout", "30s")

	assert.Equal(t, 0, code, said)
	assert.Empty(t, c.controller, "the acknowledgement was awaited")
	assert.Empty(t, c.finalizers())
	require.Len(t, c.writes, 1)
	assert.NotContains(t, c.writes[0].body, "spec", "the owner is not written again")
}

// Nothing is written for an instance of the controller: the command reports
// what the controller says of the present spec.
func TestHandoff_TheControllerHasItAlready(t *testing.T) {
	for name, tc := range map[string]struct {
		spec object
		args []string
		step func(c *shopCluster)
		want int
		says string
	}{
		"applied":             {nil, nil, (*shopCluster).applied, 0, ""},
		"no owner in it":      {object{"owner": nil}, nil, (*shopCluster).applied, 0, ""},
		"with its account":    {object{"serviceAccountName": "shop-applier"}, []string{"--service-account", "shop-applier"}, (*shopCluster).applied, 0, ""},
		"it cannot go on":     {nil, nil, (*shopCluster).stalled, opmexit.ExitGeneralError, "ResolutionFailed"},
		"no owner, it stalls": {object{"owner": nil}, nil, (*shopCluster).stalled, opmexit.ExitGeneralError, "ResolutionFailed"},
	} {
		t.Run(name, func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerController)
			c.edit("spec", tc.spec) // the controller has not seen this generation
			if owner, set := tc.spec["owner"]; set && owner == nil {
				delete(c.at("spec"), "owner")
			}
			c.controller = then(c.silent, c.progressing, func() { tc.step(c) })
			c.controllerBusy = true

			code, said := c.handoff(append([]string{"--to", "controller", "--timeout", "30s"}, tc.args...)...)

			assert.Equal(t, tc.want, code, said)
			assert.Contains(t, said, tc.says)
			assert.Empty(t, c.writes)
			assert.Empty(t, c.controller, "the report on the present generation was awaited")
		})
	}
}

// Another account is a change of the instance and no move.
func TestHandoff_TheControllerHasItWithAnotherAccount(t *testing.T) {
	c := newShopCluster(t, inventory.OwnerController)
	c.edit("spec", object{"serviceAccountName": "old-applier"})

	code, said := c.handoff(toController...)

	assert.Equal(t, opmexit.ExitValidationError, code, said)
	assert.Contains(t, said, "old-applier")
	assert.Contains(t, said, "shop-applier")
	assert.Empty(t, c.writes)
}

// Whoever has rights in one namespace only cannot see a controller. The way
// back must work for them, and say what is not known.
func TestHandoff_ToCLIWhenNobodyCanTell(t *testing.T) {
	blind, grace := inventory.HandoverBlindWait, inventory.HandoverGrace
	inventory.HandoverBlindWait, inventory.HandoverGrace = time.Second, time.Second
	t.Cleanup(func() { inventory.HandoverBlindWait, inventory.HandoverGrace = blind, grace })

	t.Run("the Deployment may not be read", func(t *testing.T) {
		c := newShopCluster(t, inventory.OwnerController)
		c.answer = func(_, path string) int {
			if path == controllerPath {
				return http.StatusForbidden
			}
			return 0
		}

		code, said := c.handoff("--to", "cli", "--timeout", "30s")

		assert.Equal(t, 0, code, said)
		assert.Contains(t, said, "could not see whether a controller runs")
		assert.Equal(t, []any{"example.com/keep-me"}, c.finalizers())
	})
	t.Run("the controller never took it over", func(t *testing.T) {
		c := newShopCluster(t, inventory.OwnerController)
		c.edit("metadata", object{"finalizers": []any{"example.com/keep-me"}})

		code, said := c.handoff("--to", "cli", "--timeout", "30s")

		assert.Equal(t, 0, code, said)
		assert.Contains(t, said, "did not answer")
		assert.Len(t, c.writes, 1, "there is no finalizer to remove")
	})
}

// A delete does not treat a disk as the other objects.
func TestHandoff_SaysWhatADeleteDoesWithADisk(t *testing.T) {
	for policy, says := range map[string]string{"Delete": "data on them included", "Keep": "PersistentVolumeClaims"} {
		t.Run(policy, func(t *testing.T) {
			c := newShopCluster(t, inventory.OwnerCLI)
			c.edit("spec", object{"dataPolicy": policy})
			c.add("/api/v1/namespaces/shop/persistentvolumeclaims/data", "v1", "PersistentVolumeClaim", nil)
			c.controller = then(c.applied)

			code, said := c.handoff(toController...)

			assert.Equal(t, 0, code, said)
			assert.Contains(t, said, says)
		})
	}
}
