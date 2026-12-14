package render

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"
	"github.com/open-platform-model/library/opm/k8s/object"
	"github.com/open-platform-model/library/opm/kernel"
)

// digestObjects is a typical three-object compiled set, as a render result
// holds it; each object carries the given managed-by value and team label.
func digestObjects(t *testing.T, managedBy, team string) []*kernel.Compiled {
	t.Helper()
	labels := `labels: {"app.kubernetes.io/managed-by": "` + managedBy + `", team: "` + team + `"}`
	return []*kernel.Compiled{
		compiledObject(t, "deployment", `apiVersion: "apps/v1", kind: "Deployment", metadata: {name: "app", namespace: "ns", `+labels+`}, spec: replicas: 2`),
		compiledObject(t, "service", `apiVersion: "v1", kind: "Service", metadata: {name: "app", namespace: "ns", `+labels+`}, spec: port: 8080`),
		compiledObject(t, "config", `apiVersion: "v1", kind: "ConfigMap", metadata: {name: "config", namespace: "ns", `+labels+`}, data: key: "value"`),
	}
}

// retiredRenderDigest is the value the CLI's own render digest gave for the
// three-object set of TestExportAndDigest_DiffersFromTheRetiredDigest. The
// stored render digest changes once, in the release that first records the
// library's shared digest, on purpose (enhancement 0012).
const retiredRenderDigest = "sha256:0404868537e1114e9ea6e7d02af68ba6a4693531727c4be713212753de6840ae"

// The exported objects are the compiled objects of the render result, in
// their order and with their bytes and provenance, and the digest is the
// library's digest of that same exported set.
func TestExportAndDigest_IsTheLibraryDigestOfTheExport(t *testing.T) {
	compiled := digestObjects(t, "opm-cli", "a")
	exported, digest, err := exportAndDigest(compiled)
	require.NoError(t, err)
	require.Len(t, exported, len(compiled))
	for i, want := range []string{"Deployment", "Service", "ConfigMap"} {
		assert.Equal(t, want, exported[i].Object.GetKind(), "the export keeps the input order")
		assert.Equal(t, compiled[i].Component, exported[i].Component, "exported object %d is compiled object %d", i, i)
		assert.Equal(t, compiled[i].Transformer, exported[i].Transformer)
		assert.Equal(t, compiled[i].Instance, exported[i].Instance)
		assert.Equal(t, compiled[i].JSON, exported[i].JSON, "the export reads the compiled bytes as they are")
	}

	want, err := k8sinventory.RenderDigest(exported)
	require.NoError(t, err)
	assert.Equal(t, want, digest)
}

// The managed-by value is the runtime's name, so the CLI and the controller
// digest one render equally (enhancement 0012).
func TestExportAndDigest_IgnoresTheManagedByValue(t *testing.T) {
	_, cli, err := exportAndDigest(digestObjects(t, "opm-cli", "a"))
	require.NoError(t, err)
	_, controller, err := exportAndDigest(digestObjects(t, "opm-controller", "a"))
	require.NoError(t, err)
	assert.Equal(t, cli, controller)
}

// Any other label moves the digest (enhancement 0012).
func TestExportAndDigest_AnotherLabelMovesTheDigest(t *testing.T) {
	_, a, err := exportAndDigest(digestObjects(t, "opm-cli", "a"))
	require.NoError(t, err)
	_, b, err := exportAndDigest(digestObjects(t, "opm-cli", "b"))
	require.NoError(t, err)
	assert.NotEqual(t, a, b)
}

func TestExportAndDigest_DiffersFromTheRetiredDigest(t *testing.T) {
	_, digest, err := exportAndDigest([]*kernel.Compiled{
		compiledObject(t, "deployment", `apiVersion: "apps/v1", kind: "Deployment", metadata: {name: "app", namespace: "ns"}, spec: replicas: 2`),
		compiledObject(t, "service", `apiVersion: "v1", kind: "Service", metadata: {name: "app", namespace: "ns"}, spec: port: 8080`),
		compiledObject(t, "config", `apiVersion: "v1", kind: "ConfigMap", metadata: {name: "config", namespace: "ns"}, data: key: "value"`),
	})
	require.NoError(t, err)
	assert.NotEqual(t, retiredRenderDigest, digest)
}

// A compiled object whose JSON is no object fails the render with the
// general exit code, an error naming the conversion, and the component and
// the transformer of the object that failed.
func TestExportAndDigest_ExportFailureNamesComponentAndTransformer(t *testing.T) {
	const (
		component   = "broken-list"
		transformer = "example.com/transformers/list-transformer@1.0.0"
	)
	failing := compiledObject(t, component, `[{apiVersion: "v1", kind: "ConfigMap", metadata: {name: "config", namespace: "ns"}}]`)
	failing.Transformer = transformer

	_, _, err := exportAndDigest([]*kernel.Compiled{
		compiledObject(t, "config", `apiVersion: "v1", kind: "ConfigMap", metadata: {name: "config", namespace: "ns"}, data: key: "value"`),
		failing,
	})

	var exitErr *opmexit.ExitError
	require.ErrorAs(t, err, &exitErr)
	assert.Equal(t, opmexit.ExitGeneralError, exitErr.Code)
	assert.Contains(t, err.Error(), "converting rendered resources")
	assert.Contains(t, err.Error(), component, "the message names the component of the failing object")
	assert.Contains(t, err.Error(), transformer, "the message names the transformer of the failing object")

	var exportErr *object.ExportError
	require.ErrorAs(t, err, &exportErr, "the library's export error is passed on")
	assert.Equal(t, component, exportErr.Component)
	assert.Equal(t, transformer, exportErr.Transformer)
}
