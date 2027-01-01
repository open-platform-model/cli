package instance

import (
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/validation/field"
	k8stesting "k8s.io/client-go/testing"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
)

// olderController does not know the annotation.
const olderController = "1.6.1"

// naming is obj with the annotation that leaves the field in line alone.
func naming(obj *unstructured.Unstructured, line string) *unstructured.Unstructured {
	obj.SetAnnotations(map[string]string{opmlabels.AnnotationUnmanagedFields: line})
	return obj
}

// scaledShop is a Deployment whose annotation is line.
func scaledShop(replicas int64, image, line string) *unstructured.Unstructured {
	return naming(shopObject("apps/v1", "Deployment", "shop", map[string]any{
		"replicas": replicas, "template": map[string]any{"image": image},
	}), line)
}

// overlay is live with the fields of sent, which is what an apply stores where
// it removes nothing.
func overlay(live, sent map[string]any) map[string]any {
	out := maps.Clone(live)
	for key, value := range sent {
		below, isMap := value.(map[string]any)
		have, hadMap := out[key].(map[string]any)
		if isMap && hadMap {
			out[key] = overlay(have, below)
			continue
		}
		out[key] = value
	}
	return out
}

// diffUnmanaged is the diff of the instance demo of owner, in a cluster whose
// Platform names controllerVersion, or where there is none when it is "none".
// refusal is the answer to the dry run, if any.
func diffUnmanaged(t *testing.T, owner, controllerVersion string, refusal error, live []*unstructured.Unstructured, rendered ...*unstructured.Unstructured) (string, error) {
	t.Helper()
	return diffUnmanagedUnread(t, owner, controllerVersion, refusal, "", live, rendered...)
}

// diffUnmanagedUnread is diffUnmanaged in a cluster that refuses to read the
// objects of the resource unread.
func diffUnmanagedUnread(t *testing.T, owner, controllerVersion string, refusal error, unread string, live []*unstructured.Unstructured, rendered ...*unstructured.Unstructured) (string, error) {
	t.Helper()
	objs := []runtime.Object{ownedModuleInstance("apps", "demo", owner)}
	for _, obj := range live {
		objs = append(objs, obj)
	}
	if controllerVersion != "none" {
		objs = append(objs, &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": inventory.APIVersionModuleInstance, "kind": inventory.KindPlatform,
			"metadata": map[string]any{"name": inventory.PlatformSingletonName},
			"status":   map[string]any{"controllerVersion": controllerVersion},
		}})
	}
	client, fake := fakeClusterClient(objs...)
	fake.PrependReactor("patch", "*", func(action k8stesting.Action) (bool, runtime.Object, error) {
		patch := action.(k8stesting.PatchActionImpl)
		assert.NotEmpty(t, patch.PatchOptions.DryRun, "a diff writes nothing")
		if refusal != nil {
			return true, nil, refusal
		}
		sent := &unstructured.Unstructured{}
		if err := sent.UnmarshalJSON(patch.GetPatch()); err != nil {
			return true, nil, err
		}
		stands, err := fake.Tracker().Get(patch.GetResource(), "apps", patch.GetName())
		if err != nil {
			return true, nil, err
		}
		return true, &unstructured.Unstructured{Object: overlay(stands.(*unstructured.Unstructured).DeepCopy().Object, sent.Object)}, nil
	})
	if unread != "" {
		fake.PrependReactor("get", unread, func(action k8stesting.Action) (bool, runtime.Object, error) {
			return true, nil, forbiddenRead(unread, action.(k8stesting.GetAction).GetName())
		})
	}
	return runDiff(t, func() error {
		return executeInstanceDiff(t.Context(), client, rendered, "demo", "apps", "uuid-demo", output.InstanceLogger("demo"))
	})
}

const leavesReplicas = "Deployment/shop: leaves .spec.replicas alone (opmodel.dev/unmanaged-fields)"

// The diff leaves out what the apply leaves alone and says so: for the CLI, and
// for a controller that knows the annotation.
func TestExecuteInstanceDiff_LeavesTheNamedFieldsAlone(t *testing.T) {
	for name, tc := range map[string]struct{ owner, controller string }{
		"the CLI":                          {inventory.OwnerCLI, "none"},
		"the CLI beside an old controller": {inventory.OwnerCLI, olderController},
		"a controller that knows it":       {inventory.OwnerController, inventory.UnmanagedFieldsSince},
	} {
		t.Run(name, func(t *testing.T) {
			live := []*unstructured.Unstructured{scaledShop(5, "shop:1", ".spec.replicas")}

			out, err := diffUnmanaged(t, tc.owner, tc.controller, nil, live, scaledShop(2, "shop:1", ".spec.replicas"))
			require.NoError(t, err, out)
			assert.Contains(t, out, noDifferences)
			assert.Equal(t, 1, strings.Count(out, leavesReplicas), out)

			out, err = diffUnmanaged(t, tc.owner, tc.controller, nil, live, scaledShop(2, "shop:2", ".spec.replicas"))
			require.NoError(t, err, out)
			assert.Contains(t, out, "--- Deployment/shop (apps) [modified]")
			assert.Contains(t, out, "shop:2")
			assert.Equal(t, 1, strings.Count(out, leavesReplicas), out)
			assert.Equal(t, 1, strings.Count(out, "replicas"), "the line alone names it: %s", out)
		})
	}
}

