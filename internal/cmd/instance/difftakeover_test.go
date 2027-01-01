package instance

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	authorizationv1 "k8s.io/api/authorization/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/validation/field"
	k8sfake "k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/kubernetes/kubetest"
	"github.com/open-platform-model/cli/internal/output"
	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
)

const (
	byCLI        = "opm-cli"
	byController = "opm-controller"
	byEdit       = "kubectl-edit"
	byOther      = "some-ui"
)

// port is one port of the Service shop. by is the field manager that holds
// it in the cluster; a rendered port has none.
type port struct {
	name   string
	number int64
	by     string
	node   int64
}

func (p port) field() string { return fmt.Sprintf(`.spec.ports[port=%d,protocol="TCP"]`, p.number) }

func shopObject(apiVersion, kind, name string, spec map[string]any) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": apiVersion, "kind": kind,
		"metadata": map[string]any{"name": name, "namespace": "apps", "labels": map[string]any{
			"app.kubernetes.io/managed-by": "opm-cli", "module-instance.opmodel.dev/uuid": "uuid-demo",
		}},
		"spec": spec,
	}}
}

func shopService(ports ...port) *unstructured.Unstructured {
	list := make([]any, 0, len(ports))
	for _, p := range ports {
		entry := map[string]any{"name": p.name, "port": p.number, "protocol": "TCP"}
		if p.node != 0 {
			entry["nodePort"] = p.node
		}
		list = append(list, entry)
	}
	return shopObject("v1", "Service", "shop", map[string]any{"ports": list})
}

// liveService is shopService in the cluster, with the managed fields that the
// API server keeps: runtimeName applied it, and each port is held by its by.
func liveService(runtimeName string, ports ...port) *unstructured.Unstructured {
	obj := shopService(ports...)
	obj.SetUID("uid-shop")
	obj.SetResourceVersion("7")
	managed := make([]metav1.ManagedFieldsEntry, 0, 1+len(ports))
	managed = append(managed, metav1.ManagedFieldsEntry{
		Manager: runtimeName, Operation: metav1.ManagedFieldsOperationApply, APIVersion: "v1", FieldsType: "FieldsV1",
		FieldsV1: metav1.NewFieldsV1(`{"f:metadata":{"f:labels":{"f:module-instance.opmodel.dev/uuid":{}}}}`),
	})
	for _, p := range ports {
		operation := metav1.ManagedFieldsOperationUpdate
		if p.by == byCLI || p.by == byController {
			operation = metav1.ManagedFieldsOperationApply
		}
		node := ""
		if p.node != 0 {
			node = `,"f:nodePort":{}`
		}
		managed = append(managed, metav1.ManagedFieldsEntry{
			Manager: p.by, Operation: operation, APIVersion: "v1", FieldsType: "FieldsV1",
			FieldsV1: metav1.NewFieldsV1(fmt.Sprintf(
				`{"f:spec":{"f:ports":{"k:{\"port\":%d,\"protocol\":\"TCP\"}":{".":{},"f:name":{},"f:port":{},"f:protocol":{}%s}}}}`, p.number, node)),
		})
	}
	obj.SetManagedFields(managed)
	return obj
}

// doubledPorts is the API server's refusal of an apply that adds the rendered
// ports beside the live ones, which another manager holds.
func doubledPorts(rendered ...port) error {
	var errs field.ErrorList
	for i, p := range rendered {
		if p.node != 0 {
			// Found before the validation, without a reason or a cause.
			return &apierrors.StatusError{ErrStatus: metav1.Status{
				Status: metav1.StatusFailure, Code: 500, Message: fmt.Sprintf("duplicate nodePort: {TCP %d}", p.node),
			}}
		}
		errs = append(errs, field.Duplicate(field.NewPath("spec", "ports").Index(len(rendered)+i).Child("name"), p.name))
	}
	return apierrors.NewInvalid(schema.GroupKind{Kind: "Service"}, "shop", errs)
}

