package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	utiljson "k8s.io/apimachinery/pkg/util/json"

	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"
	k8sobject "github.com/open-platform-model/library/opm/k8s/object"
	"github.com/open-platform-model/library/opm/k8s/revisions"
	"github.com/open-platform-model/library/opm/module"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
	"github.com/open-platform-model/cli/internal/platform"
	"github.com/open-platform-model/cli/internal/workflow/apply"
	"github.com/open-platform-model/cli/internal/workflow/render"
	"github.com/open-platform-model/cli/internal/workflow/rollback"
)

const (
	shopModule = "opmodel.dev/modules/web_app@v1"
	shopExtra  = "/api/v1/namespaces/shop/configmaps/shop-extra"
	shopClaim  = "/api/v1/namespaces/shop/persistentvolumeclaims/shop-data"

	// answerLost is an answer that never comes, of a write that was stored.
	answerLost = -2

	jsonPatch  = "application/json-patch+json"
	mergePatch = "application/merge-patch+json"
	applyPatch = "application/apply-patch+yaml"
)

// versionsCluster is a shopCluster that also takes what an apply writes: the
// objects of shop, its record and the status of that. It starts without shop.
//
// It keeps what the list of versions depends on: a server-side apply of the
// status leaves the fields of others alone, a write with an old resourceVersion
// is refused, a merge patch drops each null, and a field that the definition
// does not name is dropped.
type versionsCluster struct {
	*shopCluster

	// changes are the writes that the cluster got, without dry runs.
	changes []change
	// before is what happens when a write arrives. It can refuse the write with
	// a status, cutOff or answerLost; 0 lets it through.
	before func(w change) int
	// down are the paths of the objects that never become healthy.
	down map[string]bool
	// owned are the fields of each block of the record that the last
	// server-side apply set.
	owned map[string][]string

	// asked are the builds of an earlier version, and building is what
	// somebody else does during one.
	asked    []render.RecordOpts
	building func()
	// restored changes such a build or lets it fail; nil leaves it as it is.
	restored func(opts render.RecordOpts, built *render.Result) (*render.Result, error)

	// alone is the second build of an apply, from what its revision holds alone.
	// Nil: the apply has none. second are the versions that it was asked for.
	alone  func(ctx context.Context, version revisions.Revision) (*render.Result, error)
	second []revisions.Revision
}

// change is a request that writes.
type change struct{ method, path, contentType, body string }

func (w change) onRecord() bool { return strings.HasPrefix(w.path, shopPath) }

// isList says whether the write holds the list of versions.
func (w change) isList() bool { return w.onRecord() && strings.Contains(w.body, "revisions") }

func newVersionsCluster(t *testing.T) *versionsCluster {
	t.Helper()
	c := &versionsCluster{shopCluster: newShopCluster(t, inventory.OwnerCLI), down: map[string]bool{}, owned: map[string][]string{}}
	for _, path := range []string{shopPath, shopDeployment, shopService} {
		delete(c.objects, path)
	}
	c.knowsRevisions(true)
	srv := httptest.NewServer(c)
	t.Cleanup(srv.Close)
	c.url = srv.URL

	was := rollback.BuildRecord
	t.Cleanup(func() { rollback.BuildRecord = was })
	rollback.BuildRecord = func(_ context.Context, opts render.RecordOpts) (*render.Result, error) {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.asked = append(c.asked, opts)
		if c.building != nil {
			c.building()
		}
		path, version, values := askedVersion(opts)
		built := c.version(path, version, values)
		if c.restored != nil {
			return c.restored(opts, built)
		}
		return built, nil
	}
	return c
}

// newCheckedCluster is a versionsCluster in which an apply builds a second time.
// That build gives what the module gives for the version and its values.
func newCheckedCluster(t *testing.T) *versionsCluster {
	t.Helper()
	c := newVersionsCluster(t)
	c.alone = func(_ context.Context, version revisions.Revision) (*render.Result, error) {
		return c.plain(version), nil
	}
	return c
}

