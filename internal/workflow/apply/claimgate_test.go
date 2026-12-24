package apply

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"cuelang.org/go/cue/cuecontext"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"

	"github.com/open-platform-model/library/opm/catalog"
	oerrors "github.com/open-platform-model/library/opm/errors"
	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/module"
	libplatform "github.com/open-platform-model/library/opm/platform"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/platform"
)

const (
	backupContract  = "opmodel.dev/catalogs/opm/traits/backup@v4"
	restoreContract = "opmodel.dev/catalogs/opm/traits/restore@v4"
	providerPath    = "opmodel.dev/catalogs/k8up@v1"
	otherPath       = "opmodel.dev/catalogs/velero@v2"
	basePath        = "opmodel.dev/catalogs/opm@v4"
	claimName       = "default.demo"
)

// fakeProviderSources serves a catalog implementing provides, and a built
// platform whose providers are providedBy (contract to registry keys).
type fakeProviderSources struct {
	t          *testing.T
	provides   []string
	providedBy map[string]string

	catalogErr  error
	platformErr error

	catalogCalls int
	specs        []platform.Spec
}

func (f *fakeProviderSources) Catalog(_ context.Context, path, version string) (*catalog.Catalog, error) {
	f.catalogCalls++
	if f.catalogErr != nil {
		return nil, f.catalogErr
	}
	src := fmt.Sprintf("kind: \"Catalog\"\nmetadata: {modulePath: %q, version: %q, fqn: %q}\n", path, version, path)
	src += "#transformers: \"example.com/transformers/schedule@1.0.0\": requiredTraits: {\n"
	for _, c := range f.provides {
		src += fmt.Sprintf("\t%q: fulfilment: \"provider\"\n", c) //nolint:misspell // the field name core defines
	}
	src += "}\n"
	v := cuecontext.New().CompileString(src)
	require.NoError(f.t, v.Err())
	cat, err := catalog.NewCatalogFromValue(v)
	require.NoError(f.t, err)
	const root = "/synthetic/catalog"
	cat.Source = &module.Source{Root: root, Overlay: map[string][]byte{
		filepath.Join(root, "cue.mod", "module.cue"): []byte(fmt.Sprintf("module: %q\nlanguage: version: \"v0.17.0\"\n", path)),
	}}
	return cat, nil
}

func (f *fakeProviderSources) Platform(_ context.Context, spec platform.Spec) (*libplatform.Platform, map[string]string, error) {
	f.specs = append(f.specs, spec)
	if f.platformErr != nil {
		return nil, nil, f.platformErr
	}
	lines := ""
	for contract, key := range f.providedBy {
		lines += fmt.Sprintf("%q: [%q]\n", contract, key)
	}
	v := cuecontext.New().CompileString(`kind: "Platform"
type: "kubernetes"
metadata: name: "cluster"
#contracts: {
	providedBy: {` + lines + `}
	definedBy: {}
	requiredBy: {}
	unfulfilled: []
	overSubscribed: []
	comparable: []
	fulfilled: true
	routable: true
	discriminated: true
}
`)
	require.NoError(f.t, v.Err())
	p, err := libplatform.NewPlatformFromValue(v)
	require.NoError(f.t, err)
	return p, map[string]string{"opmodel.dev/core@v1": "v1.0.0"}, nil
}

func (f *fakeProviderSources) RegistryHost(string) string { return "registry.example" }

func strs(values []string) []any {
	out := make([]any, 0, len(values))
	for _, v := range values {
		out = append(out, v)
	}
	return out
}

// claimObject is a TransformerRegistration applied by the instance "demo".
func claimObject(name, path string, provides ...string) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "opmodel.dev/v1alpha1",
		"kind":       "TransformerRegistration",
		"metadata": map[string]any{
			"name": name,
			"labels": map[string]any{
				opmlabels.ManagedBy:          opmlabels.ManagedByCLI,
				opmlabels.ModuleInstanceUUID: "uuid-1",
			},
		},
		"spec": map[string]any{
			"catalog":     path,
			"version":     "1.1.0",
			"provides":    strs(provides),
			"providerRef": map[string]any{"namespace": "default", "name": "demo"},
		},
	}}
}

// olderClaim is a stored claim of the version before the rendered one.
func olderClaim(name, path string, provides ...string) *unstructured.Unstructured {
	obj := claimObject(name, path, provides...)
	obj.Object["spec"].(map[string]any)["version"] = "1.0.0"
	return obj
}