// diffShop runs the diff of the instance demo, whose spec.owner is owner. live
// is what stands in the cluster, and refusals is the answer to the dry run of
// a resource. It checks that the diff wrote nothing and returns the output.
func diffShop(t *testing.T, owner string, live []*unstructured.Unstructured, refusals map[string]error, rendered ...*unstructured.Unstructured) string {
	t.Helper()
	objs := make([]runtime.Object, 0, 1+len(live))
	objs = append(objs, ownedModuleInstance("apps", "demo", owner))
	for _, obj := range live {
		objs = append(objs, obj.DeepCopy())
	}
	client, fake := fakeClusterClient(objs...)
	rights := k8sfake.NewClientset()
	rights.PrependReactor("create", "selfsubjectaccessreviews", func(action k8stesting.Action) (bool, runtime.Object, error) {
		review := action.(k8stesting.CreateAction).GetObject().(*authorizationv1.SelfSubjectAccessReview).DeepCopy()
		review.Status.Allowed = !apierrors.IsForbidden(refusals[review.Spec.ResourceAttributes.Resource])
		return true, review, nil
	})
	client.Clientset = rights
	manager := byCLI
	if owner == inventory.OwnerController {
		manager = byController
	}
	fake.PrependReactor("patch", "*", func(action k8stesting.Action) (bool, runtime.Object, error) {
		patch := action.(k8stesting.PatchActionImpl)
		// Who asks about an object that is not there makes no difference.
		if _, err := fake.Tracker().Get(patch.GetResource(), "apps", patch.GetName()); err == nil {
			assert.Equal(t, manager, patch.PatchOptions.FieldManager)
		}
		return true, nil, refusals[action.GetResource().Resource]
	})

	out, err := runDiff(t, func() error {
		return executeInstanceDiff(context.Background(), client, rendered, "demo", "apps", "uuid-demo", output.InstanceLogger("demo"))
	})

	require.NoError(t, err, "the exit code does not change: %s", out)
	for _, action := range fake.Actions() {
		switch action.GetVerb() {
		case "get", "list":
		case "patch":
			assert.NotEmpty(t, action.(k8stesting.PatchActionImpl).PatchOptions.DryRun, "a diff writes nothing")
		default:
			t.Errorf("the diff sent %s %s", action.GetVerb(), action.GetResource().Resource)
		}
	}
	for _, obj := range live {
		stands, err := fake.Tracker().Get(kubetest.GVR(obj), "apps", obj.GetName())
		require.NoError(t, err)
		assert.Equal(t, obj, stands, "%s is as before", obj.GetKind())
	}
	return out
}

func TestExecuteInstanceDiff_SaysWhatTheApplyTakesBack(t *testing.T) {
	const byApply, byTheController = "the apply takes %s back from %s; the rest of this object is not checked",
		"the controller takes %s back from %s (from 1.6.1 on); the rest of this object is not checked"
	for name, tc := range map[string]struct {
		owner    string
		live     []port
		rendered []port
		line     string
	}{
		"an instance of the CLI": {
			owner: inventory.OwnerCLI, line: byApply,
			live:     []port{{name: "http", number: 8080, by: byEdit}},
			rendered: []port{{name: "http", number: 9090}},
		},
		"an instance that came back from the controller": {
			owner: inventory.OwnerCLI, line: byApply,
			live:     []port{{name: "http", number: 8080, by: byController}},
			rendered: []port{{name: "http", number: 9090}},
		},
		"two ports": {
			owner: inventory.OwnerCLI, line: byApply,
			live:     []port{{name: "http", number: 8080, by: byEdit}, {name: "admin", number: 8081, by: "kubectl-patch"}},
			rendered: []port{{name: "http", number: 9090}, {name: "admin", number: 9091}},
		},
		// The cluster answers with an internal error, which reads like no
		// answer.
		"a fixed node port": {
			owner: inventory.OwnerCLI, line: byApply,
			live:     []port{{name: "http", number: 8080, by: byEdit, node: 30080}},
			rendered: []port{{name: "http", number: 9090, node: 30080}},
		},
		"an instance of the controller": {
			owner: inventory.OwnerController, line: byTheController,
			live:     []port{{name: "http", number: 8080, by: byEdit}},
			rendered: []port{{name: "http", number: 9090}},
		},
		"an instance that went over to the controller": {
			owner: inventory.OwnerController, line: byTheController,
			live:     []port{{name: "http", number: 8080, by: byCLI}},
			rendered: []port{{name: "http", number: 9090}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			runtimeName := byCLI
			if tc.owner == inventory.OwnerController {
				runtimeName = byController
			}

			out := diffShop(t, tc.owner, []*unstructured.Unstructured{liveService(runtimeName, tc.live...)},
				map[string]error{"services": doubledPorts(tc.rendered...)}, shopService(tc.rendered...))

			assert.Contains(t, out, "--- Service/shop (apps) [modified]")
			for i, p := range tc.live {
				assert.Contains(t, out, fmt.Sprintf(tc.line, p.field(), p.by))
				assert.Contains(t, out, fmt.Sprint(p.number), "the port that goes")
				assert.Contains(t, out, fmt.Sprint(tc.rendered[i].number), "the port that comes")
			}
			assert.Equal(t, len(tc.live), strings.Count(out, " takes "), out)
			assert.NotContains(t, out, "would be refused")
			assert.NotContains(t, out, "did not answer", "the takeover is the answer")
		})
	}
}

