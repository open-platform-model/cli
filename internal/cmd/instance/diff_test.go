package instance

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	fakedynamic "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	"github.com/open-platform-model/cli/internal/config"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
	"github.com/open-platform-model/cli/internal/workflow/render"
)

const noDifferences = "No differences found"

func renderedConfigMap(name, value string) *unstructured.Unstructured {
	cm := trackedConfigMap(name)
	cm.Object["data"] = map[string]any{"key": value}
	return cm
}

// failConfigMapGets makes the GET of each named ConfigMap fail with its error.
func failConfigMapGets(fake *fakedynamic.FakeDynamicClient, failures map[string]error) {
	fake.PrependReactor("get", "configmaps", func(a k8stesting.Action) (bool, runtime.Object, error) {
		if err, ok := failures[a.(k8stesting.GetAction).GetName()]; ok {
			return true, nil, err
		}
		return false, nil, nil
	})
}

func runDiff(t *testing.T, fn func() error) (string, error) {
	t.Helper()
	var runErr error
	out := captureOutput(t, func() { runErr = fn() })
	return out, runErr
}

// Every rendered resource is unreadable: one error per resource, no "No
// differences found", and the exit code of the cause.
func TestExecuteInstanceDiff_AllReadsForbiddenFails(t *testing.T) {
	client, fake := fakeClusterClient(renderedConfigMap("a", "1"), renderedConfigMap("b", "1"))
	failConfigMapGets(fake, map[string]error{
		"a": forbiddenRead("configmaps", "a"),
		"b": forbiddenRead("configmaps", "b"),
	})

	out, err := runDiff(t, func() error {
		return executeInstanceDiff(context.Background(), client,
			[]*unstructured.Unstructured{renderedConfigMap("a", "1"), renderedConfigMap("b", "1")},
			"demo", "apps", "", output.InstanceLogger("demo"))
	})

	requireExitCode(t, err, opmexit.ExitPermissionDenied)
	assert.NotContains(t, out, noDifferences)
	assert.Contains(t, out, "name=a")
	assert.Contains(t, out, "name=b")
	assert.Contains(t, out, "diff is incomplete: 2 resource(s) could not be read or compared")
}

// One resource differs and another cannot be read: the difference is printed,
// the unreadable resource is an error, and the command fails.
func TestExecuteInstanceDiff_PrintsDifferencesAndFails(t *testing.T) {
	client, fake := fakeClusterClient(renderedConfigMap("changed", "old"), renderedConfigMap("broken", "1"))
	failConfigMapGets(fake, map[string]error{"broken": apierrors.NewInternalError(errors.New("etcd is down"))})

	out, err := runDiff(t, func() error {
		return executeInstanceDiff(context.Background(), client,
			[]*unstructured.Unstructured{renderedConfigMap("changed", "new"), renderedConfigMap("broken", "1")},
			"demo", "apps", "", output.InstanceLogger("demo"))
	})

	requireExitCode(t, err, opmexit.ExitGeneralError)
	assert.Contains(t, out, "ConfigMap/changed (apps) [modified]")
	assert.Contains(t, out, "name=broken")
	assert.NotContains(t, out, noDifferences)
}

// A tracked resource that is not rendered cannot be read: orphan detection
// warns that it could not check it and the exit code does not change.
func TestExecuteInstanceDiff_UnreadableTrackedResourceStillWarns(t *testing.T) {
	mi := moduleInstanceObj("apps", "demo")
	require.NoError(t, unstructured.SetNestedSlice(mi.Object, []any{
		map[string]any{"kind": "ConfigMap", "namespace": "apps", "name": "web", "v": "v1"},
		map[string]any{"kind": "ConfigMap", "namespace": "apps", "name": "settings", "v": "v1"},
	}, "status", "inventory", "entries"))
	client, fake := fakeClusterClient(mi, renderedConfigMap("web", "1"), renderedConfigMap("settings", "1"))
	failConfigMapGets(fake, map[string]error{"settings": forbiddenRead("configmaps", "settings")})

	out, err := runDiff(t, func() error {
		return executeInstanceDiff(context.Background(), client,
			[]*unstructured.Unstructured{renderedConfigMap("web", "1")},
			"demo", "apps", "uuid-demo", output.InstanceLogger("demo"))
	})

	require.NoError(t, err, out)
	assert.Contains(t, out, "could not read tracked resource")
	assert.Contains(t, out, "orphan detection could not check 1 tracked resource(s)")
}

