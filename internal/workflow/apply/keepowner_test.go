package apply

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"

	"github.com/open-platform-model/library/opm/module"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
)

// What the command says about who has the instance now.
const (
	controllerHasIt = "the controller looks after demo now"
	cliHasIt        = "the CLI looks after demo now"
)

// request is one request to the fake cluster, for the moment of a move.
type request func(k8stesting.Action) bool

func patchOf(resource, subresource, name string, dryRun bool) request {
	return func(a k8stesting.Action) bool {
		patch, ok := a.(k8stesting.PatchAction)
		return ok && a.GetResource().Resource == resource && a.GetSubresource() == subresource &&
			patch.GetName() == name && isDryRun(a) == dryRun
	}
}

// checks is the dry run of a ConfigMap, applies the write of it.
func checks(name string) request  { return patchOf("configmaps", "", name, true) }
func applies(name string) request { return patchOf("configmaps", "", name, false) }

func prunes(name string) request {
	return func(a k8stesting.Action) bool {
		del, ok := a.(k8stesting.DeleteAction)
		return ok && a.GetResource().Resource == "configmaps" && del.GetName() == name
	}
}

var (
	writesSpec   = patchOf("moduleinstances", "", "demo", false)
	writesStatus = patchOf("moduleinstances", "status", "demo", false)
)

// on runs do once, as the request arrives and before the cluster answers it.
func (c *applyCluster) on(when request, do func()) {
	done := false
	c.dyn.PrependReactor("*", "*", func(a k8stesting.Action) (bool, runtime.Object, error) {
		if !done && when(a) {
			done = true
			do()
		}
		return false, nil, nil
	})
}

// moveTo gives the instance to owner, as a move with the command does, and
// returns what the cluster holds then. An empty owner leaves spec.owner out.
func (c *applyCluster) moveTo(t *testing.T, owner string) *unstructured.Unstructured {
	t.Helper()
	c.storeRecord(t, func(mi *unstructured.Unstructured) {
		spec := mi.Object["spec"].(map[string]any)
		spec["owner"] = owner
		if owner == "" {
			delete(spec, "owner")
		}
		if owner == inventory.OwnerCLI {
			return
		}
		spec["serviceAccountName"], spec["prune"] = "shop-applier", true
		spec["module"] = map[string]any{"path": "testing.opmodel.dev/modules/demo@v1", "version": "v1.0.0"}
		spec["values"] = map[string]any{"replicas": int64(1)}
		// A first install has no status before its second write.
		status, ok := mi.Object["status"].(map[string]any)
		if !ok {
			status = map[string]any{}
			mi.Object["status"] = status
		}
		status["conditions"] = readyConditions()
	})
	return c.storedInstance(t)
}

func readyConditions() []any {
	return []any{map[string]any{"type": "Ready", "status": "True", "reason": "ReconciliationSucceeded"}}
}

func (c *applyCluster) storedInstance(t *testing.T) *unstructured.Unstructured {
	t.Helper()
	obj, err := c.dyn.Tracker().Get(inventory.ModuleInstanceGVR, "default", "demo")
	require.NoError(t, err)
	return obj.(*unstructured.Unstructured).DeepCopy()
}

// recorded is the instance "demo" of the CLI with a resourceVersion, as each
// stored object has one.
func recorded(configMaps ...string) *unstructured.Unstructured {
	mi := cliOwnedInstance("demo", "default", configMaps...)
	mi.SetUID("uid-1")
	mi.SetResourceVersion("7")
	return mi
}

// ofController is the same instance with the controller as its owner. It has
// been applied. An empty owner leaves spec.owner out.
func ofController(owner string) *unstructured.Unstructured {
	mi := recorded("one")
	spec := map[string]any{"module": map[string]any{"path": "testing.opmodel.dev/modules/demo@v1", "version": "v1.0.0"}}
	if owner != "" {
		spec["owner"] = owner
	}
	mi.Object["spec"] = spec
	mi.Object["status"].(map[string]any)["conditions"] = readyConditions()
	return mi
}

func liveOf(name string) *unstructured.Unstructured {
	cm := renderedConfigMap(name)
	cm.SetResourceVersion("3")
	return cm
}

// nextVersion is an apply of a published version of the module, which the
// controller can apply too.
func (c *applyCluster) nextVersion(configMaps ...string) Request {
	req := c.request(Options{Timeout: time.Second}, configMaps...)
	req.Result.Module = module.ModuleMetadata{ModulePath: "testing.opmodel.dev/modules/demo@v1", Name: "demo", Version: "1.1.0"}
	req.Result.Values = map[string]any{"replicas": int64(2)}
	return req
}

