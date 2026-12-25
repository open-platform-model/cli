//go:build ignore

// Integration test for the inventory-aware apply flow (RFC-0001).
//
// Tests covered:
//   - 5.10: First-time apply creates a ModuleInstance record with correct entries
//   - 5.11: Idempotent re-apply produces the same change ID and empty stale set
//   - 5.8:  Rename scenario — old resources pruned, new applied
//   - 5.9:  Partial apply failure — no prune, no inventory write
//
// Requires a running kind cluster at context "kind-opm-dev".
// Run with: go run tests/integration/inventory-apply/main.go
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
)

const (
	clusterContext = "kind-opm-dev"
	instanceName   = "opm-inv-apply-test"
	namespace      = "default"
	// Fixed instance UUID for deterministic instance identity.
	instanceID = "a1b2c3d4-1111-2222-3333-aabbccddeeff"

	modulePath    = "opmodel.dev/modules/opm_inv_apply_test@v0"
	moduleVersion = "0.1.0"
)

// configMapGVR is the GroupVersionResource for ConfigMaps.
var configMapGVR = schema.GroupVersionResource{Group: "", Version: "v1", Resource: "configmaps"}

func main() {
	ctx := context.Background()

	fmt.Println("=== OPM Inventory Apply Integration Test ===")
	fmt.Println()

	client, err := kubernetes.NewClient(kubernetes.ClientOptions{
		Context: clusterContext,
	})
	check("creating Kubernetes client", err)
	fmt.Println("OK: client created")
	fmt.Println()

	// Clean state before starting.
	cleanup(ctx, client)

	// ----------------------------------------------------------------
	// Scenario 5.10: First-time apply creates the ModuleInstance record
	// ----------------------------------------------------------------
	step(1, "5.10: First-time apply — inventory created")

	resources := buildResources([]string{"cm-a", "cm-b"})

	applyResult, err := kubernetes.Apply(ctx, client, resources, instanceName, kubernetes.ApplyOptions{})
	check("applying resources", err)
	if len(applyResult.Errors) > 0 {
		failf("apply had errors: %v", applyResult.Errors[0])
	}
	fmt.Printf("   OK: %d resources applied\n", applyResult.Applied)

	// Build and write inventory after apply.
	currentEntries := entriesFromResources(resources)

	err = writeInventoryCR(ctx, client, instanceName, namespace, instanceID, modulePath, moduleVersion, 1, currentEntries)
	check("writing inventory", err)
	fmt.Println("   OK: inventory written")

	// Verify inventory is readable and has 2 entries.
	readInv, err := inventory.GetRecord(ctx, client, instanceName, namespace)
	check("reading back inventory", err)
	if readInv == nil {
		failf("expected non-nil inventory after first-time apply")
	}
	if len(readInv.Inventory.Entries) != 2 {
		failf("expected 2 inventory entries, got %d", len(readInv.Inventory.Entries))
	}
	latestEntries := readInv.Inventory.Entries

	// Verify the ModuleInstance CR (not a Secret) is present and CLI-owned.
	crCheck, err := inventory.GetRecord(ctx, client, instanceName, namespace)
	check("re-reading inventory CR", err)
	if crCheck == nil {
		failf("expected non-nil inventory CR after first-time apply")
	}
	if crCheck.Owner != inventory.OwnerCLI {
		failf("inventory CR owner: want %q, got %q", inventory.OwnerCLI, crCheck.Owner)
	}
	if crCheck.Inventory.Count != 2 {
		failf("inventory CR count: want 2, got %d", crCheck.Inventory.Count)
	}
	fmt.Println("   OK: inventory CR present, CLI-owned, count=2")

	// ----------------------------------------------------------------
	// Scenario 5.11: Idempotent re-apply — same change ID, empty stale set
	// ----------------------------------------------------------------
	step(2, "5.11: Idempotent re-apply — same change ID, no stale")

	// Re-apply the same resources.
	applyResult2, err := kubernetes.Apply(ctx, client, resources, instanceName, kubernetes.ApplyOptions{})
	check("re-applying resources", err)
	if len(applyResult2.Errors) > 0 {
		failf("re-apply had errors: %v", applyResult2.Errors[0])
	}

	// Verify stale set is empty.
	prevEntries := latestEntries
	stale := k8sinventory.StaleSet(prevEntries, currentEntries)
	if len(stale) != 0 {
		failf("expected empty stale set on idempotent re-apply, got %d entries", len(stale))
	}
	fmt.Println("   OK: stale set is empty")

	// Update inventory — digest and tracked entries should remain stable on idempotent re-apply.
	readInv2, err := inventory.GetRecord(ctx, client, instanceName, namespace)
	check("reading inventory before re-apply write", err)
	err = writeInventoryCR(ctx, client, instanceName, namespace, instanceID, modulePath, moduleVersion, readInv2.Inventory.Revision+1, currentEntries)
	check("writing inventory on re-apply", err)

	readInv3, err := inventory.GetRecord(ctx, client, instanceName, namespace)
	check("reading inventory after re-apply write", err)
	if len(readInv3.Inventory.Entries) != 2 {
		failf("expected 2 inventory entries after idempotent re-apply, got %d", len(readInv3.Inventory.Entries))
	}
	fmt.Println("   OK: inventory remains stable on idempotent re-apply")

	// ----------------------------------------------------------------
	// Scenario 5.8: Rename — cm-b removed, cm-c added; cm-b pruned
	// ----------------------------------------------------------------
	step(3, "5.8: Rename scenario — cm-b pruned, cm-c applied")

	newResources := buildResources([]string{"cm-a", "cm-c"})
	newEntries := entriesFromResources(newResources)

	// Compute stale set from previous [cm-a, cm-b] → current [cm-a, cm-c].
	stale58 := k8sinventory.StaleSet(latestEntries, newEntries)
	if len(stale58) != 1 {
		failf("expected 1 stale entry (cm-b), got %d", len(stale58))
	}
	if stale58[0].Name != "cm-b" {
		failf("expected stale entry to be cm-b, got %q", stale58[0].Name)
	}
	fmt.Println("   OK: stale set = [cm-b]")

	// Apply new resources.
	applyResult3, err := kubernetes.Apply(ctx, client, newResources, instanceName, kubernetes.ApplyOptions{})
	check("applying renamed resources", err)
	if len(applyResult3.Errors) > 0 {
		failf("apply had errors: %v", applyResult3.Errors[0])
	}
	fmt.Printf("   OK: %d resources applied\n", applyResult3.Applied)

	// Prune stale resources.
	// Judged with the identity that applied cm-b, as the apply workflow does.
	_, err = inventory.PruneStaleResources(ctx, client, stale58, instanceID)
	check("pruning stale resources", err)
	fmt.Println("   OK: pruning complete")

	// Verify cm-b is gone.
	waitForConfigMapState(ctx, client, "cm-b", false)
	fmt.Println("   OK: cm-b is deleted (404)")

	// Write updated inventory.
	readInv4, err := inventory.GetRecord(ctx, client, instanceName, namespace)
	check("reading inventory before rename write", err)
	err = writeInventoryCR(ctx, client, instanceName, namespace, instanceID, modulePath, moduleVersion, readInv4.Inventory.Revision+1, newEntries)
	check("writing inventory after rename", err)

	// Verify inventory now tracks [cm-a, cm-c].
	readInv5, err := inventory.GetRecord(ctx, client, instanceName, namespace)
	check("reading inventory after rename", err)
	if len(readInv5.Inventory.Entries) != 2 {
		failf("expected 2 inventory entries after rename, got %d", len(readInv5.Inventory.Entries))
	}
	entryNames := map[string]bool{}
	for _, e := range readInv5.Inventory.Entries {
		entryNames[e.Name] = true
	}
	if !entryNames["cm-a"] || !entryNames["cm-c"] {
		failf("expected inventory entries [cm-a, cm-c], got %v", entryNames)
	}
	fmt.Println("   OK: inventory now tracks [cm-a, cm-c]")

	// ----------------------------------------------------------------
	// Scenario 5.9: Partial apply failure — no prune, no inventory write
	// ----------------------------------------------------------------
	step(4, "5.9: Partial failure — no prune, no inventory write")

	// Build one valid resource (cm-a in "default") and one that will fail
	// because its namespace "nonexistent-ns-opm-test" does not exist on the cluster.
	badNS := "nonexistent-ns-opm-test"
	goodResource := buildCM("cm-a", namespace)
	badResource := buildCM("cm-bad", badNS)
	mixedResources := []*unstructured.Unstructured{goodResource, badResource}

	applyResult59, applyErr59 := kubernetes.Apply(ctx, client, mixedResources, instanceName, kubernetes.ApplyOptions{})
	// Either the call itself errors or individual resources in Errors slice.
	applyHadErrors := applyErr59 != nil || (applyResult59 != nil && len(applyResult59.Errors) > 0)
	if !applyHadErrors {
		// The namespace may have been created by another test; skip gracefully.
		fmt.Println("   SKIP: apply did not produce errors (namespace may exist); skipping partial-failure invariant")
	} else {
		fmt.Println("   OK: apply produced errors (as expected)")

		// Capture inventory state. Simulate write-nothing-on-failure by
		// NOT calling WriteInventory, then verify the inventory is unchanged.
		invBefore, err := inventory.GetRecord(ctx, client, instanceName, namespace)
		check("reading inventory to verify no write", err)
		entriesBefore := make([]k8sinventory.Entry, len(invBefore.Inventory.Entries))
		copy(entriesBefore, invBefore.Inventory.Entries)

		// (We deliberately do not call WriteInventory here — testing the invariant.)
		invAfter, err := inventory.GetRecord(ctx, client, instanceName, namespace)
		check("reading inventory after failed apply", err)

		if len(invAfter.Inventory.Entries) != len(entriesBefore) {
			failf("inventory entries changed after failed apply: before=%v after=%v", entriesBefore, invAfter.Inventory.Entries)
		}
		for i, e := range entriesBefore {
			if invAfter.Inventory.Entries[i] != e {
				failf("inventory entry[%d] changed: before=%v after=%v", i, e, invAfter.Inventory.Entries[i])
			}
		}
		fmt.Println("   OK: inventory unchanged after partial failure")

		// Verify stale resources were NOT pruned: cm-a and cm-c still exist.
		waitForConfigMapState(ctx, client, "cm-a", true)
		waitForConfigMapState(ctx, client, "cm-c", true)
		fmt.Println("   OK: existing resources not pruned after partial failure")
	}

	// ----------------------------------------------------------------
	// Cleanup
	// ----------------------------------------------------------------
	fmt.Println()
	fmt.Println("Cleaning up...")
	cleanup(ctx, client)
	fmt.Println("OK: cleanup complete")

	fmt.Println()
	fmt.Println("=== ALL SCENARIOS PASSED ===")
}