// Failures of two classes have no single cause to report: exit 1.
func TestExecuteInstanceDiff_MixedCausesExitGeneral(t *testing.T) {
	client, fake := fakeClusterClient(renderedConfigMap("a", "1"), renderedConfigMap("b", "1"))
	failConfigMapGets(fake, map[string]error{
		"a": forbiddenRead("configmaps", "a"),
		"b": apierrors.NewInternalError(errors.New("etcd is down")),
	})

	_, err := runDiff(t, func() error {
		return executeInstanceDiff(context.Background(), client,
			[]*unstructured.Unstructured{renderedConfigMap("a", "1"), renderedConfigMap("b", "1")},
			"demo", "apps", "", output.InstanceLogger("demo"))
	})

	requireExitCode(t, err, opmexit.ExitGeneralError)
}

// Nothing failed and nothing differs: the one case that prints "No
// differences found". An instance with no record yet is not a failure.
func TestExecuteInstanceDiff_CleanDiff(t *testing.T) {
	client, _ := fakeClusterClient(renderedConfigMap("web", "1"))

	out, err := runDiff(t, func() error {
		return executeInstanceDiff(context.Background(), client,
			[]*unstructured.Unstructured{renderedConfigMap("web", "1")},
			"demo", "apps", "uuid-demo", output.InstanceLogger("demo"))
	})

	require.NoError(t, err, out)
	assert.Contains(t, out, noDifferences)
}

// The exit code of an incomplete diff is the code its failures share, and 1
// when they differ.
func TestFailureExitCode(t *testing.T) {
	forbidden := forbiddenRead("configmaps", "a")
	unavailable := apierrors.NewServiceUnavailable("apiserver is starting")
	timeout := apierrors.NewServerTimeout(schema.GroupResource{Resource: "configmaps"}, "get", 1)
	internal := apierrors.NewInternalError(errors.New("etcd is down"))
	tests := []struct {
		name     string
		failures []error
		want     int
	}{
		{"forbidden", []error{forbidden, forbidden}, opmexit.ExitPermissionDenied},
		{"unauthorized", []error{apierrors.NewUnauthorized("no token")}, opmexit.ExitPermissionDenied},
		{"unavailable and timeout", []error{unavailable, timeout}, opmexit.ExitConnectivityError},
		{"internal error", []error{internal}, opmexit.ExitGeneralError},
		{"comparison failure", []error{errors.New("cannot marshal")}, opmexit.ExitGeneralError},
		{"two classes", []error{forbidden, unavailable}, opmexit.ExitGeneralError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, failureExitCode(tt.failures))
		})
	}
}

// ownedModuleInstance is the ModuleInstance name/namespace with spec.owner
// set to owner; an empty owner leaves spec.owner out.
func ownedModuleInstance(namespace, name, owner string) *unstructured.Unstructured {
	mi := moduleInstanceObj(namespace, name)
	if owner != "" {
		mi.Object["spec"] = map[string]any{"owner": owner}
	}
	return mi
}

// failModuleInstanceGets makes every GET of a ModuleInstance fail with err.
func failModuleInstanceGets(fake *fakedynamic.FakeDynamicClient, err error) {
	fake.PrependReactor("get", inventory.ModuleInstanceGVR.Resource, func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, err
	})
}

// chooseRuntimeName runs the diff's runtime-name chooser for demo in apps and
// returns what it wrote, the name it chose and its error.
func chooseRuntimeName(t *testing.T, client *kubernetes.Client) (out, name string, err error) {
	t.Helper()
	out = captureOutput(t, func() {
		name, err = diffRuntimeName(client)(context.Background(), "demo", "apps")
	})
	return out, name, err
}

// The ModuleInstance of a controller-owned instance either has no
// spec.owner or names an owner other than the cli: the diff renders as the
// controller.
func TestDiffRuntimeName_ControllerOwnedPicksController(t *testing.T) {
	// Scenario: Controller-owned instance shows no managed-by change
	// Fails when: the chooser picks opm-cli for a ModuleInstance with no spec.owner or a non-cli owner, or fails on a readable record
	for _, owner := range []string{"", "controller"} {
		t.Run("owner="+owner, func(t *testing.T) {
			client, _ := fakeClusterClient(ownedModuleInstance("apps", "demo", owner))

			out, name, err := chooseRuntimeName(t, client)

			require.NoError(t, err, out)
			assert.Equal(t, "opm-controller", name)
		})
	}
}

// A ModuleInstance with spec.owner: cli renders as the cli.
func TestDiffRuntimeName_CLIOwnedPicksCLI(t *testing.T) {
	// Scenario: Instance owned by the cli renders as the cli
	// Fails when: the chooser picks opm-controller for spec.owner: cli, or fails on a readable record
	client, _ := fakeClusterClient(ownedModuleInstance("apps", "demo", "cli"))

	out, name, err := chooseRuntimeName(t, client)

	require.NoError(t, err, out)
	assert.Equal(t, "opm-cli", name)
}