// activeClaim is an older claim the controller accepted and activated.
func activeClaim(name, path string, provides ...string) *unstructured.Unstructured {
	obj := olderClaim(name, path, provides...)
	obj.Object["status"] = map[string]any{
		"accepted":        true,
		"active":          true,
		"acceptedCatalog": map[string]any{"catalog": path, "version": "1.0.0"},
	}
	return obj
}

func recordedPlatform(rows ...any) *unstructured.Unstructured {
	status := map[string]any{}
	if len(rows) > 0 {
		status["registry"] = rows
	}
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": inventory.APIVersionModuleInstance,
		"kind":       inventory.KindPlatform,
		"metadata":   map[string]any{"name": inventory.PlatformSingletonName},
		"spec": map[string]any{
			"type":     "kubernetes",
			"registry": map[string]any{basePath: map[string]any{"version": "4.0.0"}},
		},
		"status": status,
	}}
}

func row(path, source string) map[string]any {
	return map[string]any{"catalog": path, "version": "1.0.0", "enabled": true, "source": source}
}

func defaultPlatform() *unstructured.Unstructured {
	return recordedPlatform(row(basePath, platform.EntrySourceSubscription), row(providerPath, platform.EntrySourceRegistration))
}

func demandingInstance(namespace, name string, contracts ...string) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": inventory.APIVersionModuleInstance,
		"kind":       inventory.KindModuleInstance,
		"metadata":   map[string]any{"name": name, "namespace": namespace},
		"status":     map[string]any{"requiredContracts": strs(contracts)},
	}}
}

// providerCluster is newApplyCluster that also answers the apply of a claim.
func providerCluster(objs ...*unstructured.Unstructured) *applyCluster {
	c := newApplyCluster(objs...)
	c.dyn.PrependReactor("patch", "transformerregistrations", func(action k8stesting.Action) (bool, runtime.Object, error) {
		return true, claimObject(action.(k8stesting.PatchAction).GetName(), providerPath), nil
	})
	return c
}

// claimRequest is an apply that renders a ConfigMap and the claim.
func (c *applyCluster) claimRequest(sources ProviderSources, opts Options, claim *unstructured.Unstructured) Request {
	req := c.request(opts, "app")
	req.Result.Resources = append(req.Result.Resources, claim)
	req.Providers = sources
	return req
}

func forbid(c *applyCluster, verb, resource string) {
	c.dyn.PrependReactor(verb, resource, func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewForbidden(moduleInstanceGR, "", errors.New("denied"))
	})
}

func (c *applyCluster) listed(resource string) bool {
	for _, a := range c.dyn.Actions() {
		if a.GetVerb() == "list" && a.GetResource().Resource == resource {
			return true
		}
	}
	return false
}

// refusingSources makes the check refuse the claim: the catalog implements
// more than the claim lists.
func refusingSources(t *testing.T) *fakeProviderSources {
	return &fakeProviderSources{t: t, provides: []string{backupContract, restoreContract}}
}

func TestProviderGate_RefusesAnUpgradeThatStrandsInstances(t *testing.T) {
	withReleasedCLIVersion(t)
	captureLog(t)
	cluster := providerCluster(
		defaultPlatform(),
		activeClaim(claimName, providerPath, backupContract),
		demandingInstance("team-a", "db", backupContract),
		demandingInstance("team-b", "web", backupContract),
		demandingInstance("team-c", "other", "example.com/other@v1"),
	)
	sources := refusingSources(t)

	err := Execute(context.Background(), cluster.claimRequest(sources, Options{}, claimObject(claimName, providerPath, backupContract)))

	requireExitCode(t, err, opmexit.ExitValidationError)
	for _, want := range []string{
		`TransformerRegistration "default.demo" (ProvidesMismatch)`,
		"acceptance requires them to match exactly",
		"2 instance(s) would lose their provider",
		"team-a/db, team-b/web",
		"nothing was applied",
	} {
		assert.Contains(t, err.Error(), want)
	}
	assert.NotContains(t, err.Error(), "team-c/other")
	assert.Empty(t, cluster.writes())
	require.Len(t, sources.specs, 1, "judged against the platform the controller recorded")
	assert.Equal(t, []platform.Entry{
		{Path: providerPath, Version: "1.0.0", Enable: true},
		{Path: basePath, Version: "1.0.0", Enable: true},
	}, sortedEntries(sources.specs[0].Entries))
}