func TestExecuteInstanceDiff_NamesTheOtherProgram(t *testing.T) {
	for name, node := range map[string]int64{"a port": 0, "a fixed node port": 30080} {
		t.Run(name, func(t *testing.T) {
			rendered := port{name: "http", number: 9090, node: node}
			live := port{name: "http", number: 8080, by: byOther, node: node}

			out := diffShop(t, inventory.OwnerCLI, []*unstructured.Unstructured{liveService(byCLI, live)},
				map[string]error{"services": doubledPorts(rendered)}, shopService(rendered))

			assert.Equal(t, 1, strings.Count(out, "apply would be refused: "), out)
			assert.Contains(t, out, byOther+" holds "+live.field()+", and OPM takes back only what kubectl changed")
			assert.NotContains(t, out, " takes "+live.field())
			assert.NotContains(t, out, "did not answer")
		})
	}
}

// The apply takes nothing back when it cannot take everything that is in the
// way, so the diff promises nothing.
func TestExecuteInstanceDiff_PromisesNothingWhenAnotherObjectStaysRefused(t *testing.T) {
	rendered := port{name: "http", number: 9090}
	edited := liveService(byCLI, port{name: "http", number: 8080, by: byEdit})

	t.Run("a mistake in the module", func(t *testing.T) {
		deployment := func(replicas int64) *unstructured.Unstructured {
			return shopObject("apps/v1", "Deployment", "shop", map[string]any{"replicas": replicas})
		}

		out := diffShop(t, inventory.OwnerCLI, []*unstructured.Unstructured{edited, deployment(1)}, map[string]error{
			"services": doubledPorts(rendered),
			"deployments": apierrors.NewInvalid(schema.GroupKind{Group: "apps", Kind: "Deployment"}, "shop", field.ErrorList{
				field.Required(field.NewPath("spec", "template", "spec", "containers").Index(0).Child("image"), ""),
			}),
		}, shopService(rendered), deployment(2))

		assert.Equal(t, 2, strings.Count(out, "apply would be refused: "), out)
		assert.NotContains(t, out, " takes ")
	})

	t.Run("a new object with a mistake", func(t *testing.T) {
		out := diffShop(t, inventory.OwnerCLI, []*unstructured.Unstructured{edited}, map[string]error{
			"services": doubledPorts(rendered),
			"deployments": apierrors.NewInvalid(schema.GroupKind{Group: "apps", Kind: "Deployment"}, "shop", field.ErrorList{
				field.Required(field.NewPath("spec", "template", "spec", "containers").Index(0).Child("image"), ""),
			}),
		}, shopService(rendered), shopObject("apps/v1", "Deployment", "shop", map[string]any{}))

		assert.Contains(t, out, "+++ Deployment/shop (apps) [new resource]\napply would be refused: ")
		assert.Equal(t, 2, strings.Count(out, "apply would be refused: "), out)
		assert.NotContains(t, out, " takes ")
	})

	t.Run("a new object that a policy denies", func(t *testing.T) {
		// A policy may say it so, and a missing right is never said so.
		denied := &apierrors.StatusError{ErrStatus: metav1.Status{Status: metav1.StatusFailure, Code: 422, Message: "not on a Friday"}}

		for _, owner := range []string{inventory.OwnerCLI, inventory.OwnerController} {
			out := diffShop(t, owner, []*unstructured.Unstructured{edited}, map[string]error{
				"services": doubledPorts(rendered), "deployments": denied,
			}, shopService(rendered), shopObject("apps/v1", "Deployment", "shop", map[string]any{}))

			assert.Contains(t, out, "not on a Friday")
			assert.Equal(t, 2, strings.Count(out, "apply would be refused: "), out)
			assert.NotContains(t, out, " takes ")
		}
	})

	t.Run("no verdict on it", func(t *testing.T) {
		configMap := shopObject("v1", "ConfigMap", "shop", nil)

		out := diffShop(t, inventory.OwnerCLI, []*unstructured.Unstructured{edited, configMap}, map[string]error{
			"services":   doubledPorts(rendered),
			"configmaps": apierrors.NewConflict(schema.GroupResource{Resource: "configmaps"}, "shop", errors.New("somebody else writes")),
		}, shopService(rendered), configMap)

		assert.NotContains(t, out, " takes ")
	})

	t.Run("no answer about it", func(t *testing.T) {
		configMap := shopObject("v1", "ConfigMap", "shop", nil)

		out := diffShop(t, inventory.OwnerCLI, []*unstructured.Unstructured{edited, configMap}, map[string]error{
			"services":   doubledPorts(rendered),
			"configmaps": apierrors.NewInternalError(errors.New("etcd leader changed")),
		}, shopService(rendered), configMap)

		assert.Contains(t, out, "did not answer")
		assert.NotContains(t, out, " takes ")
	})

	t.Run("an object that the user may not write", func(t *testing.T) {
		configMap := shopObject("v1", "ConfigMap", "shop", nil)

		out := diffShop(t, inventory.OwnerCLI, []*unstructured.Unstructured{edited, configMap}, map[string]error{
			"services":   doubledPorts(rendered),
			"configmaps": apierrors.NewForbidden(schema.GroupResource{Resource: "configmaps"}, "shop", nil),
		}, shopService(rendered), configMap)

		assert.Equal(t, 1, strings.Count(out, "apply would be refused: "), out)
		assert.NotContains(t, out, " takes ")
	})

	t.Run("a task that still runs", func(t *testing.T) {
		out := diffShop(t, inventory.OwnerCLI, []*unstructured.Unstructured{edited, migrateJob("v1", "")},
			map[string]error{"services": doubledPorts(rendered), "jobs": fixedTemplate()}, shopService(rendered), migrateJob("v2", ""))

		assert.Contains(t, out, "apply would stop: the task still runs")
		assert.Equal(t, 1, strings.Count(out, "apply would be refused: "), out)
		assert.NotContains(t, out, " takes ")
	})
}