// No ModuleInstance exists: the instance renders as the cli, as before, and a
// missing record is not worth a warning.
func TestDiffRuntimeName_NoModuleInstancePicksCLI(t *testing.T) {
	// Scenario: Instance with no ModuleInstance renders as the cli
	// Fails when: a NotFound read picks opm-controller, fails the render, or warns that the managed-by label may be wrong
	client, _ := fakeClusterClient()

	out, name, err := chooseRuntimeName(t, client)

	require.NoError(t, err, out)
	assert.Equal(t, "opm-cli", name)
	assert.NotContains(t, out, "may be wrong")
}

// A Forbidden read of the ModuleInstance warns, naming the ModuleInstance and
// the cause and saying the managed-by label may be wrong, and renders as the
// cli without an error.
func TestDiffRuntimeName_ForbiddenReadWarnsAndPicksCLI(t *testing.T) {
	// Scenario: Forbidden read of the ModuleInstance
	// Fails when: a Forbidden read fails the render, picks opm-controller, or is silent or warns without the ModuleInstance, the cause or the managed-by caveat
	client, fake := fakeClusterClient(ownedModuleInstance("apps", "demo", ""))
	failModuleInstanceGets(fake, forbiddenRead(inventory.ModuleInstanceGVR.Resource, "demo"))

	out, name, err := chooseRuntimeName(t, client)

	require.NoError(t, err, out)
	assert.Equal(t, "opm-cli", name)
	assert.Contains(t, out, "WARN")
	assert.Contains(t, out, "ModuleInstance")
	assert.Contains(t, out, "demo")
	assert.Contains(t, out, "denied", "the warning carries the cause of the failed read")
	assert.Contains(t, out, "managed-by")
	assert.Contains(t, out, "may be wrong")
}

// Instance of the render package's skip-unprovided fixture, rendered by the
// end-to-end diff tests below.
const (
	diffFixtureName      = "backup-demo"
	diffFixtureNamespace = "opm-skip-unprovided-itest"
	diffFixtureRegistry  = "opmodel.dev=ghcr.io/open-platform-model,registry.cue.works"
)

// renderDiffFixture renders the skip-unprovided fixture of the render
// package (backup off, so a Deployment and a StatefulSet) with chooser as its
// runtime-name chooser, and returns the result and what the render wrote.
// The test skips when core cannot be fetched.
func renderDiffFixture(t *testing.T, chooser func(ctx context.Context, name, namespace string) (string, error)) (result *render.Result, out string) {
	t.Helper()
	if os.Getenv("OPM_SKIP_REGISTRY_TESTS") != "" {
		t.Skip("skipping registry-backed tests")
	}
	if _, err := config.NewKernel(diffFixtureRegistry).SchemaCache().Get(); err != nil {
		t.Skipf("core v1 schema unavailable (registry/cache): %v", err)
	}
	dir, err := filepath.Abs(filepath.Join("..", "..", "workflow", "render", "testdata", "skip-unprovided"))
	require.NoError(t, err)
	values := filepath.Join(t.TempDir(), "values.cue")
	require.NoError(t, os.WriteFile(values, []byte("backup: false\n"), 0o600))

	var renderErr error
	out = captureOutput(t, func() {
		result, renderErr = render.FromInstanceFile(context.Background(), render.InstanceFileOpts{
			InstanceFilePath: filepath.Join(dir, "instance"),
			ValuesFiles:      []string{values},
			RuntimeName:      chooser,
			Config:           &config.GlobalConfig{ConfigPath: filepath.Join(t.TempDir(), "config.cue"), Registry: diffFixtureRegistry},
			K8sConfig:        &config.ResolvedKubernetesConfig{},
		})
	})
	require.NoError(t, renderErr, out)
	require.Greater(t, len(result.Resources), 1, "the fixture renders more than one object")
	return result, out
}

// liveCopies returns copies of the rendered objects as the cluster holds
// them, each with managedBy as its managed-by label.
func liveCopies(rendered []*unstructured.Unstructured, managedBy string) []runtime.Object {
	live := make([]runtime.Object, 0, len(rendered))
	for _, r := range rendered {
		obj := r.DeepCopy()
		labels := obj.GetLabels()
		if labels == nil {
			labels = map[string]string{}
		}
		labels[opmlabels.ManagedBy] = managedBy
		obj.SetLabels(labels)
		live = append(live, obj)
	}
	return live
}

