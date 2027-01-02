package apply

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/managedfields"
	"k8s.io/apimachinery/pkg/util/validation/field"
	"k8s.io/client-go/applyconfigurations"
	"k8s.io/client-go/kubernetes/scheme"
	k8stesting "k8s.io/client-go/testing"

	"github.com/open-platform-model/cli/internal/kubernetes/kubetest"
)

// managedCluster is an applyCluster that keeps Deployments, Services,
// Namespaces and Secrets as an API server does: server-side apply and the managed fields
// are those of the API server's own code, a write needs the resource version
// it names, and an object with a mistake is refused with the API server's
// error. A dry run is judged in the same way and stores nothing.
type managedCluster struct {
	*applyCluster
	t *testing.T

	// policy, when set, denies an object that is valid, as an admission
	// policy does.
	policy func(obj *unstructured.Unstructured) error
	// noAnswer, when set, fails a request before the object is judged. verb
	// is "get" or "patch".
	noAnswer func(verb, resource string) error
	// beforeTakeover, when set, runs when a takeover arrives and before it is
	// judged. attempt counts from 1.
	beforeTakeover func(attempt int)
	takeovers      int
	// beforeWrite, when set, runs when an apply that is no dry run arrives and
	// before it is judged. attempt counts from 1, over all objects.
	beforeWrite func(attempt int)
	writes      int
	// refused counts the applies, dry or not, that were refused.
	refused int
}

var managedResources = []string{"deployments", "services", "namespaces", "secrets"}

func newManagedCluster(t *testing.T) *managedCluster {
	t.Helper()
	return manageFields(t, newApplyCluster(cliOwnedInstance("demo", "default")))
}

// manageFields makes cluster keep managedResources as an API server does.
func manageFields(t *testing.T, cluster *applyCluster) *managedCluster {
	t.Helper()
	c := &managedCluster{applyCluster: cluster, t: t}
	for _, resource := range managedResources {
		cluster.dyn.PrependReactor("patch", resource, func(action k8stesting.Action) (bool, runtime.Object, error) {
			out, err := c.patch(action.(k8stesting.PatchActionImpl))
			if err != nil {
				return true, nil, err
			}
			return true, out, nil
		})
		cluster.dyn.PrependReactor("get", resource, func(k8stesting.Action) (bool, runtime.Object, error) {
			if c.noAnswer != nil {
				if err := c.noAnswer("get", resource); err != nil {
					return true, nil, err
				}
			}
			return false, nil, nil
		})
	}
	return c
}

func (c *managedCluster) patch(action k8stesting.PatchActionImpl) (*unstructured.Unstructured, error) {
	if c.noAnswer != nil {
		if err := c.noAnswer("patch", action.GetResource().Resource); err != nil {
			return nil, err
		}
	}
	if action.GetPatchType() == types.MergePatchType {
		return c.mergePatch(action)
	}
	if action.GetPatchType() != types.ApplyPatchType {
		return nil, apierrors.NewBadRequest(fmt.Sprintf("patch type %s", action.GetPatchType()))
	}
	applied := &unstructured.Unstructured{}
	if err := json.Unmarshal(action.GetPatch(), applied); err != nil {
		return nil, err
	}
	if !isDryRun(action) {
		c.writes++
		if c.beforeWrite != nil {
			c.beforeWrite(c.writes)
		}
	}
	// An apply that names a version holds for that version only.
	if version := applied.GetResourceVersion(); version != "" {
		gvr, name := action.GetResource(), action.GetName()
		if live := c.live(gvr, name); live == nil || live.GetResourceVersion() != version {
			return nil, apierrors.NewConflict(gvr.GroupResource(), name, errors.New("the object has been modified"))
		}
	}
	force := action.PatchOptions.Force != nil && *action.PatchOptions.Force
	out, err := c.apply(applied, action.PatchOptions.FieldManager, force, isDryRun(action))
	if apierrors.IsInvalid(err) || apierrors.IsForbidden(err) {
		c.refused++
	}
	return out, err
}

