package kubernetes

import (
	"context"
	"strings"
	"testing"

	"github.com/open-platform-model/library/opm/k8s/health"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/fake"
)

// ─────────────────────────────────────────────────────────────────────────────
// Helpers
// ─────────────────────────────────────────────────────────────────────────────

// formatPlainTree renders the tree without any ANSI color codes.
// Test helper — moved from tree.go since it has no production callers.
func formatPlainTree(result *TreeResult) string {
	return formatTreeTable(result, false)
}

func makeRes(kind, ns, name string) *unstructured.Unstructured {
	u := &unstructured.Unstructured{}
	u.SetKind(kind)
	u.SetAPIVersion("v1")
	u.SetNamespace(ns)
	u.SetName(name)
	u.SetUID(types.UID("uid-" + name))
	return u
}

func makeTreeClient(objects ...runtime.Object) *Client {
	return &Client{Clientset: fake.NewSimpleClientset(objects...)}
}

// ─────────────────────────────────────────────────────────────────────────────
// Section 2: Component grouping
// ─────────────────────────────────────────────────────────────────────────────

func TestGroupByComponent_NormalMapping(t *testing.T) {
	res := makeRes("Deployment", "default", "web")
	componentMap := map[string]string{
		"Deployment/default/web": "server",
	}

	groups := groupByComponent([]*unstructured.Unstructured{res}, componentMap)
	assert.Len(t, groups, 1)
	assert.Contains(t, groups, "server")
	assert.Len(t, groups["server"], 1)
}

func TestGroupByComponent_MissingKey_GoesToNoComponent(t *testing.T) {
	res := makeRes("ConfigMap", "default", "cfg")
	groups := groupByComponent([]*unstructured.Unstructured{res}, map[string]string{})
	assert.Contains(t, groups, noComponentLabel)
	assert.Len(t, groups[noComponentLabel], 1)
}

func TestGroupByComponent_EmptyStringValue_GoesToNoComponent(t *testing.T) {
	res := makeRes("Service", "default", "svc")
	componentMap := map[string]string{
		"Service/default/svc": "",
	}
	groups := groupByComponent([]*unstructured.Unstructured{res}, componentMap)
	assert.Contains(t, groups, noComponentLabel)
}

func TestGroupByComponent_MultipleComponents(t *testing.T) {
	r1 := makeRes("Deployment", "ns", "web")
	r2 := makeRes("StatefulSet", "ns", "db")
	r3 := makeRes("ConfigMap", "ns", "cfg")
	componentMap := map[string]string{
		"Deployment/ns/web": "server",
		"StatefulSet/ns/db": "database",
		"ConfigMap/ns/cfg":  "server",
	}

	groups := groupByComponent([]*unstructured.Unstructured{r1, r2, r3}, componentMap)
	assert.Len(t, groups["server"], 2)
	assert.Len(t, groups["database"], 1)
}

// weightOrderInput returns one component's resources in inventory order that
// is not weight order: Deployment web (100), Service web (50), ConfigMaps
// config-z and config-a (15).
func weightOrderInput() (resources []*unstructured.Unstructured, componentMap map[string]string) {
	resources = []*unstructured.Unstructured{
		makeRes("Deployment", "ns", "web"),
		makeRes("Service", "ns", "web"),
		makeRes("ConfigMap", "ns", "config-z"),
		makeRes("ConfigMap", "ns", "config-a"),
	}
	componentMap = map[string]string{
		"Deployment/ns/web":     "server",
		"Service/ns/web":        "server",
		"ConfigMap/ns/config-z": "server",
		"ConfigMap/ns/config-a": "server",
	}
	return resources, componentMap
}

var wantWeightOrder = []string{"ConfigMap/config-a", "ConfigMap/config-z", "Service/web", "Deployment/web"}

func TestGroupByComponent_SortsByWeightThenName(t *testing.T) {
	resources, componentMap := weightOrderInput()
	groups := groupByComponent(resources, componentMap)

	got := make([]string, 0, len(groups["server"]))
	for _, res := range groups["server"] {
		got = append(got, res.GetKind()+"/"+res.GetName())
	}
	assert.Equal(t, wantWeightOrder, got)
}

func TestGroupByComponent_EqualWeightAndNameOrderedByKindThenNamespace(t *testing.T) {
	// Secret and ConfigMap share weight 15; with one name, kind and then
	// namespace decide, whatever the inventory order.
	resources := []*unstructured.Unstructured{
		makeRes("Secret", "b", "config"),
		makeRes("ConfigMap", "b", "config"),
		makeRes("ConfigMap", "a", "config"),
	}
	groups := groupByComponent(resources, map[string]string{})

	got := make([]string, 0, len(resources))
	for _, res := range groups[noComponentLabel] {
		got = append(got, res.GetKind()+"/"+res.GetNamespace())
	}
	assert.Equal(t, []string{"ConfigMap/a", "ConfigMap/b", "Secret/b"}, got)
}

func TestGroupByComponent_EqualKindAndNameOrderedByAPIGroup(t *testing.T) {
	// Two CRDs can both define a Certificate; with one weight, kind, name and
	// namespace, the API group decides, whatever the inventory order.
	certificate := func(apiVersion string) *unstructured.Unstructured {
		res := makeRes("Certificate", "a", "web")
		res.SetAPIVersion(apiVersion)
		return res
	}
	resources := []*unstructured.Unstructured{
		certificate("z.example.com/v1"),
		certificate("cert-manager.io/v1"),
	}
	groups := groupByComponent(resources, map[string]string{})

	got := make([]string, 0, len(resources))
	for _, res := range groups[noComponentLabel] {
		got = append(got, res.GroupVersionKind().Group)
	}
	assert.Equal(t, []string{"cert-manager.io", "z.example.com"}, got)
}

