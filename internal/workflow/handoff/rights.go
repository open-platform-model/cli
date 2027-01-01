package handoff

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/open-platform-model/cli/internal/cmdutil"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/workflow/render"
)

// objectVerbs are what the controller does with each kind of object of an app.
var objectVerbs = []string{"get", "list", "watch", "create", "patch", "delete"}

const (
	kindClusterRole = "ClusterRole"
	kindRole        = "Role"
)

// roleResources are the resources of the two kinds of roles.
var roleResources = map[string]string{kindRole: "roles", kindClusterRole: "clusterroles"}

// needs are the rights that the controller needs for an app.
type needs struct {
	objects []objectNeed
	roles   []roleNeed
	binds   []bindNeed
}

// objectNeed is a verb on a kind of object in one namespace.
type objectNeed struct {
	kubernetes.Right
	// unused says that the controller does not use it for this app now.
	unused bool
	// names are the objects that a right by name has to reach. Empty where
	// Kubernetes cannot limit the verb to names.
	names []string
}

func (n *objectNeed) byName() []kubernetes.Right {
	rights := make([]kubernetes.Right, 0, len(n.names))
	for _, name := range n.names {
		r := n.Right
		r.Name = name
		rights = append(rights, r)
	}
	return rights
}

// roleRef names a role. Namespace is the one of a Role, and the one of the
// binding for a ClusterRole that a RoleBinding names.
type roleRef struct{ kind, namespace, name string }

func (r roleRef) right(verb string) kubernetes.Right {
	return kubernetes.Right{Verb: verb, Group: rbacv1.GroupName, Resource: roleResources[r.kind], Namespace: r.namespace, Name: r.name}
}

// roleNeed is a role that the app brings. Kubernetes lets nobody write one
// with rights that they do not hold, unless they may escalate it.
type roleNeed struct {
	roleRef
	rights []kubernetes.Right
	// aggregated says that the cluster fills in the rights.
	aggregated bool
}

// bindNeed is a role that the app binds. Who binds it holds its rights, or may
// bind it.
type bindNeed struct{ roleRef }

// rights checks that the account that the controller will use has the rights
// for the app, and hands out the YAML that gives what is missing.
func (c *checks) rights(ctx context.Context, result *render.Result) {
	if ctx.Err() != nil {
		return
	}
	who, named, known := c.account()
	if !known {
		return
	}
	found := &rightsCheck{checks: c, who: who}
	if err := found.run(ctx, result, named); err != nil && ctx.Err() == nil {
		c.noAnswer(cmdutil.ExitCodeFromK8sError(err), "could not find out what "+who.Name+" may do", err.Error())
	}
}

// account is the one that the controller will use for the app. named says that
// it is an account of the namespace, and not the controller's own.
func (c *checks) account() (who kubernetes.Subject, named, known bool) {
	const recommend = "An account of its own is safer for each app: create one and name it with --service-account"
	rec := c.req.Record
	for _, name := range []string{c.req.ServiceAccount, rec.ServiceAccountName} {
		if name != "" {
			return kubernetes.Subject{Namespace: rec.Namespace, Name: name}, true, true
		}
	}
	switch run := c.controller; {
	case run.DefaultAccount != "":
		c.warn(fmt.Sprintf("no account is named, so the controller uses its default one: %s in namespace %s", run.DefaultAccount, rec.Namespace), recommend)
		return kubernetes.Subject{Namespace: rec.Namespace, Name: run.DefaultAccount}, true, true
	case run.Account != "":
		c.warn(fmt.Sprintf("no account is named, so the controller uses its own: %s in namespace %s", run.Account, run.Namespace), recommend)
		return kubernetes.Subject{Namespace: run.Namespace, Name: run.Account}, false, true
	case run.Unseen:
		c.warn("no account is named, and you may not see which one the controller uses, so its rights were not checked", recommend)
	}
	return kubernetes.Subject{}, false, false
}

