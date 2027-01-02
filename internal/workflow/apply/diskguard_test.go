package apply

import (
	"bytes"
	"context"
	"errors"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	k8stesting "k8s.io/client-go/testing"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
)

var (
	statefulSetGVR = schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "statefulsets"}
	claimGVR       = schema.GroupVersionResource{Version: "v1", Resource: "persistentvolumeclaims"}
)

// The two shapes of the disk of volume "data" of component "db" of instance
// "demo": the claim the pod template names, and the claim of a claim template.
const (
	namedClaim    = "demo-db-data"
	templateClaim = "data-demo-db-0"
)

func diskLabels() map[string]any {
	return map[string]any{
		opmlabels.ManagedBy: opmlabels.ManagedByCLI, opmlabels.ModuleInstanceName: "demo",
		opmlabels.ModuleInstanceUUID: "uuid-1",
		opmlabels.ComponentName:      "db", opmlabels.Name: "db",
	}
}

// diskSet is the StatefulSet of the app, with a claim template or with a
// named claim for its volume.
func diskSet(templated bool) *unstructured.Unstructured {
	pod := map[string]any{"containers": []any{map[string]any{"name": "db", "image": "db:1"}}}
	spec := map[string]any{"serviceName": "demo-db", "template": map[string]any{"spec": pod}}
	if templated {
		spec["volumeClaimTemplates"] = []any{map[string]any{"metadata": map[string]any{"name": "data"}}}
	} else {
		pod["volumes"] = []any{map[string]any{"name": "data", "persistentVolumeClaim": map[string]any{"claimName": namedClaim}}}
	}
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "apps/v1", "kind": "StatefulSet",
		"metadata": map[string]any{"name": "demo-db", "namespace": "default", "uid": "uid-sts", "labels": diskLabels()},
		"spec":     spec,
	}}
}

func diskClaim(name string) *unstructured.Unstructured {
	labels := diskLabels()
	labels[opmlabels.VolumeName] = "data"
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "v1", "kind": "PersistentVolumeClaim",
		"metadata": map[string]any{"name": name, "namespace": "default", "uid": "uid-" + name, "labels": labels},
		"spec":     map[string]any{"accessModes": []any{"ReadWriteOnce"}},
	}}
}

// releasedDisk is a claim the user took the instance label off.
func releasedDisk(name string) *unstructured.Unstructured {
	claim := diskClaim(name)
	labels := claim.GetLabels()
	delete(labels, opmlabels.ModuleInstanceName)
	claim.SetLabels(labels)
	return claim
}

// diskRender is the new version of the app in one of the two shapes.
func diskRender(templated bool) []*unstructured.Unstructured {
	if templated {
		return []*unstructured.Unstructured{diskSet(true)}
	}
	claim := diskClaim(namedClaim)
	claim.SetUID("")
	return []*unstructured.Unstructured{claim, diskSet(false)}
}

// diskCluster is a cluster that serves the apply of StatefulSets and claims.
func diskCluster(objs ...*unstructured.Unstructured) *applyCluster {
	c := newApplyCluster(objs...)
	for _, resource := range []string{"statefulsets", "persistentvolumeclaims"} {
		c.dyn.PrependReactor("patch", resource, func(action k8stesting.Action) (bool, runtime.Object, error) {
			obj := &unstructured.Unstructured{}
			if err := obj.UnmarshalJSON(action.(k8stesting.PatchAction).GetPatch()); err != nil {
				return true, nil, err
			}
			return true, obj, nil
		})
	}
	return c
}

func diskRequest(c *applyCluster, opts Options, templated bool) Request {
	req := c.request(opts)
	req.Result.Resources = diskRender(templated)
	return req
}

