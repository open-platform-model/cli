package apply

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes/kubetest"
)

const (
	// anyWrongValue is in every report of a wrong value.
	anyWrongValue = "opmodel.dev/keep has the value"
	untilCorrect  = "The object is kept until it is corrected"
)

// wrongValue is the report of the wrong value of object; then is what happens
// to the object.
func wrongValue(object, value, then string) string {
	return fmt.Sprintf(`%s: the annotation opmodel.dev/keep has the value %q; allowed are "true" and "false". %s`, object, value, then)
}

// wrongInModule is the report of a wrong value that only the module writes.
func wrongInModule(object, value string) string {
	return fmt.Sprintf(`%s: the annotation opmodel.dev/keep has the value %q in the module; allowed are "true" and "false". The mark set by hand stays`, object, value)
}

// keeping sets the keep annotation of obj to value.
func keeping(obj *unstructured.Unstructured, value string) *unstructured.Unstructured {
	obj.SetAnnotations(map[string]string{opmlabels.AnnotationKeep: value})
	return obj
}

func demoSecret(name string) *unstructured.Unstructured {
	return ownLive("Secret", "default", name, "uuid-1")
}

// secretsCluster holds objs and serves the apply of a Secret.
func secretsCluster(objs ...*unstructured.Unstructured) *applyCluster {
	c := newApplyCluster(objs...)
	c.dyn.PrependReactor("patch", "secrets", kubetest.KeepsAnnotations(c.dyn.Tracker()))
	return c
}

// rendering is an apply of the instance "demo" that renders the ConfigMap
// "keep" and objs.
func (c *applyCluster) rendering(opts Options, objs ...*unstructured.Unstructured) Request {
	req := c.request(opts, "keep")
	req.Result.Resources = append(req.Result.Resources, objs...)
	return req
}

// reads counts the reads of the object name.
func (c *applyCluster) reads(resource, name string) int {
	n := 0
	for _, a := range c.dyn.Actions() {
		if get, ok := a.(k8stesting.GetAction); ok && a.GetVerb() == "get" && a.GetResource().Resource == resource && get.GetName() == name {
			n++
		}
	}
	return n
}

// assertReports holds that log warns with each text once, and of no other
// wrong value.
func assertReports(t *testing.T, log string, texts ...string) {
	t.Helper()
	for _, text := range texts {
		assert.Equal(t, 1, linesWith(log, "WARN", text), "one warning says %q:\n%s", text, log)
	}
	assert.Equal(t, len(texts), strings.Count(log, anyWrongValue), log)
}

// assertNoWarning holds that log warns of nothing but the ModuleInstance
// definition of the fake cluster, which is an older one.
func assertNoWarning(t *testing.T, log string) {
	t.Helper()
	assert.Equal(t, linesWith(log, "WARN", "the ModuleInstance CRD has no status.revisions"), strings.Count(log, "WARN"), log)
}

// runBoth runs do for an apply and for its dry run.
func runBoth(t *testing.T, do func(t *testing.T, dryRun bool)) {
	t.Helper()
	for name, dryRun := range map[string]bool{"apply": false, "dry run": true} {
		t.Run(name, func(t *testing.T) {
			withReleasedCLIVersion(t)
			do(t, dryRun)
		})
	}
}

// A wrong value is reported once, whether the module sets it or somebody set
// it by hand, and the object is applied and recorded as any other.
func TestExecute_ReportsAWrongKeepValue(t *testing.T) {
	for name, tc := range map[string]struct {
		live, rendered *unstructured.Unstructured
		value          string
	}{
		"the module sets it, new object": {nil, keeping(demoSecret("db"), "yes"), "yes"},
		"the module sets it":             {demoSecret("db"), keeping(demoSecret("db"), "yes"), "yes"},
		"set by hand":                    {keeping(demoSecret("db"), "ture"), demoSecret("db"), "ture"},
		"an empty value set by hand":     {keeping(demoSecret("db"), ""), demoSecret("db"), ""},
	} {
		t.Run(name, func(t *testing.T) {
			runBoth(t, func(t *testing.T, dryRun bool) {
				logBuf := captureLog(t)
				objs := []*unstructured.Unstructured{recordOf("uuid-1", secretEntry("db"))}
				if tc.live != nil {
					objs = append(objs, tc.live.DeepCopy())
				}
				cluster := secretsCluster(objs...)

				captureStdout(t, func() {
					require.NoError(t, Execute(context.Background(), cluster.rendering(Options{DryRun: dryRun}, tc.rendered.DeepCopy())))
				})

				assertReports(t, logBuf.String(), wrongValue("Secret/default/db", tc.value, untilCorrect))
				entries, written := cluster.writtenInventory(t)
				if dryRun {
					assert.Empty(t, cluster.stored())
					assert.False(t, written)
					return
				}
				assert.Contains(t, cluster.stored(), "patch secrets db")
				assert.ElementsMatch(t, []string{"keep", "db"}, entryNames(entries))
			})
		})
	}
}

