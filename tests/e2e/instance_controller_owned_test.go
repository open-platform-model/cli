package e2e

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Thin-editor apply and controller-owned delete, end to end against a live kind
// cluster with a REAL reconciling controller.
//
// These require a controller that can actually reconcile — not just the CRDs.
// Bring one up with `task cluster:controller`, which installs the controller,
// points its --registry at the local registry over kind's docker network, and
// seeds the cluster Platform. Without it these tests FAIL rather than skip:
// the controller-owned paths are the security core of the ownership model, and
// silently skipping them is how they stayed unverified in the first place.

const (
	controllerOwnedNamespace = "default"
	controllerOwnedInstance  = "e2e-controller-owned"
	// podSelector is the label the render stamps on the instance's workloads.
	podSelector = "module-instance.opmodel.dev/name=" + controllerOwnedInstance
)

// repoPath resolves a path relative to the cli repo root (tests run in tests/e2e).
func repoPath(t *testing.T, rel string) string {
	t.Helper()
	abs, err := filepath.Abs(filepath.Join("..", "..", rel))
	require.NoError(t, err)
	return abs
}

// runControllerOwnedOPM runs the CLI against the kind cluster with the repo's
// hermetic dev config, so it does not depend on the developer's ~/.opm.
func runControllerOwnedOPM(t *testing.T, timeout time.Duration, args ...string) (stdout, stderr string, err error) {
	t.Helper()

	kubeconfig := requireKindCluster(t)
	full := make([]string, 0, len(args)+6)
	full = append(full, args...)
	full = append(full,
		"--config", repoPath(t, "hack/opm-config.cue"),
		"--kubeconfig", kubeconfig,
		"--context", kindContext,
	)
	return runOPMWithEnv(t, t.TempDir(), homeDir, timeout, full...)
}

const (
	controllerNamespace  = "opm-system"
	controllerDeployment = "opm-controller-manager"
	controllerSA         = "system:serviceaccount:" + controllerNamespace + ":" + controllerDeployment
	defaultSAFlag        = "--default-service-account="
)

// controllerRunning reports whether the controller Deployment has an available
// replica — the difference between "the manifest was applied" and "something is
// reconciling".
func controllerRunning(t *testing.T, kubeconfig string) bool {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "kubectl", "--kubeconfig", kubeconfig, "--context", kindContext,
		"get", "deployment", controllerDeployment, "-n", controllerNamespace,
		"-o", "jsonpath={.status.availableReplicas}").Output()
	if err != nil {
		return false
	}
	replicas := strings.TrimSpace(string(out))
	return replicas != "" && replicas != "0"
}

// requireReconcilingController fails (does not skip) when no controller is running,
// or when the controller's effective applier identity may not patch the workload
// kinds the fixtures render in the test namespace. The second check is the
// suite's own precondition for the dev grant in hack/kind-controller-rbac.yaml,
// which only `task cluster:controller` applies: without it a controller-owned test
// would otherwise fail 90 seconds later with the controller's own
// `cannot patch resource "services"` error, pointing away from the remedy.
func requireReconcilingController(t *testing.T, kubeconfig string) {
	t.Helper()
	if !controllerRunning(t, kubeconfig) {
		t.Fatal("no reconciling opm-controller in the cluster — run `task cluster:controller` " +
			"(installs the controller, wires its --registry to the local registry, seeds the cluster Platform)")
	}
	requireControllerApplierGrant(t, kubeconfig)
}

// controllerApplierIdentity returns the identity the controller applies workloads
// as, read from the controller Deployment's container args. With
// --default-service-account=<sa> the controller impersonates <sa> in the
// instance's namespace (the fixtures live in controllerOwnedNamespace); without
// it, applies run as the controller's own ServiceAccount. Probing a constant
// would report a false denial the day the dev controller runs with the flag.
func controllerApplierIdentity(t *testing.T, kubeconfig string) string {
	t.Helper()

	out := kubectlOut(t, kubeconfig, "get", "deployment", controllerDeployment, "-n", controllerNamespace,
		"-o", `jsonpath={range .spec.template.spec.containers[*].args[*]}{@}{"\n"}{end}`)
	for arg := range strings.SplitSeq(out, "\n") {
		arg = strings.TrimSpace(arg)
		if sa, ok := strings.CutPrefix(arg, defaultSAFlag); ok && sa != "" {
			return "system:serviceaccount:" + controllerOwnedNamespace + ":" + sa
		}
	}
	return controllerSA
}

