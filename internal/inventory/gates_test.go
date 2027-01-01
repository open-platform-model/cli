package inventory

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func TestGateCRDPresent(t *testing.T) {
	ctx := context.Background()

	t.Run("present passes", func(t *testing.T) {
		client := newDynamicClient(makeModuleInstanceCRD(true, true))
		require.NoError(t, GateCRDPresent(ctx, client))
	})

	t.Run("absent yields install hint", func(t *testing.T) {
		client := newDynamicClient()
		err := GateCRDPresent(ctx, client)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "ModuleInstance CRD not found")
		assert.Contains(t, err.Error(), "opm controller install --crds-only")
	})
}

func TestGateCRDFieldFloor(t *testing.T) {
	ctx := context.Background()

	t.Run("both fields present passes", func(t *testing.T) {
		client := newDynamicClient(makeModuleInstanceCRD(true, true))
		require.NoError(t, GateCRDFieldFloor(ctx, client))
	})

	t.Run("missing spec.owner refused", func(t *testing.T) {
		client := newDynamicClient(makeModuleInstanceCRD(false, true))
		err := GateCRDFieldFloor(ctx, client)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "missing required fields")
	})

	t.Run("missing status.inventory refused", func(t *testing.T) {
		client := newDynamicClient(makeModuleInstanceCRD(true, false))
		err := GateCRDFieldFloor(ctx, client)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "missing required fields")
	})
}

// The API server drops a field that the definition lacks without a word.
func TestReadCRDFields_Revisions(t *testing.T) {
	with := makeModuleInstanceCRD(true, true)
	versions, _, err := unstructured.NestedSlice(with.Object, "spec", "versions")
	require.NoError(t, err)
	require.NoError(t, unstructured.SetNestedMap(versions[0].(map[string]any), map[string]any{"type": "array"},
		"schema", "openAPIV3Schema", "properties", "status", "properties", "revisions"))
	require.NoError(t, unstructured.SetNestedSlice(with.Object, versions, "spec", "versions"))
	for name, tc := range map[string]struct {
		crd  *unstructured.Unstructured
		want bool
	}{"with the list": {with, true}, "without it": {makeModuleInstanceCRD(true, true), false}} {
		t.Run(name, func(t *testing.T) {
			fields, err := ReadCRDFields(context.Background(), newDynamicClient(tc.crd))

			require.NoError(t, err)
			assert.Equal(t, tc.want, fields.Revisions)
		})
	}
}

func TestGateControllerVersionCeiling(t *testing.T) {
	ctx := context.Background()

	t.Run("dev build skips", func(t *testing.T) {
		client := newDynamicClient(makePlatform("2.0.0"))
		require.NoError(t, GateControllerVersionCeiling(ctx, client, "dev"))
	})

	t.Run("non-semver CLI skips", func(t *testing.T) {
		client := newDynamicClient(makePlatform("2.0.0"))
		require.NoError(t, GateControllerVersionCeiling(ctx, client, "not-a-version"))
	})

	t.Run("no Platform skips (solo cluster)", func(t *testing.T) {
		client := newDynamicClient()
		require.NoError(t, GateControllerVersionCeiling(ctx, client, "1.0.0"))
	})

	t.Run("absent controllerVersion skips", func(t *testing.T) {
		client := newDynamicClient(makePlatform(""))
		require.NoError(t, GateControllerVersionCeiling(ctx, client, "1.0.0"))
	})

	t.Run("newer controller refuses older CLI", func(t *testing.T) {
		client := newDynamicClient(makePlatform("1.2.0"))
		err := GateControllerVersionCeiling(ctx, client, "1.1.0")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "older than the cluster controller")
	})

	t.Run("equal version passes", func(t *testing.T) {
		client := newDynamicClient(makePlatform("1.2.0"))
		require.NoError(t, GateControllerVersionCeiling(ctx, client, "1.2.0"))
	})

	t.Run("tolerates v-prefixed versions on both sides", func(t *testing.T) {
		client := newDynamicClient(makePlatform("v1.2.0"))
		require.NoError(t, GateControllerVersionCeiling(ctx, client, "v1.3.0"))
	})

	t.Run("newer prerelease counter on the same line passes", func(t *testing.T) {
		client := newDynamicClient(makePlatform("1.0.0-beta.3"))
		require.NoError(t, GateControllerVersionCeiling(ctx, client, "1.0.0-beta.2"))
	})

	t.Run("beta controller against an alpha cli of the same line passes", func(t *testing.T) {
		client := newDynamicClient(makePlatform("1.0.0-beta.1"))
		require.NoError(t, GateControllerVersionCeiling(ctx, client, "1.0.0-alpha.27"))
	})

	t.Run("newer controller patch passes", func(t *testing.T) {
		client := newDynamicClient(makePlatform("1.0.4"))
		require.NoError(t, GateControllerVersionCeiling(ctx, client, "1.0.1"))
	})

	t.Run("build metadata is ignored", func(t *testing.T) {
		client := newDynamicClient(makePlatform("v1.0.0-beta.1+gabc123.dirty"))
		require.NoError(t, GateControllerVersionCeiling(ctx, client, "1.0.0-beta.1"))
	})

	t.Run("newer controller minor refuses", func(t *testing.T) {
		client := newDynamicClient(makePlatform("1.1.0"))
		err := GateControllerVersionCeiling(ctx, client, "1.0.0")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "older than the cluster controller")
		assert.Contains(t, err.Error(), "1.1.0")
		assert.Contains(t, err.Error(), "1.0.0")
	})

	t.Run("newer controller minor prerelease refuses", func(t *testing.T) {
		client := newDynamicClient(makePlatform("1.1.0-beta.1"))
		err := GateControllerVersionCeiling(ctx, client, "1.0.0")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "older than the cluster controller")
		assert.Contains(t, err.Error(), "CLI (1.0.0)")
		assert.Contains(t, err.Error(), "controller (1.1.0-beta.1)")
	})
}

func TestGateStatusRBAC(t *testing.T) {
	ctx := context.Background()

	t.Run("allowed passes silently", func(t *testing.T) {
		client := withSSAR(newDynamicClient(), true)
		require.NoError(t, GateStatusRBAC(ctx, client, "demo"))
	})

	t.Run("denied aborts with rbac hint", func(t *testing.T) {
		client := withSSAR(newDynamicClient(), false)
		err := GateStatusRBAC(ctx, client, "demo")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "moduleinstances/status")
		assert.Contains(t, err.Error(), "--rbac")
	})
}