func sortedEntries(entries []platform.Entry) []platform.Entry {
	out := append([]platform.Entry(nil), entries...)
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].Path < out[j-1].Path; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

func TestProviderGate_WarnsAndGoesOnWhenNobodyLoses(t *testing.T) {
	notAccepted := olderClaim(claimName, providerPath, backupContract)
	cases := map[string][]*unstructured.Unstructured{
		"first install":                {defaultPlatform(), demandingInstance("team-a", "db", backupContract)},
		"no instance requires it":      {defaultPlatform(), activeClaim(claimName, providerPath, backupContract)},
		"stored claim is not accepted": {defaultPlatform(), notAccepted, demandingInstance("team-a", "db", backupContract)},
	}
	for name, objs := range cases {
		t.Run(name, func(t *testing.T) {
			withReleasedCLIVersion(t)
			logBuf := captureLog(t)
			cluster := providerCluster(objs...)

			err := Execute(context.Background(), cluster.claimRequest(refusingSources(t), Options{}, claimObject(claimName, providerPath, backupContract)))

			require.NoError(t, err)
			assert.Contains(t, logBuf.String(), "the controller will refuse")
			assert.Contains(t, logBuf.String(), "ProvidesMismatch")
			assert.Contains(t, cluster.writes(), "patch transformerregistrations "+claimName)
		})
	}
}

func TestProviderGate_AcceptedClaimIsAppliedWithoutAWarning(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	// A younger claim for the same catalog loses to the stored one, and the
	// catalog the platform took from the claim is no second provider.
	younger := claimObject("team-z.demo", providerPath, backupContract)
	younger.Object["metadata"].(map[string]any)["creationTimestamp"] = "2026-02-01T00:00:00Z"
	stored := activeClaim(claimName, providerPath, backupContract)
	stored.Object["metadata"].(map[string]any)["creationTimestamp"] = "2026-01-01T00:00:00Z"
	cluster := providerCluster(defaultPlatform(), stored, younger, demandingInstance("team-a", "db", backupContract))
	sources := &fakeProviderSources{t: t, provides: []string{backupContract}, providedBy: map[string]string{backupContract: providerPath}}

	err := Execute(context.Background(), cluster.claimRequest(sources, Options{}, claimObject(claimName, providerPath, backupContract)))

	require.NoError(t, err)
	assert.NotContains(t, logBuf.String(), "TransformerRegistration \""+claimName)
	assert.Contains(t, cluster.writes(), "patch transformerregistrations "+claimName)
}

func TestProviderGate_JudgesAgainstOtherClaimsAndSubscriptions(t *testing.T) {
	// The other claim contributes the build of its last acceptance, not the
	// catalog its spec names now.
	moved := activeClaim("aaa.other", providerPath, restoreContract)
	moved.Object["spec"].(map[string]any)["catalog"] = otherPath
	moved.Object["metadata"].(map[string]any)["creationTimestamp"] = "2025-01-01T00:00:00Z"

	cases := []struct {
		name       string
		other      *unstructured.Unstructured
		providedBy map[string]string
		reason     string
	}{
		{name: "duplicate claim", other: moved, reason: "DuplicateClaim"},
		{name: "active claim", other: activeClaim("aaa.other", otherPath, backupContract), reason: "ContractClaimed"},
		{name: "subscription", providedBy: map[string]string{backupContract: basePath}, reason: "ContractSubscribed"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			withReleasedCLIVersion(t)
			logBuf := captureLog(t)
			objs := []*unstructured.Unstructured{defaultPlatform()}
			if c.other != nil {
				objs = append(objs, c.other.DeepCopy())
			}
			cluster := providerCluster(objs...)
			sources := &fakeProviderSources{t: t, provides: []string{backupContract}, providedBy: c.providedBy}

			err := Execute(context.Background(), cluster.claimRequest(sources, Options{}, claimObject(claimName, providerPath, backupContract)))

			require.NoError(t, err, "a first install takes nothing away")
			assert.Contains(t, logBuf.String(), c.reason)
		})
	}
}