// Nothing is said of an allowed value, of an object without the annotation,
// and of a wrong value that this apply corrects.
func TestExecute_NoReportOfAnAllowedKeepValue(t *testing.T) {
	runBoth(t, func(t *testing.T, dryRun bool) {
		logBuf := captureLog(t)
		cluster := secretsCluster(recordOf("uuid-1", secretEntry("by-hand"), secretEntry("corrected"), secretEntry("old")),
			keeping(demoSecret("by-hand"), "true"), kubetest.Applied(t, nil, keeping(demoSecret("corrected"), "ture"), byCLI), keeping(demoSecret("old"), "true"))

		captureStdout(t, func() {
			require.NoError(t, Execute(context.Background(), cluster.rendering(Options{DryRun: dryRun}, demoSecret("by-hand"),
				keeping(demoSecret("corrected"), "true"), keeping(demoSecret("no"), "false"), demoSecret("plain"))))
		})

		assert.NotContains(t, logBuf.String(), anyWrongValue)
		assertNoWarning(t, logBuf.String())
	})
}

// An apply that fails for one object still reports the value of another that
// was applied, and fails as without it.
func TestExecute_ReportsAWrongKeepValueBesideAFailure(t *testing.T) {
	report := wrongValue("Secret/default/db", "ture", untilCorrect)

	t.Run("a refused object", func(t *testing.T) {
		withReleasedCLIVersion(t)
		logBuf := captureLog(t)
		cluster := secretsCluster()
		cluster.refuseApply("keep", apierrors.NewForbidden(configMapGR, "keep", errors.New("denied by policy")))

		err := Execute(context.Background(), cluster.rendering(Options{}, keeping(demoSecret("db"), "ture")))

		requireExitCode(t, err, opmexit.ExitGeneralError)
		assert.Contains(t, err.Error(), "1 resource(s) failed to apply")
		assertReports(t, logBuf.String(), report)
		entries, _ := cluster.writtenInventory(t)
		assert.Equal(t, []string{"db"}, entryNames(entries))
	})
	t.Run("a refused object in a dry run", func(t *testing.T) {
		withReleasedCLIVersion(t)
		logBuf := captureLog(t)
		cluster := secretsCluster()
		cluster.dyn.PrependReactor("patch", "configmaps", func(k8stesting.Action) (bool, runtime.Object, error) {
			return true, nil, apierrors.NewForbidden(configMapGR, "keep", errors.New("denied by policy"))
		})

		err := Execute(context.Background(), cluster.rendering(Options{DryRun: true}, keeping(demoSecret("db"), "ture")))

		requireExitCode(t, err, opmexit.ExitGeneralError)
		assert.Contains(t, err.Error(), "dry run failed: 1 of 2")
		assertReports(t, logBuf.String(), report)
	})
	t.Run("the apply stops", func(t *testing.T) {
		withReleasedCLIVersion(t)
		logBuf := captureLog(t)
		cluster := secretsCluster()
		req := cluster.rendering(Options{}, keeping(demoSecret("db"), "ture"), &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": "unknown.example/v1", "kind": "Thing", "metadata": map[string]any{"name": "t", "namespace": "default"},
		}})
		req.K8sClient.Resources = &failsLater{ResourceResolver: req.K8sClient.Resources, group: "unknown.example"}

		require.Error(t, Execute(context.Background(), req))

		require.Contains(t, cluster.stored(), "patch secrets db", "the Secret was applied before the apply stopped")
		assertReports(t, logBuf.String(), report)
	})
}