// plain is what the module gives for a version, without what the files set.
func (c *versionsCluster) plain(version revisions.Revision) *render.Result {
	values := object{}
	if len(version.Values) > 0 {
		assert.NoError(c.t, utiljson.Unmarshal(version.Values, &values))
	}
	return c.version(version.ModulePath, version.ModuleVersion, values)
}

// askedVersion is the version that render.FromRecord would build for opts.
func askedVersion(opts render.RecordOpts) (path, version string, values object) {
	path, version, values = opts.Record.ModulePath, opts.ModuleVersion, opts.Values
	if version == "" {
		version = opts.Record.ModuleVersion
	}
	if values == nil {
		values = opts.Record.SpecValues
	}
	return path, version, values
}

// knowsRevisions says whether the definition in the cluster has the list.
func (c *versionsCluster) knowsRevisions(yes bool) {
	status := object{"inventory": object{"type": "object"}, "tasks": object{"type": "array"},
		"requiredContracts": object{"type": "array"}, "previousInstanceUUID": object{"type": "string"}}
	if yes {
		status["revisions"] = object{"type": "array"}
	}
	c.objects[instanceCRDPath]["spec"] = object{"versions": []any{object{
		"name": "v1alpha1", "served": true, "storage": true,
		"schema": object{"openAPIV3Schema": object{"properties": object{
			"spec":   object{"properties": object{"owner": object{"type": "string"}}},
			"status": object{"properties": status},
		}}},
	}}}
}

func (c *versionsCluster) hasRevisions() bool {
	data, err := json.Marshal(c.objects[instanceCRDPath])
	assert.NoError(c.t, err)
	return strings.Contains(string(data), `"revisions"`)
}

// version is what the module gives for a version and values: a Deployment with
// the image of the version or of the values, a Service on the port, and with
// the value extras a ConfigMap and a claim.
func (c *versionsCluster) version(path, version string, values object) *render.Result {
	image, port := any("web:"+version), any(80)
	if settings, ok := values["image"].(object); ok && settings["tag"] != nil {
		image = fmt.Sprintf("web:%v", settings["tag"])
	}
	if values["port"] != nil {
		port = values["port"]
	}
	deployment := rendered(shopDeployment, "apps/v1", "Deployment")
	deployment["spec"] = object{"replicas": 2, "template": podTemplate(image.(string))}
	service := rendered(shopService, "v1", "Service")
	service["spec"] = object{"ports": []any{object{"port": port}}}
	objects := []object{deployment, service}
	if values["extras"] == true {
		extra := rendered(shopExtra, "v1", "ConfigMap")
		extra["data"] = object{"a": "b"}
		claim := rendered(shopClaim, "v1", "PersistentVolumeClaim")
		claim["spec"] = object{"accessModes": []any{"ReadWriteOnce"}, "resources": object{"requests": object{"storage": "1Gi"}}}
		objects = append(objects, extra, claim)
	}

	result := &render.Result{
		Instance: module.InstanceMetadata{Name: "shop", Namespace: "shop", UUID: shopUUID},
		Module:   module.ModuleMetadata{Name: "web_app", ModulePath: path, Version: version},
		Platform: platform.Resolution{Source: platform.SourceClusterCR, Location: "cluster"},
		Values:   values,
	}
	for _, obj := range objects {
		result.Resources = append(result.Resources, c.unstructured(obj))
	}
	return c.digested(result)
}

// digested gives result the digest of its objects.
func (c *versionsCluster) digested(result *render.Result) *render.Result {
	exported := make([]k8sobject.Exported, 0, len(result.Resources))
	for _, obj := range result.Resources {
		data, err := obj.MarshalJSON()
		assert.NoError(c.t, err)
		exported = append(exported, k8sobject.Exported{JSON: data, Object: obj})
	}
	var err error
	result.RenderDigest, err = k8sinventory.RenderDigest(exported)
	assert.NoError(c.t, err)
	return result
}