// requireControllerApplierGrant asks the cluster (SubjectAccessReview via
// `kubectl auth can-i --as=<identity>`) whether the controller's applier may
// patch the two representative kinds every fixture renders. An explicit "no"
// is a preparation mistake on a reachable cluster and FAILS; anything other
// than "yes"/"no" (kubectl error, test user lacking `impersonate`) means the
// check could not be performed and follows the reachability rule: skip, or
// fail when the run requires the cluster (skipOrFailf).
func requireControllerApplierGrant(t *testing.T, kubeconfig string) {
	t.Helper()

	identity := controllerApplierIdentity(t, kubeconfig)
	for _, resource := range []string{"services", "deployments.apps"} {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		// kubectl exits 1 for a denial AND for a failed check; stdout tells them apart.
		out, err := exec.CommandContext(ctx, "kubectl", "--kubeconfig", kubeconfig, "--context", kindContext,
			"auth", "can-i", "patch", resource, "-n", controllerOwnedNamespace, "--as="+identity).Output()
		cancel()
		answer := strings.TrimSpace(string(out))
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && len(exitErr.Stderr) > 0 {
			answer = strings.TrimSpace(answer + " " + string(exitErr.Stderr))
		}
		switch strings.TrimSpace(string(out)) {
		case "yes":
			continue
		case "no":
			t.Fatalf("controller applier %s may not patch %s in namespace %q: the dev grant "+
				"(hack/kind-controller-rbac.yaml) is missing; `opm controller install` does not apply it. "+
				"Run `task cluster:controller`.", identity, resource, controllerOwnedNamespace)
		default:
			skipOrFailf(t, "could not check whether %s may patch %s in namespace %q (kubectl auth can-i: %v: %s)",
				identity, resource, controllerOwnedNamespace, err, answer)
		}
	}
}

func instanceField(t *testing.T, kubeconfig, jsonpath string) string {
	t.Helper()
	return kubectlOut(t, kubeconfig, "get", "moduleinstance", controllerOwnedInstance,
		"-n", controllerOwnedNamespace, "-o", "jsonpath="+jsonpath)
}

// waitForNoInstancePods blocks until every pod of the fixture is gone, so a
// following apply's "before" snapshot cannot catch a straggler.
func waitForNoInstancePods(t *testing.T, kubeconfig string) {
	t.Helper()

	for range 60 {
		out := kubectlOut(t, kubeconfig, "get", "pods", "-n", controllerOwnedNamespace, "-l", podSelector,
			"-o", "name")
		if out == "" {
			return
		}
		time.Sleep(time.Second)
	}
	t.Fatal("fixture pods still present after 60s; refusing to run with a dirty namespace")
}

// resetControllerOwnedInstance removes the CR and any workloads it left behind,
// so each test starts clean regardless of how the previous one ended (a
// prune-less delete deliberately orphans workloads).
func resetControllerOwnedInstance(t *testing.T, kubeconfig string) {
	t.Helper()
	stripAllModuleInstanceFinalizers(t, kubeconfig)
	kubectlDeleteIfExists(t, kubeconfig, "moduleinstance", controllerOwnedInstance, "-n", controllerOwnedNamespace)
	kubectlDeleteIfExists(t, kubeconfig, "deployment,service", "-n", controllerOwnedNamespace, "-l", podSelector)
	waitForNoInstancePods(t, kubeconfig)
}

// logControllerOwnedDiagnostics, registered as a t.Cleanup right after
// resetControllerOwnedInstance's (cleanups run last-in-first-out, so it runs
// first), logs the evidence of a failure while it still exists: the test's
// ModuleInstance, the cluster Platform and the controller's logs. Once the reset
// cleanup and the later lifecycle test have run, all three are gone or replaced.
// Best effort: a kubectl error is logged, never fails the test.
func logControllerOwnedDiagnostics(t *testing.T, kubeconfig string) {
	t.Helper()
	if !t.Failed() {
		return
	}

	for _, args := range [][]string{
		{"get", "moduleinstance", controllerOwnedInstance, "-n", controllerOwnedNamespace, "-o", "yaml"},
		{"get", "platform", "cluster", "-o", "yaml"},
		{"-n", controllerNamespace, "logs", "deploy/" + controllerDeployment, "--tail=300"},
	} {
		fullArgs := append([]string{"--kubeconfig", kubeconfig, "--context", kindContext}, args...)
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		out, err := exec.CommandContext(ctx, "kubectl", fullArgs...).CombinedOutput()
		cancel()
		if err != nil {
			t.Logf("diagnostics: kubectl %s: %v\n%s", strings.Join(args, " "), err, out)
			continue
		}
		t.Logf("diagnostics: kubectl %s\n%s", strings.Join(args, " "), out)
	}
}