// mergePatch is a JSON merge patch, which a takeover is sent as.
func (c *managedCluster) mergePatch(action k8stesting.PatchActionImpl) (*unstructured.Unstructured, error) {
	gvr, name := action.GetResource(), action.GetName()
	var doc map[string]any
	if err := json.Unmarshal(action.GetPatch(), &doc); err != nil {
		return nil, err
	}
	if c.live(gvr, name) == nil {
		return nil, apierrors.NewNotFound(gvr.GroupResource(), name)
	}
	if takesOver(doc) && !isDryRun(action) {
		c.takeovers++
		if c.beforeTakeover != nil {
			c.beforeTakeover(c.takeovers)
		}
	}
	live := c.live(gvr, name)
	metadata, _ := doc["metadata"].(map[string]any)
	for key, have := range map[string]string{"resourceVersion": live.GetResourceVersion(), "uid": string(live.GetUID())} {
		if want, ok := metadata[key]; ok && want != have {
			return nil, apierrors.NewConflict(gvr.GroupResource(), name, errors.New("the object has been modified"))
		}
	}
	raw, err := json.Marshal(mergeJSON(live.DeepCopy().Object, doc))
	if err != nil {
		return nil, err
	}
	changed := &unstructured.Unstructured{}
	if err := changed.UnmarshalJSON(raw); err != nil {
		return nil, err
	}
	return c.update(changed, action.PatchOptions.FieldManager, isDryRun(action))
}

// takesOver reports a patch that writes managed fields.
func takesOver(patch map[string]any) bool {
	metadata, _ := patch["metadata"].(map[string]any)
	_, ok := metadata["managedFields"]
	return ok
}

// mergeJSON applies a JSON merge patch (RFC 7386) to target.
func mergeJSON(target, patch map[string]any) map[string]any {
	out := maps.Clone(target)
	if out == nil {
		out = map[string]any{}
	}
	for key, value := range patch {
		if value == nil {
			delete(out, key)
			continue
		}
		if below, ok := value.(map[string]any); ok {
			have, _ := out[key].(map[string]any)
			out[key] = mergeJSON(have, below)
			continue
		}
		out[key] = value
	}
	return out
}

// apply is a server-side apply.
func (c *managedCluster) apply(applied *unstructured.Unstructured, manager string, force, dryRun bool) (*unstructured.Unstructured, error) {
	live := c.live(kubetest.GVR(applied), applied.GetName())
	base := live
	if base == nil {
		base = &unstructured.Unstructured{Object: map[string]any{}}
		base.SetGroupVersionKind(applied.GroupVersionKind())
		base.SetName(applied.GetName())
		base.SetNamespace(applied.GetNamespace())
	}
	fields, err := fieldManager(applied.GroupVersionKind())
	if err != nil {
		return nil, err
	}
	out, err := fields.Apply(base.DeepCopy(), applied.DeepCopy(), manager, force)
	if err != nil {
		return nil, err
	}
	return c.store(live, out.(*unstructured.Unstructured), dryRun)
}

// update is every other write: changed is the whole object after it.
func (c *managedCluster) update(changed *unstructured.Unstructured, manager string, dryRun bool) (*unstructured.Unstructured, error) {
	live := c.live(kubetest.GVR(changed), changed.GetName())
	fields, err := fieldManager(changed.GroupVersionKind())
	if err != nil {
		return nil, err
	}
	out, err := fields.Update(live.DeepCopy(), changed.DeepCopy(), manager)
	if err != nil {
		return nil, err
	}
	return c.store(live, out.(*unstructured.Unstructured), dryRun)
}

