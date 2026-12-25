package query

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"

	"github.com/open-platform-model/cli/internal/cmdutil"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/output"
)

// controllerRecord is a controller-managed instance at generation 2 with one
// healthy tracked ServiceAccount.
func controllerRecord(conditions ...inventory.Condition) *inventory.Record {
	return &inventory.Record{
		Name: "demo", Namespace: "apps", Owner: inventory.OwnerController,
		// The forms the cluster holds: the spec with "v", the status without.
		ModulePath: "a.example/m@v0", ModuleVersion: "v0.2.0", LastAppliedVersion: "0.1.0",
		Generation: 2, ObservedGeneration: 2, Conditions: conditions,
		Inventory: inventory.Inventory{Entries: []k8sinventory.Entry{entryOf("", "ServiceAccount", "runner")}},
	}
}

func ready(status, reason string, generation int64) inventory.Condition {
	return inventory.Condition{Type: "Ready", Status: status, Reason: reason, Message: "the message", ObservedGeneration: generation}
}

func statusOf(t *testing.T, rec *inventory.Record, format output.Format) (string, error) {
	t.Helper()
	client := makeCRClient(namedObject("v1", "ServiceAccount", "runner"))
	live, missing, unreadable, err := inventory.DiscoverResourcesFromInventory(context.Background(), client, rec)
	require.NoError(t, err)
	captureLog(t)
	opts := BuildStatusOptions("apps", &cmdutil.InstanceSelectorFlags{InstanceName: rec.Name}, format, false, rec, live, missing, unreadable)
	var runErr error
	out := captureStdout(t, func() { runErr = PrintInstanceStatus(context.Background(), client, opts, "demo") })
	return ansiEscape.ReplaceAllString(out, ""), runErr
}

func assertNotReady(t *testing.T, err error) {
	t.Helper()
	var exitErr *opmexit.ExitError
	require.ErrorAs(t, err, &exitErr)
	assert.Equal(t, opmexit.ExitValidationError, exitErr.Code)
}

func TestStatus_TheControllerConditionDecidesTheHeadline(t *testing.T) {
	out, err := statusOf(t, controllerRecord(ready("False", "RenderFailed", 2)), output.FormatTable)
	assertNotReady(t, err)
	assert.Contains(t, out, "Status:     NotReady")
	assert.Contains(t, out, "Reason:     RenderFailed: the message")
	assert.Contains(t, out, "v0.1.0 applied, v0.2.0 wanted")

	out, err = statusOf(t, controllerRecord(ready("False", "RenderFailed", 2)), output.FormatJSON)
	assertNotReady(t, err)
	assert.Contains(t, out, `"aggregateStatus": "NotReady"`)
	assert.Contains(t, out, `"reason": "RenderFailed"`)

	rec := controllerRecord(ready("True", "ReconciliationSucceeded", 2))
	rec.LastAppliedVersion = "0.2.0"
	out, err = statusOf(t, rec, output.FormatTable)
	require.NoError(t, err)
	assert.Contains(t, out, "Status:     Ready")
	assert.Contains(t, out, "Version:    v0.2.0\n")
	assert.NotContains(t, out, "applied")
	assert.NotContains(t, out, "Reason:")
}

func TestStatus_AnOlderConditionIsNotTheTruth(t *testing.T) {
	out, err := statusOf(t, controllerRecord(ready("True", "ReconciliationSucceeded", 1)), output.FormatTable)
	assertNotReady(t, err)
	assert.Contains(t, out, "waiting for the controller")
	assert.Contains(t, out, "(about an earlier spec)")
}

func TestStatus_NeverAppliedIsNotReadyNotNotFound(t *testing.T) {
	rec := controllerRecord(ready("False", "RenderFailed", 2))
	rec.Inventory.Entries = nil
	rec.LastAppliedVersion = ""

	out, err := statusOf(t, rec, output.FormatTable)
	assertNotReady(t, err)
	assert.Contains(t, out, "0 total")
	assert.Contains(t, out, "Ready=False RenderFailed: the message")
	assert.Contains(t, out, "v0.2.0 wanted, never applied")
}