// A stale object that its wrong value keeps is listed as kept and reported
// once, a claim too, with and without --delete-data.
func TestExecute_ReportsAWrongKeepValueOfAStaleObject(t *testing.T) {
	for _, deleteData := range []bool{false, true} {
		t.Run(fmt.Sprintf("deleteData=%v", deleteData), func(t *testing.T) {
			runBoth(t, func(t *testing.T, dryRun bool) {
				logBuf := captureLog(t)
				cluster := newApplyCluster(
					recordOf("uuid-1", configMapEntry("keep"), secretEntry("db"), secretEntry("fine"), claimEntry("data")),
					keeping(demoSecret("db"), "ture"), keeping(demoSecret("fine"), "true"),
					keeping(ownLive("PersistentVolumeClaim", "default", "data", "uuid-1"), "ture"),
				)

				captureStdout(t, func() {
					require.NoError(t, Execute(context.Background(), cluster.request(Options{DryRun: dryRun, DeleteData: deleteData}, "keep")))
				})

				log := logBuf.String()
				assertReports(t, log, wrongValue("Secret/default/db", "ture", untilCorrect),
					wrongValue("PersistentVolumeClaim/default/data", "ture", untilCorrect))
				for _, object := range []string{"Secret/default/db", "Secret/default/fine", "PersistentVolumeClaim/default/data"} {
					assert.Equal(t, 1, linesWith(log, object, "= kept"), log)
				}
				assert.Empty(t, cluster.deletes())
				if entries, written := cluster.writtenInventory(t); !dryRun {
					require.True(t, written)
					assert.Equal(t, []string{"keep"}, entryNames(entries), "what its mark keeps leaves the inventory")
				}
			})
		})
	}
}

// A stale object of another instance stays because of its owner: its value is
// not reported.
func TestExecute_NoReportOfAnotherInstancesKeepValue(t *testing.T) {
	runBoth(t, func(t *testing.T, dryRun bool) {
		logBuf := captureLog(t)
		cluster := newApplyCluster(recordOf("uuid-1", configMapEntry("keep"), secretEntry("theirs")),
			keeping(ownLive("Secret", "default", "theirs", "uuid-other"), "ture"))

		captureStdout(t, func() {
			require.NoError(t, Execute(context.Background(), cluster.request(Options{DryRun: dryRun}, "keep")))
		})

		assert.NotContains(t, logBuf.String(), anyWrongValue)
		assert.Empty(t, cluster.deletes())
	})
}

// The value of a stale object is read once more after the prune judged it. A
// read that fails, or that meets a cancel, reports nothing and changes neither
// what is pruned nor how the apply ends.
func TestExecute_AFailedReadOfAStaleKeepValue(t *testing.T) {
	staleDB := func() *applyCluster {
		return newApplyCluster(recordOf("uuid-1", configMapEntry("keep"), secretEntry("db")), keeping(demoSecret("db"), "ture"))
	}
	fromTheSecondRead := func(c *applyCluster, answer func() error) {
		reads := 0
		c.dyn.PrependReactor("get", "secrets", func(k8stesting.Action) (bool, runtime.Object, error) {
			reads++
			if reads < 2 {
				return false, nil, nil
			}
			return true, nil, answer()
		})
	}
	t.Run("the read fails", func(t *testing.T) {
		withReleasedCLIVersion(t)
		logBuf := captureLog(t)
		cluster := staleDB()
		fromTheSecondRead(cluster, func() error { return apierrors.NewForbidden(secretGVR.GroupResource(), "db", errors.New("no RBAC")) })

		captureStdout(t, func() {
			require.NoError(t, Execute(context.Background(), cluster.request(Options{}, "keep")))
		})

		assert.Equal(t, 2, cluster.reads("secrets", "db"))
		assert.Equal(t, 1, linesWith(logBuf.String(), "Secret/default/db", "= kept"), logBuf.String())
		assertNoWarning(t, logBuf.String())
		entries, written := cluster.writtenInventory(t)
		require.True(t, written)
		assert.Equal(t, []string{"keep"}, entryNames(entries))
	})
	t.Run("the apply is canceled", func(t *testing.T) {
		withReleasedCLIVersion(t)
		logBuf := captureLog(t)
		cluster := staleDB()
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		fromTheSecondRead(cluster, func() error {
			cancel()
			return context.Canceled
		})

		var err error
		captureStdout(t, func() { err = Execute(ctx, cluster.request(Options{}, "keep")) })

		require.Equal(t, 2, cluster.reads("secrets", "db"))
		requireExitCode(t, err, opmexit.ExitGeneralError)
		assert.Contains(t, err.Error(), "everything was applied and recorded before it stopped")
		assertNoWarning(t, logBuf.String())
		entries, written := cluster.writtenInventory(t)
		require.True(t, written)
		assert.Equal(t, []string{"keep"}, entryNames(entries))
	})
}