// requireManagedByOnAll asserts every rendered object carries want as its
// managed-by label.
func requireManagedByOnAll(t *testing.T, resources []*unstructured.Unstructured, want string) {
	t.Helper()
	for _, r := range resources {
		assert.Equal(t, want, r.GetLabels()[opmlabels.ManagedBy], "managed-by label of %s %s", r.GetKind(), r.GetName())
	}
}

// A controller-owned instance whose live objects carry opm-controller and
// equal what the file renders: the diff renders as the controller and finds
// no difference.
func TestInstanceDiff_ControllerOwnedShowsNoManagedByChange(t *testing.T) {
	// Scenario: Controller-owned instance shows no managed-by change
	// Scenario: Instance diff of a controller-owned instance renders as the controller
	// Fails when: the diff renders a controller-owned instance as opm-cli, so the managed-by label shows as a change, or the diff fails or exits non-zero
	asCLI, _ := renderDiffFixture(t, nil)
	objs := append(liveCopies(asCLI.Resources, "opm-controller"), ownedModuleInstance(diffFixtureNamespace, diffFixtureName, ""))
	client, _ := fakeClusterClient(objs...)

	result, _ := renderDiffFixture(t, diffRuntimeName(client))
	requireManagedByOnAll(t, result.Resources, "opm-controller")
	out, err := runDiff(t, func() error {
		return executeInstanceDiff(context.Background(), client, result.Resources,
			result.Instance.Name, result.Instance.Namespace, result.Instance.UUID, output.InstanceLogger(result.Instance.Name))
	})

	require.NoError(t, err, out)
	assert.Contains(t, out, noDifferences)
	assert.NotContains(t, out, "[modified]")
}

// The render of the diff stamps opm-cli on every object of an instance whose
// ModuleInstance has spec.owner: cli, and of an instance with no
// ModuleInstance.
func TestInstanceDiff_RendersAsCLI(t *testing.T) {
	// Scenario: Instance owned by the cli renders as the cli
	// Scenario: Instance with no ModuleInstance renders as the cli
	// Scenario: Runtime label distinguishes actor
	// Fails when: either table row, cli-owned or with no ModuleInstance, gets a diff render whose managed-by label is not opm-cli on some object
	tests := []struct {
		name string
		seed []runtime.Object
	}{
		{
			// Scenario: Instance owned by the cli renders as the cli
			// Scenario: Runtime label distinguishes actor
			// Fails when: the diff's render stamps opm-controller, or anything but opm-cli, on an object of a cli-owned instance
			name: "cli-owned",
			seed: []runtime.Object{ownedModuleInstance(diffFixtureNamespace, diffFixtureName, "cli")},
		},
		{
			// Scenario: Instance with no ModuleInstance renders as the cli
			// Fails when: the diff's render stamps anything but opm-cli on an object of an instance with no ModuleInstance, or a NotFound read fails the render
			name: "no ModuleInstance",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, _ := fakeClusterClient(tt.seed...)

			result, _ := renderDiffFixture(t, diffRuntimeName(client))

			requireManagedByOnAll(t, result.Resources, "opm-cli")
		})
	}
}

// The ModuleInstance cannot be read (Forbidden) and every rendered resource
// equals its live object: the diff warns about the owner, renders as the
// cli, prints "No differences found" and exits 0.
func TestInstanceDiff_ForbiddenModuleInstanceWarnsAndDiffsClean(t *testing.T) {
	// Scenario: Forbidden read of the ModuleInstance
	// Fails when: a Forbidden owner read fails the diff, changes its exit code, renders as opm-controller, or gives no warning that the owner could not be read and the managed-by label may be wrong
	asCLI, _ := renderDiffFixture(t, nil)
	client, fake := fakeClusterClient(liveCopies(asCLI.Resources, "opm-cli")...)
	failModuleInstanceGets(fake, forbiddenRead(inventory.ModuleInstanceGVR.Resource, diffFixtureName))

	result, warnings := renderDiffFixture(t, diffRuntimeName(client))
	requireManagedByOnAll(t, result.Resources, "opm-cli")
	out, err := runDiff(t, func() error {
		return executeInstanceDiff(context.Background(), client, result.Resources,
			result.Instance.Name, result.Instance.Namespace, result.Instance.UUID, output.InstanceLogger(result.Instance.Name))
	})

	require.NoError(t, err, out)
	assert.Contains(t, out, noDifferences)
	assert.Contains(t, warnings, "ModuleInstance")
	assert.Contains(t, warnings, "denied", "the warning carries the cause of the failed read")
	assert.Contains(t, warnings, "may be wrong")
}