// store judges obj and stores it, unless it equals live or dryRun is set.
func (c *managedCluster) store(live, obj *unstructured.Unstructured, dryRun bool) (*unstructured.Unstructured, error) {
	setPortDefaults(obj)
	if err := doubledNodePort(obj); err != nil {
		return nil, err
	}
	if errs := mistakesOf(obj); len(errs) > 0 {
		return nil, apierrors.NewInvalid(obj.GroupVersionKind().GroupKind(), obj.GetName(), errs)
	}
	if c.policy != nil {
		if err := c.policy(obj); err != nil {
			return nil, err
		}
	}
	if live != nil && equality.Semantic.DeepEqual(live.Object, obj.Object) {
		return live, nil
	}
	if dryRun {
		return obj, nil
	}
	gvr := kubetest.GVR(obj)
	if live == nil {
		obj.SetUID(types.UID("uid-" + gvr.Resource + "-" + obj.GetName()))
		obj.SetResourceVersion("1")
		return obj, c.dyn.Tracker().Create(gvr, obj, obj.GetNamespace())
	}
	version, err := strconv.Atoi(live.GetResourceVersion())
	if err != nil {
		return nil, err
	}
	obj.SetResourceVersion(strconv.Itoa(version + 1))
	return obj, c.dyn.Tracker().Update(gvr, obj, obj.GetNamespace())
}

// doubledNodePort is the answer to a Service that uses a node port twice. The
// API server gives it before it validates the object, as an internal error
// without a reason or a cause.
func doubledNodePort(obj *unstructured.Unstructured) error {
	if obj.GetKind() != "Service" {
		return nil
	}
	seen := map[any]bool{}
	for _, p := range portsOf(obj) {
		number, ok := p.(map[string]any)["nodePort"]
		if ok && seen[number] {
			return &apierrors.StatusError{ErrStatus: metav1.Status{
				Status: metav1.StatusFailure, Code: 500, Message: fmt.Sprintf("duplicate nodePort: {TCP %v}", number),
			}}
		}
		seen[number] = ok
	}
	return nil
}

// live is a copy of the stored object, or nil.
func (c *managedCluster) live(gvr schema.GroupVersionResource, name string) *unstructured.Unstructured {
	namespace := "default"
	if gvr.Resource == "namespaces" {
		namespace = ""
	}
	obj, err := c.dyn.Tracker().Get(gvr, namespace, name)
	if err != nil {
		return nil
	}
	return obj.(*unstructured.Unstructured).DeepCopy()
}

// stands is the stored object of the same kind and name as like.
func (c *managedCluster) stands(like *unstructured.Unstructured) *unstructured.Unstructured {
	c.t.Helper()
	obj := c.live(kubetest.GVR(like), like.GetName())
	require.NotNil(c.t, obj, "%s/%s stands in the cluster", like.GetKind(), like.GetName())
	return obj
}

// applyAs is a forced server-side apply by another program than the command
// under test.
func (c *managedCluster) applyAs(manager string, objs ...*unstructured.Unstructured) {
	c.t.Helper()
	for _, obj := range objs {
		_, err := c.apply(obj, manager, true, false)
		require.NoError(c.t, err)
	}
}

// editAs changes the stored object of the same kind and name as like, as
// kubectl edit does.
func (c *managedCluster) editAs(manager string, like *unstructured.Unstructured, edit func(obj *unstructured.Unstructured)) {
	c.t.Helper()
	obj := c.stands(like)
	edit(obj)
	_, err := c.update(obj, manager, false)
	require.NoError(c.t, err)
}

// storedOf is the writes, dry runs left out, that reached managedResources.
func (c *managedCluster) storedOf() []string {
	var out []string
	for _, a := range c.dyn.Actions() {
		patch, ok := a.(k8stesting.PatchActionImpl)
		if !ok || isDryRun(a) {
			continue
		}
		for _, resource := range managedResources {
			if patch.GetResource().Resource == resource {
				out = append(out, string(patch.GetPatchType())+" "+resource+" "+patch.GetName())
			}
		}
	}
	return out
}