// rightsCheck compares what an account may do with what an app needs.
type rightsCheck struct {
	*checks
	who  kubernetes.Subject
	held *kubernetes.Holdings
	// needed are all rights for the YAML, and missing those of them that the
	// account lacks or that nobody could ask about.
	needed, missing []kubernetes.Right
	// lacks are the rights that stop the move, and unused those that do not.
	lacks, unused []kubernetes.Right
	// holds are the roles of the app whose rights the account holds, or gets
	// with the YAML.
	holds []roleRef
	// roles are lines about roles, and unasked the namespaces where the
	// caller may not ask, empty for the whole cluster.
	roles, unasked []string
}

func (r *rightsCheck) run(ctx context.Context, result *render.Result, named bool) error {
	needs, err := r.needs(ctx, result)
	if err != nil {
		return err
	}
	exists, err := r.exists(ctx, named)
	if err != nil {
		return err
	}
	if r.held, err = kubernetes.NewHoldings(ctx, r.req.Client, r.who); err != nil {
		return err
	}
	if err := r.ask(ctx, needs); err != nil {
		return err
	}
	if err := r.judge(ctx, needs); err != nil {
		return err
	}
	docs, err := r.yaml(ctx, !exists)
	if err != nil {
		return err
	}
	r.report(exists)
	if docs != "" {
		r.req.Rights(docs)
	}
	return nil
}

// judge sorts the answers into what is missing and what follows from it.
func (r *rightsCheck) judge(ctx context.Context, needs needs) error {
	for i := range needs.objects {
		r.object(&needs.objects[i])
	}
	for _, need := range needs.roles {
		r.role(need)
	}
	for _, need := range needs.binds {
		if err := r.bind(ctx, need); err != nil {
			return err
		}
	}
	return ctx.Err()
}

// exists reports whether the account is there. Who may not read it gets a
// warning.
func (r *rightsCheck) exists(ctx context.Context, named bool) (bool, error) {
	if !named {
		return true, nil
	}
	_, err := r.req.Client.Clientset.CoreV1().ServiceAccounts(r.who.Namespace).Get(ctx, r.who.Name, metav1.GetOptions{})
	switch {
	case apierrors.IsNotFound(err):
		return false, nil
	case apierrors.IsForbidden(err):
		r.warn(fmt.Sprintf("could not see whether the ServiceAccount %s exists, because you may not read it", r.who.Name))
		return true, nil
	case err != nil:
		return false, fmt.Errorf("reading ServiceAccount %s/%s: %w", r.who.Namespace, r.who.Name, err)
	}
	return true, nil
}

// needs lists the rights for the objects that the controller will apply as the
// account, and for those that it will delete.
func (r *rightsCheck) needs(ctx context.Context, result *render.Result) (needs, error) {
	var n needs
	deletes := r.req.Record.SpecPrune == nil || *r.req.Record.SpecPrune
	own := map[roleRef]bool{}
	for _, obj := range result.Resources {
		gvk := obj.GroupVersionKind()
		if inventory.IsRegistration(gvk.Group, gvk.Kind) {
			continue
		}
		if err := r.addObject(ctx, &n, result.Resources, obj, objectVerbs, deletes); err != nil {
			return needs{}, err
		}
		if gvk.Group != rbacv1.GroupName || roleResources[gvk.Kind] == "" {
			continue
		}
		var role rbacv1.ClusterRole
		if err := runtime.DefaultUnstructuredConverter.FromUnstructured(obj.Object, &role); err != nil {
			return needs{}, fmt.Errorf("reading %s/%s: %w", gvk.Kind, obj.GetName(), err)
		}
		need := roleNeed{
			roleRef:    roleRef{kind: gvk.Kind, namespace: obj.GetNamespace(), name: obj.GetName()},
			rights:     kubernetes.RightsOf(role.Rules, obj.GetNamespace()),
			aggregated: role.AggregationRule != nil,
		}
		own[need.roleRef] = true
		n.roles = append(n.roles, need)
	}
	for _, obj := range result.Resources {
		ref, ok := bound(obj)
		if ok && !slices.Contains(n.binds, bindNeed{ref}) {
			n.binds = append(n.binds, bindNeed{ref})
		}
	}
	for _, obj := range r.deletes {
		if err := r.addObject(ctx, &n, result.Resources, obj, []string{"get", "delete"}, true); err != nil {
			return needs{}, err
		}
	}
	return n, nil
}