// files is what the files of shop give at v1.2.0 with values.
func (c *versionsCluster) files(values object) *render.Result {
	return c.version(shopModule, "v1.2.0", values)
}

// apply is `opm instance apply` of files that give result.
func (c *versionsCluster) apply(result *render.Result, opts apply.Options) (code int, said string) {
	t := c.t
	t.Helper()
	var fromRevision func(context.Context, revisions.Revision) (*render.Result, error)
	if c.alone != nil {
		fromRevision = func(ctx context.Context, version revisions.Revision) (*render.Result, error) {
			c.second = append(c.second, version)
			return c.alone(ctx, version)
		}
	}
	opts.WarnUnrecorded = true
	opts.SuccessAppliedMessage, opts.SuccessUpToDateMessage = "Instance applied", "Instance up to date"
	kubernetes.ResetClient()
	t.Cleanup(kubernetes.ResetClient)
	client, err := kubernetes.NewClient(kubernetes.ClientOptions{Kubeconfig: kubeconfig(t, c.url)})
	require.NoError(t, err)

	all, err := os.Create(t.TempDir() + "/said")
	require.NoError(t, err)
	stdout, stderr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = all, all
	output.SetupLogging(output.LogConfig{})
	func() {
		defer func() {
			os.Stdout, os.Stderr = stdout, stderr
			output.SetupLogging(output.LogConfig{})
		}()
		err = apply.Execute(context.Background(), apply.Request{
			Result: result, K8sClient: client, Log: output.InstanceLogger("shop"), Options: opts, FromRevision: fromRevision,
		})
	}()
	require.NoError(t, all.Close())
	data, readErr := os.ReadFile(all.Name())
	require.NoError(t, readErr)
	said = string(data)
	if err == nil {
		return opmexit.ExitSuccess, said
	}
	var exit *opmexit.ExitError
	if !errors.As(err, &exit) {
		return opmexit.ExitGeneralError, said + err.Error()
	}
	return exit.Code, said + err.Error()
}

// applied applies the files with each of the values, one after the other, and
// waits for health when asked to.
func (c *versionsCluster) applied(wait bool, versions ...object) {
	c.t.Helper()
	for _, values := range versions {
		code, said := c.apply(c.files(values), apply.Options{Wait: wait})
		require.Equal(c.t, 0, code, said)
	}
}

// remembers puts a list into the record of shop that runs the last of it: each
// entry is revision 1, 2 ... with its values, healthy unless a test changes it.
func (c *versionsCluster) remembers(versions ...object) {
	c.t.Helper()
	results := make([]*render.Result, 0, len(versions))
	for _, values := range versions {
		results = append(results, c.files(values))
	}
	c.remembersFiles(results...)
}

// remembersFiles is remembers for files that give results. Nobody checked the
// revisions.
func (c *versionsCluster) remembersFiles(results ...*render.Result) {
	c.t.Helper()
	entries := make([]any, 0, len(results))
	for i, result := range results {
		code, said := c.apply(result, apply.Options{AllowRolledBack: true})
		require.Equal(c.t, 0, code, said)
		at := fmt.Sprintf("2026-12-%02dT16:40:02Z", i+1)
		entries = append(entries, object{
			"revision": int64(i + 1), "module": object{"path": result.Module.ModulePath, "version": result.Module.Version}, "values": exact(c.t, result.Values),
			"appliedAt": at, "healthyAt": strings.Replace(at, "16:40:02", "16:41:31", 1),
			"renderDigest": result.RenderDigest,
		})
	}
	c.at("status")["revisions"] = entries
	c.moved()
	c.changes, c.app.dryRuns, c.second = nil, nil, nil
}