// Every change of disk is refused before the first write, in a dry run as in
// a real one, and no option lifts it.
func TestExecute_RefusesAnEmptyDisk(t *testing.T) {
	cases := map[string]struct {
		live      []*unstructured.Unstructured
		templated bool // the new version
		today     string
		fresh     string
	}{
		"claim to claim template, the app runs": {
			live: []*unstructured.Unstructured{diskSet(false), diskClaim(namedClaim)}, templated: true,
			today: namedClaim, fresh: templateClaim,
		},
		"claim to claim template, the StatefulSet was deleted": {
			live: []*unstructured.Unstructured{diskClaim(namedClaim)}, templated: true,
			today: namedClaim, fresh: templateClaim,
		},
		"claim template to claim, the app runs": {
			live: []*unstructured.Unstructured{diskSet(true), diskClaim(templateClaim)}, templated: false,
			today: templateClaim, fresh: namedClaim,
		},
		"claim template to claim, the StatefulSet was deleted": {
			live: []*unstructured.Unstructured{diskClaim(templateClaim)}, templated: false,
			today: templateClaim, fresh: namedClaim,
		},
		"both claims exist, the StatefulSet was deleted": {
			live: []*unstructured.Unstructured{diskClaim(namedClaim), diskClaim(templateClaim)}, templated: true,
			today: namedClaim, fresh: templateClaim,
		},
		"an empty leftover beside the running app": {
			live: []*unstructured.Unstructured{diskSet(false), diskClaim(namedClaim), diskClaim(templateClaim)}, templated: true,
			today: namedClaim, fresh: templateClaim,
		},
	}
	options := map[string]Options{
		"plain": {}, "--force": {Force: true}, "--delete-data": {DeleteData: true},
		"--no-prune": {NoPrune: true}, "--dry-run": {DryRun: true}, "--dry-run --force": {DryRun: true, Force: true},
	}
	for name, tc := range cases {
		for flags, opts := range options {
			t.Run(name+" "+flags, func(t *testing.T) {
				withReleasedCLIVersion(t)
				captureLog(t)
				cluster := diskCluster(tc.live...)

				err := Execute(context.Background(), diskRequest(cluster, opts, tc.templated))

				requireExitCode(t, err, opmexit.ExitValidationError)
				var refusal *kubernetes.DiskRefusalError
				require.ErrorAs(t, err, &refusal)
				require.Len(t, refusal.Moves, 1)
				assert.Equal(t, tc.today, refusal.Moves[0].Today)
				assert.Equal(t, tc.fresh, refusal.Moves[0].New)
				assert.Contains(t, err.Error(), "Nothing was changed")
				assert.Empty(t, cluster.writes(), "nothing is sent, the server-side dry run included")
			})
		}
	}
}

// What the rule lets through still applies.
func TestExecute_DiskGuardLetsThrough(t *testing.T) {
	cases := map[string]struct {
		live      []*unstructured.Unstructured
		templated bool
	}{
		"a first install": {templated: true},
		"the same shape":  {live: []*unstructured.Unstructured{diskSet(true), diskClaim(templateClaim)}, templated: true},
		"the data was copied and the old claim lost its label": {
			live: []*unstructured.Unstructured{releasedDisk(namedClaim), diskClaim(templateClaim)}, templated: true,
		},
		"the disk was moved and the StatefulSet deleted": {
			live: []*unstructured.Unstructured{diskClaim(templateClaim)}, templated: true,
		},
		"the old claim was deleted with the app": {templated: false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			withReleasedCLIVersion(t)
			captureLog(t)
			cluster := diskCluster(tc.live...)

			err := Execute(context.Background(), diskRequest(cluster, Options{DryRun: true}, tc.templated))

			require.NoError(t, err)
			assert.NotEmpty(t, cluster.writes(), "the objects reach the server-side dry run")
		})
	}
}