// run is Execute with all that it says: the log, the error and standard output.
func run(ctx context.Context, t *testing.T, c *applyCluster, opts Options, configMaps ...string) (said string, err error) {
	t.Helper()
	log := captureLog(t)
	req := c.nextVersion(configMaps...)
	req.Options.NoPrune, req.Options.AfterCallerWrites = opts.NoPrune, opts.AfterCallerWrites
	stdout := captureStdout(t, func() { err = Execute(ctx, req) })
	said = log.String() + stdout
	if err != nil {
		said += err.Error()
		assert.Empty(t, stdout, "no line of success")
	}
	return said, err
}

// An apply that is under way when the instance moves does not take it back:
// what the move and the controller wrote stays, and the command fails and says
// who has the instance.
func TestExecute_AMoveDuringTheApplyStays(t *testing.T) {
	for name, tc := range map[string]struct {
		during request
		first  bool
	}{
		"while the first object is applied":        {during: applies("one")},
		"while the last object is applied":         {during: applies("new")},
		"while a stale object is deleted":          {during: prunes("stale")},
		"between the read and the write":           {during: writesSpec},
		"between the two writes":                   {during: writesStatus},
		"first install, while objects are applied": {during: applies("one"), first: true},
		"first install, between the two writes":    {during: writesStatus, first: true},
	} {
		for _, owner := range []string{inventory.OwnerController, ""} {
			t.Run(name+", owner "+owner, func(t *testing.T) {
				withReleasedCLIVersion(t)
				cluster := newApplyCluster(recorded("one", "stale"), liveOf("stale"))
				if tc.first {
					cluster = newApplyCluster()
				}
				var moved *unstructured.Unstructured
				cluster.on(tc.during, func() { moved = cluster.moveTo(t, owner) })

				said, err := run(context.Background(), t, cluster, Options{}, "one", "new")

				require.NotNil(t, moved, "the instance was moved")
				requireExitCode(t, err, opmexit.ExitGeneralError)
				assert.Equal(t, moved, cluster.storedInstance(t), "the ModuleInstance is as the move left it")
				assert.Contains(t, said, controllerHasIt)
				assert.Contains(t, said, "opm instance apply")
				if name == "while a stale object is deleted" {
					assert.NotContains(t, said, "nothing was pruned")
				}
			})
		}
	}
}

// An instance that moved and came back is the CLI's, and so is one of which
// only another field changed. The apply records its objects.
func TestExecute_TheApplyRecordsWhileTheOwnerIsTheCLI(t *testing.T) {
	annotate := func(t *testing.T, c *applyCluster) {
		c.storeRecord(t, func(mi *unstructured.Unstructured) {
			mi.SetAnnotations(map[string]string{"seen": mi.GetResourceVersion()})
		})
	}
	thereAndBack := func(t *testing.T, c *applyCluster) {
		c.moveTo(t, inventory.OwnerController)
		c.moveTo(t, inventory.OwnerCLI)
	}
	for name, during := range map[string]func(t *testing.T, c *applyCluster){
		"there, and back with a later object": func(t *testing.T, c *applyCluster) {
			c.on(applies("one"), func() { c.moveTo(t, inventory.OwnerController) })
			c.on(applies("new"), func() { c.moveTo(t, inventory.OwnerCLI) })
		},
		"there and back, before the write of the spec": func(t *testing.T, c *applyCluster) {
			c.on(writesSpec, func() { thereAndBack(t, c) })
		},
		"there and back, between the two writes": func(t *testing.T, c *applyCluster) {
			c.on(writesStatus, func() { thereAndBack(t, c) })
		},
		"another field, while objects are applied": func(t *testing.T, c *applyCluster) {
			c.on(applies("one"), func() { annotate(t, c) })
		},
		"another field, before each write": func(t *testing.T, c *applyCluster) {
			for range 3 {
				c.on(writesSpec, func() { annotate(t, c) })
				c.on(writesStatus, func() { annotate(t, c) })
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			withReleasedCLIVersion(t)
			cluster := newApplyCluster(recorded("one", "stale"), liveOf("stale"))
			during(t, cluster)

			said, err := run(context.Background(), t, cluster, Options{}, "one", "new")

			require.NoError(t, err, said)
			rec := cluster.storedRecord(t)
			assert.Equal(t, inventory.OwnerCLI, rec.Owner)
			assert.Equal(t, "v1.1.0", rec.ModuleVersion)
			assert.ElementsMatch(t, []string{"one", "new"}, entryNames(rec.Inventory.Entries))
			assert.Equal(t, []string{"configmaps/stale"}, cluster.deletes())
		})
	}
}