// applyCLIOwned deploys the fixture as a CLI-owned instance and waits for its
// Deployment to roll out.
func applyCLIOwned(t *testing.T, kubeconfig string) {
	t.Helper()

	stdout, stderr, err := runControllerOwnedOPM(t, 5*time.Minute,
		"instance", "apply", repoPath(t, "tests/e2e/testdata/controller-owned/instance.cue"))
	require.NoError(t, err, "CLI apply failed: %s%s", stdout, stderr)
	require.Equal(t, "cli", instanceField(t, kubeconfig, "{.spec.owner}"))

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, "kubectl", "--kubeconfig", kubeconfig, "--context", kindContext,
		"rollout", "status", "deployment/"+controllerOwnedInstance+"-podinfo", "-n", controllerOwnedNamespace, "--timeout=90s").CombinedOutput()
	require.NoError(t, err, "waiting for the CLI-applied Deployment: %s", out)
}

// makeControllerOwned turns the CLI-applied fixture into a controller-owned
// instance the way one is created outside the CLI: apply CLI-owned, patch
// spec.owner to "controller" with kubectl, then wait for the controller's
// reconcile of the new generation. The CLI offers no ownership transfer, so
// the patch stands in for the out-of-band creation the ownership model
// expects (kubectl, GitOps, the controller's own fixtures).
func makeControllerOwned(t *testing.T, kubeconfig string) {
	t.Helper()

	applyCLIOwned(t, kubeconfig)
	kubectlOut(t, kubeconfig, "patch", "moduleinstance", controllerOwnedInstance, "-n", controllerOwnedNamespace,
		"--type=merge", "-p", `{"spec":{"owner":"controller"}}`)

	generation, err := strconv.ParseInt(instanceField(t, kubeconfig, "{.metadata.generation}"), 10, 64)
	require.NoError(t, err, "the patched CR should report a generation")

	// Same criterion as inventory.Record.ReadyFor: the Ready condition's
	// observedGeneration (falling back to the CR-level one when the condition
	// states none) has caught up to the patched generation, and Ready is True.
	deadline := time.Now().Add(3 * time.Minute)
	for time.Now().Before(deadline) {
		observed, _ := strconv.ParseInt(instanceField(t, kubeconfig,
			`{.status.conditions[?(@.type=="Ready")].observedGeneration}`), 10, 64)
		if observed == 0 {
			observed, _ = strconv.ParseInt(instanceField(t, kubeconfig,
				"{.status.observedGeneration}"), 10, 64)
		}
		ready := instanceField(t, kubeconfig,
			`{.status.conditions[?(@.type=="Ready")].status}`)
		if observed >= generation && ready == "True" {
			require.Equal(t, "controller", instanceField(t, kubeconfig, "{.spec.owner}"))
			return
		}
		time.Sleep(2 * time.Second)
	}
	t.Fatalf("controller did not reconcile generation %d of %s/%s within 3m; Ready condition: %s",
		generation, controllerOwnedNamespace, controllerOwnedInstance,
		instanceField(t, kubeconfig,
			`{range .status.conditions[?(@.type=="Ready")]}status={.status} reason={.reason} `+
				`observedGeneration={.observedGeneration} message={.message}{end}`))
}

// swapFixtureReplicas rewrites one line of the fixture and returns a function
// restoring the original bytes, so a values-edit test leaves the repo tree as
// it found it even when the test fails.
func swapFixtureReplicas(t *testing.T, path, old, replacement string) func() {
	t.Helper()

	original, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Contains(t, string(original), old, "fixture does not contain %q — has it drifted?", old)

	edited := strings.Replace(string(original), old, replacement, 1)
	require.NoError(t, os.WriteFile(path, []byte(edited), 0o644))

	return func() {
		if err := os.WriteFile(path, original, 0o644); err != nil {
			t.Errorf("restoring fixture %s: %v", path, err)
		}
	}
}