// Where nothing is marked, looking for a wrong value sends no request: the
// ones below are what the guard, the dry run, the apply and the prune need.
func TestExecute_NoRequestForAKeepValueWithoutAMark(t *testing.T) {
	withReleasedCLIVersion(t)
	captureLog(t)
	cluster := secretsCluster(recordOf("uuid-1", secretEntry("db"), secretEntry("old"), claimEntry("data")),
		demoSecret("db"), demoSecret("old"), ownLive("PersistentVolumeClaim", "default", "data", "uuid-1"))

	captureStdout(t, func() {
		require.NoError(t, Execute(context.Background(), cluster.rendering(Options{}, demoSecret("db"))))
	})

	assert.Equal(t, []int{2, 1, 1, 1}, []int{
		cluster.reads("secrets", "db"), cluster.reads("secrets", "old"), cluster.reads("persistentvolumeclaims", "data"),
		cluster.reads("platforms", inventory.PlatformSingletonName),
	})
}

// controllerCluster holds the controller-managed instance "demo", ready, and a
// running controller whose Platform reports version; empty is a Platform
// without one.
func controllerCluster(t *testing.T, version string, live ...*unstructured.Unstructured) *applyCluster {
	t.Helper()
	rec := recordOf("uuid-1", secretEntry("db"))
	require.NoError(t, unstructured.SetNestedField(rec.Object, inventory.OwnerController, "spec", "owner"))
	require.NoError(t, unstructured.SetNestedField(rec.Object, true, "spec", "prune"))
	require.NoError(t, unstructured.SetNestedSlice(rec.Object, []any{map[string]any{
		"type": "Ready", "status": "True", "reason": "ReconciliationSucceeded",
	}}, "status", "conditions"))
	deployment := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "apps/v1", "kind": "Deployment",
		"metadata": map[string]any{"name": inventory.ControllerDeploymentName, "namespace": inventory.ControllerNamespace},
	}}
	return newApplyCluster(append([]*unstructured.Unstructured{rec, deployment, makePlatform(version)}, live...)...)
}

// editing is an apply of the controller-managed instance that renders objs.
func (c *applyCluster) editing(dryRun bool, objs ...*unstructured.Unstructured) Request {
	req := c.request(Options{DryRun: dryRun, Timeout: 5 * time.Second})
	req.Result.Resources = objs
	req.Result.Module = guardedResult().Module
	return req
}

// For an instance of the controller the report says what that controller does
// with the object. The spec is written as without the wrong value, and no
// object of the instance is read for it.
func TestExecute_ReportsAWrongKeepValueToTheControllersInstance(t *testing.T) {
	for name, tc := range map[string]struct{ version, then string }{
		"knows the mark":     {"1.7.0", untilCorrect},
		"is older":           {"1.6.0", "The controller in this cluster (1.6.0) does not know the annotation and deletes the object all the same"},
		"reports no version": {"", "A controller from 1.7.0 on keeps the object until it is corrected, an older one deletes it"},
	} {
		t.Run(name, func(t *testing.T) {
			runBoth(t, func(t *testing.T, dryRun bool) {
				run := func(rendered *unstructured.Unstructured) (string, *applyCluster) {
					logBuf := captureLog(t)
					cluster := controllerCluster(t, tc.version, keeping(demoSecret("db"), "by hand"))
					captureStdout(t, func() {
						require.NoError(t, Execute(context.Background(), cluster.editing(dryRun, rendered, keeping(demoSecret("no"), "false"))))
					})
					return logBuf.String(), cluster
				}

				log, cluster := run(keeping(demoSecret("db"), "ture"))
				assertReports(t, log, wrongValue("Secret/default/db", "ture", tc.then))
				assert.Zero(t, cluster.reads("secrets", "db"))

				plainLog, plain := run(demoSecret("db"))
				assert.NotContains(t, plainLog, anyWrongValue, "a value set by hand is the controller's to report")
				assert.Equal(t, plain.writtenDocument(t, ""), cluster.writtenDocument(t, ""))
				assert.Equal(t, plain.writes(), cluster.writes())
				if dryRun {
					assert.Empty(t, cluster.writes())
				}
			})
		})
	}
}

// Without a wrong value the version of the controller is not asked for: the
// one read of the Platform is the gate of a real apply.
func TestExecute_TheControllersVersionIsNotReadWithoutAWrongKeepValue(t *testing.T) {
	runBoth(t, func(t *testing.T, dryRun bool) {
		captureLog(t)
		cluster := controllerCluster(t, "1.6.0")
		captureStdout(t, func() {
			require.NoError(t, Execute(context.Background(), cluster.editing(dryRun, demoSecret("db"), keeping(demoSecret("yes"), "true"))))
		})

		want := 1
		if dryRun {
			want = 0
		}
		assert.Equal(t, want, cluster.reads("platforms", inventory.PlatformSingletonName))
	})
}