func TestSortedComponentNames_AlphabeticalWithNoComponentLast(t *testing.T) {
	groups := map[string][]*unstructured.Unstructured{
		"zebra":          {},
		noComponentLabel: {},
		"alpha":          {},
		"middle":         {},
	}
	names := sortedComponentNames(groups)
	assert.Equal(t, []string{"alpha", "middle", "zebra", noComponentLabel}, names)
}

func TestSortedComponentNames_NoNoComponent(t *testing.T) {
	groups := map[string][]*unstructured.Unstructured{
		"server":   {},
		"database": {},
	}
	names := sortedComponentNames(groups)
	assert.Equal(t, []string{"database", "server"}, names)
}

func TestSortedComponentNames_OnlyNoComponent(t *testing.T) {
	groups := map[string][]*unstructured.Unstructured{
		noComponentLabel: {},
	}
	names := sortedComponentNames(groups)
	assert.Equal(t, []string{noComponentLabel}, names)
}

// ─────────────────────────────────────────────────────────────────────────────
// Section 4: Replica count extraction
// ─────────────────────────────────────────────────────────────────────────────

func TestGetReplicaCount_Deployment(t *testing.T) {
	res := makeRes("Deployment", "ns", "web")
	_ = unstructured.SetNestedField(res.Object, int64(3), "spec", "replicas")
	_ = unstructured.SetNestedField(res.Object, int64(2), "status", "readyReplicas")
	assert.Equal(t, "2/3", getReplicaCount(res))
}

func TestGetReplicaCount_Deployment_DefaultReplicas(t *testing.T) {
	// spec.replicas omitted — Kubernetes defaults to 1
	res := makeRes("Deployment", "ns", "web")
	_ = unstructured.SetNestedField(res.Object, int64(1), "status", "readyReplicas")
	assert.Equal(t, "1/1", getReplicaCount(res))
}

func TestGetReplicaCount_StatefulSet(t *testing.T) {
	res := makeRes("StatefulSet", "ns", "db")
	_ = unstructured.SetNestedField(res.Object, int64(2), "spec", "replicas")
	_ = unstructured.SetNestedField(res.Object, int64(1), "status", "readyReplicas")
	assert.Equal(t, "1/2", getReplicaCount(res))
}

func TestGetReplicaCount_DaemonSet(t *testing.T) {
	res := makeRes("DaemonSet", "ns", "agent")
	_ = unstructured.SetNestedField(res.Object, int64(3), "status", "currentNumberScheduled")
	assert.Equal(t, "3 pods", getReplicaCount(res))
}

func TestGetReplicaCount_DaemonSet_SinglePod(t *testing.T) {
	res := makeRes("DaemonSet", "ns", "agent")
	_ = unstructured.SetNestedField(res.Object, int64(1), "status", "currentNumberScheduled")
	assert.Equal(t, "1 pod", getReplicaCount(res))
}

func TestGetReplicaCount_Job(t *testing.T) {
	res := makeRes("Job", "ns", "migrate")
	_ = unstructured.SetNestedField(res.Object, int64(1), "spec", "completions")
	_ = unstructured.SetNestedField(res.Object, int64(1), "status", "succeeded")
	assert.Equal(t, "1/1", getReplicaCount(res))
}

func TestGetReplicaCount_PassiveResource(t *testing.T) {
	for _, kind := range []string{"Service", "ConfigMap", "Secret", "PersistentVolumeClaim", "Ingress"} {
		res := makeRes(kind, "ns", "r")
		assert.Empty(t, getReplicaCount(res), "kind %s should have empty replica count", kind)
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// Section 3: Ownership walking
// ─────────────────────────────────────────────────────────────────────────────

func TestWalkDeployment_ReturnsRSAndPods(t *testing.T) {
	ctx := context.Background()

	deployUID := types.UID("deploy-uid")
	rsUID := types.UID("rs-uid")

	rs := &appsv1.ReplicaSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "web-rs-abc",
			Namespace: "default",
			UID:       rsUID,
			OwnerReferences: []metav1.OwnerReference{
				{UID: deployUID},
			},
		},
		Status: appsv1.ReplicaSetStatus{Replicas: 2, ReadyReplicas: 2},
	}
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "web-rs-abc-x1",
			Namespace: "default",
			OwnerReferences: []metav1.OwnerReference{
				{UID: rsUID},
			},
		},
		Status: corev1.PodStatus{
			Phase: corev1.PodRunning,
			Conditions: []corev1.PodCondition{
				{Type: corev1.PodReady, Status: corev1.ConditionTrue},
			},
		},
	}

	client := makeTreeClient(rs, pod)
	deploy := makeRes("Deployment", "default", "web")
	deploy.SetUID(deployUID)

	children := walkDeployment(ctx, client, deploy, newListCache())
	require.Len(t, children, 1)
	assert.Equal(t, "ReplicaSet", children[0].Kind)
	assert.Equal(t, "web-rs-abc", children[0].Name)
	assert.Equal(t, "2 pods", children[0].Replicas)
	assert.Equal(t, health.Ready, children[0].Status)

	require.Len(t, children[0].Children, 1)
	assert.Equal(t, "Pod", children[0].Children[0].Kind)
	assert.Equal(t, "web-rs-abc-x1", children[0].Children[0].Name)
	// Pod status is raw K8s phase ("Running"), not a health.Status enum value.
	assert.Equal(t, health.Status("Running"), children[0].Children[0].Status)
	assert.True(t, children[0].Children[0].Ready, "pod with Ready condition=True should have Ready=true")
}