// An owner that cannot be read is neither "the same" nor "no instance": the
// record is not written, nothing is deleted, and the command ends as it does
// when the write of the record fails.
func TestExecute_AnOwnerThatCannotBeReadIsNotWrittenOver(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		code int
	}{
		"denied":    {apierrors.NewForbidden(moduleInstanceGR, "demo", errors.New("no access")), opmexit.ExitPermissionDenied},
		"no answer": {apierrors.NewServiceUnavailable("shutting down"), opmexit.ExitConnectivityError},
		"a fault":   {apierrors.NewInternalError(errors.New("etcd leader changed")), opmexit.ExitGeneralError},
	} {
		for _, stale := range []bool{false, true} {
			label := name
			if stale {
				label += ", with an object to prune"
			}
			t.Run(label, func(t *testing.T) {
				withReleasedCLIVersion(t)
				cluster := newApplyCluster(recorded("one"))
				if stale {
					cluster = newApplyCluster(recorded("one", "stale"), liveOf("stale"))
				}
				before := cluster.storedInstance(t)
				applied := false
				cluster.on(applies("new"), func() { applied = true })
				cluster.dyn.PrependReactor("get", "moduleinstances", func(k8stesting.Action) (bool, runtime.Object, error) {
					return applied, nil, tc.err
				})

				said, err := run(context.Background(), t, cluster, Options{}, "one", "new")

				requireExitCode(t, err, tc.code)
				assert.Equal(t, before, cluster.storedInstance(t))
				assert.Contains(t, said, "the applied resources are not recorded")
				assert.NotContains(t, said, "looks after", "nobody knows who has it")
				assert.Empty(t, cluster.deletes(), "nothing is deleted for an owner that nobody could read")
			})
		}
	}
}

// A move before the first write leaves the whole cluster as it is.
func TestExecute_AMoveDuringTheChecksChangesNothing(t *testing.T) {
	for name, tc := range map[string]struct {
		during request
		first  bool
		opts   Options
	}{
		"with the first check":                  {during: checks("one")},
		"with the last check":                   {during: checks("new")},
		"first install":                         {during: checks("new"), first: true},
		"without a prune":                       {during: checks("new"), opts: Options{NoPrune: true}},
		"after the caller wrote something else": {during: checks("new"), opts: Options{AfterCallerWrites: true}},
	} {
		t.Run(name, func(t *testing.T) {
			withReleasedCLIVersion(t)
			cluster := newApplyCluster(recorded("one", "stale"), liveOf("stale"))
			if tc.first {
				cluster = newApplyCluster()
			}
			var moved *unstructured.Unstructured
			cluster.on(tc.during, func() { moved = cluster.moveTo(t, inventory.OwnerController) })

			said, err := run(context.Background(), t, cluster, tc.opts, "one", "new")

			require.NotNil(t, moved)
			requireExitCode(t, err, opmexit.ExitGeneralError)
			assert.Empty(t, cluster.stored(), "nothing is written")
			assert.Empty(t, cluster.deletes())
			assert.Equal(t, moved, cluster.storedInstance(t))
			assert.Contains(t, said, controllerHasIt)
			if tc.opts.AfterCallerWrites {
				assert.NotContains(t, strings.ToLower(said), "nothing was changed")
				return
			}
			assert.Contains(t, strings.ToLower(said), "nothing was changed")
		})
	}
}

// Before the first object is applied, an apply can take a port back from
// kubectl. That writes to the object, so a move comes before it too.
func TestExecute_AMoveDuringTheChecksTakesNoFieldOver(t *testing.T) {
	withReleasedCLIVersion(t)
	captureLog(t)
	cluster := editedShop(t)
	cluster.on(patchOf("deployments", "", "shop", true), func() { cluster.moveTo(t, inventory.OwnerController) })

	cluster.unchangedBy(func() {
		err := cluster.execute(Options{}, deployment(9090), service(9090))
		requireExitCode(t, err, opmexit.ExitGeneralError)
	}, deployment(9090), service(9090))

	assert.Empty(t, cluster.storedOf())
	assert.Zero(t, cluster.takeovers)
}