// wereChecked notes in the revisions 1, 2 ... what the check of each gave.
func (c *versionsCluster) wereChecked(restore ...revisions.Restore) {
	c.t.Helper()
	for i, check := range restore {
		c.entry(i + 1)["restore"] = string(check)
		if check == revisions.PackageFields {
			c.entry(i + 1)["packageFields"] = []any{limitField}
		}
	}
}

// earlierApply is when earlierRelease applied.
const earlierApply = "2026-12-20T08:00:00Z"

// earlierRelease applies values as opm 1.6.0 does, which leaves the list as it
// is, or leaves the record without one. It does not know the stop after a way
// back either.
func (c *versionsCluster) earlierRelease(values object) {
	c.t.Helper()
	c.leavingTheList(func() {
		code, said := c.apply(c.files(values), apply.Options{AllowRolledBack: true})
		require.Equal(c.t, 0, code, said)
	})
	c.at("status")["lastAppliedAt"] = earlierApply
}

// earlierReleaseRefused is the same for an apply that the cluster refuses after
// its first object.
func (c *versionsCluster) earlierReleaseRefused(values object) {
	c.t.Helper()
	c.leavingTheList(func() {
		c.before = refusedMidway
		code, said := c.apply(c.files(values), apply.Options{AllowRolledBack: true})
		c.before = nil
		require.Equal(c.t, opmexit.ExitGeneralError, code, said)
		require.Equal(c.t, exact(c.t, values), c.at("spec")["values"])
	})
}

func (c *versionsCluster) leavingTheList(do func()) {
	c.t.Helper()
	var list any
	if c.objects[shopPath] != nil {
		list = exact(c.t, c.at("status")["revisions"])
	}
	do()
	delete(c.at("status"), "revisions")
	if list != nil {
		c.at("status")["revisions"] = list
	}
	c.moved()
	c.changes = nil
}

// refusedMidway refuses the Deployment, which comes after the Service.
func refusedMidway(w change) int {
	if w.path == shopDeployment {
		return http.StatusUnprocessableEntity
	}
	return 0
}

// neverHealthy takes the time away at which revisions were seen healthy.
func (c *versionsCluster) neverHealthy(numbers ...int) {
	c.t.Helper()
	for _, number := range numbers {
		delete(c.entry(number), "healthyAt")
	}
}

// withoutValues makes a revision one whose values were too large to keep.
func (c *versionsCluster) withoutValues(number int) {
	c.t.Helper()
	entry := c.entry(number)
	delete(entry, "values")
	entry["restore"] = "TooLarge"
}

// keeps sets spec.revisionHistoryLimit, as a person does.
func (c *versionsCluster) keeps(limit int64) {
	c.somebody("spec", object{"revisionHistoryLimit": limit})
}

// web is the version of shop with an image and a port of its own, so that both
// objects differ between two of them.
func web(number int) object {
	return object{"port": 8000 + number, "image": object{"tag": fmt.Sprintf("1.%d", number)}}
}

// entry is the revision with a number, to be changed in place.
func (c *versionsCluster) entry(number int) object {
	c.t.Helper()
	for _, entry := range c.revisions() {
		if fmt.Sprint(entry["revision"]) == strconv.Itoa(number) {
			return entry
		}
	}
	require.Failf(c.t, "no such revision", "%d in %v", number, c.revisions())
	return nil
}

func (c *versionsCluster) revisions() []object {
	list, _ := c.at("status")["revisions"].([]any)
	all := make([]object, 0, len(list))
	for _, item := range list {
		entry, ok := item.(object)
		assert.True(c.t, ok, "%T", item)
		all = append(all, entry)
	}
	return all
}

func (c *versionsCluster) numbers() []int {
	all := make([]int, 0, len(c.revisions()))
	for _, entry := range c.revisions() {
		n, err := strconv.Atoi(fmt.Sprint(entry["revision"]))
		assert.NoError(c.t, err)
		all = append(all, n)
	}
	return all
}