func TestProviderGate_RefusesAClaimThatDropsARequiredContract(t *testing.T) {
	withReleasedCLIVersion(t)
	captureLog(t)
	cluster := providerCluster(
		defaultPlatform(),
		activeClaim(claimName, providerPath, backupContract, restoreContract),
		demandingInstance("team-a", "db", restoreContract),
	)
	sources := &fakeProviderSources{t: t, provides: []string{backupContract}}

	err := Execute(context.Background(), cluster.claimRequest(sources, Options{}, claimObject(claimName, providerPath, backupContract)))

	requireExitCode(t, err, opmexit.ExitValidationError)
	assert.Contains(t, err.Error(), "would stop providing "+restoreContract)
	assert.Contains(t, err.Error(), "team-a/db")
	assert.Contains(t, err.Error(), "nothing was applied")
	assert.Zero(t, sources.catalogCalls)
	assert.Empty(t, cluster.writes())
}

func TestProviderGate_DryRunShowsTheRefusal(t *testing.T) {
	withReleasedCLIVersion(t)
	captureLog(t)
	cluster := providerCluster(
		defaultPlatform(),
		activeClaim(claimName, providerPath, backupContract),
		demandingInstance("team-a", "db", backupContract),
	)

	err := Execute(context.Background(), cluster.claimRequest(refusingSources(t), Options{DryRun: true}, claimObject(claimName, providerPath, backupContract)))

	requireExitCode(t, err, opmexit.ExitValidationError)
	assert.Contains(t, err.Error(), "dry run: a real apply would be refused")
	assert.Contains(t, err.Error(), "the dry run changed nothing")
	assert.Empty(t, cluster.writes())
}

func TestProviderGate_SkippedWithoutAControllerPlatform(t *testing.T) {
	cases := map[string]struct {
		objs  []*unstructured.Unstructured
		noCRD bool
	}{
		"no Platform":          {},
		"no recorded registry": {objs: []*unstructured.Unstructured{recordedPlatform()}},
		"no claim CRD":         {objs: []*unstructured.Unstructured{defaultPlatform()}, noCRD: true},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			withReleasedCLIVersion(t)
			captureLog(t)
			cluster := providerCluster(c.objs...)
			if c.noCRD {
				cluster.dyn.PrependReactor("list", "transformerregistrations", func(k8stesting.Action) (bool, runtime.Object, error) {
					return true, nil, apierrors.NewNotFound(moduleInstanceGR, "")
				})
			}
			sources := refusingSources(t)

			require.NoError(t, Execute(context.Background(), cluster.claimRequest(sources, Options{}, claimObject(claimName, providerPath))))

			assert.Zero(t, sources.catalogCalls)
		})
	}
}

func TestProviderGate_RenderWithoutAClaimReadsNothing(t *testing.T) {
	withReleasedCLIVersion(t)
	captureLog(t)
	cluster := providerCluster(defaultPlatform())
	sources := refusingSources(t)
	req := cluster.request(Options{}, "app")
	req.Providers = sources

	require.NoError(t, Execute(context.Background(), req))

	assert.False(t, cluster.listed("transformerregistrations"))
	assert.False(t, cluster.listed("moduleinstances"))
	assert.Zero(t, sources.catalogCalls)
	assert.Empty(t, sources.specs)
}

func TestProviderGate_NoVerdictWritesNothing(t *testing.T) {
	transient := fmt.Errorf("acquiring: %w", &oerrors.FetchError{Kind: oerrors.FetchUnreachable, Err: errors.New("dial refused")})
	fail := func(verb, resource string) func(*applyCluster) {
		return func(c *applyCluster) {
			c.dyn.PrependReactor(verb, resource, func(k8stesting.Action) (bool, runtime.Object, error) {
				return true, nil, apierrors.NewInternalError(errors.New("boom"))
			})
		}
	}
	cases := map[string]struct {
		sources  fakeProviderSources
		sabotage func(*applyCluster)
		code     int
	}{
		"registry does not answer": {sources: fakeProviderSources{catalogErr: transient}, code: opmexit.ExitConnectivityError},
		"platform does not build":  {sources: fakeProviderSources{platformErr: errors.New("no such module")}, code: opmexit.ExitGeneralError},
		"claims cannot be listed":  {sabotage: fail("list", "transformerregistrations"), code: opmexit.ExitGeneralError},
		"instances cannot be listed": {
			sources:  fakeProviderSources{provides: []string{restoreContract}},
			sabotage: fail("list", "moduleinstances"), code: opmexit.ExitGeneralError,
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			withReleasedCLIVersion(t)
			captureLog(t)
			cluster := providerCluster(defaultPlatform(), activeClaim(claimName, providerPath, backupContract),
				demandingInstance("team-a", "db", backupContract))
			if c.sabotage != nil {
				c.sabotage(cluster)
			}
			sources := c.sources
			sources.t = t

			err := Execute(context.Background(), cluster.claimRequest(&sources, Options{}, claimObject(claimName, providerPath, backupContract)))

			requireExitCode(t, err, c.code)
			assert.Contains(t, err.Error(), "nothing was applied")
			assert.Empty(t, cluster.writes())
		})
	}
}