// bound is the role that obj binds, when it is a binding.
func bound(obj *unstructured.Unstructured) (roleRef, bool) {
	gvk := obj.GroupVersionKind()
	if gvk.Group != rbacv1.GroupName || (gvk.Kind != "RoleBinding" && gvk.Kind != "ClusterRoleBinding") {
		return roleRef{}, false
	}
	kind, _, _ := unstructured.NestedString(obj.Object, "roleRef", "kind") //nolint:errcheck // another type names no role
	name, _, _ := unstructured.NestedString(obj.Object, "roleRef", "name") //nolint:errcheck // another type names no role
	return roleRef{kind: kind, namespace: obj.GetNamespace(), name: name}, roleResources[kind] != "" && name != ""
}

// addObject adds the verbs on the kind of obj. deletes says that the
// controller deletes objects of the app.
func (r *rightsCheck) addObject(ctx context.Context, n *needs, all []*unstructured.Unstructured, obj *unstructured.Unstructured, verbs []string, deletes bool) error {
	resource, found, err := r.resourceOf(ctx, all, obj)
	if err != nil || !found {
		return err
	}
	for _, verb := range verbs {
		right := kubernetes.Right{Verb: verb, Group: resource.Group, Resource: resource.Resource, Namespace: obj.GetNamespace()}
		i := slices.IndexFunc(n.objects, func(have objectNeed) bool { return have.Right == right })
		if i < 0 {
			i = len(n.objects)
			n.objects = append(n.objects, objectNeed{Right: right, unused: true})
		}
		need := &n.objects[i]
		switch verb {
		case "list", "watch":
		case "delete":
			need.unused = need.unused && !deletes
		default:
			need.unused = false
		}
		if verb == "get" || verb == "patch" || verb == "delete" {
			need.names = append(need.names, obj.GetName())
		}
	}
	return nil
}

// resourceOf is the resource that serves the kind of obj: from the cluster, or
// from the CustomResourceDefinition that the app brings. found is false when
// neither has it; the comparison names such an object.
func (r *rightsCheck) resourceOf(ctx context.Context, all []*unstructured.Unstructured, obj *unstructured.Unstructured) (resource schema.GroupResource, found bool, err error) {
	gvk := obj.GroupVersionKind()
	gvr, err := r.req.Client.ResourceFor(ctx, gvk)
	if err == nil {
		return gvr.GroupResource(), true, nil
	}
	if !kubernetes.IsKindNotServed(err) {
		return schema.GroupResource{}, false, err
	}
	for _, crd := range all {
		if crd.GetKind() != "CustomResourceDefinition" {
			continue
		}
		text := func(path ...string) string {
			s, _, _ := unstructured.NestedString(crd.Object, path...) //nolint:errcheck // another type names no kind
			return s
		}
		if text("spec", "group") == gvk.Group && text("spec", "names", "kind") == gvk.Kind {
			return schema.GroupResource{Group: gvk.Group, Resource: text("spec", "names", "plural")}, true, nil
		}
	}
	return schema.GroupResource{}, false, nil
}

// ask asks the cluster about all rights at once, and then about the names
// where the answer was no.
func (r *rightsCheck) ask(ctx context.Context, n needs) error {
	var rights []kubernetes.Right
	for i := range n.objects {
		need := &n.objects[i]
		rights = append(rights, need.Right)
	}
	for _, need := range n.roles {
		rights = append(append(rights, need.right("escalate")), need.rights...)
	}
	for _, need := range n.binds {
		rights = append(rights, need.right("bind"))
	}
	if err := r.held.Learn(ctx, rights...); err != nil {
		return err
	}
	var byName []kubernetes.Right
	for i := range n.objects {
		need := &n.objects[i]
		if r.held.Of(need.Right) == kubernetes.RightDenied {
			byName = append(byName, need.byName()...)
		}
	}
	return r.held.Learn(ctx, byName...)
}