// requireNumbers asserts which revisions the record has.
func (c *versionsCluster) requireNumbers(want ...int) {
	c.t.Helper()
	require.Equal(c.t, want, c.numbers())
}

// listWrites are the writes that hold the list of versions.
func (c *versionsCluster) listWrites() []change {
	return slices.DeleteFunc(slices.Clone(c.changes), func(w change) bool { return !w.isList() })
}

// snapshot is everything that the cluster holds.
func (c *versionsCluster) snapshot() string {
	data, err := json.Marshal(c.objects)
	assert.NoError(c.t, err)
	return string(data)
}

// assertUntouched asserts that the cluster is as it was and got no write.
func (c *versionsCluster) assertUntouched(before string) {
	c.t.Helper()
	assert.Empty(c.t, c.changes)
	assert.JSONEq(c.t, before, c.snapshot())
}

// assertRuns asserts that every object of shop is as the files with values give
// it, and that the record says so.
func (c *versionsCluster) assertRuns(values object) {
	c.t.Helper()
	want := c.files(values)
	for path, like := range map[string]*unstructured.Unstructured{shopDeployment: want.Resources[0], shopService: want.Resources[1]} {
		if !assert.NotNil(c.t, c.objects[path], path) {
			continue
		}
		live := c.unstructured(c.objects[path])
		wantSpec, liveSpec := like.Object["spec"].(object), live.Object["spec"].(object)
		for field := range wantSpec {
			assert.Equal(c.t, wantSpec[field], liveSpec[field], "%s .spec.%s", path, field)
		}
	}
	assert.Equal(c.t, object{"path": shopModule, "version": "v1.2.0"}, c.at("spec")["module"])
	if len(values) == 0 {
		assert.Empty(c.t, c.at("spec")["values"])
		return
	}
	assert.Equal(c.t, exact(c.t, values), c.at("spec")["values"])
}

// exact is in as the API server reads it: whole numbers stay whole.
func exact(t *testing.T, in any) any {
	t.Helper()
	data, err := json.Marshal(in)
	assert.NoError(t, err)
	var out any
	assert.NoError(t, utiljson.Unmarshal(data, &out))
	return out
}

func (c *versionsCluster) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	dryRun := r.URL.Query().Get("dryRun") == "All"
	if r.Method == http.MethodGet || dryRun || strings.HasPrefix(r.URL.Path, "/apis/authorization.k8s.io/") {
		c.shopCluster.ServeHTTP(w, r)
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.requests++
	data, err := io.ReadAll(r.Body)
	assert.NoError(c.t, err)
	got := change{r.Method, r.URL.Path, r.Header.Get("Content-Type"), string(data)}
	c.changes = append(c.changes, got)
	status := 0
	if c.before != nil {
		status = c.before(got)
	}
	if status == cutOff {
		hangUp(w)
		return
	}
	if status > 0 {
		refuse(w, status, "a policy said no")
		return
	}

	code, message := c.store(got, r.URL.Query().Get("fieldManager"))
	switch {
	case code >= http.StatusBadRequest:
		refuse(w, code, message)
	case status == answerLost:
		hangUp(w)
	case r.Method == http.MethodDelete:
		answerJSON(w, code, object{"kind": "Status", "apiVersion": "v1", "status": "Success"})
	default:
		answerJSON(w, code, c.objects[strings.TrimSuffix(got.path, "/status")])
	}
}

