package apply

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"

	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"
	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
)

const (
	claimName    = "default.demo"
	claimKind    = "TransformerRegistration"
	claimRes     = "transformerregistrations"
	noticeText   = "this module is a provider"
	refusalText  = `TransformerRegistration "default.demo" serves the platform`
	claimRight   = `"get" on transformerregistrations.opmodel.dev`
	claimDeleted = "delete transformerregistrations " + claimName
	claimPatched = "patch transformerregistrations " + claimName
)

// claimObject is a TransformerRegistration applied by the instance "demo".
func claimObject(name string) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "opmodel.dev/v1alpha1",
		"kind":       claimKind,
		"metadata": map[string]any{
			"name": name,
			"labels": map[string]any{
				opmlabels.ManagedBy:          opmlabels.ManagedByCLI,
				opmlabels.ModuleInstanceUUID: renderIdentity,
			},
		},
		"spec": map[string]any{
			"catalog":     "opmodel.dev/catalogs/k8up@v1",
			"version":     "1.1.0",
			"providerRef": map[string]any{"namespace": "default", "name": "demo"},
		},
	}}
}

// activeClaim is a registration the controller activated.
func activeClaim() *unstructured.Unstructured {
	obj := claimObject(claimName)
	obj.Object["status"] = map[string]any{"accepted": true, "active": true}
	return obj
}

// providerCluster is newApplyCluster that also answers the apply of a
// registration, so that a test sees one that is sent.
func providerCluster(objs ...*unstructured.Unstructured) *applyCluster {
	c := newApplyCluster(objs...)
	c.dyn.PrependReactor("patch", claimRes, func(action k8stesting.Action) (bool, runtime.Object, error) {
		return true, claimObject(action.(k8stesting.PatchAction).GetName()), nil
	})
	return c
}

// claimRequest is an apply that renders a ConfigMap and the registration.
func (c *applyCluster) claimRequest(opts Options) Request {
	req := c.request(opts, "app")
	req.Result.Instance.UUID = renderIdentity
	req.Result.Resources = append(req.Result.Resources, claimObject(claimName))
	return req
}

// recordedProvider is the record of "demo" whose inventory holds a ConfigMap
// and the registration, as an older CLI wrote it.
func recordedProvider(t *testing.T) []*unstructured.Unstructured {
	t.Helper()
	rec := recordWithIdentity(renderIdentity, "app")
	entries, _, err := unstructured.NestedSlice(rec.Object, "status", "inventory", "entries")
	require.NoError(t, err)
	entries = append(entries, map[string]any{"group": "opmodel.dev", "kind": claimKind, "name": claimName, "v": "v1alpha1"})
	require.NoError(t, unstructured.SetNestedSlice(rec.Object, entries, "status", "inventory", "entries"))
	return []*unstructured.Unstructured{rec, liveConfigMap("app", opmlabels.ManagedByCLI, renderIdentity, "")}
}

// claimGets counts the reads of a registration.
func (c *applyCluster) claimGets() int {
	n := 0
	for _, a := range c.dyn.Actions() {
		if a.GetVerb() == "get" && a.GetResource().Resource == claimRes {
			n++
		}
	}
	return n
}

func (c *applyCluster) failClaimGet(err error) {
	c.dyn.PrependReactor("get", claimRes, func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, err
	})
}

func requireNoClaimRecorded(t *testing.T, cluster *applyCluster) []k8sinventory.Entry {
	t.Helper()
	entries, written := cluster.writtenInventory(t)
	require.True(t, written)
	for _, e := range entries {
		assert.NotEqual(t, claimKind, e.Kind)
	}
	return entries
}