// TestE2E_ThinEditor_ValuesRoundTrip covers the thin-editor mode of enhancement 0006 against a
// live controller: the CLI edits spec only, and the controller acts on the edit.
func TestE2E_ThinEditor_ValuesRoundTrip(t *testing.T) {
	kubeconfig := requireKindCluster(t)
	requireReconcilingController(t, kubeconfig)

	t.Cleanup(func() { resetControllerOwnedInstance(t, kubeconfig) })
	t.Cleanup(func() { logControllerOwnedDiagnostics(t, kubeconfig) })
	resetControllerOwnedInstance(t, kubeconfig)
	makeControllerOwned(t, kubeconfig)
	require.Equal(t, "1", instanceField(t, kubeconfig, "{.spec.values.replicas}"))

	// Re-apply with a changed value. The fixture is edited in place and
	// restored, so the repo tree is left as found.
	fixture := repoPath(t, "tests/e2e/testdata/controller-owned/instance.cue")
	restore := swapFixtureReplicas(t, fixture, "\treplicas: 1", "\treplicas: 2")
	t.Cleanup(restore)

	stdout, stderr, err := runControllerOwnedOPM(t, 10*time.Minute, "instance", "apply", fixture)
	require.NoError(t, err, "thin-editor apply failed: %s%s", stdout, stderr)

	combined := stdout + stderr
	assert.Contains(t, combined, "controller-managed", "the apply should announce thin-editor mode")
	assert.NotContains(t, combined, "applying 2 resources",
		"the CLI must not apply resources itself in thin-editor mode")

	assert.Equal(t, "2", instanceField(t, kubeconfig, "{.spec.values.replicas}"),
		"the values edit should have reached the CR")
	assert.Equal(t, "controller", instanceField(t, kubeconfig, "{.spec.owner}"),
		"a thin-editor apply must never rewrite spec.owner")
	assert.Equal(t, "True", instanceField(t, kubeconfig,
		`{.status.conditions[?(@.type=="Ready")].status}`))

	// The controller, not the CLI, acted on the edit.
	assert.Equal(t, "2", kubectlOut(t, kubeconfig, "get", "deployment", controllerOwnedInstance+"-podinfo",
		"-n", controllerOwnedNamespace, "-o", "jsonpath={.spec.replicas}"),
		"the controller should have scaled the Deployment to the new value")
}

// TestE2E_Delete_ControllerOwnedDelegates covers both outcomes of a
// controller-owned delete. Whether the workloads go away depends on spec.prune,
// which has no CRD default and which the CLI does not write — so the default
// for a CLI-created instance is that the controller orphans them. The CLI must
// report which of the two actually happened.
func TestE2E_Delete_ControllerOwnedDelegates(t *testing.T) {
	kubeconfig := requireKindCluster(t)
	requireReconcilingController(t, kubeconfig)
	t.Cleanup(func() { resetControllerOwnedInstance(t, kubeconfig) })

	// Each subtest resets the instance first, which would wipe the previous
	// subtest's evidence, so the diagnostics cleanup is registered per subtest.
	t.Run("without spec.prune the controller orphans the workloads, and the CLI says so", func(t *testing.T) {
		t.Cleanup(func() { logControllerOwnedDiagnostics(t, kubeconfig) })
		resetControllerOwnedInstance(t, kubeconfig)
		makeControllerOwned(t, kubeconfig)

		stdout, stderr, err := runControllerOwnedOPM(t, 10*time.Minute,
			"instance", "delete", controllerOwnedInstance, "--yes")
		require.NoError(t, err, "delete failed: %s%s", stdout, stderr)

		combined := stdout + stderr
		assert.Contains(t, combined, "left running", "the CLI must not claim a prune that did not happen")
		assert.Contains(t, combined, "spec.prune")

		assert.Empty(t, kubectlOut(t, kubeconfig, "get", "moduleinstance", controllerOwnedInstance,
			"-n", controllerOwnedNamespace, "--ignore-not-found", "-o", "name"),
			"the CR should be gone once the finalizer completed")
		assert.NotEmpty(t, kubectlOut(t, kubeconfig, "get", "deployment",
			"-n", controllerOwnedNamespace, "-l", podSelector, "-o", "name"),
			"the workloads should have been orphaned, not pruned")
	})

	t.Run("with spec.prune the controller removes the workloads", func(t *testing.T) {
		t.Cleanup(func() { logControllerOwnedDiagnostics(t, kubeconfig) })
		resetControllerOwnedInstance(t, kubeconfig)
		makeControllerOwned(t, kubeconfig)

		kubectlOut(t, kubeconfig, "patch", "moduleinstance", controllerOwnedInstance, "-n", controllerOwnedNamespace,
			"--type=merge", "-p", `{"spec":{"prune":true}}`)

		stdout, stderr, err := runControllerOwnedOPM(t, 10*time.Minute,
			"instance", "delete", controllerOwnedInstance, "--yes")
		require.NoError(t, err, "delete failed: %s%s", stdout, stderr)

		assert.Contains(t, stdout+stderr, "controller pruned")
		assert.Empty(t, kubectlOut(t, kubeconfig, "get", "deployment",
			"-n", controllerOwnedNamespace, "-l", podSelector, "-o", "name"),
			"the controller should have pruned the workloads")
	})
}