func TestWalkDeployment_OldRSWithZeroPods(t *testing.T) {
	ctx := context.Background()
	deployUID := types.UID("deploy-uid")

	rs := &appsv1.ReplicaSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "web-rs-old",
			Namespace: "default",
			UID:       "rs-old",
			OwnerReferences: []metav1.OwnerReference{
				{UID: deployUID},
			},
		},
		Status: appsv1.ReplicaSetStatus{Replicas: 0},
	}

	client := makeTreeClient(rs)
	deploy := makeRes("Deployment", "default", "web")
	deploy.SetUID(deployUID)

	children := walkDeployment(ctx, client, deploy, newListCache())
	require.Len(t, children, 1)
	assert.Equal(t, health.Ready, children[0].Status, "RS with 0 replicas should be Ready")
	assert.Equal(t, "0 pods", children[0].Replicas)
}

func TestWalkStatefulSet_ReturnsPods(t *testing.T) {
	ctx := context.Background()
	ssUID := types.UID("ss-uid")

	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "db-0",
			Namespace: "default",
			OwnerReferences: []metav1.OwnerReference{
				{UID: ssUID},
			},
		},
		Status: corev1.PodStatus{
			Phase: corev1.PodRunning,
			Conditions: []corev1.PodCondition{
				{Type: corev1.PodReady, Status: corev1.ConditionTrue},
			},
		},
	}

	client := makeTreeClient(pod)
	ss := makeRes("StatefulSet", "default", "db")
	ss.SetUID(ssUID)

	children := walkStatefulSet(ctx, client, ss, newListCache())
	require.Len(t, children, 1)
	assert.Equal(t, "Pod", children[0].Kind)
	assert.Equal(t, "db-0", children[0].Name)
	// Pod status is raw K8s phase, not health.Status enum.
	assert.Equal(t, health.Status("Running"), children[0].Status)
	assert.True(t, children[0].Ready)
	assert.Empty(t, children[0].Children, "StatefulSet pods should have no RS layer")
}

func TestWalkOwnership_IgnoresUnownedPods(t *testing.T) {
	ctx := context.Background()
	deployUID := types.UID("deploy-uid")

	// Pod NOT owned by this deployment
	unownedPod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "other-pod",
			Namespace: "default",
		},
	}
	// RS NOT owned by this deployment
	unownedRS := &appsv1.ReplicaSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "other-rs",
			Namespace: "default",
		},
	}

	client := makeTreeClient(unownedPod, unownedRS)
	deploy := makeRes("Deployment", "default", "web")
	deploy.SetUID(deployUID)

	children := walkDeployment(ctx, client, deploy, newListCache())
	assert.Empty(t, children)
}

