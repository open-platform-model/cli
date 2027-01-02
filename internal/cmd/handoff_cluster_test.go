package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
	authorizationv1 "k8s.io/api/authorization/v1"
	rbacv1 "k8s.io/api/rbac/v1"

	cmdinstance "github.com/open-platform-model/cli/internal/cmd/instance"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/output"
)

const (
	shopPath        = "/apis/opmodel.dev/v1alpha1/namespaces/shop/moduleinstances/shop"
	shopDeployment  = "/apis/apps/v1/namespaces/shop/deployments/shop"
	shopService     = "/api/v1/namespaces/shop/services/shop-front"
	shopNamespace   = "/api/v1/namespaces/shop"
	platformPath    = "/apis/opmodel.dev/v1alpha1/platforms/cluster"
	controllerPath  = "/apis/apps/v1/namespaces/opm-system/deployments/opm-controller-manager"
	instanceCRDPath = "/apis/apiextensions.k8s.io/v1/customresourcedefinitions/moduleinstances.opmodel.dev"

	shopUUID = "6f0e1f2a-3b4c-5d6e-8f70-112233445566"

	// cutOff is an answer that never comes: the connection closes.
	cutOff = -1
)

type object = map[string]any

// shopCluster is an API server with one instance, "shop" in namespace "shop",
// and a controller. It keeps what the move depends on and client-go's fake
// does not: a merge patch, a resourceVersion that refuses an old write, and a
// generation that only the spec moves.
type shopCluster struct {
	t   *testing.T
	url string

	mu       sync.Mutex
	objects  map[string]object
	version  int
	requests int
	writes   []clusterWrite
	// reviews are the answered questions about what an account may do.
	reviews []authorizationv1.SubjectAccessReviewSpec

	// app is what the module gives for the instance, and what a dry run of
	// an apply says about it.
	app appBuild

	// manager is who applies the objects of the instance: the CLI, unless a
	// test says another one.
	manager string
	// registry is the one that the command uses, with the modules that it
	// fetched before in cueCache. Empty: none, and nothing fetched.
	registry, cueCache string

	// controller is what the controller does, one step for each read of the
	// instance once it has something to do: after a write of the spec, or
	// from the start with controllerBusy.
	controller     []func()
	controllerBusy bool
	// onReturn takes the place of controller when a patch gives the instance
	// back to the CLI, unless it is nil.
	onReturn []func()
	// beforePatch is what somebody else does in the moment before a patch of
	// the instance arrives, one for each patch; nil is nothing.
	beforePatch []func()
	// loseAnswers is how many accepted patches get no answer.
	loseAnswers int
	// answer replaces the answer to a request when it is not 0. The method of
	// a dry run is dryRunPatch.
	answer func(method, path string) int
}

// clusterWrite is a request that is not a read.
type clusterWrite struct {
	method, path, contentType, fieldManager string

	body object
	// before is the instance as it was when the write arrived.
	before object
	status int
}

func (w *clusterWrite) landed() bool { return w.status == http.StatusOK }