func TestProviderClaim_IsLeftOutOfTheApply(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	cluster := providerCluster()
	req := cluster.claimRequest(Options{})
	second := claimObject("second")
	req.Result.Resources = append(req.Result.Resources, second)

	require.NoError(t, Execute(context.Background(), req))

	writes := cluster.writes()
	assert.Contains(t, writes, "patch configmaps app")
	for _, w := range writes {
		assert.NotContains(t, w, claimRes)
	}
	entries := requireNoClaimRecorded(t, cluster)
	assert.Equal(t, []string{"app"}, entryNames(entries))
	assert.Equal(t, k8sinventory.Digest(entries), cluster.statusWritten(t)["inventory"].(map[string]any)["digest"])
	assert.Contains(t, logBuf.String(), "applying 1 resources")
	assert.Equal(t, 1, strings.Count(logBuf.String(), noticeText), "one notice for each apply")
	assert.Contains(t, logBuf.String(), "spec.owner: controller")
}

func TestProviderClaim_ARenderOfOnlyARegistrationIsRecordedEmpty(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	cluster := providerCluster()
	req := cluster.claimRequest(Options{})
	req.Result.Resources = req.Result.Resources[1:]

	require.NoError(t, Execute(context.Background(), req))

	assert.Empty(t, requireNoClaimRecorded(t, cluster))
	assert.Contains(t, logBuf.String(), noticeText)
}

func TestProviderClaim_AServingRegistrationRefusesTheApply(t *testing.T) {
	cases := map[string]struct {
		opts     Options
		rendered bool
		recorded bool
	}{
		"rendered":                    {rendered: true},
		"recorded and no longer held": {recorded: true},
		"no prune":                    {recorded: true, opts: Options{NoPrune: true}},
		"force":                       {rendered: true, recorded: true, opts: Options{Force: true}},
		"dry run":                     {rendered: true, opts: Options{DryRun: true}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			withReleasedCLIVersion(t)
			logBuf := captureLog(t)
			objs := []*unstructured.Unstructured{activeClaim()}
			if c.recorded {
				objs = append(objs, recordedProvider(t)...)
			}
			cluster := providerCluster(objs...)
			req := cluster.request(c.opts, "app")
			req.Result.Instance.UUID = renderIdentity
			if c.rendered {
				req = cluster.claimRequest(c.opts)
			}

			err := Execute(context.Background(), req)

			requireExitCode(t, err, opmexit.ExitValidationError)
			assert.Contains(t, err.Error(), refusalText)
			assert.Contains(t, err.Error(), "through the controller")
			if c.opts.DryRun {
				assert.Contains(t, err.Error(), "the dry run changed nothing")
			} else {
				assert.Contains(t, err.Error(), "nothing was applied")
			}
			assert.Empty(t, cluster.writes())
			assert.Equal(t, 1, cluster.claimGets())
			assert.NotContains(t, logBuf.String(), noticeText, "nothing is installed, so no notice says so")
		})
	}
}