func TestWalkOwnership_PassiveResourceReturnsNil(t *testing.T) {
	ctx := context.Background()
	client := makeTreeClient()

	for _, kind := range []string{"Service", "ConfigMap", "Ingress", "PersistentVolumeClaim"} {
		res := makeRes(kind, "ns", "r")
		children := walkOwnership(ctx, client, res, newListCache())
		assert.Nil(t, children, "passive resource %s should have no children", kind)
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// Section 5: Tree building
// ─────────────────────────────────────────────────────────────────────────────

// makeReadyDeployment builds Deployment ns/web, rolled out and ready by the
// library rule.
func makeReadyDeployment() *unstructured.Unstructured {
	res := makeRes("Deployment", "ns", "web")
	_ = unstructured.SetNestedField(res.Object, int64(1), "spec", "replicas")
	_ = unstructured.SetNestedField(res.Object, int64(1), "status", "readyReplicas")
	_ = unstructured.SetNestedField(res.Object, int64(1), "status", "updatedReplicas")
	_ = unstructured.SetNestedField(res.Object, int64(1), "status", "availableReplicas")
	_ = unstructured.SetNestedField(res.Object, int64(1), "status", "replicas")
	// Deployment Available condition = true
	_ = unstructured.SetNestedSlice(res.Object, []interface{}{
		map[string]interface{}{"type": "Available", "status": "True"},
	}, "status", "conditions")
	return res
}

func TestBuildTree_Depth0_ComponentSummaryOnly(t *testing.T) {
	ctx := context.Background()
	client := makeTreeClient()

	r1 := makeReadyDeployment()
	r2 := makeRes("ConfigMap", "ns", "cfg")
	_ = unstructured.SetNestedField(r2.Object, nil, "status") // passive

	opts := TreeOptions{
		InstanceInfo:  InstanceInfo{Name: "my-app", Namespace: "ns"},
		InventoryLive: []*unstructured.Unstructured{r1, r2},
		ComponentMap: map[string]string{
			"Deployment/ns/web": "server",
			"ConfigMap/ns/cfg":  "server",
		},
		Depth: 0,
	}

	result := BuildTree(ctx, client, opts)
	require.Len(t, result.Components, 1)
	comp := result.Components[0]
	assert.Equal(t, "server", comp.Name)
	assert.Equal(t, 2, comp.ResourceCount)
	assert.Empty(t, comp.Resources, "depth=0 should not populate Resources")
	assert.Equal(t, health.Unknown, comp.Status, "depth=0 builds no resource nodes, so nothing folds")
}

func TestBuildTree_Depth1_ResourcesNoChildren(t *testing.T) {
	ctx := context.Background()
	client := makeTreeClient() // no K8s objects — walkOwnership should not be called

	res := makeReadyDeployment()
	opts := TreeOptions{
		InstanceInfo:  InstanceInfo{Name: "my-app", Namespace: "ns"},
		InventoryLive: []*unstructured.Unstructured{res},
		ComponentMap:  map[string]string{"Deployment/ns/web": "server"},
		Depth:         1,
	}

	result := BuildTree(ctx, client, opts)
	require.Len(t, result.Components, 1)
	require.Len(t, result.Components[0].Resources, 1)
	node := result.Components[0].Resources[0]
	assert.Equal(t, "Deployment", node.Kind)
	assert.Equal(t, "web", node.Name)
	assert.Equal(t, "1/1", node.Replicas)
	assert.Empty(t, node.Children, "depth=1 should not walk ownership")
	assert.Equal(t, health.Ready, node.Status)
	assert.Equal(t, health.Ready, result.Components[0].Status)
}

// A Deployment whose Available condition is True but whose rollout is behind
// (updatedReplicas below spec.replicas) takes the library verdict NotReady,
// and the component folds to NotReady with it.
func TestBuildTree_Depth1_RolloutBehindIsNotReady(t *testing.T) {
	res := makeReadyDeployment()
	_ = unstructured.SetNestedField(res.Object, int64(3), "spec", "replicas")
	for _, field := range []string{"readyReplicas", "availableReplicas", "replicas"} {
		_ = unstructured.SetNestedField(res.Object, int64(3), "status", field)
	}
	_ = unstructured.SetNestedField(res.Object, int64(1), "status", "updatedReplicas")
	opts := TreeOptions{
		InstanceInfo:  InstanceInfo{Name: "my-app", Namespace: "ns"},
		InventoryLive: []*unstructured.Unstructured{res},
		ComponentMap:  map[string]string{"Deployment/ns/web": "server"},
		Depth:         1,
	}

	result := BuildTree(context.Background(), makeTreeClient(), opts)
	require.Len(t, result.Components, 1)
	require.Len(t, result.Components[0].Resources, 1)
	assert.Equal(t, health.NotReady, result.Components[0].Resources[0].Status)
	assert.Equal(t, health.NotReady, result.Components[0].Status)
}

func TestBuildTree_Depth1_ResourcesInWeightThenNameOrder(t *testing.T) {
	resources, componentMap := weightOrderInput()
	opts := TreeOptions{
		InstanceInfo:  InstanceInfo{Name: "my-app", Namespace: "ns"},
		InventoryLive: resources,
		ComponentMap:  componentMap,
		Depth:         1,
	}

	result := BuildTree(context.Background(), makeTreeClient(), opts)
	require.Len(t, result.Components, 1)
	got := make([]string, 0, len(result.Components[0].Resources))
	for _, node := range result.Components[0].Resources {
		got = append(got, node.Kind+"/"+node.Name)
	}
	assert.Equal(t, wantWeightOrder, got)
}

func TestBuildTree_Depth2_FullTree(t *testing.T) {
	ctx := context.Background()

	deployUID := types.UID("deploy-uid-web")
	rsUID := types.UID("rs-uid")

	rs := &appsv1.ReplicaSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:            "web-rs",
			Namespace:       "ns",
			UID:             rsUID,
			OwnerReferences: []metav1.OwnerReference{{UID: deployUID}},
		},
		Status: appsv1.ReplicaSetStatus{Replicas: 1, ReadyReplicas: 1},
	}
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:            "web-rs-x1",
			Namespace:       "ns",
			OwnerReferences: []metav1.OwnerReference{{UID: rsUID}},
		},
		Status: corev1.PodStatus{
			Phase: corev1.PodRunning,
			Conditions: []corev1.PodCondition{
				{Type: corev1.PodReady, Status: corev1.ConditionTrue},
			},
		},
	}
	client := makeTreeClient(rs, pod)

	deploy := makeReadyDeployment()
	deploy.SetUID(deployUID)

	opts := TreeOptions{
		InstanceInfo:  InstanceInfo{Name: "my-app", Namespace: "ns"},
		InventoryLive: []*unstructured.Unstructured{deploy},
		ComponentMap:  map[string]string{"Deployment/ns/web": "server"},
		Depth:         2,
	}

	result := BuildTree(ctx, client, opts)
	require.Len(t, result.Components, 1)
	require.Len(t, result.Components[0].Resources, 1)
	deployNode := result.Components[0].Resources[0]
	require.Len(t, deployNode.Children, 1, "should have ReplicaSet child")
	rsNode := deployNode.Children[0]
	assert.Equal(t, "ReplicaSet", rsNode.Kind)
	require.Len(t, rsNode.Children, 1, "should have Pod grandchild")
	assert.Equal(t, "Pod", rsNode.Children[0].Kind)
}

func TestBuildTree_ComponentSorting(t *testing.T) {
	ctx := context.Background()
	client := makeTreeClient()

	r1 := makeRes("ConfigMap", "ns", "c1")
	r2 := makeRes("ConfigMap", "ns", "c2")
	r3 := makeRes("ConfigMap", "ns", "c3")

	opts := TreeOptions{
		InstanceInfo:  InstanceInfo{Name: "app", Namespace: "ns"},
		InventoryLive: []*unstructured.Unstructured{r1, r2, r3},
		ComponentMap: map[string]string{
			"ConfigMap/ns/c1": "zebra",
			"ConfigMap/ns/c2": "alpha",
			"ConfigMap/ns/c3": noComponentLabel,
		},
		Depth: 1,
	}

	result := BuildTree(ctx, client, opts)
	require.Len(t, result.Components, 3)
	assert.Equal(t, "alpha", result.Components[0].Name)
	assert.Equal(t, "zebra", result.Components[1].Name)
	assert.Equal(t, noComponentLabel, result.Components[2].Name)
}

// ─────────────────────────────────────────────────────────────────────────────
// Section 9: GetModuleTree entry point
// ─────────────────────────────────────────────────────────────────────────────

func TestGetModuleTree_EmptyInventory_ReturnsError(t *testing.T) {
	ctx := context.Background()
	client := makeTreeClient()

	opts := TreeOptions{
		InstanceInfo:  InstanceInfo{Name: "my-app", Namespace: "default"},
		InventoryLive: nil,
	}

	_, err := GetModuleTree(ctx, client, opts)
	require.Error(t, err)
	assert.True(t, IsNoResourcesFound(err))
	assert.Contains(t, err.Error(), "my-app")
}