// holding is what is known of several rights together.
func (r *rightsCheck) holding(rights []kubernetes.Right) kubernetes.Holding {
	worst := kubernetes.RightHeld
	for _, right := range rights {
		switch r.held.Of(right) {
		case kubernetes.RightDenied:
			return kubernetes.RightDenied
		case kubernetes.RightUnknown:
			worst = kubernetes.RightUnknown
		case kubernetes.RightHeld:
		}
	}
	return worst
}

// wants adds rights that the YAML may have to hold.
func (r *rightsCheck) wants(rights ...kubernetes.Right) {
	r.needed = append(r.needed, rights...)
	for _, right := range rights {
		switch r.held.Of(right) {
		case kubernetes.RightUnknown:
			r.missing = append(r.missing, right)
			if !slices.Contains(r.unasked, right.Namespace) {
				r.unasked = append(r.unasked, right.Namespace)
			}
		case kubernetes.RightDenied:
			r.missing = append(r.missing, right)
		case kubernetes.RightHeld:
		}
	}
}

func (r *rightsCheck) object(need *objectNeed) {
	held := r.held.Of(need.Right)
	if held == kubernetes.RightDenied && len(need.names) > 0 && r.holding(need.byName()) == kubernetes.RightHeld {
		r.needed = append(r.needed, need.byName()...)
		return
	}
	r.wants(need.Right)
	switch {
	case held != kubernetes.RightDenied:
	case need.unused:
		r.unused = append(r.unused, need.Right)
	default:
		r.lacks = append(r.lacks, need.Right)
	}
}

func (r *rightsCheck) role(need roleNeed) {
	escalate := need.right("escalate")
	if need.aggregated {
		r.wants(escalate)
		if r.held.Of(escalate) == kubernetes.RightDenied {
			r.roles = append(r.roles, fmt.Sprintf("%s/%s takes its rights from other roles, and only an account that may escalate it can write it", need.kind, need.name))
		}
		return
	}
	held := r.holding(need.rights)
	if held != kubernetes.RightHeld && r.held.Of(escalate) == kubernetes.RightHeld {
		return
	}
	r.holds = append(r.holds, need.roleRef)
	r.wants(need.rights...)
	if held == kubernetes.RightDenied {
		r.roles = append(r.roles, fmt.Sprintf("%s/%s grants what %s does not hold: %s", need.kind, need.name, r.who.Name, r.lackedIn(need.rights)))
	}
}