// A finished task that changed is deleted to make room for the new one. That
// delete is a change like the others.
func TestExecute_AMoveDuringTheChecksKeepsTheFinishedTask(t *testing.T) {
	withReleasedCLIVersion(t)
	captureLog(t)
	cluster := jobCluster(t, migrationJob("v1", finishedConditions))
	cluster.on(patchOf("jobs", "", "migrate", true), func() { cluster.moveTo(t, inventory.OwnerController) })

	err := Execute(context.Background(), jobRequest(cluster, Options{Timeout: time.Second}))

	requireExitCode(t, err, opmexit.ExitGeneralError)
	assert.Empty(t, cluster.deletes())
	assert.Empty(t, cluster.stored())
}

// The controller can need what the render of this apply does not have, so an
// apply that lost the instance deletes nothing.
func TestExecute_AMoveBeforeThePruneKeepsTheStaleObject(t *testing.T) {
	for _, owner := range []string{inventory.OwnerController, ""} {
		t.Run("owner "+owner, func(t *testing.T) {
			withReleasedCLIVersion(t)
			cluster := newApplyCluster(recorded("one", "stale"), liveOf("stale"))
			cluster.on(applies("one"), func() { cluster.moveTo(t, owner) })

			said, err := run(context.Background(), t, cluster, Options{}, "one")

			requireExitCode(t, err, opmexit.ExitGeneralError)
			assert.Empty(t, cluster.deletes())
			assert.Contains(t, said, controllerHasIt)
		})
	}
}

// An apply that the cluster refused in part records what it applied, but not
// over a move. It names both, the refusal and the move.
func TestExecute_ARefusedObjectAndAMove(t *testing.T) {
	for name, during := range map[string]request{
		"while objects are applied":  applies("one"),
		"before the spec is written": writesSpec,
		"between the two writes":     writesStatus,
	} {
		t.Run(name, func(t *testing.T) {
			withReleasedCLIVersion(t)
			cluster := newApplyCluster(recorded("one"), liveOf("one"))
			cluster.refuseApply("bad", apierrors.NewForbidden(configMapGR, "bad", errors.New("denied by policy")))
			var moved *unstructured.Unstructured
			cluster.on(during, func() { moved = cluster.moveTo(t, inventory.OwnerController) })

			said, err := run(context.Background(), t, cluster, Options{}, "one", "bad", "new")

			require.NotNil(t, moved)
			requireExitCode(t, err, opmexit.ExitGeneralError)
			assert.Equal(t, moved, cluster.storedInstance(t))
			assert.Contains(t, said, "denied by policy")
			assert.Contains(t, said, controllerHasIt)
			assert.Contains(t, said, "ConfigMap/new", "what was created and no record lists")
			assert.NotContains(t, said, "applied and recorded")
		})
	}
}

// An apply that is interrupted records what it applied, but not over a move.
func TestExecute_AnInterruptAndAMove(t *testing.T) {
	withReleasedCLIVersion(t)
	cluster := newApplyCluster(recorded("one", "stale"), liveOf("one"), liveOf("stale"))
	cluster.honourContexts()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var moved *unstructured.Unstructured
	cluster.on(applies("new"), func() {
		moved = cluster.moveTo(t, inventory.OwnerController)
		cancel()
	})

	said, err := run(ctx, t, cluster, Options{}, "one", "new", "never")

	require.NotNil(t, moved)
	requireExitCode(t, err, opmexit.ExitGeneralError)
	assert.Contains(t, said, "interrupted")
	assert.Contains(t, said, controllerHasIt)
	assert.NotContains(t, said, "applied and recorded")
	assert.Equal(t, moved, cluster.storedInstance(t))
	assert.Empty(t, cluster.deletes())
	assert.NotContains(t, cluster.stored(), "patch configmaps never")
}