// Somebody moved the volume of the running StatefulSet to a claim of their own.
// The apply is refused only when the module brings its own claim and the other
// claim exists. The upgrade notes of 1.6.1 say so.
func TestExecute_DiskGuardAndAVolumeMovedByHand(t *testing.T) {
	const byHand = "by-hand"
	withVolume := func(source map[string]any) *unstructured.Unstructured {
		set := diskSet(false)
		source["name"] = "data"
		require.NoError(t, unstructured.SetNestedSlice(set.Object, []any{source}, "spec", "template", "spec", "volumes"))
		return set
	}
	moved := func() *unstructured.Unstructured {
		return withVolume(map[string]any{"persistentVolumeClaim": map[string]any{"claimName": byHand}})
	}
	emptyDir := []*unstructured.Unstructured{withVolume(map[string]any{"emptyDir": map[string]any{}})}
	for name, tc := range map[string]struct {
		live, module []*unstructured.Unstructured
		refused      bool
	}{
		"the module brings its claim":                  {[]*unstructured.Unstructured{moved(), diskClaim(namedClaim), releasedDisk(byHand)}, diskRender(false), true},
		"the claim set by hand has the instance label": {[]*unstructured.Unstructured{moved(), diskClaim(namedClaim), diskClaim(byHand)}, diskRender(false), true},
		"the claim set by hand does not exist":         {[]*unstructured.Unstructured{moved(), diskClaim(namedClaim)}, diskRender(false), false},
		"the module names a claim it does not bring":   {[]*unstructured.Unstructured{moved(), releasedDisk(namedClaim), releasedDisk(byHand)}, diskRender(false)[1:], false},
		"the module has an emptyDir":                   {[]*unstructured.Unstructured{moved(), releasedDisk(byHand)}, emptyDir, false},
	} {
		for flags, opts := range map[string]Options{"apply": {}, "dry run": {DryRun: true}} {
			t.Run(name+", "+flags, func(t *testing.T) {
				withReleasedCLIVersion(t)
				captureLog(t)
				cluster := diskCluster(append([]*unstructured.Unstructured{cliOwnedInstance("demo", "default")}, tc.live...)...)
				req := cluster.request(opts)
				req.Result.Resources = tc.module

				err := Execute(context.Background(), req)

				if !tc.refused {
					require.NoError(t, err)
					assert.NotEmpty(t, cluster.writes())
					return
				}
				requireExitCode(t, err, opmexit.ExitValidationError)
				assert.ErrorContains(t, err, byHand)
				assert.Empty(t, cluster.writes())
			})
		}
	}
}

// A claim the caller may not read refuses only what the running StatefulSet
// shows, and names the right.
func TestExecute_DiskGuardAndAForbiddenClaim(t *testing.T) {
	forbidden := apierrors.NewForbidden(claimGVR.GroupResource(), namedClaim, errors.New("no access"))
	deny := func(c *applyCluster) {
		for _, verb := range []string{"get", "list"} {
			c.dyn.PrependReactor(verb, "persistentvolumeclaims", func(k8stesting.Action) (bool, runtime.Object, error) {
				return true, nil, forbidden
			})
		}
	}

	t.Run("the running app shows the change", func(t *testing.T) {
		withReleasedCLIVersion(t)
		captureLog(t)
		cluster := diskCluster(diskSet(false), diskClaim(namedClaim))
		deny(cluster)

		err := Execute(context.Background(), diskRequest(cluster, Options{}, true))

		requireExitCode(t, err, opmexit.ExitValidationError)
		assert.Contains(t, err.Error(), "get persistentvolumeclaims in namespace default")
		assert.Empty(t, cluster.writes())
	})
	t.Run("no StatefulSet, the data is known and the new claim unread", func(t *testing.T) {
		withReleasedCLIVersion(t)
		captureLog(t)
		cluster := diskCluster(diskClaim(namedClaim))
		cluster.dyn.PrependReactor("get", "persistentvolumeclaims", func(a k8stesting.Action) (bool, runtime.Object, error) {
			if a.(k8stesting.GetAction).GetName() == templateClaim {
				return true, nil, forbidden
			}
			return false, nil, nil
		})

		err := Execute(context.Background(), diskRequest(cluster, Options{DryRun: true}, true))

		requireExitCode(t, err, opmexit.ExitValidationError)
		assert.Contains(t, err.Error(), "get persistentvolumeclaims in namespace default")
		assert.Empty(t, cluster.writes())
	})
	t.Run("no StatefulSet, no verdict", func(t *testing.T) {
		withReleasedCLIVersion(t)
		captureLog(t)
		cluster := diskCluster(diskClaim(namedClaim))
		deny(cluster)

		require.NoError(t, Execute(context.Background(), diskRequest(cluster, Options{DryRun: true}, true)))
	})
}