// newShopCluster holds a healthy instance of owner that the CLI applied, a
// Deployment and a Service. Each account in it may do everything.
func newShopCluster(t *testing.T, owner string) *shopCluster {
	t.Helper()
	c := &shopCluster{t: t, objects: map[string]object{}, version: 100, manager: opmlabels.ManagedByCLI}
	c.app = appBuild{digest: "sha256:a", objects: map[string]object{}}
	c.objects[shopPath] = object{
		"apiVersion": "opmodel.dev/v1alpha1", "kind": "ModuleInstance",
		"metadata": object{
			"name": "shop", "namespace": "shop", "uid": "uid-instance", "generation": 1, "resourceVersion": "100",
			"labels": object{opmlabels.ManagedBy: opmlabels.ManagedByCLI},
		},
		"spec": object{
			"owner":  owner,
			"module": object{"path": "opmodel.dev/modules/web_app@v1", "version": "v1.2.0"},
			"values": object{"replicas": 2, "host": "shop.example.com"},
		},
		"status": object{
			"instanceUUID": shopUUID, "lastAppliedRenderDigest": "sha256:a", "lastAppliedConfigDigest": "sha256:b",
			"inventory": object{"revision": 1, "digest": "sha256:one"},
		},
	}
	c.objects[shopNamespace] = object{"apiVersion": "v1", "kind": "Namespace", "metadata": object{"name": "shop"}}
	c.add(shopDeployment, "apps/v1", "Deployment", object{"replicas": 2, "template": podTemplate("web:1")})
	c.add(shopService, "v1", "Service", object{"ports": []any{object{"port": 80}}})
	c.objects[controllerPath] = object{
		"apiVersion": "apps/v1", "kind": "Deployment",
		"metadata": object{"name": "opm-controller-manager", "namespace": "opm-system"},
		"spec": object{"replicas": 1, "template": object{"spec": object{"serviceAccountName": controllerAccount.Name,
			"containers": []any{object{"name": "manager", "args": []any{"--leader-elect"}}}}}},
		"status": object{"readyReplicas": 1},
	}
	c.withRoles()
	for _, who := range []rbacv1.Subject{shopApplier, account("shop", "old"), account("shop", "old-applier"), controllerAccount} {
		c.withAccount(who)
		c.allow(who, "", everything()...)
	}
	c.objects[platformPath] = object{
		"apiVersion": "opmodel.dev/v1alpha1", "kind": "Platform", "metadata": object{"name": "cluster"},
		"spec": object{"type": "kubernetes"}, "status": object{"controllerVersion": "v1.6.0"},
	}
	c.objects[instanceCRDPath] = object{
		"apiVersion": "apiextensions.k8s.io/v1", "kind": "CustomResourceDefinition",
		"metadata": object{"name": "moduleinstances.opmodel.dev"},
		"spec": object{"versions": []any{object{
			"name": "v1alpha1", "served": true, "storage": true,
			"schema": object{"openAPIV3Schema": object{"properties": object{
				"spec":   object{"properties": object{"owner": object{"type": "string"}}},
				"status": object{"properties": object{"inventory": object{"type": "object"}}},
			}}},
		}}},
	}
	if owner == inventory.OwnerCLI {
		c.onReturn = then(c.letGo)
	} else {
		c.edit("metadata", object{"finalizers": []any{"example.com/keep-me", inventory.CleanupFinalizer}})
		c.report("Ready", "True", "ReconciliationSucceeded", "applied")
	}

	c.replaceBuild()
	srv := httptest.NewServer(c)
	t.Cleanup(srv.Close)
	c.url = srv.URL
	return c
}

func podTemplate(image string) object {
	return object{"spec": object{"containers": []any{object{"name": "web", "image": image}}}}
}

// add puts an object of the instance into the cluster, as its manager applied it,
// into its inventory, and into what the module gives.
func (c *shopCluster) add(path, apiVersion, kind string, spec object) {
	rendered := rendered(path, apiVersion, kind)
	if spec != nil {
		rendered["spec"] = spec
	}
	c.addObject(path, rendered)
}

func (c *shopCluster) addObject(path string, rendered object) {
	c.app.give(path, rendered)
	live := c.applyAs(path, rendered, c.manager)
	meta, ok := live["metadata"].(object)
	assert.True(c.t, ok)
	meta["uid"] = fmt.Sprintf("uid-%s-%s", rendered["kind"], meta["name"])
	c.objects[path] = live
	group, version, grouped := strings.Cut(fmt.Sprint(rendered["apiVersion"]), "/")
	if !grouped {
		group, version = "", group
	}
	entry := object{"group": group, "v": version, "kind": rendered["kind"], "name": meta["name"], "component": "web"}
	if meta["namespace"] != nil {
		entry["namespace"] = meta["namespace"]
	}
	c.recordEntries(append(c.entries(), entry)...)
}

func (c *shopCluster) at(path ...string) object {
	at := c.objects[shopPath]
	for _, key := range path {
		next, ok := at[key].(object)
		if !ok {
			next = object{}
			at[key] = next
		}
		at = next
	}
	return at
}

func (c *shopCluster) entries() []any {
	entries, _ := c.at("status", "inventory")["entries"].([]any)
	return entries
}

func (c *shopCluster) recordEntries(entries ...any) {
	c.at("status", "inventory")["entries"] = entries
	c.at("status", "inventory")["count"] = len(entries)
}

// edit is a change that somebody else makes to one block of the instance.
func (c *shopCluster) edit(block string, fields object) {
	maps.Copy(c.at(block), fields)
	c.version++
	c.at("metadata")["resourceVersion"] = strconv.Itoa(c.version)
	if block == "spec" {
		c.at("metadata")["generation"] = c.generation() + 1
	}
}

func (c *shopCluster) generation() int {
	generation, ok := c.at("metadata")["generation"].(int)
	assert.True(c.t, ok)
	return generation
}