// The error names what this apply created and the ModuleInstance does not
// list, because no delete would find it. It names nothing else.
func TestExecute_AMoveNamesWhatNoRecordLists(t *testing.T) {
	withReleasedCLIVersion(t)
	// "gone" is listed and was deleted by hand, so the apply creates it again.
	// "found" is there and not listed, so the apply only changes it.
	cluster := newApplyCluster(recorded("one", "gone"), liveOf("one"), liveOf("found"))
	cluster.on(applies("new"), func() {
		cluster.moveTo(t, inventory.OwnerController)
		// The controller has recorded an object of its own render.
		cluster.storeRecord(t, func(mi *unstructured.Unstructured) {
			other := cliOwnedInstance("demo", "default", "one", "gone", "listed")
			status := mi.Object["status"].(map[string]any)
			status["inventory"] = other.Object["status"].(map[string]any)["inventory"]
		})
	})

	_, err := run(context.Background(), t, cluster, Options{}, "one", "gone", "found", "listed", "new")

	requireExitCode(t, err, opmexit.ExitGeneralError)
	assert.Contains(t, err.Error(), "5 objects")
	assert.Contains(t, err.Error(), "ConfigMap/new")
	for _, name := range []string{"one", "gone", "found", "listed"} {
		assert.NotContains(t, err.Error(), "ConfigMap/"+name)
	}
	assert.Contains(t, err.Error(), "opm instance apply")
}

// The same command again hands the version to the controller, which has the
// instance now.
func TestExecute_TheNextApplyGivesTheVersionToTheController(t *testing.T) {
	withReleasedCLIVersion(t)
	cluster := newApplyCluster(recorded("one"), liveOf("one"), makePlatform("v1.3.0"))
	cluster.on(applies("new"), func() { cluster.moveTo(t, inventory.OwnerController) })
	_, err := run(context.Background(), t, cluster, Options{}, "one", "new")
	requireExitCode(t, err, opmexit.ExitGeneralError)
	sent := len(cluster.stored())

	said, err := run(context.Background(), t, cluster, Options{}, "one", "new")

	require.NoError(t, err, said)
	rec := cluster.storedRecord(t)
	assert.Equal(t, inventory.OwnerController, rec.Owner)
	assert.Equal(t, "v1.1.0", rec.ModuleVersion)
	assert.Equal(t, map[string]any{"replicas": int64(2)}, rec.SpecValues)
	assert.Equal(t, []string{"patch moduleinstances demo"}, cluster.stored()[sent:], "the controller does the rest")
}

// The same the other way: an apply that read an instance of the controller
// does not give it back to the controller after the CLI got it.
func TestExecute_AMoveToTheCLIStays(t *testing.T) {
	for _, owner := range []string{inventory.OwnerController, ""} {
		for name, before := range map[string]func(c *applyCluster, move func()){
			"right after the read": func(c *applyCluster, move func()) {
				read := false
				c.dyn.PrependReactor("get", "moduleinstances", func(a k8stesting.Action) (bool, runtime.Object, error) {
					if read {
						return false, nil, nil
					}
					read = true
					obj, err := c.dyn.Tracker().Get(a.GetResource(), "default", "demo")
					if err != nil {
						return true, nil, err
					}
					old := obj.DeepCopyObject()
					move()
					return true, old, nil
				})
			},
			"between the read and the write": func(c *applyCluster, move func()) { c.on(writesSpec, move) },
		} {
			t.Run(name+", owner "+owner, func(t *testing.T) {
				withReleasedCLIVersion(t)
				cluster := newApplyCluster(ofController(owner), makePlatform("v1.3.0"))
				var moved *unstructured.Unstructured
				before(cluster, func() { moved = cluster.moveTo(t, inventory.OwnerCLI) })

				said, err := run(context.Background(), t, cluster, Options{}, "one", "new")

				require.NotNil(t, moved)
				requireExitCode(t, err, opmexit.ExitGeneralError)
				assert.Equal(t, moved, cluster.storedInstance(t))
				assert.Contains(t, said, cliHasIt)
				assert.Contains(t, said, "opm instance apply")
				assert.NotContains(t, said, "waiting for the controller to reconcile")
				assert.NotContains(t, strings.Join(cluster.stored(), "\n"), "configmaps")
			})
		}
	}
}

// The controller writes its status while the CLI edits the spec. That is no
// move.
func TestExecute_AStatusOfTheControllerDoesNotStopTheEdit(t *testing.T) {
	withReleasedCLIVersion(t)
	cluster := newApplyCluster(ofController(inventory.OwnerController), makePlatform("v1.3.0"))
	cluster.on(writesSpec, func() {
		cluster.storeRecord(t, func(mi *unstructured.Unstructured) {
			mi.Object["status"].(map[string]any)["lastAppliedVersion"] = "v1.0.0"
		})
	})

	said, err := run(context.Background(), t, cluster, Options{}, "one")

	require.NoError(t, err, said)
	assert.Equal(t, "v1.1.0", cluster.storedRecord(t).ModuleVersion)
	assert.Equal(t, inventory.OwnerController, cluster.storedRecord(t).Owner)
}