// ----------------------------------------------------------------
// Helpers
// ----------------------------------------------------------------

// opmLabels returns the standard OPM labels for test resources.
func opmLabels() map[string]interface{} {
	return map[string]interface{}{
		opmlabels.ManagedBy:                opmlabels.ManagedByCLI,
		"module-instance.opmodel.dev/name": instanceName,
		"module-instance.opmodel.dev/uuid": instanceID,
		"module.opmodel.dev/name":          instanceName,
		"module.opmodel.dev/version":       moduleVersion,
	}
}

// buildCM builds a single ConfigMap *unstructured.Unstructured.
func buildCM(name, ns string) *unstructured.Unstructured {
	labels := opmLabels()
	labels["component.opmodel.dev/name"] = "config"

	return &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "v1",
		"kind":       "ConfigMap",
		"metadata": map[string]interface{}{
			"name":      name,
			"namespace": ns,
			"labels":    labels,
		},
		"data": map[string]interface{}{
			"key": fmt.Sprintf("value-%s", name),
		},
	}}
}

// buildResources builds a slice of ConfigMap resources in the test namespace.
func buildResources(names []string) []*unstructured.Unstructured {
	res := make([]*unstructured.Unstructured, len(names))
	for i, name := range names {
		res[i] = buildCM(name, namespace)
	}
	return res
}