// The apply stops for the disk before it takes anything back.
func TestExecuteInstanceDiff_PromisesNothingWhenTheDiskIsRefused(t *testing.T) {
	database := func(spec map[string]any) *unstructured.Unstructured {
		set := shopObject("apps/v1", "StatefulSet", "demo-db", spec)
		set.SetLabels(map[string]string{opmlabels.ModuleInstanceName: "demo", opmlabels.ComponentName: "db"})
		return set
	}
	live := database(map[string]any{"template": map[string]any{"spec": map[string]any{"volumes": []any{
		map[string]any{"name": "data", "persistentVolumeClaim": map[string]any{"claimName": "demo-db-data"}},
	}}}})
	rendered := database(map[string]any{"volumeClaimTemplates": []any{map[string]any{"metadata": map[string]any{"name": "data"}}}})
	client, fake := fakeClusterClient(ownedModuleInstance("apps", "demo", inventory.OwnerCLI), live,
		shopObject("v1", "PersistentVolumeClaim", "demo-db-data", nil), liveService(byCLI, port{name: "http", number: 8080, by: byEdit}))
	fake.PrependReactor("patch", "*", func(action k8stesting.Action) (bool, runtime.Object, error) {
		if action.GetResource().Resource == "services" {
			return true, nil, doubledPorts(port{name: "http", number: 9090})
		}
		return true, rendered.DeepCopy(), nil
	})

	out, err := runDiff(t, func() error {
		return executeInstanceDiff(context.Background(), client, []*unstructured.Unstructured{rendered, shopService(port{name: "http", number: 9090})},
			"demo", "apps", "uuid-demo", output.InstanceLogger("demo"))
	})

	var refusal *kubernetes.DiskRefusalError
	require.ErrorAs(t, err, &refusal, out)
	assert.Equal(t, 1, strings.Count(out, "apply would be refused: "), out)
	assert.NotContains(t, out, " takes ")
}