// A read that fails in another way stops the apply: the guard has no verdict
// without it.
func TestExecute_DiskGuardStopsOnAFailedRead(t *testing.T) {
	for _, tc := range []struct{ verb, resource string }{
		{"get", "statefulsets"}, {"get", "persistentvolumeclaims"}, {"list", "persistentvolumeclaims"},
	} {
		t.Run(tc.verb+" "+tc.resource, func(t *testing.T) {
			withReleasedCLIVersion(t)
			captureLog(t)
			cluster := diskCluster()
			cause := apierrors.NewServiceUnavailable("down")
			cluster.dyn.PrependReactor(tc.verb, tc.resource, func(k8stesting.Action) (bool, runtime.Object, error) {
				return true, nil, cause
			})
			req := diskRequest(cluster, Options{DryRun: true}, true)
			// Without the ownership guard's own read of the same object.
			err := guardDisks(context.Background(), req, nil, req.Result.Resources, nil, false, true)

			requireExitCode(t, err, opmexit.ExitConnectivityError)
			assert.ErrorIs(t, err, cause)
			assert.Empty(t, cluster.writes())
		})
	}
}

// On a controller-managed instance the cli writes only the spec; it refuses
// that write too, and needs no right on the objects to go on.
func TestExecute_DiskGuardOnAControllerManagedInstance(t *testing.T) {
	controllerOwned := func() *unstructured.Unstructured {
		rec := cliOwnedInstance("demo", "default")
		require.NoError(t, unstructured.SetNestedField(rec.Object, inventory.OwnerController, "spec", "owner"))
		return rec
	}
	for name, opts := range map[string]Options{"apply": {}, "dry run": {DryRun: true}} {
		t.Run(name, func(t *testing.T) {
			withReleasedCLIVersion(t)
			captureLog(t)
			cluster := diskCluster(controllerOwned(), diskSet(false), diskClaim(namedClaim))
			req := diskRequest(cluster, opts, true)
			req.Result.Module.ModulePath, req.Result.Module.Version = "example.com/m/db@v0", "0.1.0"

			err := Execute(context.Background(), req)

			requireExitCode(t, err, opmexit.ExitValidationError)
			var refusal *kubernetes.DiskRefusalError
			assert.ErrorAs(t, err, &refusal, err)
			assert.Empty(t, cluster.writes())
		})
	}
	// A controller that does not know the annotation sets the named field, so
	// the guard judges what the module says.
	for controller, refused := range map[string]bool{"": true, "1.6.1": true, inventory.UnmanagedFieldsSince: false} {
		t.Run("the disk is a named field, controller "+controller, func(t *testing.T) {
			captureLog(t)
			const field = `.spec.template.spec.volumes[name="data"].persistentVolumeClaim.claimName`
			moved := diskSet(false)
			require.NoError(t, unstructured.SetNestedSlice(moved.Object, []any{
				map[string]any{"name": "data", "persistentVolumeClaim": map[string]any{"claimName": "moved-data"}},
			}, "spec", "template", "spec", "volumes"))
			platform := &unstructured.Unstructured{Object: map[string]any{
				"apiVersion": "opmodel.dev/v1alpha1", "kind": "Platform",
				"metadata": map[string]any{"name": inventory.PlatformSingletonName},
				"status":   map[string]any{"controllerVersion": controller},
			}}
			cluster := diskCluster(naming(moved, field), diskClaim("moved-data"), diskClaim(namedClaim))
			require.NoError(t, cluster.dyn.Tracker().Create(inventory.PlatformGVR, platform, ""))
			req := diskRequest(cluster, Options{}, false)

			err := guardDisks(context.Background(), req, nil, req.Result.Resources, nil, true, true)

			if refused {
				var refusal *kubernetes.DiskRefusalError
				require.ErrorAs(t, err, &refusal)
				return
			}
			assert.NoError(t, err)
		})
	}
	t.Run("no right to read StatefulSets", func(t *testing.T) {
		captureLog(t)
		cluster := diskCluster(diskSet(false), diskClaim(namedClaim))
		cluster.dyn.PrependReactor("get", "statefulsets", func(k8stesting.Action) (bool, runtime.Object, error) {
			return true, nil, apierrors.NewForbidden(statefulSetGVR.GroupResource(), "demo-db", errors.New("no access"))
		})
		req := diskRequest(cluster, Options{}, true)

		assert.NoError(t, guardDisks(context.Background(), req, nil, req.Result.Resources, nil, true, true))
	})
}