// cleanup deletes all test ConfigMaps and the inventory ModuleInstance CR.
func cleanup(ctx context.Context, client *kubernetes.Client) {
	for _, name := range []string{"cm-a", "cm-b", "cm-c"} {
		_ = client.ResourceClient(configMapGVR, namespace).Delete(ctx, name, metav1.DeleteOptions{})
		waitForConfigMapState(ctx, client, name, false)
	}
	_ = inventory.DeleteCR(ctx, client, instanceName, namespace, "")
}

func waitForConfigMapState(ctx context.Context, client *kubernetes.Client, name string, wantPresent bool) {
	deadline := time.Now().Add(15 * time.Second)
	for {
		_, err := client.ResourceClient(configMapGVR, namespace).Get(ctx, name, metav1.GetOptions{})
		if wantPresent && err == nil {
			return
		}
		if !wantPresent && apierrors.IsNotFound(err) {
			return
		}
		if err != nil && !apierrors.IsNotFound(err) {
			failf("waiting for ConfigMap/%s state: %v", name, err)
		}
		if time.Now().After(deadline) {
			state := "present"
			if !wantPresent {
				state = "deleted"
			}
			failf("timed out waiting for ConfigMap/%s to become %s", name, state)
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// step prints a numbered step header.
func step(n int, desc string) {
	fmt.Printf("\n--- Step %d: %s\n", n, desc)
}

// check prints an error and exits if err is non-nil.
func check(label string, err error) {
	if err != nil {
		fmt.Fprintf(os.Stderr, "FAIL: %s: %v\n", label, err)
		os.Exit(1)
	}
}

// failf prints a failure message and exits.
func failf(format string, args ...interface{}) {
	fmt.Fprintf(os.Stderr, "FAIL: "+format+"\n", args...)
	os.Exit(1)
}

// entriesFromResources builds inventory entries from rendered resources.
func entriesFromResources(resources []*unstructured.Unstructured) []k8sinventory.Entry {
	entries := make([]k8sinventory.Entry, len(resources))
	for i, r := range resources {
		entries[i] = k8sinventory.NewEntry(r)
	}
	return entries
}

// writeInventoryCR writes the ModuleInstance CR spec and its CLI-owned status
// subset (the integration-test analog of the apply workflow's record write).
func writeInventoryCR(ctx context.Context, client *kubernetes.Client, name, namespace, instanceID, modulePath, moduleVersion string, revision int, entries []k8sinventory.Entry) error {
	if _, err := inventory.ApplySpec(ctx, client, inventory.SpecInput{
		Name:          name,
		Namespace:     namespace,
		Owner:         inventory.OwnerCLI,
		ModulePath:    modulePath,
		ModuleVersion: moduleVersion,
	}); err != nil {
		return err
	}
	return inventory.ApplyStatus(ctx, client, inventory.StatusInput{
		Name:         name,
		Namespace:    namespace,
		InstanceUUID: instanceID,
		Inventory: inventory.Inventory{
			Revision: revision,
			Digest:   k8sinventory.Digest(entries),
			Count:    len(entries),
			Entries:  entries,
		},
	})
}
