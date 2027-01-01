package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/stretchr/testify/assert"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/util/managedfields"
	"k8s.io/apimachinery/pkg/util/managedfields/managedfieldstest"
	"k8s.io/client-go/applyconfigurations"
	"k8s.io/client-go/kubernetes/scheme"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/module"

	"github.com/open-platform-model/cli/internal/workflow/handoff"
	"github.com/open-platform-model/cli/internal/workflow/render"
)

const (
	// dryRunPatch is the method of a dry run for shopCluster.answer.
	dryRunPatch = "DRY RUN"

	accessReviewPath = "/apis/authorization.k8s.io/v1/selfsubjectaccessreviews"
	shopClaims       = "/api/v1/namespaces/shop/persistentvolumeclaims"
)

// appBuild is what the module gives for the instance. It stands in for
// render.FromRecord, which needs a registry.
type appBuild struct {
	paths   []string
	objects map[string]object
	digest  string
	// err is why the app cannot be built.
	err error
	// asked are the builds that the command asked for, and dryRuns the paths
	// of the objects it sent as a dry run.
	asked   []render.RecordOpts
	dryRuns []string
	// denied says that the caller may not patch the objects.
	denied bool
	// refuses is why the cluster refuses the object at a path.
	refuses map[string]string
}

func (a *appBuild) give(path string, rendered object) {
	if a.objects[path] == nil {
		a.paths = append(a.paths, path)
	}
	a.objects[path] = rendered
}

// drop takes the object at path out of what the module gives.
func (a *appBuild) drop(path string) {
	delete(a.objects, path)
	a.paths = slices.DeleteFunc(a.paths, func(p string) bool { return p == path })
}

// rendered is an object of the instance as the module gives it.
func rendered(path, apiVersion, kind string) object {
	parts := strings.Split(path, "/")
	meta := object{
		"name": parts[len(parts)-1],
		"labels": object{opmlabels.ManagedBy: opmlabels.ManagedByCLI, opmlabels.ModuleInstanceUUID: shopUUID,
			opmlabels.ModuleInstanceName: "shop"},
	}
	if strings.Contains(path, "/namespaces/shop/") {
		meta["namespace"] = "shop"
	}
	return object{"apiVersion": apiVersion, "kind": kind, "metadata": meta}
}

func (c *shopCluster) replaceBuild() {
	was := handoff.BuildRecord
	c.t.Cleanup(func() { handoff.BuildRecord = was })
	handoff.BuildRecord = func(ctx context.Context, opts render.RecordOpts) (*render.Result, error) {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.app.asked = append(c.app.asked, opts)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if c.app.err != nil {
			return nil, c.app.err
		}
		result := &render.Result{
			Instance:     module.InstanceMetadata{Name: "shop", Namespace: "shop", UUID: shopUUID},
			RenderDigest: c.app.digest,
		}
		for _, path := range c.app.paths {
			result.Resources = append(result.Resources, c.unstructured(c.app.objects[path]))
		}
		return result, nil
	}
}

func (c *shopCluster) unstructured(obj object) *unstructured.Unstructured {
	data, err := json.Marshal(obj)
	assert.NoError(c.t, err)
	u := &unstructured.Unstructured{}
	assert.NoError(c.t, u.UnmarshalJSON(data))
	return u
}

// fieldManager is the one of the API server for the kind of obj: it merges an
// apply by the schema of the kind and keeps who set which field.
func fieldManager(obj *unstructured.Unstructured) *managedfields.FieldManager {
	gvk := obj.GroupVersionKind()
	converter := managedfields.NewDeducedTypeConverter()
	if scheme.Scheme.Recognizes(gvk) {
		converter = applyconfigurations.NewTypeConverter(scheme.Scheme)
	}
	return managedfieldstest.NewFakeFieldManager(converter, gvk)
}

func (c *shopCluster) liveAt(path string, like *unstructured.Unstructured) *unstructured.Unstructured {
	if c.objects[path] != nil {
		return c.unstructured(c.objects[path])
	}
	return &unstructured.Unstructured{Object: object{"apiVersion": like.GetAPIVersion(), "kind": like.GetKind()}}
}

// applyAs is the object at path as the cluster would store it after a forced
// server-side apply of obj by manager.
func (c *shopCluster) applyAs(path string, obj object, manager string) object {
	sent := c.unstructured(obj)
	merged, err := fieldManager(sent).Apply(c.liveAt(path, sent), sent, manager, true)
	if !assert.NoError(c.t, err, path) {
		return obj
	}
	return c.stored(merged)
}