// An older controller sets the field, so the diff shows it.
func TestExecuteInstanceDiff_AnOlderControllerLeavesNothingAlone(t *testing.T) {
	for name, version := range map[string]string{"an older version": olderController, "no version": "", "no Platform": "none"} {
		t.Run(name, func(t *testing.T) {
			out, err := diffUnmanaged(t, inventory.OwnerController, version, nil,
				[]*unstructured.Unstructured{scaledShop(5, "shop:1", ".spec.replicas")}, scaledShop(2, "shop:1", ".spec.replicas"))

			require.NoError(t, err, out)
			assert.Contains(t, out, "--- Deployment/shop (apps) [modified]")
			assert.Contains(t, out, "replicas")
			assert.NotContains(t, out, ": leaves ")
		})
	}
}

// The line about a typing error comes also when no difference is left.
func TestExecuteInstanceDiff_WarnsAboutALineThatNamesNoField(t *testing.T) {
	out, err := diffUnmanaged(t, inventory.OwnerCLI, "none", nil,
		[]*unstructured.Unstructured{scaledShop(2, "shop:1", ".spec.replica")}, scaledShop(2, "shop:1", ".spec.replica"))

	require.NoError(t, err, out)
	assert.Equal(t, 1, strings.Count(out,
		`Deployment/shop: opmodel.dev/unmanaged-fields holds ".spec.replica", which names no field that OPM can leave alone`), out)
	assert.Contains(t, out, noDifferences)
}

// A finished task that the apply replaces gets the values of the module, so the
// diff does not say that one is left alone.
func TestExecuteInstanceDiff_AReplacedTaskLeavesNothingAlone(t *testing.T) {
	task := func(image, condition string, parallelism int64) *unstructured.Unstructured {
		job := migrateJob(image, condition)
		job.Object["spec"].(map[string]any)["parallelism"] = parallelism
		return naming(job, ".spec.parallelism")
	}

	out, err := diffUnmanaged(t, inventory.OwnerCLI, "none", fixedTemplate(),
		[]*unstructured.Unstructured{task("v1", "Complete", 5)}, task("v2", "", 1))

	require.NoError(t, err, out)
	assert.Contains(t, out, "would replace: ")
	assert.NotContains(t, out, ": leaves ")
}

// The disk check of the diff judges the claim that the apply keeps. An older
// controller would change it.
func TestExecuteInstanceDiff_TheDiskCheckJudgesWhatTheApplySends(t *testing.T) {
	database := func(claim string) *unstructured.Unstructured {
		set := naming(shopObject("apps/v1", "StatefulSet", "demo-db", map[string]any{
			"template": map[string]any{"spec": map[string]any{"volumes": []any{
				map[string]any{"name": "data", "persistentVolumeClaim": map[string]any{"claimName": claim}},
			}}},
		}), `.spec.template.spec.volumes[name="data"].persistentVolumeClaim.claimName`)
		set.SetLabels(map[string]string{opmlabels.ModuleInstanceName: "demo", opmlabels.ComponentName: "db"})
		return set
	}
	for _, tc := range []struct {
		owner, controller string
		refused           bool
	}{
		{inventory.OwnerCLI, "none", false},
		{inventory.OwnerController, inventory.UnmanagedFieldsSince, false},
		{inventory.OwnerController, olderController, true},
	} {
		t.Run(fmt.Sprintf("%s, controller %s", tc.owner, tc.controller), func(t *testing.T) {
			claim := shopObject("v1", "PersistentVolumeClaim", "demo-db-data", map[string]any{"volumeName": "pv-1"})
			out, err := diffUnmanaged(t, tc.owner, tc.controller, nil, []*unstructured.Unstructured{
				database("moved-data"), claim, shopObject("v1", "PersistentVolumeClaim", "moved-data", nil),
			}, database("demo-db-data"), claim.DeepCopy())

			if tc.refused {
				requireExitCode(t, err, opmexit.ExitValidationError)
				var refusal *kubernetes.DiskRefusalError
				require.ErrorAs(t, err, &refusal)
				return
			}
			require.NoError(t, err, out)
			assert.Contains(t, out, noDifferences)
		})
	}
}

// The refusal points to the annotation when the apply keeps a field for it. An
// older controller keeps none.
func TestExecuteInstanceDiff_ARefusalPointsToTheKeptFields(t *testing.T) {
	refusal := apierrors.NewInvalid(schema.GroupKind{Group: "apps", Kind: "Deployment"}, "shop",
		field.ErrorList{field.Duplicate(field.NewPath("spec", "ports").Index(1).Child("name"), "http")})
	for controller, points := range map[string]bool{inventory.UnmanagedFieldsSince: true, olderController: false} {
		t.Run(controller, func(t *testing.T) {
			out, err := diffUnmanaged(t, inventory.OwnerController, controller, refusal,
				[]*unstructured.Unstructured{scaledShop(5, "shop:1", ".spec.replicas")}, scaledShop(2, "shop:2", ".spec.replicas"))

			require.NoError(t, err, out)
			assert.Contains(t, out, "Duplicate value")
			assert.Equal(t, points, strings.Contains(out, "the object keeps .spec.replicas, named in opmodel.dev/unmanaged-fields"), out)
		})
	}
}