func TestStatus_AnEmptyInstanceOfTheCLIIsReady(t *testing.T) {
	rec := controllerRecord()
	rec.Owner, rec.Inventory.Entries = inventory.OwnerCLI, nil
	rec.Inventory.Revision = 1
	rec.LastAppliedRenderDigest = "sha256:r"

	out, err := statusOf(t, rec, output.FormatTable)
	require.NoError(t, err)
	assert.Contains(t, out, "0 total")
}

func TestList_ShowsTheControllerVerdict(t *testing.T) {
	client := makeCRClient(namedObject("v1", "ServiceAccount", "runner"))
	captureLog(t)
	failed := controllerRecord(ready("False", "RenderFailed", 2))
	waiting := controllerRecord(ready("True", "ReconciliationSucceeded", 1))

	summaries := EvaluateInstanceHealth(context.Background(), client, []*inventory.Record{failed, waiting}, 1, false)

	assert.Equal(t, "NotReady", summaries[0].Status)
	assert.Equal(t, "RenderFailed", summaries[0].Reason)
	assert.Equal(t, "v0.1.0", summaries[0].AppliedVersion)
	assert.Equal(t, "v0.2.0", summaries[0].Version)
	assert.Equal(t, "NotReady", summaries[1].Status)
	assert.Equal(t, "waiting for the controller", summaries[1].Reason)

	out := ansiEscape.ReplaceAllString(captureStdout(t, func() { renderInstanceListTable(summaries, false, false) }), "")
	assert.Contains(t, out, "v0.2.0 (applied v0.1.0)")
	assert.Contains(t, out, "RenderFailed")
}

// A spec was written and no status: the record says nothing of what runs.
func TestStatus_ARecordWithoutAnInventoryIsNotReady(t *testing.T) {
	rec := controllerRecord()
	rec.Owner, rec.Inventory.Entries = inventory.OwnerCLI, nil

	_, err := statusOf(t, rec, output.FormatTable)
	var exitErr *opmexit.ExitError
	require.ErrorAs(t, err, &exitErr)
	assert.Equal(t, opmexit.ExitNotFound, exitErr.Code)

	captureLog(t)
	summaries := EvaluateInstanceHealth(context.Background(), makeCRClient(), []*inventory.Record{rec}, 1, false)
	assert.Equal(t, "Unknown", summaries[0].Status)
}

func TestStatus_AnUnfinishedApplyIsNotReady(t *testing.T) {
	rec := controllerRecord()
	rec.Owner = inventory.OwnerCLI
	rec.Inventory.Revision = 1

	out, err := statusOf(t, rec, output.FormatTable)
	assertNotReady(t, err)
	assert.Contains(t, out, "Status:     NotReady")
	assert.Contains(t, out, "the last apply did not finish")

	out, err = statusOf(t, rec, output.FormatJSON)
	assertNotReady(t, err)
	assert.Contains(t, out, `"lastApplyUnfinished": true`)

	captureLog(t)
	summaries := EvaluateInstanceHealth(context.Background(), makeCRClient(namedObject("v1", "ServiceAccount", "runner")), []*inventory.Record{rec}, 1, false)
	assert.Equal(t, "NotReady", summaries[0].Status)
	assert.Equal(t, "the last apply did not finish", summaries[0].Reason)

	// A record a full apply of an earlier release wrote carries the digests.
	rec.LastAppliedRenderDigest, rec.LastAppliedConfigDigest = "sha256:r", "sha256:c"
	_, err = statusOf(t, rec, output.FormatTable)
	require.NoError(t, err)
}

// The controller's records are judged by its conditions, never as an
// unfinished apply of the CLI, whatever digests they lack.
func TestStatus_AControllerOwnedRecordWithoutDigestsIsNotUnfinished(t *testing.T) {
	for _, owner := range []string{inventory.OwnerController, ""} {
		rec := controllerRecord(ready("True", "ReconciliationSucceeded", 2))
		rec.Owner, rec.LastAppliedVersion = owner, "0.2.0"
		rec.Inventory.Revision = 3

		out, err := statusOf(t, rec, output.FormatTable)

		require.NoError(t, err, "owner %q", owner)
		assert.NotContains(t, out, "did not finish")
	}
}