// byHand is a change of the object at path that somebody makes with kubectl.
func (c *shopCluster) byHand(path string, change func(obj *unstructured.Unstructured)) {
	live := c.liveAt(path, nil)
	changed := live.DeepCopy()
	change(changed)
	merged, err := fieldManager(live).Update(live, changed, "kubectl-edit")
	assert.NoError(c.t, err, path)
	c.objects[path] = c.stored(merged)
}

// byFiles is an apply of the CLI in which the files of the instance changed
// the object at path. The module alone gives another digest than that apply.
func (c *shopCluster) byFiles(path string, change func(obj *unstructured.Unstructured)) {
	sent := c.unstructured(c.app.objects[path])
	change(sent)
	c.objects[path] = c.applyAs(path, sent.Object, opmlabels.ManagedByCLI)
	c.app.digest = "sha256:of-the-record"
}

// stored is obj with the defaults and the normal forms of the API server.
func (c *shopCluster) stored(obj any) object {
	u, ok := obj.(*unstructured.Unstructured)
	if !assert.True(c.t, ok, "%T", obj) {
		return nil
	}
	switch u.GetKind() {
	case "Deployment":
		if _, found, _ := unstructured.NestedFieldNoCopy(u.Object, "spec", "revisionHistoryLimit"); !found {
			set(c, u, int64(10), "spec", "revisionHistoryLimit")
		}
		for _, container := range containers(c, u) {
			resources, _ := container["resources"].(object)
			for _, list := range resources {
				quantities, _ := list.(object)
				for name, value := range quantities {
					quantity := resource.MustParse(fmt.Sprint(value))
					quantities[name] = quantity.String()
				}
			}
		}
	case "Service":
		if _, found, _ := unstructured.NestedFieldNoCopy(u.Object, "spec", "type"); !found {
			set(c, u, "ClusterIP", "spec", "type")
		}
	}
	return u.Object
}

func set(c *shopCluster, obj *unstructured.Unstructured, value any, path ...string) {
	assert.NoError(c.t, unstructured.SetNestedField(obj.Object, value, path...))
}

// containers are those of a workload, to be read or changed in place.
func containers(c *shopCluster, obj *unstructured.Unstructured) []object {
	list, _, err := unstructured.NestedFieldNoCopy(obj.Object, "spec", "template", "spec", "containers")
	assert.NoError(c.t, err)
	items, _ := list.([]any)
	all := make([]object, 0, len(items))
	for _, item := range items {
		container, ok := item.(object)
		assert.True(c.t, ok)
		all = append(all, container)
	}
	return all
}

func (c *shopCluster) dryRun(w http.ResponseWriter, r *http.Request, status int) {
	path := r.URL.Path
	c.app.dryRuns = append(c.app.dryRuns, path)
	assert.Equal(c.t, "application/apply-patch+yaml", r.Header.Get("Content-Type"), path)
	assert.Equal(c.t, opmlabels.ManagedByCLI, r.URL.Query().Get("fieldManager"), path)
	data, err := io.ReadAll(r.Body)
	assert.NoError(c.t, err)
	var obj object
	assert.NoError(c.t, json.Unmarshal(data, &obj))
	switch {
	case status == cutOff:
		hangUp(w)
	case status != 0:
		refuse(w, status, "etcd or a policy said no")
	case c.app.denied:
		refuse(w, http.StatusForbidden, path+" is forbidden: User \"kim\" cannot patch it")
	case c.app.refuses[path] != "":
		refuse(w, http.StatusUnprocessableEntity, c.app.refuses[path])
	default:
		answerJSON(w, http.StatusOK, c.applyAs(path, obj, r.URL.Query().Get("fieldManager")))
	}
}

// reviewAccess answers whether the caller may do something to an object.
func (c *shopCluster) reviewAccess(w http.ResponseWriter) {
	answerJSON(w, http.StatusCreated, object{"apiVersion": "authorization.k8s.io/v1", "kind": "SelfSubjectAccessReview",
		"metadata": object{}, "spec": object{}, "status": object{"allowed": !c.app.denied}})
}

func (c *shopCluster) listClaims(w http.ResponseWriter, r *http.Request) {
	selector, err := labels.Parse(r.URL.Query().Get("labelSelector"))
	assert.NoError(c.t, err)
	items := []any{}
	for _, path := range slices.Sorted(maps.Keys(c.objects)) {
		if strings.HasPrefix(path, shopClaims+"/") && selector.Matches(labels.Set(c.unstructured(c.objects[path]).GetLabels())) {
			items = append(items, c.objects[path])
		}
	}
	answerJSON(w, http.StatusOK, object{"apiVersion": "v1", "kind": "PersistentVolumeClaimList", "metadata": object{}, "items": items})
}