func TestProviderGate_ForbiddenReadsWarnAndGoOn(t *testing.T) {
	cases := []struct {
		name, verb, resource string
		want                 []string
	}{
		{name: "claims", verb: "list", resource: "transformerregistrations", want: []string{`"list" on transformerregistrations.opmodel.dev`}},
		{name: "platform", verb: "get", resource: "platforms", want: []string{`"get" on platforms.opmodel.dev`}},
		{name: "instances", verb: "list", resource: "moduleinstances", want: []string{`"list" on moduleinstances.opmodel.dev`, "ProvidesMismatch"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			withReleasedCLIVersion(t)
			logBuf := captureLog(t)
			cluster := providerCluster(defaultPlatform(), activeClaim(claimName, providerPath, backupContract))
			forbid(cluster, c.verb, c.resource)

			err := Execute(context.Background(), cluster.claimRequest(refusingSources(t), Options{}, claimObject(claimName, providerPath, backupContract)))

			require.NoError(t, err)
			for _, want := range c.want {
				assert.Contains(t, logBuf.String(), want)
			}
			assert.Contains(t, cluster.writes(), "patch transformerregistrations "+claimName)
		})
	}
}

// A claim the apply does not change takes nothing away, whatever the check
// would say: nothing is fetched or built for it.
func TestProviderGate_UnchangedClaimIsNotJudged(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	stored := activeClaim(claimName, providerPath, backupContract, restoreContract)
	stored.Object["spec"].(map[string]any)["version"] = "v1.1.0"
	cluster := providerCluster(defaultPlatform(), stored, demandingInstance("team-a", "db", backupContract))
	sources := refusingSources(t)

	err := Execute(context.Background(), cluster.claimRequest(sources, Options{}, claimObject(claimName, providerPath, restoreContract, backupContract)))

	require.NoError(t, err)
	assert.Zero(t, sources.catalogCalls)
	assert.Empty(t, sources.specs)
	assert.False(t, cluster.listed("moduleinstances"))
	assert.NotContains(t, logBuf.String(), "the controller")
}

func TestProviderGate_AnyChangeOfTheClaimIsJudged(t *testing.T) {
	changes := map[string]func(spec map[string]any){
		"catalog":     func(s map[string]any) { s["catalog"] = otherPath },
		"version":     func(s map[string]any) { s["version"] = "1.0.0" },
		"providerRef": func(s map[string]any) { s["providerRef"] = map[string]any{"namespace": "other", "name": "demo"} },
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			withReleasedCLIVersion(t)
			captureLog(t)
			stored := claimObject(claimName, providerPath, backupContract)
			change(stored.Object["spec"].(map[string]any))
			cluster := providerCluster(defaultPlatform(), stored)
			sources := refusingSources(t)

			require.NoError(t, Execute(context.Background(), cluster.claimRequest(sources, Options{}, claimObject(claimName, providerPath, backupContract))))

			assert.Equal(t, 1, sources.catalogCalls)
		})
	}
}

// Refused credentials say nothing about the controller's, so they give no
// verdict.
func TestProviderGate_RefusedCredentialsAreNoVerdict(t *testing.T) {
	for _, status := range []int{401, 403} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			withReleasedCLIVersion(t)
			captureLog(t)
			cluster := providerCluster(defaultPlatform(), activeClaim(claimName, providerPath, backupContract),
				demandingInstance("team-a", "db", backupContract))
			sources := &fakeProviderSources{t: t, catalogErr: fmt.Errorf("acquiring: %w",
				&oerrors.FetchError{Kind: oerrors.FetchUnauthorized, Status: status, Err: errors.New("denied")})}

			err := Execute(context.Background(), cluster.claimRequest(sources, Options{}, claimObject(claimName, providerPath, backupContract)))

			requireExitCode(t, err, opmexit.ExitPermissionDenied)
			assert.Contains(t, err.Error(), "registry refused the credentials")
			assert.Contains(t, err.Error(), "registry.example")
			assert.Contains(t, err.Error(), "opm registry login registry.example")
			assert.Contains(t, err.Error(), "nothing was applied")
			assert.Empty(t, cluster.writes())
		})
	}
}