// Without any right on claims, the warning says that no disk was checked.
func TestExecute_DiskGuardSaysThatNothingWasChecked(t *testing.T) {
	deny := func(c *applyCluster, verbs ...string) {
		for _, verb := range verbs {
			c.dyn.PrependReactor(verb, "persistentvolumeclaims", func(k8stesting.Action) (bool, runtime.Object, error) {
				return true, nil, apierrors.NewForbidden(claimGVR.GroupResource(), namedClaim, errors.New("no access"))
			})
		}
	}
	for name, tc := range map[string]struct {
		verbs []string
		want  string
	}{
		"no list and no get": {verbs: []string{"list", "get"}, want: "no disk was checked"},
		"no list":            {verbs: []string{"list"}, want: "a disk under an unexpected name is not checked"},
	} {
		t.Run(name, func(t *testing.T) {
			captureLog(t)
			warnings := &bytes.Buffer{}
			output.SetLogWriter(warnings)
			t.Cleanup(func() { output.SetLogWriter(os.Stderr) })
			cluster := diskCluster()
			deny(cluster, tc.verbs...)
			req := diskRequest(cluster, Options{}, true)

			require.NoError(t, guardDisks(context.Background(), req, nil, req.Result.Resources, nil, false, true))

			assert.Contains(t, warnings.String(), tc.want)
		})
	}
}

// The render that was applied last brings the app back onto the claim it
// mounts, beside a leftover disk of the same volume; any other render, and a
// record whose last apply did not finish, is refused.
func TestExecute_DiskGuardLetsTheLastRenderBack(t *testing.T) {
	cases := map[string]struct {
		recorded  string
		newExists bool
		refused   bool
	}{
		"the same render":                         {recorded: "sha256:same", newExists: true},
		"another render":                          {recorded: "sha256:other", newExists: true, refused: true},
		"no digest, as after a partial apply":     {newExists: true, refused: true},
		"the same render, its claim is not there": {recorded: "sha256:same", refused: true},
	}
	for name, tc := range cases {
		for mode, dryRun := range map[string]bool{"apply": false, "dry run": true} {
			t.Run(name+" "+mode, func(t *testing.T) {
				withReleasedCLIVersion(t)
				captureLog(t)
				rec := cliOwnedInstance("demo", "default")
				require.NoError(t, unstructured.SetNestedField(rec.Object, "uuid-1", "status", "instanceUUID"))
				if tc.recorded != "" {
					require.NoError(t, unstructured.SetNestedField(rec.Object, tc.recorded, "status", "lastAppliedRenderDigest"))
				}
				live := []*unstructured.Unstructured{rec, diskClaim(namedClaim)}
				if tc.newExists {
					live = append(live, diskClaim(templateClaim))
				}
				cluster := diskCluster(live...)
				req := diskRequest(cluster, Options{DryRun: dryRun}, true)
				req.Result.RenderDigest = "sha256:same"

				err := Execute(context.Background(), req)

				if tc.refused {
					var refusal *kubernetes.DiskRefusalError
					require.ErrorAs(t, err, &refusal)
					assert.Empty(t, cluster.writes())
					return
				}
				require.NoError(t, err)
				assert.Contains(t, cluster.writes(), "patch statefulsets demo-db")
			})
		}
	}
}

// The edit of a controller-managed instance asks the digest the controller
// recorded.
func TestExecute_DiskGuardOnAControllerManagedRestore(t *testing.T) {
	for name, tc := range map[string]struct {
		digest  string
		refused bool
	}{"the same render": {digest: "sha256:same"}, "another render": {digest: "sha256:other", refused: true}} {
		t.Run(name, func(t *testing.T) {
			withReleasedCLIVersion(t)
			captureLog(t)
			rec := cliOwnedInstance("demo", "default")
			require.NoError(t, unstructured.SetNestedField(rec.Object, inventory.OwnerController, "spec", "owner"))
			require.NoError(t, unstructured.SetNestedField(rec.Object, tc.digest, "status", "lastAppliedRenderDigest"))
			cluster := diskCluster(rec, diskClaim(namedClaim), diskClaim(templateClaim))
			req := diskRequest(cluster, Options{DryRun: true}, true)
			req.Result.RenderDigest = "sha256:same"
			req.Result.Module.ModulePath, req.Result.Module.Version = "example.com/m/db@v0", "0.1.0"

			err := Execute(context.Background(), req)

			var refusal *kubernetes.DiskRefusalError
			assert.Equal(t, tc.refused, errors.As(err, &refusal), "%v", err)
		})
	}
}