// TestE2E_Diff_ControllerOwnedShowsNoManagedByChange runs `opm instance diff`
// on an instance the controller owns and has reconciled: the diff renders as
// the controller, so the managed-by label of the live objects is no change.
func TestE2E_Diff_ControllerOwnedShowsNoManagedByChange(t *testing.T) {
	// Scenario: Controller-owned instance shows no managed-by change
	// Fails when: the diff renders a controller-owned instance as opm-cli, so the managed-by label of the live objects shows as a change, or the diff fails or exits non-zero
	kubeconfig := requireKindCluster(t)
	requireReconcilingController(t, kubeconfig)

	t.Cleanup(func() { resetControllerOwnedInstance(t, kubeconfig) })
	t.Cleanup(func() { logControllerOwnedDiagnostics(t, kubeconfig) })
	resetControllerOwnedInstance(t, kubeconfig)
	makeControllerOwned(t, kubeconfig)

	// The handover reconcile applies nothing, so the live objects still carry
	// opm-cli. A values edit makes the controller apply its own render, which
	// stamps opm-controller on every live object.
	fixture := repoPath(t, "tests/e2e/testdata/controller-owned/instance.cue")
	t.Cleanup(swapFixtureReplicas(t, fixture, "\treplicas: 1", "\treplicas: 2"))
	stdout, stderr, err := runControllerOwnedOPM(t, 10*time.Minute, "instance", "apply", fixture)
	require.NoError(t, err, "thin-editor apply failed: %s%s", stdout, stderr)

	// An absent spec.owner is controller-owned too; drop it so the instance
	// has no spec.owner, as the scenario states.
	kubectlOut(t, kubeconfig, "patch", "moduleinstance", controllerOwnedInstance, "-n", controllerOwnedNamespace,
		"--type=json", "-p", `[{"op":"remove","path":"/spec/owner"}]`)
	require.Empty(t, instanceField(t, kubeconfig, "{.spec.owner}"), "the ModuleInstance should have no spec.owner")

	managedBy := kubectlOut(t, kubeconfig, "get", "deployment,service", "-n", controllerOwnedNamespace, "-l", podSelector,
		"-o", `jsonpath={range .items[*]}{.kind}/{.metadata.name}={.metadata.labels.app\.kubernetes\.io/managed-by}{"\n"}{end}`)
	require.NotEmpty(t, strings.TrimSpace(managedBy), "the instance should have live objects")
	for line := range strings.SplitSeq(strings.TrimSpace(managedBy), "\n") {
		require.True(t, strings.HasSuffix(line, "=opm-controller"),
			"the controller's reconcile should have stamped every live object as opm-controller: %s", line)
	}

	stdout, stderr, err = runControllerOwnedOPM(t, 5*time.Minute, "instance", "diff", fixture)
	require.NoError(t, err, "diff should exit 0: %s%s", stdout, stderr)
	assert.Contains(t, stdout+stderr, "No differences found")
	assert.NotContains(t, stdout+stderr, "managed-by", "the managed-by label must not show as a change")
}