func TestGetModuleTree_WithResources_ReturnsTree(t *testing.T) {
	ctx := context.Background()
	client := makeTreeClient()

	res := makeRes("ConfigMap", "ns", "cfg")
	opts := TreeOptions{
		InstanceInfo:  InstanceInfo{Name: "my-app", Namespace: "ns", Module: "example.com/app", Version: "1.0.0"},
		InventoryLive: []*unstructured.Unstructured{res},
		ComponentMap:  map[string]string{"ConfigMap/ns/cfg": "core"},
		Depth:         1,
	}

	result, err := GetModuleTree(ctx, client, opts)
	require.NoError(t, err)
	assert.Equal(t, "my-app", result.Instance.Name)
	assert.Equal(t, "example.com/app", result.Instance.Module)
	assert.Equal(t, "1.0.0", result.Instance.Version)
	assert.Len(t, result.Components, 1)
}

// ─────────────────────────────────────────────────────────────────────────────
// Section 6/7: Tree rendering
// ─────────────────────────────────────────────────────────────────────────────

func makeSimpleResult() *TreeResult {
	return &TreeResult{
		Instance: InstanceInfo{Name: "my-app", Namespace: "ns", Module: "example.com/app", Version: "1.0.0"},
		Components: []Component{
			{
				Name:          "server",
				ResourceCount: 2,
				Status:        health.Ready,
				Resources: []ResourceNode{
					{Kind: "Deployment", Name: "web", Namespace: "ns", Status: health.Ready, Replicas: "3/3"},
					{Kind: "Service", Name: "web-svc", Namespace: "ns", Status: health.Ready},
				},
			},
			{
				Name:          "database",
				ResourceCount: 1,
				Status:        health.Ready,
				Resources: []ResourceNode{
					{Kind: "StatefulSet", Name: "db", Namespace: "ns", Status: health.Ready, Replicas: "1/1"},
				},
			},
		},
	}
}

func TestFormatTreeTable_Colored_ContainsKeyElements(t *testing.T) {
	result := makeSimpleResult()
	out := formatTreeTable(result, true)

	assert.Contains(t, out, "my-app")
	assert.Contains(t, out, "example.com/app, version 1.0.0")
	assert.Contains(t, out, "server")
	assert.Contains(t, out, "database")
	assert.Contains(t, out, "Deployment/web")
	assert.Contains(t, out, "Service/web-svc")
	assert.Contains(t, out, "StatefulSet/db")
	assert.Contains(t, out, "3/3")
	assert.Contains(t, out, "1/1")
	// Tree chrome
	assert.Contains(t, out, "├──")
	assert.Contains(t, out, "└──")
	assert.Contains(t, out, "│")
}

func TestFormatPlainTree_NoANSICodes(t *testing.T) {
	result := makeSimpleResult()
	out := formatPlainTree(result)

	// No ANSI escape sequences
	assert.NotContains(t, out, "\x1b[")
	// Structure is preserved
	assert.Contains(t, out, "my-app")
	assert.Contains(t, out, "server")
	assert.Contains(t, out, "Deployment/web")
	assert.Contains(t, out, "├──")
	assert.Contains(t, out, "└──")
}

func TestFormatTreeTable_Depth0_SummaryLines(t *testing.T) {
	result := &TreeResult{
		Instance: InstanceInfo{Name: "app", Namespace: "ns"},
		Components: []Component{
			{Name: "server", ResourceCount: 3, Status: health.Ready},
			{Name: "database", ResourceCount: 1, Status: health.NotReady},
		},
	}
	out := formatPlainTree(result)

	assert.Contains(t, out, "server")
	assert.Contains(t, out, "3 resources")
	assert.Contains(t, out, "database")
	assert.Contains(t, out, "1 resource")
	// No "│" separator — depth 0 has no sub-items
	assert.NotContains(t, out, "│\n")
}

func TestFormatTreeTable_NoModule_HeaderSimple(t *testing.T) {
	result := &TreeResult{
		Instance:   InstanceInfo{Name: "local-app", Namespace: "ns"},
		Components: []Component{{Name: "core", ResourceCount: 1, Status: health.Ready}},
	}
	out := formatPlainTree(result)
	// Header should just be the instance name, no parenthesised module
	assert.True(t, strings.HasPrefix(out, "local-app\n"))
}

func TestFormatTreeTable_Children_Rendered(t *testing.T) {
	result := &TreeResult{
		Instance: InstanceInfo{Name: "app", Namespace: "ns"},
		Components: []Component{
			{
				Name:          "server",
				ResourceCount: 1,
				Status:        health.Ready,
				Resources: []ResourceNode{
					{
						Kind: "Deployment", Name: "web", Namespace: "ns", Status: health.Ready, Replicas: "2/2",
						Children: []ResourceNode{
							{
								Kind: "ReplicaSet", Name: "web-rs", Namespace: "ns", Status: health.Ready, Replicas: "2 pods",
								Children: []ResourceNode{
									{Kind: "Pod", Name: "web-rs-p1", Namespace: "ns", Status: "Running", Ready: true},
									{Kind: "Pod", Name: "web-rs-p2", Namespace: "ns", Status: "Running", Ready: true},
								},
							},
						},
					},
				},
			},
		},
	}
	out := formatPlainTree(result)
	assert.Contains(t, out, "ReplicaSet/web-rs")
	assert.Contains(t, out, "Pod/web-rs-p1")
	assert.Contains(t, out, "Pod/web-rs-p2")
}

// ─────────────────────────────────────────────────────────────────────────────
// Section 8: JSON / YAML output
// ─────────────────────────────────────────────────────────────────────────────

func TestFormatTreeJSON_Schema(t *testing.T) {
	result := makeSimpleResult()
	out, err := FormatTreeJSON(result)
	require.NoError(t, err)

	assert.Contains(t, out, `"name": "my-app"`)
	assert.Contains(t, out, `"module": "example.com/app"`)
	assert.Contains(t, out, `"version": "1.0.0"`)
	assert.Contains(t, out, `"components"`)
	assert.Contains(t, out, `"name": "server"`)
	assert.Contains(t, out, `"kind": "Deployment"`)
	assert.Contains(t, out, `"replicas": "3/3"`)
}