func (c *versionsCluster) store(w change, manager string) (code int, message string) {
	switch {
	case w.method == http.MethodDelete:
		if c.objects[w.path] == nil {
			return http.StatusNotFound, w.path + " not found"
		}
		delete(c.objects, w.path)
		return http.StatusOK, ""
	case w.method != http.MethodPatch:
		return http.StatusMethodNotAllowed, w.method + " is not served here"
	case w.onRecord():
		return c.storeRecord(w)
	case w.contentType != applyPatch:
		return http.StatusUnsupportedMediaType, w.contentType
	}
	var obj object
	assert.NoError(c.t, json.Unmarshal([]byte(w.body), &obj))
	was := c.content(w.path)
	live := c.applyAs(w.path, obj, manager)
	meta, ok := live["metadata"].(object)
	assert.True(c.t, ok)
	meta["uid"], meta["generation"] = "uid-"+w.path, 1
	c.objects[w.path] = live
	if c.content(w.path) != was {
		c.shopCluster.version++
		meta["resourceVersion"] = strconv.Itoa(c.shopCluster.version)
	}
	switch live["kind"] {
	case "Deployment":
		all := nested(live, "spec")["replicas"]
		ready := all
		if c.down[w.path] {
			ready = 0
		}
		live["status"] = object{"observedGeneration": 1, "replicas": all, "updatedReplicas": all, "readyReplicas": ready, "availableReplicas": ready}
	case "PersistentVolumeClaim":
		live["status"] = object{"phase": "Bound"}
	}
	return http.StatusOK, ""
}

// content is what somebody set in the object at path; "" for none.
func (c *versionsCluster) content(path string) string {
	if c.objects[path] == nil {
		return ""
	}
	obj := c.unstructured(c.objects[path])
	obj.SetManagedFields(nil)
	obj.SetResourceVersion("")
	delete(obj.Object, "status")
	return fmt.Sprint(obj.Object)
}

// storeRecord is a write of the ModuleInstance or of its status.
func (c *versionsCluster) storeRecord(w change) (code int, message string) {
	record, sub, _ := strings.Cut(w.path, "/status")
	assert.Equal(c.t, shopPath, record)
	assert.Empty(c.t, sub)
	onStatus := record != w.path
	now := c.objects[shopPath]
	if now == nil {
		if onStatus || w.contentType != applyPatch {
			return http.StatusNotFound, "moduleinstances shop not found"
		}
		now = object{"metadata": object{"uid": "uid-instance", "generation": 0, "resourceVersion": "100"}, "spec": object{}}
		c.owned = map[string][]string{}
	}
	now, ok := exact(c.t, now).(object)
	assert.True(c.t, ok)
	version := nested(now, "metadata")["resourceVersion"]

	next, code, message := c.patched(now, w, onStatus)
	if code != 0 {
		return code, message
	}
	if given := nested(next, "metadata")["resourceVersion"]; given != nil && given != version {
		return http.StatusConflict, "the object has been modified"
	}
	// A write of the status changes nothing else, and the other way round.
	if onStatus {
		now["status"], next = next["status"], now
	} else if now["status"] != nil {
		next["status"] = now["status"]
	}
	if !c.hasRevisions() {
		delete(nested(next, "status"), "revisions")
	}
	was := ""
	if before := c.objects[shopPath]; before != nil {
		was = fmt.Sprint(exact(c.t, before["spec"]))
	}
	generation, err := strconv.Atoi(fmt.Sprint(nested(next, "metadata")["generation"]))
	assert.NoError(c.t, err)
	if !onStatus && was != fmt.Sprint(next["spec"]) {
		generation++
	}
	nested(next, "metadata")["generation"] = generation
	c.objects[shopPath] = next
	c.moved()
	return http.StatusOK, ""
}