// setPortDefaults fills in the protocol, as the API server does.
func setPortDefaults(obj *unstructured.Unstructured) {
	for _, list := range portLists(obj) {
		for _, p := range list.ports {
			if port := p.(map[string]any); port["protocol"] == nil {
				port["protocol"] = "TCP"
			}
		}
	}
}

// mistakesOf is what the API server's validation says about obj, as far as
// the tests need it: a port name used twice, and a container with no image.
func mistakesOf(obj *unstructured.Unstructured) field.ErrorList {
	var errs field.ErrorList
	for _, list := range portLists(obj) {
		seen := map[any]bool{}
		for i, p := range list.ports {
			name := p.(map[string]any)["name"]
			if seen[name] {
				errs = append(errs, field.Duplicate(list.path.Index(i).Child("name"), name))
			}
			seen[name] = true
		}
	}
	for i, container := range containersOf(obj) {
		if container.(map[string]any)["image"] == nil {
			errs = append(errs, field.Required(containersPath.Index(i).Child("image"), ""))
		}
		env, _ := container.(map[string]any)["env"].([]any)
		for j, e := range env {
			variable := e.(map[string]any)
			if variable["value"] != nil && variable["valueFrom"] != nil {
				errs = append(errs, field.Invalid(containersPath.Index(i).Child("env").Index(j).Child("valueFrom"), "",
					"may not be specified when `value` is not empty"))
			}
		}
	}
	return errs
}

var containersPath = field.NewPath("spec", "template", "spec", "containers")

type portList struct {
	path  *field.Path
	ports []any
}

func portLists(obj *unstructured.Unstructured) []portList {
	if obj.GetKind() == "Service" {
		return []portList{{field.NewPath("spec", "ports"), portsOf(obj)}}
	}
	var out []portList
	for i, container := range containersOf(obj) {
		ports, _ := container.(map[string]any)["ports"].([]any)
		out = append(out, portList{containersPath.Index(i).Child("ports"), ports})
	}
	return out
}

func containersOf(obj *unstructured.Unstructured) []any {
	template, _ := specOf(obj)["template"].(map[string]any)
	pod, _ := template["spec"].(map[string]any)
	containers, _ := pod["containers"].([]any)
	return containers
}

func specOf(obj *unstructured.Unstructured) map[string]any {
	spec, _ := obj.Object["spec"].(map[string]any)
	return spec
}

// portsOf is the ports of a Service, or of the first container.
func portsOf(obj *unstructured.Unstructured) []any {
	holder := specOf(obj)
	if obj.GetKind() != "Service" {
		holder = containersOf(obj)[0].(map[string]any)
	}
	ports, _ := holder["ports"].([]any)
	return ports
}

// fieldManager is the API server's code for the managed fields of a built-in
// kind.
func fieldManager(gvk schema.GroupVersionKind) (*managedfields.FieldManager, error) {
	return managedfields.NewDefaultFieldManager(applyconfigurations.NewTypeConverter(scheme.Scheme),
		oneVersion{}, oneVersion{}, oneVersion{}, gvk, gvk.GroupVersion(), "", nil)
}

// oneVersion serves each kind at one version, so nothing is converted, and
// store sets the defaults.
type oneVersion struct{}

func (oneVersion) Convert(_, _, _ any) error { return errors.New("no conversion") }

func (oneVersion) ConvertToVersion(in runtime.Object, _ runtime.GroupVersioner) (runtime.Object, error) {
	return in, nil
}

func (oneVersion) ConvertFieldLabel(_ schema.GroupVersionKind, _, _ string) (label, value string, err error) {
	return "", "", errors.New("no field labels")
}

func (oneVersion) Default(runtime.Object) {}

func (oneVersion) New(gvk schema.GroupVersionKind) (runtime.Object, error) {
	obj := &unstructured.Unstructured{Object: map[string]any{}}
	obj.SetGroupVersionKind(gvk)
	return obj, nil
}