func TestFormatTreeYAML_Schema(t *testing.T) {
	result := makeSimpleResult()
	out, err := FormatTreeYAML(result)
	require.NoError(t, err)

	assert.Contains(t, out, "name: my-app")
	assert.Contains(t, out, "module: example.com/app")
	assert.Contains(t, out, "components:")
	assert.Contains(t, out, "kind: Deployment")
	assert.Contains(t, out, "replicas: 3/3")
}

func TestFormatTreeJSON_NestedChildren(t *testing.T) {
	result := &TreeResult{
		Instance: InstanceInfo{Name: "app", Namespace: "ns"},
		Components: []Component{
			{
				Name:          "server",
				ResourceCount: 1,
				Status:        health.Ready,
				Resources: []ResourceNode{
					{
						Kind: "Deployment", Name: "web", Namespace: "ns", Status: health.Ready,
						Children: []ResourceNode{
							{Kind: "ReplicaSet", Name: "web-rs", Namespace: "ns", Status: health.Ready,
								Children: []ResourceNode{
									{Kind: "Pod", Name: "web-rs-p1", Namespace: "ns", Status: "Running", Ready: true},
								},
							},
						},
					},
				},
			},
		},
	}

	out, err := FormatTreeJSON(result)
	require.NoError(t, err)
	assert.Contains(t, out, `"children"`)
	assert.Contains(t, out, `"kind": "ReplicaSet"`)
	assert.Contains(t, out, `"kind": "Pod"`)
}

// ─────────────────────────────────────────────────────────────────────────────
// Section 9 extras: pod phase and CrashLoop display (spec scenarios)
// ─────────────────────────────────────────────────────────────────────────────

// TestPodToNode_RunningReadyPod verifies that a Running+Ready pod is represented
// with Status="Running" and Ready=true — matching the spec "Pod shows phase status"
// scenario and the display convention of `mod status`.
func TestPodToNode_RunningReadyPod(t *testing.T) {
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "web-0", Namespace: "ns"},
		Status: corev1.PodStatus{
			Phase: corev1.PodRunning,
			Conditions: []corev1.PodCondition{
				{Type: corev1.PodReady, Status: corev1.ConditionTrue},
			},
		},
	}
	node := podToNode(pod)
	assert.Equal(t, health.Status("Running"), node.Status, "Running pod should preserve phase, not use health.Status enum")
	assert.True(t, node.Ready)
}

// TestPodToNode_CrashLoopPod verifies that a pod with CrashLoopBackOff waiting
// reason is represented with Status="CrashLoop" — matching the spec
// "Pod shows detailed container status" scenario.
func TestPodToNode_CrashLoopPod(t *testing.T) {
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "web-0", Namespace: "ns"},
		Status: corev1.PodStatus{
			Phase: corev1.PodRunning,
			ContainerStatuses: []corev1.ContainerStatus{
				{
					State: corev1.ContainerState{
						Waiting: &corev1.ContainerStateWaiting{
							Reason: "CrashLoopBackOff",
						},
					},
				},
			},
		},
	}
	node := podToNode(pod)
	assert.Equal(t, health.Status("CrashLoop"), node.Status,
		"CrashLoopBackOff should be shortened to CrashLoop per mapWaitingReason")
	assert.False(t, node.Ready)
}

// TestPodToNode_PendingPod verifies a Pending pod shows phase "Pending".
func TestPodToNode_PendingPod(t *testing.T) {
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "web-0", Namespace: "ns"},
		Status:     corev1.PodStatus{Phase: corev1.PodPending},
	}
	node := podToNode(pod)
	assert.Equal(t, health.Status("Pending"), node.Status)
	assert.False(t, node.Ready)
}

// ─────────────────────────────────────────────────────────────────────────────
// Section 10: Output refinements — displayKind, PVC capacity, alignment
// ─────────────────────────────────────────────────────────────────────────────

func TestDisplayKind_PVC(t *testing.T) {
	assert.Equal(t, "PVC", displayKind("PersistentVolumeClaim"))
}

func TestDisplayKind_OtherKindsUnchanged(t *testing.T) {
	for _, kind := range []string{"Deployment", "StatefulSet", "Service", "ConfigMap", "Ingress", "Pod"} {
		assert.Equal(t, kind, displayKind(kind), "kind %s should not be abbreviated", kind)
	}
}

func TestGetReplicaCount_PVC_ActualCapacity(t *testing.T) {
	pvc := makeRes("PersistentVolumeClaim", "ns", "data")
	_ = unstructured.SetNestedField(pvc.Object, "10Gi", "status", "capacity", "storage")
	assert.Equal(t, "10Gi", getReplicaCount(pvc))
}

func TestGetReplicaCount_PVC_FallbackToRequest(t *testing.T) {
	// No status.capacity — falls back to spec.resources.requests.storage.
	pvc := makeRes("PersistentVolumeClaim", "ns", "data")
	_ = unstructured.SetNestedField(pvc.Object, "5Gi", "spec", "resources", "requests", "storage")
	assert.Equal(t, "5Gi", getReplicaCount(pvc))
}

func TestGetReplicaCount_PVC_NoCapacity(t *testing.T) {
	// Neither status nor spec capacity → empty string.
	pvc := makeRes("PersistentVolumeClaim", "ns", "data")
	assert.Empty(t, getReplicaCount(pvc))
}