// report writes a condition for the present generation.
func (c *shopCluster) report(kind, status, reason, message string) {
	var conditions []any
	old, _ := c.at("status")["conditions"].([]any)
	for _, condition := range old {
		if known, ok := condition.(object); ok && known["type"] != kind {
			conditions = append(conditions, known)
		}
	}
	c.edit("status", object{"observedGeneration": c.generation(), "conditions": append(conditions, object{
		"type": kind, "status": status, "reason": reason, "message": message, "observedGeneration": c.generation(),
	})})
}

func (c *shopCluster) letGo()  { c.report("Ready", "Unknown", "ManagedExternally", "not mine") }
func (c *shopCluster) silent() {}

func (c *shopCluster) progressing() {
	c.hold()
	c.report("Ready", "Unknown", "Progressing", "reconciling")
}

// hold is the finalizer that the controller sets on an instance of its own
// before it does anything else.
func (c *shopCluster) hold() {
	finalizers, _ := c.at("metadata")["finalizers"].([]any)
	if c.at("spec")["owner"] != inventory.OwnerCLI && !slices.Contains(finalizers, any(inventory.CleanupFinalizer)) {
		c.edit("metadata", object{"finalizers": append(finalizers, inventory.CleanupFinalizer)})
	}
}

func (c *shopCluster) retrying() {
	c.report("Ready", "False", "ApplyFailed", "services is forbidden")
}

func (c *shopCluster) stalled() {
	c.report("Ready", "False", "ResolutionFailed", "no version v1.2.0 of web_app")
	c.report("Stalled", "True", "ResolutionFailed", "no version v1.2.0 of web_app")
}

// applied is the end of an apply of the controller that changed nothing but
// who manages the objects.
func (c *shopCluster) applied() { c.appliedBut() }

// appliedBut is an apply that reports success and leaves the label of the
// objects at paths as it is.
func (c *shopCluster) appliedBut(paths ...string) {
	for path, obj := range c.objects {
		meta, _ := obj["metadata"].(object)
		labels, _ := meta["labels"].(object)
		if path != shopPath && labels != nil && !slices.Contains(paths, path) {
			labels[opmlabels.ManagedBy] = opmlabels.ManagedByController
		}
	}
	c.hold()
	c.report("Ready", "True", "ReconciliationSucceeded", "applied")
}

// mayOnlyRead is what the controller reports with an account that may not
// change the objects, when there was nothing to change.
func (c *shopCluster) mayOnlyRead() {
	c.report("Drifted", "Unknown", "DriftCheckForbidden", "deployments.apps shop is forbidden")
	c.appliedBut(shopDeployment, shopService)
}

func (c *shopCluster) spec() object {
	c.mu.Lock()
	defer c.mu.Unlock()
	return clone(c.t, c.at("spec"))
}

func (c *shopCluster) finalizers() []any {
	c.mu.Lock()
	defer c.mu.Unlock()
	finalizers, _ := clone(c.t, c.at("metadata"))["finalizers"].([]any)
	return finalizers
}

// landed are the writes that the API server accepted.
func (c *shopCluster) landed() []clusterWrite {
	c.mu.Lock()
	defer c.mu.Unlock()
	var landed []clusterWrite
	for i := range c.writes {
		if c.writes[i].landed() {
			landed = append(landed, c.writes[i])
		}
	}
	return landed
}

func clone(t *testing.T, in object) object {
	t.Helper()
	data, err := json.Marshal(in)
	assert.NoError(t, err)
	out := object{}
	assert.NoError(t, json.Unmarshal(data, &out))
	return out
}

func (c *shopCluster) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.requests++

	method := r.Method
	if method == http.MethodPatch && r.URL.Query().Get("dryRun") == "All" {
		method = dryRunPatch
	}
	status := 0
	if c.answer != nil {
		status = c.answer(method, r.URL.Path)
	}
	switch {
	case method == dryRunPatch:
		c.dryRun(w, r, status)
	case method == http.MethodPost && r.URL.Path == accessReviewPath:
		c.reviewAccess(w)
	case method == http.MethodPost && (r.URL.Path == subjectReviews || strings.HasSuffix(r.URL.Path, namespaceReviews)):
		c.reviewSubject(w, r, status)
	case method != http.MethodGet:
		c.write(w, r, status)
	default:
		c.read(w, r, status)
	}
}