// A finished task that the apply replaces is refused as well, and does not
// stop the takeover.
func TestExecuteInstanceDiff_AFinishedTaskDoesNotStopTheTakeover(t *testing.T) {
	rendered := port{name: "http", number: 9090}
	live := port{name: "http", number: 8080, by: byEdit}

	out := diffShop(t, inventory.OwnerCLI, []*unstructured.Unstructured{liveService(byCLI, live), migrateJob("v1", "Complete")},
		map[string]error{"services": doubledPorts(rendered), "jobs": fixedTemplate()}, shopService(rendered), migrateJob("v2", ""))

	assert.Contains(t, out, "would replace: ")
	assert.Contains(t, out, "the apply takes "+live.field()+" back from "+byEdit)
	assert.NotContains(t, out, "would be refused")
}

// migrateJob is a one-time task; condition is how it ended, empty while it
// runs.
func migrateJob(image, condition string) *unstructured.Unstructured {
	job := shopObject("batch/v1", "Job", "migrate", map[string]any{
		"template": map[string]any{"spec": map[string]any{"image": image}},
	})
	if condition != "" {
		job.Object["status"] = map[string]any{"conditions": []any{map[string]any{"type": condition, "status": "True"}}}
	}
	return job
}

// fixedTemplate is the API server's refusal of a changed task.
func fixedTemplate() error {
	return apierrors.NewInvalid(schema.GroupKind{Group: "batch", Kind: "Job"}, "migrate", field.ErrorList{
		field.Invalid(field.NewPath("spec", "template"), "x", "field is immutable"),
	})
}

// The port that the apply takes back and a mark set by hand are told apart:
// the mark stays, and its wrong value is reported once.
func TestExecuteInstanceDiff_ATakeoverLeavesAMarkSetByHand(t *testing.T) {
	for _, value := range []string{"true", "ture"} {
		t.Run(value, func(t *testing.T) {
			live := liveService(byCLI, port{name: "http", number: 8080, by: byEdit})
			live.SetAnnotations(map[string]string{opmlabels.AnnotationKeep: value})
			live.SetManagedFields(append(live.GetManagedFields(), metav1.ManagedFieldsEntry{
				Manager: "kubectl-annotate", Operation: metav1.ManagedFieldsOperationUpdate, APIVersion: "v1", FieldsType: "FieldsV1",
				FieldsV1: metav1.NewFieldsV1(`{"f:metadata":{"f:annotations":{".":{},"f:opmodel.dev/keep":{}}}}`),
			}))
			want := port{name: "http", number: 9090}
			rendered := shopService(want)
			rendered.SetAnnotations(map[string]string{opmlabels.AnnotationKeep: "false"})

			out := diffShop(t, inventory.OwnerCLI, []*unstructured.Unstructured{live}, map[string]error{"services": doubledPorts(want)}, rendered)

			assert.Contains(t, out, "the apply takes "+port{number: 8080}.field()+" back from "+byEdit)
			if value == "true" {
				assert.NotContains(t, out, opmlabels.AnnotationKeep)
				return
			}
			assert.Equal(t, 1, strings.Count(out, opmlabels.AnnotationKeep), out)
			assert.Contains(t, out, wrongValue("Service/apps/shop", value, untilCorrect))
		})
	}
}

// The value that the module set goes with the next apply when the render no
// longer has it, so the diff does not say that the object is kept.
func TestExecuteInstanceDiff_ATakeoverDoesNotReportAValueThatTheModuleDrops(t *testing.T) {
	live := liveService(byCLI, port{name: "http", number: 8080, by: byEdit})
	live.SetAnnotations(map[string]string{opmlabels.AnnotationKeep: "ture"})
	managed := live.GetManagedFields()
	managed[0].FieldsV1 = metav1.NewFieldsV1(
		`{"f:metadata":{"f:annotations":{"f:opmodel.dev/keep":{}},"f:labels":{"f:module-instance.opmodel.dev/uuid":{}}}}`)
	live.SetManagedFields(managed)
	want := port{name: "http", number: 9090}

	out := diffShop(t, inventory.OwnerCLI, []*unstructured.Unstructured{live}, map[string]error{"services": doubledPorts(want)}, shopService(want))

	assert.Contains(t, out, "the apply takes "+port{number: 8080}.field()+" back from "+byEdit)
	assert.NotContains(t, out, anyWrongValue)
}