// TestFormatPlainTree_StatusBeforeReplicas verifies that status appears before replicas.
func TestFormatPlainTree_StatusBeforeReplicas(t *testing.T) {
	result := makeSimpleResult() // has Deployment with Replicas="3/3" and Status=health.Ready
	out := formatPlainTree(result)

	// Find the Deployment line and check "Ready" comes before "3/3".
	for _, line := range strings.Split(out, "\n") {
		if !strings.Contains(line, "Deployment/web") {
			continue
		}
		readyIdx := strings.Index(line, "Ready")
		replicasIdx := strings.Index(line, "3/3")
		require.True(t, readyIdx >= 0, "Ready not found in line: %q", line)
		require.True(t, replicasIdx >= 0, "3/3 not found in line: %q", line)
		assert.Less(t, readyIdx, replicasIdx, "Ready should appear before 3/3 in: %q", line)
		return
	}
	t.Fatal("Deployment/web line not found in output")
}

// TestFormatPlainTree_AlignedColumns verifies all status tokens start at the same column
// globally — including across different tree depths (the key fix for cross-depth alignment).
func TestFormatPlainTree_AlignedColumns(t *testing.T) {
	// StatefulSet/jellyfin at depth 0, Pod/jellyfin-0 at depth 1.
	// "ContainerCreating" (17 chars) is the longest status; all col2 values must
	// start at the same column regardless of depth.
	result := &TreeResult{
		Instance: InstanceInfo{Name: "jf", Namespace: "ns", Module: "jellyfin", Version: "0.1.0"},
		Components: []Component{
			{
				Name:          "jellyfin",
				ResourceCount: 3,
				Status:        health.NotReady,
				Resources: []ResourceNode{
					{Kind: "PersistentVolumeClaim", Name: "config", Status: health.Bound, Replicas: "15Gi"},
					{Kind: "Service", Name: "jellyfin", Status: health.Ready},
					{
						Kind: "StatefulSet", Name: "jellyfin", Status: health.NotReady, Replicas: "0/1",
						Children: []ResourceNode{
							{Kind: "Pod", Name: "jellyfin-0", Status: "ContainerCreating"},
						},
					},
				},
			},
		},
	}
	out := formatPlainTree(result)

	// Collect the col2 start index for every resource line.
	targets := map[string]bool{
		"PVC/config":           true,
		"Service/jellyfin":     true,
		"StatefulSet/jellyfin": true,
		"Pod/jellyfin-0":       true,
	}
	col2Cols := map[string]int{}
	for _, line := range strings.Split(out, "\n") {
		for key := range targets {
			if strings.Contains(line, key) {
				// Find the first non-space character after the kind/name token.
				afterName := strings.Index(line, key) + len(key)
				rest := line[afterName:]
				spaceCount := len(rest) - len(strings.TrimLeft(rest, " "))
				col2Cols[key] = afterName + spaceCount
			}
		}
	}

	require.Len(t, col2Cols, 4, "expected four resource lines, got: %v", col2Cols)

	cols := make([]int, 0, len(col2Cols))
	for _, c := range col2Cols {
		cols = append(cols, c)
	}
	for i := 1; i < len(cols); i++ {
		assert.Equal(t, cols[0], cols[i], "all col2 values must start at the same column, got %v", col2Cols)
	}
}

// TestFormatPlainTree_Col3Aligned verifies that col3 values (replicas/capacity)
// start at the same column on every row that carries them, regardless of status width.
func TestFormatPlainTree_Col3Aligned(t *testing.T) {
	result := &TreeResult{
		Instance: InstanceInfo{Name: "app", Namespace: "ns"},
		Components: []Component{
			{
				Name:          "store",
				ResourceCount: 2,
				Status:        health.Ready,
				Resources: []ResourceNode{
					// "Bound" (5 chars) + col3 "15Gi"
					{Kind: "PersistentVolumeClaim", Name: "config", Status: health.Bound, Replicas: "15Gi"},
					// "NotReady" (8 chars) + col3 "0/1"
					{Kind: "StatefulSet", Name: "db", Status: health.NotReady, Replicas: "0/1"},
				},
			},
		},
	}
	out := formatPlainTree(result)

	col3Cols := make([]int, 0, 2)
	for _, line := range strings.Split(out, "\n") {
		var col3Val string
		switch {
		case strings.Contains(line, "PVC/config"):
			col3Val = "15Gi"
		case strings.Contains(line, "StatefulSet/db"):
			col3Val = "0/1"
		default:
			continue
		}
		idx := strings.Index(line, col3Val)
		require.True(t, idx >= 0, "col3 %q not found in line: %q", col3Val, line)
		col3Cols = append(col3Cols, idx)
	}

	require.Len(t, col3Cols, 2, "expected two rows with col3")
	assert.Equal(t, col3Cols[0], col3Cols[1], "col3 values must start at the same column")
}

// TestFormatPlainTree_CrossDepthAlignment verifies col2 aligns across depth-0 and depth-1 nodes.
func TestFormatPlainTree_CrossDepthAlignment(t *testing.T) {
	result := &TreeResult{
		Instance: InstanceInfo{Name: "app", Namespace: "ns"},
		Components: []Component{
			{
				Name:          "server",
				ResourceCount: 1,
				Status:        health.Ready,
				Resources: []ResourceNode{
					{
						Kind: "Deployment", Name: "web", Status: health.Ready, Replicas: "1/1",
						Children: []ResourceNode{
							// Pod at depth 1 with a long status — must share col2 with depth-0 rows.
							{Kind: "Pod", Name: "web-0", Status: "ContainerCreating"},
						},
					},
					{Kind: "Service", Name: "svc", Status: health.Applied},
				},
			},
		},
	}
	out := formatPlainTree(result)

	col2ByLine := map[string]int{}
	for _, line := range strings.Split(out, "\n") {
		var key, token string
		switch {
		case strings.Contains(line, "Deployment/web"):
			key, token = "Deployment/web", "Ready"
		case strings.Contains(line, "Pod/web-0"):
			key, token = "Pod/web-0", "ContainerCreating"
		case strings.Contains(line, "Service/svc"):
			key, token = "Service/svc", "Applied"
		default:
			continue
		}
		idx := strings.Index(line, token)
		require.True(t, idx >= 0, "token %q not found in line: %q", token, line)
		col2ByLine[key] = idx
	}

	require.Len(t, col2ByLine, 3)
	cols := []int{col2ByLine["Deployment/web"], col2ByLine["Pod/web-0"], col2ByLine["Service/svc"]}
	assert.Equal(t, cols[0], cols[1], "depth-0 and depth-1 col2 must align: %v", col2ByLine)
	assert.Equal(t, cols[0], cols[2], "all depth-0 col2 must align: %v", col2ByLine)
}