func (c *shopCluster) read(w http.ResponseWriter, r *http.Request, status int) {
	switch {
	case status == cutOff:
		hangUp(w)
	case status != 0:
		refuse(w, status, "etcd or a policy said no")
	case r.URL.Path == shopPath && c.objects[shopPath] != nil:
		if c.controllerBusy && len(c.controller) > 0 {
			step := c.controller[0]
			c.controller = c.controller[1:]
			step()
		}
		c.get(w, shopPath)
	case r.URL.Path == strings.TrimSuffix(shopPath, "/shop"):
		answerJSON(w, http.StatusOK, object{"apiVersion": "opmodel.dev/v1alpha1", "kind": "ModuleInstanceList",
			"metadata": object{}, "items": []any{c.objects[shopPath]}})
	case r.URL.Path == shopClaims:
		c.listClaims(w, r)
	case servedKinds[r.URL.Path] != nil:
		answerJSON(w, http.StatusOK, servedKinds[r.URL.Path])
	default:
		c.get(w, r.URL.Path)
	}
}

func (c *shopCluster) get(w http.ResponseWriter, path string) {
	if c.objects[path] == nil {
		refuse(w, http.StatusNotFound, path+" not found")
		return
	}
	answerJSON(w, http.StatusOK, c.objects[path])
}

func (c *shopCluster) write(w http.ResponseWriter, r *http.Request, status int) {
	got := clusterWrite{method: r.Method, path: r.URL.Path,
		contentType: r.Header.Get("Content-Type"), fieldManager: r.URL.Query().Get("fieldManager")}
	data, err := io.ReadAll(r.Body)
	assert.NoError(c.t, err)
	assert.NoError(c.t, json.Unmarshal(data, &got.body), "%s %s: %s", r.Method, r.URL.Path, data)

	message := "admission webhook \"freeze.example.com\" denied the request: no changes this week"
	if status == 0 {
		status, message = c.patchShop(&got)
	}
	got.status = status
	c.writes = append(c.writes, got)
	switch {
	case status == cutOff:
		hangUp(w)
	case status == http.StatusOK && c.loseAnswers > 0:
		c.loseAnswers--
		hangUp(w)
	case status == http.StatusOK:
		answerJSON(w, status, c.objects[shopPath])
	default:
		refuse(w, status, message)
	}
}

func (c *shopCluster) patchShop(got *clusterWrite) (status int, message string) {
	if got.method != http.MethodPatch || got.path != shopPath {
		return http.StatusMethodNotAllowed, "nothing writes here"
	}
	if len(c.beforePatch) > 0 {
		if step := c.beforePatch[0]; step != nil {
			step()
		}
		c.beforePatch = c.beforePatch[1:]
	}
	if c.objects[shopPath] == nil {
		return http.StatusNotFound, "moduleinstances shop not found"
	}
	got.before = clone(c.t, c.objects[shopPath])
	if got.contentType != "application/merge-patch+json" {
		return http.StatusUnsupportedMediaType, "the move is a merge patch"
	}
	patch := clone(c.t, got.body)
	if meta, ok := patch["metadata"].(object); ok {
		if version, given := meta["resourceVersion"]; given && version != c.at("metadata")["resourceVersion"] {
			return http.StatusConflict, "the object has been modified"
		}
		delete(meta, "resourceVersion")
	}
	before := clone(c.t, c.at("spec"))
	mergeInto(c.objects[shopPath], patch)
	c.edit("metadata", nil)
	if !reflect.DeepEqual(before, clone(c.t, c.at("spec"))) {
		c.edit("spec", nil)
		c.controllerBusy = true
		if c.onReturn != nil && before["owner"] != inventory.OwnerCLI && c.at("spec")["owner"] == inventory.OwnerCLI {
			c.controller = c.onReturn
		}
	}
	return http.StatusOK, ""
}

// mergeInto is a JSON merge patch.
func mergeInto(target, patch object) {
	for key, value := range patch {
		next, nested := value.(object)
		switch at, ok := target[key].(object); {
		case value == nil:
			delete(target, key)
		case nested && ok:
			mergeInto(at, next)
		default:
			target[key] = value
		}
	}
}

func answerJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func refuse(w http.ResponseWriter, status int, message string) {
	reasons := map[int]string{403: "Forbidden", 404: "NotFound", 405: "MethodNotAllowed", 409: "Conflict",
		415: "UnsupportedMediaType", 422: "Invalid", 500: "InternalError"}
	answerJSON(w, status, object{"kind": "Status", "apiVersion": "v1", "status": "Failure",
		"message": message, "reason": reasons[status], "code": status})
}

func hangUp(w http.ResponseWriter) {
	if hijacker, ok := w.(http.Hijacker); ok {
		if conn, _, err := hijacker.Hijack(); err == nil {
			_ = conn.Close()
		}
	}
}