// patched is now after the patch of w, before the checks of its version.
func (c *versionsCluster) patched(now object, w change, onStatus bool) (next object, code int, message string) {
	next, ok := exact(c.t, now).(object)
	assert.True(c.t, ok)
	var patch any
	if err := utiljson.Unmarshal([]byte(w.body), &patch); err != nil {
		// A list is no object for that function.
		var list []any
		assert.NoError(c.t, utiljson.Unmarshal([]byte(`{"ops":`+w.body+`}`), &patch))
		list, _ = patch.(object)["ops"].([]any)
		patch = list
	}
	switch w.contentType {
	case applyPatch:
		doc, ok := patch.(object)
		assert.True(c.t, ok)
		if given := nested(doc, "metadata")["resourceVersion"]; given != nil {
			nested(next, "metadata")["resourceVersion"] = given
		}
		next["apiVersion"], next["kind"] = doc["apiVersion"], doc["kind"]
		if onStatus {
			c.takeOver("status", nested(next, "status"), nested(doc, "status"))
			return next, 0, ""
		}
		meta := nested(next, "metadata")
		meta["name"], meta["namespace"] = "shop", "shop"
		for _, block := range []string{"labels", "annotations"} {
			c.takeOver(block, nested(meta, block), nested(nested(doc, "metadata"), block))
		}
		c.takeOver("spec", nested(next, "spec"), nested(doc, "spec"))
		return next, 0, ""
	case mergePatch:
		doc, ok := patch.(object)
		assert.True(c.t, ok)
		mergeWithoutNull(next, doc)
		return next, 0, ""
	case jsonPatch:
		ops, ok := patch.([]any)
		assert.True(c.t, ok, "%T", patch)
		for _, op := range ops {
			if message := patchOne(next, op.(object)); message != "" {
				return nil, http.StatusUnprocessableEntity, message
			}
		}
		return next, 0, ""
	}
	return nil, http.StatusUnsupportedMediaType, w.contentType
}

// takeOver is a server-side apply of doc over at: what the last one set and doc
// leaves out goes, and the fields of others stay.
func (c *versionsCluster) takeOver(block string, at, doc object) {
	for _, field := range c.owned[block] {
		delete(at, field)
	}
	maps.Copy(at, doc)
	c.owned[block] = slices.Collect(maps.Keys(doc))
}

// moved gives the record the next resourceVersion.
func (c *versionsCluster) moved() {
	c.shopCluster.version++
	c.at("metadata")["resourceVersion"] = strconv.Itoa(c.shopCluster.version)
}

// somebody changes a block of the record, as another client would.
func (c *versionsCluster) somebody(block string, fields object) {
	maps.Copy(c.at(block), fields)
	c.moved()
}

func nested(at object, key string) object {
	next, ok := at[key].(object)
	if !ok {
		next = object{}
		at[key] = next
	}
	return next
}

// mergeWithoutNull is a JSON merge patch as the API server does it: a null
// inside a new block is dropped too.
func mergeWithoutNull(target, patch object) {
	for key, value := range patch {
		next, isBlock := value.(object)
		switch {
		case value == nil:
			delete(target, key)
		case isBlock:
			mergeWithoutNull(nested(target, key), next)
		default:
			target[key] = pruneNull(value)
		}
	}
}

func pruneNull(value any) any {
	switch v := value.(type) {
	case object:
		out := object{}
		for key, child := range v {
			if child != nil {
				out[key] = pruneNull(child)
			}
		}
		return out
	case []any:
		out := make([]any, 0, len(v))
		for _, child := range v {
			out = append(out, pruneNull(child))
		}
		return out
	}
	return value
}

// patchOne does one step of a JSON patch on fields of blocks, and says why it
// cannot.
func patchOne(doc, op object) string {
	path, _ := op["path"].(string)
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	at := doc
	for _, part := range parts[:len(parts)-1] {
		next, ok := at[part].(object)
		if !ok {
			return "the path " + path + " is not there"
		}
		at = next
	}
	field := parts[len(parts)-1]
	had, found := at[field]
	switch op["op"] {
	case "test":
		if fmt.Sprint(had) != fmt.Sprint(op["value"]) {
			return "testing " + path + " failed"
		}
	case "add":
		at[field] = op["value"]
	case "replace":
		if !found {
			return "the path " + path + " is not there"
		}
		at[field] = op["value"]
	case "remove":
		if !found {
			return "the path " + path + " is not there"
		}
		delete(at, field)
	default:
		return fmt.Sprintf("%v is not served here", op["op"])
	}
	return ""
}