// TestFormatPlainTree_RSStatusSuppressed verifies ReplicaSet nodes omit the status column.
func TestFormatPlainTree_RSStatusSuppressed(t *testing.T) {
	result := &TreeResult{
		Instance: InstanceInfo{Name: "app", Namespace: "ns"},
		Components: []Component{
			{
				Name:          "server",
				ResourceCount: 1,
				Status:        health.Ready,
				Resources: []ResourceNode{
					{
						Kind: "Deployment", Name: "web", Status: health.Ready, Replicas: "2/2",
						Children: []ResourceNode{
							{Kind: "ReplicaSet", Name: "web-rs", Status: health.Ready, Replicas: "2 pods"},
						},
					},
				},
			},
		},
	}
	out := formatPlainTree(result)

	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "ReplicaSet/web-rs") {
			// Should contain "2 pods" (the replica count)...
			assert.Contains(t, line, "2 pods")
			// ...but NOT "Ready" (the health status).
			assert.NotContains(t, line, "Ready", "ReplicaSet line should not show health status: %q", line)
			return
		}
	}
	t.Fatal("ReplicaSet/web-rs line not found in output")
}

// TestFormatPlainTree_PVCAbbreviated verifies PersistentVolumeClaim is displayed as PVC.
func TestFormatPlainTree_PVCAbbreviated(t *testing.T) {
	result := &TreeResult{
		Instance: InstanceInfo{Name: "app", Namespace: "ns"},
		Components: []Component{
			{
				Name:          "storage",
				ResourceCount: 1,
				Status:        health.Bound,
				Resources: []ResourceNode{
					{Kind: "PersistentVolumeClaim", Name: "data", Status: health.Bound, Replicas: "10Gi"},
				},
			},
		},
	}
	out := formatPlainTree(result)

	assert.Contains(t, out, "PVC/data", "display kind should be abbreviated")
	assert.NotContains(t, out, "PersistentVolumeClaim/data", "full kind should not appear in terminal output")
	assert.Contains(t, out, "Bound")
	assert.Contains(t, out, "10Gi")
}

// ─────────────────────────────────────────────────────────────────────────────
// Section 6: Namespace listing reuse
// ─────────────────────────────────────────────────────────────────────────────

// countListActions returns how many LIST calls the fake clientset recorded for
// the given resource.
func countListActions(t *testing.T, client *Client, resource string) int {
	t.Helper()
	fakeClient, ok := client.Clientset.(*fake.Clientset)
	require.True(t, ok, "expected a fake clientset")

	n := 0
	for _, a := range fakeClient.Actions() {
		if a.GetVerb() == "list" && a.GetResource().Resource == resource {
			n++
		}
	}
	return n
}

// Ownership walking filters a full namespace listing by owner UID, so every
// workload used to trigger its own identical LIST. One build must reuse a single
// listing per namespace no matter how many workloads it contains.
func TestBuildTree_ReusesNamespaceListingsAcrossWorkloads(t *testing.T) {
	ctx := context.Background()

	// Four DaemonSets in one namespace: without reuse this is four pod LISTs.
	daemonSets := []string{"agent-a", "agent-b", "agent-c", "agent-d"}

	// +1 for the Deployment below and the ReplicaSet backing it.
	objects := make([]runtime.Object, 0, len(daemonSets)+1)
	live := make([]*unstructured.Unstructured, 0, len(daemonSets)+1)
	componentMap := map[string]string{}

	for _, name := range daemonSets {
		ds := makeRes("DaemonSet", "default", name)
		live = append(live, ds)
		componentMap["DaemonSet/default/"+name] = "agents"
		objects = append(objects, &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Name:            name + "-pod",
				Namespace:       "default",
				OwnerReferences: []metav1.OwnerReference{{UID: ds.GetUID()}},
			},
			Status: corev1.PodStatus{Phase: corev1.PodRunning},
		})
	}

	// A Deployment adds a ReplicaSet layer, which lists pods again.
	deploy := makeRes("Deployment", "default", "web")
	live = append(live, deploy)
	componentMap["Deployment/default/web"] = "web"
	objects = append(objects, &appsv1.ReplicaSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:            "web-rs",
			Namespace:       "default",
			UID:             types.UID("web-rs-uid"),
			OwnerReferences: []metav1.OwnerReference{{UID: deploy.GetUID()}},
		},
		Status: appsv1.ReplicaSetStatus{Replicas: 1, ReadyReplicas: 1},
	})

	client := makeTreeClient(objects...)
	result := BuildTree(ctx, client, TreeOptions{
		InventoryLive: live,
		ComponentMap:  componentMap,
		Depth:         2,
	})

	// The tree itself must still be complete.
	require.Len(t, result.Components, 2)
	var daemonSetsWithPods int
	for _, comp := range result.Components {
		for _, res := range comp.Resources {
			if res.Kind == "DaemonSet" {
				assert.Len(t, res.Children, 1, "daemonset %s lost its pod", res.Name)
				daemonSetsWithPods++
			}
		}
	}
	assert.Equal(t, 4, daemonSetsWithPods)

	// Five workloads, but each namespace is listed exactly once.
	assert.Equal(t, 1, countListActions(t, client, "pods"),
		"pods should be listed once per namespace, not once per workload")
	assert.Equal(t, 1, countListActions(t, client, "replicasets"),
		"replicasets should be listed once per namespace")
}