// A deleted registration serves for as long as the controller's finalizer
// holds it, and no longer.
func TestProviderClaim_ADeletedRegistration(t *testing.T) {
	cases := map[string]struct {
		finalizers []string
		refused    bool
	}{
		"held by the finalizer": {finalizers: []string{inventory.ClaimFinalizer}, refused: true},
		"released":              {finalizers: []string{"example.com/other"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			withReleasedCLIVersion(t)
			captureLog(t)
			claim := activeClaim()
			claim.Object["metadata"].(map[string]any)["deletionTimestamp"] = "2026-01-01T00:00:00Z"
			claim.SetFinalizers(c.finalizers)
			cluster := providerCluster(claim)

			err := Execute(context.Background(), cluster.claimRequest(Options{}))

			if c.refused {
				requireExitCode(t, err, opmexit.ExitValidationError)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestProviderClaim_ARegistrationThatDoesNotServeGoesOn(t *testing.T) {
	inactive := claimObject(claimName)
	inactive.Object["status"] = map[string]any{"accepted": true, "active": false}
	cases := map[string]struct {
		objs  []*unstructured.Unstructured
		noCRD bool
	}{
		"not found":  {},
		"no CRD":     {noCRD: true},
		"not active": {objs: []*unstructured.Unstructured{inactive}},
		"not judged": {objs: []*unstructured.Unstructured{claimObject(claimName)}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			withReleasedCLIVersion(t)
			logBuf := captureLog(t)
			cluster := providerCluster(c.objs...)
			if c.noCRD {
				cluster.failClaimGet(apierrors.NewNotFound(moduleInstanceGR, claimName))
			}

			require.NoError(t, Execute(context.Background(), cluster.claimRequest(Options{})))

			assert.Equal(t, 1, cluster.claimGets())
			assert.Contains(t, logBuf.String(), noticeText)
			assert.NotContains(t, cluster.writes(), claimPatched)
		})
	}
}

func TestProviderClaim_AForbiddenReadWarnsAndGoesOn(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	cluster := providerCluster()
	cluster.failClaimGet(apierrors.NewForbidden(moduleInstanceGR, claimName, errors.New("denied")))

	require.NoError(t, Execute(context.Background(), cluster.claimRequest(Options{})))

	assert.Contains(t, logBuf.String(), claimRight)
	assert.Contains(t, logBuf.String(), noticeText)
	assert.Contains(t, cluster.writes(), "patch configmaps app")
}

func TestProviderClaim_AFailedReadStopsTheApply(t *testing.T) {
	withReleasedCLIVersion(t)
	captureLog(t)
	cluster := providerCluster()
	cluster.failClaimGet(apierrors.NewServiceUnavailable("down"))

	err := Execute(context.Background(), cluster.claimRequest(Options{}))

	requireExitCode(t, err, opmexit.ExitConnectivityError)
	assert.Contains(t, err.Error(), "nothing was applied")
	assert.Empty(t, cluster.writes())
}

func TestProviderClaim_NoRegistrationReadsNothing(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	cluster := providerCluster(activeClaim())

	require.NoError(t, Execute(context.Background(), cluster.request(Options{}, "app")))

	assert.Zero(t, cluster.claimGets())
	assert.NotContains(t, logBuf.String(), noticeText)
}

// An older CLI applied and recorded a registration that never served.
func TestProviderClaim_ARecordedRegistrationThatDoesNotServeIsPruned(t *testing.T) {
	cases := map[string]struct {
		opts   Options
		pruned bool
	}{
		"prune":    {pruned: true},
		"no prune": {opts: Options{NoPrune: true}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			withReleasedCLIVersion(t)
			captureLog(t)
			cluster := providerCluster(append(recordedProvider(t), claimObject(claimName))...)

			require.NoError(t, Execute(context.Background(), cluster.claimRequest(c.opts)))

			if c.pruned {
				assert.Contains(t, cluster.writes(), claimDeleted)
			} else {
				assert.NotContains(t, cluster.writes(), claimDeleted)
			}
			assert.NotContains(t, cluster.writes(), claimPatched)
			if c.pruned {
				requireNoClaimRecorded(t, cluster)
				return
			}
			// Skipped by --no-prune, it stays recorded for a later prune.
			entries, _ := cluster.writtenInventory(t)
			assert.Contains(t, entryNames(entries), claimName)
		})
	}
}

func TestProviderClaim_AControllerOwnedApplyIsUnchanged(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	rec := recordWithIdentity(renderIdentity, "app")
	require.NoError(t, unstructured.SetNestedField(rec.Object, inventory.OwnerController, "spec", "owner"))
	cluster := providerCluster(rec, activeClaim())
	req := cluster.claimRequest(Options{DryRun: true})
	req.Result.Module.ModulePath = "example.com/modules/demo@v0"
	req.Result.Module.Version = "0.1.0"

	require.NoError(t, Execute(context.Background(), req))

	assert.Zero(t, cluster.claimGets())
	assert.NotContains(t, logBuf.String(), noticeText)
}