func kinds(groupVersion string, resources map[string]string) object {
	list := make([]any, 0, len(resources))
	for resource, kind := range resources {
		list = append(list, object{"name": resource, "kind": kind, "namespaced": !clusterScoped[kind], "verbs": []any{"get"}})
	}
	return object{"kind": "APIResourceList", "apiVersion": "v1", "groupVersion": groupVersion, "resources": list}
}

var clusterScoped = map[string]bool{"Namespace": true, "CustomResourceDefinition": true, "TransformerRegistration": true,
	"ClusterRole": true, "ClusterRoleBinding": true}

var servedKinds = map[string]object{
	"/api/v1": kinds("v1", map[string]string{"configmaps": "ConfigMap", "namespaces": "Namespace",
		"persistentvolumeclaims": "PersistentVolumeClaim", "secrets": "Secret", "services": "Service", "serviceaccounts": "ServiceAccount"}),
	"/apis/rbac.authorization.k8s.io/v1": kinds("rbac.authorization.k8s.io/v1", map[string]string{"roles": "Role",
		"rolebindings": "RoleBinding", "clusterroles": "ClusterRole", "clusterrolebindings": "ClusterRoleBinding"}),
	"/apis/apps/v1":                 kinds("apps/v1", map[string]string{"deployments": "Deployment", "statefulsets": "StatefulSet"}),
	"/apis/batch/v1":                kinds("batch/v1", map[string]string{"jobs": "Job"}),
	"/apis/autoscaling/v2":          kinds("autoscaling/v2", map[string]string{"horizontalpodautoscalers": "HorizontalPodAutoscaler"}),
	"/apis/apiextensions.k8s.io/v1": kinds("apiextensions.k8s.io/v1", map[string]string{"customresourcedefinitions": "CustomResourceDefinition"}),
	"/apis/opmodel.dev/v1alpha1":    kinds("opmodel.dev/v1alpha1", map[string]string{"transformerregistrations": "TransformerRegistration"}),
}

// handoff runs `opm instance handoff shop -n shop` with args, where no right is
// missing: standard output stays empty.
func (c *shopCluster) handoff(args ...string) (code int, said string) {
	c.t.Helper()
	return c.opm(append([]string{"instance", "handoff", "shop", "-n", "shop"}, args...)...)
}

func (c *shopCluster) opm(args ...string) (code int, said string) {
	c.t.Helper()
	code, printed, said := c.run(args...)
	assert.Empty(c.t, printed, "nothing goes to standard output")
	return code, said
}

// run runs opm with args. printed is what it wrote to standard output, and
// said the rest.
func (c *shopCluster) run(args ...string) (code int, printed, said string) {
	t := c.t
	t.Helper()
	isolate(t, c.registry)
	waits(t, &cmdinstance.PruneAnswerWait, 300*time.Millisecond)
	if c.cueCache != "" {
		t.Setenv("CUE_CACHE_DIR", c.cueCache)
	}
	dir := t.TempDir()
	outFile, err := os.Create(dir + "/stdout")
	require.NoError(t, err)
	errFile, err := os.Create(dir + "/stderr")
	require.NoError(t, err)

	stdout, stderr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = outFile, errFile
	code = func() int {
		defer func() {
			os.Stdout, os.Stderr = stdout, stderr
			output.SetupLogging(output.LogConfig{})
		}()
		flagsEnd := slices.Index(args, "--")
		if flagsEnd < 0 {
			flagsEnd = len(args)
		}
		return Run(slices.Insert(slices.Clone(args), flagsEnd, "--kubeconfig", kubeconfig(t, c.url)), errFile)
	}()
	require.NoError(t, outFile.Close())
	require.NoError(t, errFile.Close())
	out, err := os.ReadFile(outFile.Name())
	require.NoError(t, err)
	data, err := os.ReadFile(errFile.Name())
	require.NoError(t, err)
	return code, string(out), string(data)
}

// failReadsAfterTheWrite lets the next reads of the instance after the first
// write fail, and returns how many are left to fail.
func (c *shopCluster) failReadsAfterTheWrite(reads, failure int) *int {
	left := reads
	c.answer = func(method, path string) int {
		if method == http.MethodGet && path == shopPath && len(c.writes) > 0 && left > 0 {
			left--
			return failure
		}
		return 0
	}
	return &left
}

// assertOnlyTheRecordWritten asserts that no object of the instance and no
// status was written.
func (c *shopCluster) assertOnlyTheRecordWritten() {
	c.t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	for i := range c.writes {
		assert.Equal(c.t, "PATCH "+shopPath, c.writes[i].method+" "+c.writes[i].path)
		assert.NotContains(c.t, c.writes[i].body, "status", fmt.Sprintf("write %d", i+1))
	}
}