// Without a controller the last verdict still shows, and status says that
// nothing applies the instance any more.
func TestStatus_SaysThatNoControllerRuns(t *testing.T) {
	rec := controllerRecord(ready("True", "ReconciliationSucceeded", 2))

	out, err := statusOf(t, rec, output.FormatTable)
	require.NoError(t, err)
	assert.Contains(t, out, "no opm controller is running in this cluster")
	assert.Contains(t, out, "opm controller install")
	assert.NotContains(t, out, "the controller reconciles it")
}

// An instance addressed by its UUID is named once its record is read.
func TestResolveInventory_NamesAnInstanceAddressedByUUID(t *testing.T) {
	record := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "opmodel.dev/v1alpha1", "kind": "ModuleInstance",
		"metadata": map[string]any{"name": "demo", "namespace": "apps"},
		"status":   map[string]any{"instanceUUID": "86d3c4ad-1e90-526a-b6ff-48549872b1cd"},
	}}
	rsf := &cmdutil.InstanceSelectorFlags{InstanceID: "86d3c4ad-1e90-526a-b6ff-48549872b1cd"}
	captureLog(t)

	inv, live, _, _, err := ResolveInventory(context.Background(), makeCRClient(record), rsf, "apps", output.InstanceLogger("x"))

	require.NoError(t, err)
	assert.NotNil(t, inv)
	assert.Empty(t, live)
	assert.Equal(t, "demo", rsf.InstanceName)
	assert.Equal(t, "demo", rsf.LogName())
}

// A Platform that a controller has stamped leaves it open whether one runs:
// status warns once and does not claim that none does.
func TestStatus_NoDeploymentButAStampedPlatformIsAWarning(t *testing.T) {
	rec := controllerRecord(ready("True", "ReconciliationSucceeded", 2))
	platform := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "opmodel.dev/v1alpha1", "kind": "Platform",
		"metadata": map[string]any{"name": "cluster"},
		"status":   map[string]any{"controllerVersion": "v1.3.0"},
	}}
	client := makeCRClient(namedObject("v1", "ServiceAccount", "runner"), platform)
	live, missing, unreadable, err := inventory.DiscoverResourcesFromInventory(context.Background(), client, rec)
	require.NoError(t, err)
	logs := captureLog(t)
	opts := BuildStatusOptions("apps", &cmdutil.InstanceSelectorFlags{InstanceName: rec.Name}, output.FormatTable, false, rec, live, missing, unreadable)

	out := captureStdout(t, func() { err = PrintInstanceStatus(context.Background(), client, opts, "demo") })

	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(logs.String(), "found no controller Deployment in this cluster"), logs.String())
	assert.NotContains(t, out, "no opm controller is running")
}

// status says it too.
func TestStatus_AControllerScaledToZeroIsAWarning(t *testing.T) {
	rec := controllerRecord(ready("True", "ReconciliationSucceeded", 2))
	platform := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "opmodel.dev/v1alpha1", "kind": "Platform",
		"metadata": map[string]any{"name": "cluster"},
		"status":   map[string]any{"controllerVersion": "v1.3.0"},
	}}
	client := makeCRClient(namedObject("v1", "ServiceAccount", "runner"), platform,
		&unstructured.Unstructured{Object: map[string]any{
			"apiVersion": "apps/v1", "kind": "Deployment",
			"metadata": map[string]any{"name": "opm-controller-manager", "namespace": "opm-system"},
			"spec":     map[string]any{"replicas": int64(0)},
		}})
	live, missing, unreadable, err := inventory.DiscoverResourcesFromInventory(context.Background(), client, rec)
	require.NoError(t, err)
	logs := captureLog(t)
	opts := BuildStatusOptions("apps", &cmdutil.InstanceSelectorFlags{InstanceName: rec.Name}, output.FormatTable, false, rec, live, missing, unreadable)

	out := captureStdout(t, func() { err = PrintInstanceStatus(context.Background(), client, opts, "demo") })

	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(logs.String(), "the opm controller is scaled to zero"), logs.String())
	assert.NotContains(t, out, "no opm controller is running")
}