// lackedIn names the resources of those rights that the account lacks.
func (r *rightsCheck) lackedIn(rights []kubernetes.Right) string {
	const most = 5
	var names []string
	for _, right := range rights {
		if r.held.Of(right) != kubernetes.RightDenied {
			continue
		}
		name := right.NonResourceURL
		if name == "" {
			name = resourceName(right)
		}
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	if more := len(names) - most; more > 0 {
		return fmt.Sprintf("%s and %d more", strings.Join(names[:most], ", "), more)
	}
	return strings.Join(names, ", ")
}

// resourceName is the resource as kubectl writes it, such as
// deployments.apps or pods/log.
func resourceName(right kubernetes.Right) string {
	name := right.Resource
	if right.Subresource != "" {
		name += "/" + right.Subresource
	}
	return schema.GroupResource{Group: right.Group, Resource: name}.String()
}

func (r *rightsCheck) bind(ctx context.Context, need bindNeed) error {
	of := need.roleRef
	if of.kind == kindClusterRole {
		of.namespace = ""
	}
	if slices.Contains(r.holds, of) {
		return nil
	}
	right := need.right("bind")
	if r.held.Of(right) == kubernetes.RightDenied {
		rules, err := r.rulesOf(ctx, of)
		if err != nil {
			return err
		}
		rights := kubernetes.RightsOf(rules, need.namespace)
		if err := r.held.Learn(ctx, rights...); err != nil {
			return err
		}
		if len(rights) > 0 && r.holding(rights) == kubernetes.RightHeld {
			return nil
		}
		r.roles = append(r.roles, fmt.Sprintf("%s/%s is bound by the app, and %s may not bind it", need.kind, need.name, r.who.Name))
	}
	r.wants(right)
	return nil
}

// rulesOf reads a role of the cluster. It is empty for one that is not there
// or that the caller may not read.
func (r *rightsCheck) rulesOf(ctx context.Context, ref roleRef) ([]rbacv1.PolicyRule, error) {
	api := r.req.Client.Clientset.RbacV1()
	var rules []rbacv1.PolicyRule
	var err error
	if ref.kind == kindRole {
		var role *rbacv1.Role
		if role, err = api.Roles(ref.namespace).Get(ctx, ref.name, metav1.GetOptions{}); err == nil {
			rules = role.Rules
		}
	} else {
		var role *rbacv1.ClusterRole
		if role, err = api.ClusterRoles().Get(ctx, ref.name, metav1.GetOptions{}); err == nil {
			rules = role.Rules
		}
	}
	if err != nil && !apierrors.IsNotFound(err) && !apierrors.IsForbidden(err) {
		return nil, fmt.Errorf("reading %s/%s: %w", ref.kind, ref.name, err)
	}
	return rules, nil
}

// report prints what the check found.
func (r *rightsCheck) report(exists bool) {
	const repair = "The YAML on standard output gives them. Apply it with kubectl, then repeat the command"
	if !exists {
		r.refuse(fmt.Sprintf("the ServiceAccount %s does not exist in namespace %s", r.who.Name, r.who.Namespace),
			"The YAML on standard output creates it. Apply it with kubectl, then repeat the command")
	}
	switch {
	case len(r.lacks) > 0 || len(r.roles) > 0:
		lines := describeRights(append(slices.Clone(r.lacks), r.unused...))
		if len(r.roles) > 0 {
			lines = append(append(lines, r.roles...), "Kubernetes refuses a role, or its binding, from an account that does not hold its rights")
		}
		r.refuse(r.who.Name+" lacks rights that the controller needs", append(lines, repair)...)
	case len(r.unused) > 0:
		r.warn(r.who.Name+" lacks rights that the controller does not use for this app yet",
			append(describeRights(r.unused), "The YAML on standard output gives them")...)
	case len(r.unasked) == 0:
		r.pass(r.who.Name + " may change all objects of the app")
	}
	if len(r.unasked) > 0 {
		where := make([]string, 0, len(r.unasked))
		for _, namespace := range slices.Sorted(slices.Values(r.unasked)) {
			where = append(where, place(namespace))
		}
		r.warn(fmt.Sprintf("you may not ask what %s may do %s, so its rights there were not checked", r.who.Name, strings.Join(where, " and ")),
			"When it lacks one, the move fails and is taken back")
	}
}

func place(namespace string) string {
	if namespace == "" {
		return "in the whole cluster"
	}
	return "in namespace " + namespace
}

// describeRights puts the resources with the same verbs into one line.
func describeRights(rights []kubernetes.Right) []string {
	type key struct{ namespace, resource string }
	var order []key
	verbs := map[key][]string{}
	for _, r := range rights {
		k := key{r.Namespace, resourceName(r)}
		if verbs[k] == nil {
			order = append(order, k)
		}
		verbs[k] = append(verbs[k], r.Verb)
	}
	var lines []string
	done := map[key]bool{}
	for _, k := range order {
		if done[k] {
			continue
		}
		var names []string
		for _, other := range order {
			if other.namespace == k.namespace && sameVerbs(verbs[other], verbs[k]) {
				done[other] = true
				names = append(names, other.resource)
			}
		}
		lines = append(lines, fmt.Sprintf("%s %s: %s", strings.Join(names, ", "), place(k.namespace), strings.Join(inOrder(verbs[k]), ", ")))
	}
	return lines
}

func sameVerbs(a, b []string) bool { return slices.Equal(inOrder(a), inOrder(b)) }

// inOrder sorts verbs as objectVerbs, and others after them.
func inOrder(verbs []string) []string {
	rank := func(verb string) int {
		if i := slices.Index(objectVerbs, verb); i >= 0 {
			return i
		}
		return len(objectVerbs)
	}
	sorted := slices.SortedFunc(slices.Values(verbs), func(a, b string) int {
		return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(a, b))
	})
	return slices.Compact(sorted)
}