// statusWritten is the status document of the last status write.
func (c *applyCluster) statusWritten(t *testing.T) map[string]any {
	t.Helper()
	var out map[string]any
	for _, a := range c.dyn.Actions() {
		patch, ok := a.(k8stesting.PatchAction)
		if !ok || a.GetSubresource() != "status" {
			continue
		}
		var body map[string]any
		require.NoError(t, json.Unmarshal(patch.GetPatch(), &body))
		out, _ = body["status"].(map[string]any)
	}
	require.NotNil(t, out, "a status write was issued")
	return out
}

// clusterWithContractsField is a cluster whose ModuleInstance CRD has
// status.requiredContracts.
func clusterWithContractsField(t *testing.T) *applyCluster {
	t.Helper()
	cluster := newApplyCluster()
	crd := makeModuleInstanceCRD(true, true)
	version := crd.Object["spec"].(map[string]any)["versions"].([]any)[0].(map[string]any)
	require.NoError(t, unstructured.SetNestedField(version, "array",
		"schema", "openAPIV3Schema", "properties", "status", "properties", "requiredContracts", "type"))
	require.NoError(t, unstructured.SetNestedSlice(crd.Object, []any{version}, "spec", "versions"))
	require.NoError(t, cluster.dyn.Tracker().Update(crdGVR, crd, ""))
	return cluster
}

func TestExecute_RecordsRequiredContracts(t *testing.T) {
	cases := map[string]struct {
		required []string
		want     []any
	}{
		"contracts":  {required: []string{backupContract, restoreContract}, want: []any{backupContract, restoreContract}},
		"empty list": {required: []string{}, want: []any{}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			withReleasedCLIVersion(t)
			captureLog(t)
			cluster := clusterWithContractsField(t)
			req := cluster.request(Options{}, "app")
			req.Result.RequiredContracts = c.required

			require.NoError(t, Execute(context.Background(), req))

			assert.Equal(t, c.want, cluster.statusWritten(t)["requiredContracts"])
		})
	}
}

func TestExecute_CRDWithoutRequiredContractsIsNotWritten(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	cluster := newApplyCluster()
	req := cluster.request(Options{}, "app")
	req.Result.RequiredContracts = []string{backupContract}

	require.NoError(t, Execute(context.Background(), req))

	assert.NotContains(t, cluster.statusWritten(t), "requiredContracts")
	assert.Contains(t, logBuf.String(), "status.requiredContracts")
}

// When nothing can be lost the verdict cannot stop the apply, so a verdict
// that cannot be reached does not stop it either.
func TestProviderGate_NoVerdictGoesOnWhenNothingCanBeLost(t *testing.T) {
	failures := map[string]fakeProviderSources{
		"registry does not answer": {catalogErr: &oerrors.FetchError{Kind: oerrors.FetchUnreachable, Err: errors.New("dial refused")}},
		"refused login":            {catalogErr: &oerrors.FetchError{Kind: oerrors.FetchUnauthorized, Status: 401, Err: errors.New("denied")}},
		"platform does not build":  {platformErr: errors.New("no such module")},
	}
	objects := map[string][]*unstructured.Unstructured{
		"first install":             {demandingInstance("team-a", "db", backupContract)},
		"stored claim not serving":  {olderClaim(claimName, providerPath, backupContract), demandingInstance("team-a", "db", backupContract)},
		"no instance requires them": {activeClaim(claimName, providerPath, backupContract)},
	}
	for failure, sources := range failures {
		for state, objs := range objects {
			t.Run(failure+", "+state, func(t *testing.T) {
				withReleasedCLIVersion(t)
				logBuf := captureLog(t)
				all := make([]*unstructured.Unstructured, 0, 1+len(objs))
				all = append(all, defaultPlatform())
				for _, o := range objs {
					all = append(all, o.DeepCopy())
				}
				cluster := providerCluster(all...)
				fake := sources
				fake.t = t

				err := Execute(context.Background(), cluster.claimRequest(&fake, Options{}, claimObject(claimName, providerPath, backupContract)))

				require.NoError(t, err)
				assert.Equal(t, 1, strings.Count(logBuf.String(), "could not check TransformerRegistration"))
				assert.Contains(t, logBuf.String(), "the controller checks the registration after the apply")
				assert.Contains(t, cluster.writes(), "patch transformerregistrations "+claimName)
			})
		}
	}
}

// recordedProvider is the record of "demo" whose inventory holds a ConfigMap
// and the claim.
func recordedProvider(t *testing.T, required ...string) *unstructured.Unstructured {
	t.Helper()
	rec := recordWithIdentity(renderIdentity, "app")
	entries, _, err := unstructured.NestedSlice(rec.Object, "status", "inventory", "entries")
	require.NoError(t, err)
	entries = append(entries, map[string]any{"group": "opmodel.dev", "kind": "TransformerRegistration", "name": claimName, "v": "v1alpha1"})
	require.NoError(t, unstructured.SetNestedSlice(rec.Object, entries, "status", "inventory", "entries"))
	require.NoError(t, unstructured.SetNestedSlice(rec.Object, strs(required), "status", "requiredContracts"))
	return rec
}

// withoutClaim is a later apply of the provider whose render has no claim.
func (c *applyCluster) withoutClaim(sources ProviderSources, opts Options, required ...string) Request {
	req := c.request(opts, "app")
	req.Providers = sources
	req.Result.RequiredContracts = required
	return req
}

func appConfigMap() *unstructured.Unstructured {
	return liveConfigMap("app", opmlabels.ManagedByCLI, renderIdentity, "")
}

func TestProviderGate_RefusesARenderThatDropsTheClaim(t *testing.T) {
	for name, opts := range map[string]Options{"prune": {}, "no prune": {NoPrune: true}, "dry run": {DryRun: true}} {
		t.Run(name, func(t *testing.T) {
			withReleasedCLIVersion(t)
			captureLog(t)
			cluster := providerCluster(defaultPlatform(), recordedProvider(t), appConfigMap(),
				activeClaim(claimName, providerPath, backupContract), demandingInstance("team-a", "db", backupContract))
			sources := refusingSources(t)

			err := Execute(context.Background(), cluster.withoutClaim(sources, opts))

			requireExitCode(t, err, opmexit.ExitValidationError)
			assert.Contains(t, err.Error(), `no longer holds TransformerRegistration "default.demo"`)
			assert.Contains(t, err.Error(), backupContract)
			assert.Contains(t, err.Error(), "team-a/db")
			assert.Zero(t, sources.catalogCalls)
			assert.Empty(t, sources.specs)
			assert.Empty(t, cluster.writes())
		})
	}
}

func TestProviderGate_DroppedClaimThatStrandsNobodyIsApplied(t *testing.T) {
	cases := map[string][]*unstructured.Unstructured{
		"no instance requires it": {activeClaim(claimName, providerPath, backupContract)},
		"claim does not serve":    {olderClaim(claimName, providerPath, backupContract), demandingInstance("team-a", "db", backupContract)},
		"claim is gone":           {demandingInstance("team-a", "db", backupContract)},
	}
	for name, objs := range cases {
		t.Run(name, func(t *testing.T) {
			withReleasedCLIVersion(t)
			captureLog(t)
			all := append([]*unstructured.Unstructured{defaultPlatform(), recordedProvider(t), appConfigMap()}, objs...)
			cluster := providerCluster(all...)

			require.NoError(t, Execute(context.Background(), cluster.withoutClaim(refusingSources(t), Options{NoPrune: true})))

			assert.Contains(t, cluster.writes(), "patch configmaps app")
		})
	}
}

// The provider's own instance loses a contract only when it required it
// before and still does.
func TestProviderGate_OwnInstanceCountsForWhatItStillRequires(t *testing.T) {
	cases := []struct {
		name             string
		recorded, render []string
		refused          bool
	}{
		{name: "before and after", recorded: []string{backupContract}, render: []string{backupContract}, refused: true},
		{name: "no longer required", recorded: []string{backupContract}},
		{name: "newly required", render: []string{backupContract}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			withReleasedCLIVersion(t)
			captureLog(t)
			cluster := providerCluster(defaultPlatform(), recordedProvider(t, c.recorded...), appConfigMap(),
				activeClaim(claimName, providerPath, backupContract))

			err := Execute(context.Background(), cluster.withoutClaim(refusingSources(t), Options{NoPrune: true}, c.render...))

			if !c.refused {
				require.NoError(t, err)
				return
			}
			requireExitCode(t, err, opmexit.ExitValidationError)
			assert.Contains(t, err.Error(), "default/demo")
		})
	}
}
