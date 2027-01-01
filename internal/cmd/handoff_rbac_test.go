package cmd

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	authorizationv1 "k8s.io/api/authorization/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	utilyaml "k8s.io/apimachinery/pkg/util/yaml"
	"k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/yaml"
)

const (
	rbacPath         = "/apis/rbac.authorization.k8s.io/v1/"
	editRolePath     = rbacPath + "clusterroles/edit"
	shopAccounts     = "/api/v1/namespaces/shop/serviceaccounts/"
	subjectReviews   = "/apis/authorization.k8s.io/v1/subjectaccessreviews"
	namespaceReviews = "/localsubjectaccessreviews"

	// six are the verbs that the controller needs for each kind of object.
	six = "get,list,watch,create,patch,delete"
)

// account is a ServiceAccount as the subject of a binding.
func account(namespace, name string) rbacv1.Subject {
	return rbacv1.Subject{Kind: rbacv1.ServiceAccountKind, Namespace: namespace, Name: name}
}

var (
	shopApplier = account("shop", "shop-applier")
	// controllerAccount is the ServiceAccount of the controller's pods.
	controllerAccount = account("opm-system", "controller-runner")
)

// may is one rule for each resource, named as kubectl prints it, such as
// "deployments.apps". verbs are separated by commas.
func may(verbs string, resources ...string) []rbacv1.PolicyRule {
	rules := make([]rbacv1.PolicyRule, 0, len(resources))
	for _, r := range resources {
		resource, group, _ := strings.Cut(r, ".")
		rules = append(rules, rbacv1.PolicyRule{
			Verbs: strings.Split(verbs, ","), APIGroups: []string{group}, Resources: []string{resource},
		})
	}
	return rules
}

// mayNamed is may for the objects called names only.
func mayNamed(verbs, resource string, names ...string) []rbacv1.PolicyRule {
	rules := may(verbs, resource)
	rules[0].ResourceNames = names
	return rules
}

// everything are the rules of the ClusterRole cluster-admin.
func everything() []rbacv1.PolicyRule {
	return []rbacv1.PolicyRule{
		{Verbs: []string{"*"}, APIGroups: []string{"*"}, Resources: []string{"*"}},
		{Verbs: []string{"*"}, NonResourceURLs: []string{"*"}},
	}
}

// withRoles are a few roles of the cluster. The verbs of edit stand in several
// rules, as they do in a real cluster.
func (c *shopCluster) withRoles() {
	resources := []string{"deployments.apps", "statefulsets.apps", "services", "configmaps", "secrets", "persistentvolumeclaims"}
	edit := append(may("create,delete,deletecollection,patch,update", resources...), may("get,list,watch", resources...)...)
	c.store(editRolePath, rbacv1.ClusterRole{ObjectMeta: metav1.ObjectMeta{Name: "edit"}, Rules: append(edit, may("get,list,watch", "pods")...)})
	c.store(rbacPath+"clusterroles/system:auth-delegator", rbacv1.ClusterRole{
		ObjectMeta: metav1.ObjectMeta{Name: "system:auth-delegator"},
		Rules:      may("create", "tokenreviews.authentication.k8s.io", "subjectaccessreviews.authorization.k8s.io"),
	})
}

// store puts a typed object into the cluster.
func (c *shopCluster) store(path string, typed any) {
	data, err := json.Marshal(typed)
	assert.NoError(c.t, err)
	obj := object{}
	assert.NoError(c.t, json.Unmarshal(data, &obj))
	c.objects[path] = obj
}

// withAccount puts a ServiceAccount into the cluster.
func (c *shopCluster) withAccount(who rbacv1.Subject) {
	c.store("/api/v1/namespaces/"+who.Namespace+"/serviceaccounts/"+who.Name,
		corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Name: who.Name, Namespace: who.Namespace}})
}

// given is the start of the names of what allow stores for who.
func given(who rbacv1.Subject) string { return "given:" + who.Namespace + ":" + who.Name + ":" }

// allow gives who rules in namespace, and in the whole cluster when that is
// empty.
func (c *shopCluster) allow(who rbacv1.Subject, namespace string, rules ...rbacv1.PolicyRule) {
	c.version++
	name := fmt.Sprintf("%s%d", given(who), c.version)
	meta := metav1.ObjectMeta{Name: name, Namespace: namespace}
	if namespace == "" {
		c.store(rbacPath+"clusterroles/"+name, rbacv1.ClusterRole{ObjectMeta: meta, Rules: rules})
		c.store(rbacPath+"clusterrolebindings/"+name, rbacv1.ClusterRoleBinding{ObjectMeta: meta,
			Subjects: []rbacv1.Subject{who}, RoleRef: rbacv1.RoleRef{Kind: "ClusterRole", Name: name}})
		return
	}
	in := rbacPath + "namespaces/" + namespace + "/"
	c.store(in+"roles/"+name, rbacv1.Role{ObjectMeta: meta, Rules: rules})
	c.store(in+"rolebindings/"+name, rbacv1.RoleBinding{ObjectMeta: meta,
		Subjects: []rbacv1.Subject{who}, RoleRef: rbacv1.RoleRef{Kind: "Role", Name: name}})
}

// forbid takes everything away that allow gave to who.
func (c *shopCluster) forbid(who rbacv1.Subject) {
	for path := range c.objects {
		if strings.Contains(path, given(who)) {
			delete(c.objects, path)
		}
	}
}

// addRole adds a Role or ClusterRole to the app.
func (c *shopCluster) addRole(path, kind string, rules ...rbacv1.PolicyRule) {
	c.addRBAC(path, kind, object{"rules": rules})
}

// addBinding adds a binding to the role called role to the app.
func (c *shopCluster) addBinding(path, kind, roleKind, role string) {
	c.addRBAC(path, kind, object{
		"roleRef":  object{"apiGroup": rbacv1.GroupName, "kind": roleKind, "name": role},
		"subjects": []any{object{"kind": "ServiceAccount", "name": "shop", "namespace": "shop"}},
	})
}

func (c *shopCluster) addRBAC(path, kind string, fields object) {
	obj := rendered(path, "rbac.authorization.k8s.io/v1", kind)
	for name, value := range fields {
		obj[name] = value
	}
	c.addObject(path, clone(c.t, obj))
}

// reviewSubject answers what an account may do, as RBAC does.
func (c *shopCluster) reviewSubject(w http.ResponseWriter, r *http.Request, status int) {
	switch status {
	case 0:
	case cutOff:
		hangUp(w)
		return
	default:
		refuse(w, status, "subjectaccessreviews is forbidden: User \"kim\" cannot create it")
		return
	}
	data, err := io.ReadAll(r.Body)
	assert.NoError(c.t, err)
	decoded, _, err := scheme.Codecs.UniversalDeserializer().Decode(data, nil, nil)
	assert.NoError(c.t, err, "%s", data)
	var spec authorizationv1.SubjectAccessReviewSpec
	kind := "SubjectAccessReview"
	switch review := decoded.(type) {
	case *authorizationv1.SubjectAccessReview:
		spec = review.Spec
	case *authorizationv1.LocalSubjectAccessReview:
		kind, spec = "LocalSubjectAccessReview", review.Spec
		if in := spec.ResourceAttributes; in == nil || !strings.Contains(r.URL.Path, "/namespaces/"+in.Namespace+"/") {
			assert.Fail(c.t, "a local review asks for its own namespace", "%s: %+v", r.URL.Path, spec)
		}
	default:
		assert.Fail(c.t, "no review", "%T", decoded)
	}
	assert.True(c.t, (spec.ResourceAttributes == nil) != (spec.NonResourceAttributes == nil), "a review asks for one thing: %+v", spec)
	assert.True(c.t, strings.HasPrefix(spec.User, "system:serviceaccount:"), "the controller applies as %q", spec.User)
	c.reviews = append(c.reviews, spec)
	answerJSON(w, http.StatusCreated, object{"apiVersion": "authorization.k8s.io/v1", "kind": kind,
		"metadata": object{}, "spec": object{}, "status": object{"allowed": c.holds(&spec)}})
}

func (c *shopCluster) holds(spec *authorizationv1.SubjectAccessReviewSpec) bool {
	return slices.ContainsFunc(c.rulesOf(spec), func(rule rbacv1.PolicyRule) bool {
		if url := spec.NonResourceAttributes; url != nil {
			return has(rule.Verbs, url.Verb) && slices.ContainsFunc(rule.NonResourceURLs, func(allowed string) bool {
				start, open := strings.CutSuffix(allowed, "*")
				return allowed == url.Path || open && strings.HasPrefix(url.Path, start)
			})
		}
		want := spec.ResourceAttributes
		if want == nil {
			return false
		}
		resource := want.Resource
		if want.Subresource != "" {
			resource += "/" + want.Subresource
		}
		return has(rule.Verbs, want.Verb) && has(rule.APIGroups, want.Group) &&
			(has(rule.Resources, resource) || want.Subresource != "" && slices.Contains(rule.Resources, "*/"+want.Subresource)) &&
			(len(rule.ResourceNames) == 0 || slices.Contains(rule.ResourceNames, want.Name))
	})
}

func has(allowed []string, want string) bool {
	return slices.Contains(allowed, "*") || slices.Contains(allowed, want)
}

// rulesOf are the rules of every role that is bound to the subject of spec
// where it asks.
func (c *shopCluster) rulesOf(spec *authorizationv1.SubjectAccessReviewSpec) []rbacv1.PolicyRule {
	prefixes := []string{rbacPath + "clusterrolebindings/"}
	if in := spec.ResourceAttributes; in != nil && in.Namespace != "" {
		prefixes = append(prefixes, rbacPath+"namespaces/"+in.Namespace+"/rolebindings/")
	}
	var rules []rbacv1.PolicyRule
	for path := range c.objects {
		for _, prefix := range prefixes {
			if !strings.HasPrefix(path, prefix) {
				continue
			}
			binding := as[rbacv1.RoleBinding](c, c.objects[path])
			if !slices.ContainsFunc(binding.Subjects, func(s rbacv1.Subject) bool {
				return s.Kind == rbacv1.GroupKind && slices.Contains(spec.Groups, s.Name) ||
					s.Kind == rbacv1.ServiceAccountKind && spec.User == "system:serviceaccount:"+s.Namespace+":"+s.Name
			}) {
				continue
			}
			role := rbacPath + "clusterroles/" + binding.RoleRef.Name
			if binding.RoleRef.Kind == "Role" {
				role = strings.Replace(prefix, "/rolebindings/", "/roles/", 1) + binding.RoleRef.Name
			}
			if c.objects[role] != nil {
				rules = append(rules, as[rbacv1.ClusterRole](c, c.objects[role]).Rules...)
			}
		}
	}
	return rules
}

// as is obj as a Kubernetes type.
func as[T any](c *shopCluster, obj object) T {
	var typed T
	data, err := json.Marshal(obj)
	assert.NoError(c.t, err)
	assert.NoError(c.t, json.Unmarshal(data, &typed))
	return typed
}

// askingFails lets the reviews at the paths with one of suffixes fail, after
// the first answered ones.
func (c *shopCluster) askingFails(failure, answered int, suffixes ...string) {
	c.answer = func(method, path string) int {
		if method != http.MethodPost || !slices.ContainsFunc(suffixes, func(s string) bool { return strings.HasSuffix(path, s) }) {
			return 0
		}
		answered--
		if answered >= 0 {
			return 0
		}
		return failure
	}
}

// reading lets each read of path fail.
func (c *shopCluster) reading(path string, failure int) {
	c.answer = func(method, at string) int {
		if method == http.MethodGet && at == path {
			return failure
		}
		return 0
	}
}

// rightsFile is what the command printed on standard output, by the path of
// each object.
type rightsFile map[string]any

// parseRights reads printed as kubectl does, with no field that Kubernetes
// does not know, and nothing in it but what gives an account rights.
func (c *shopCluster) parseRights(printed string) rightsFile {
	c.t.Helper()
	file := rightsFile{}
	reader := utilyaml.NewYAMLReader(bufio.NewReader(strings.NewReader(printed)))
	for {
		doc, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return file
		}
		require.NoError(c.t, err)
		if strings.TrimSpace(strings.Trim(strings.TrimSpace(string(doc)), "-")) == "" {
			continue
		}
		var is metav1.TypeMeta
		require.NoError(c.t, yaml.Unmarshal(doc, &is), "%s", doc)
		version := "rbac.authorization.k8s.io/v1"
		var typed metav1.Object
		var resource string
		var subjects []rbacv1.Subject
		switch is.Kind {
		case "ServiceAccount":
			version = "v1"
			typed, resource = &corev1.ServiceAccount{}, "serviceaccounts"
		case "Role":
			typed, resource = &rbacv1.Role{}, "roles"
		case "ClusterRole":
			typed, resource = &rbacv1.ClusterRole{}, "clusterroles"
		case "RoleBinding":
			typed, resource = &rbacv1.RoleBinding{}, "rolebindings"
		case "ClusterRoleBinding":
			typed, resource = &rbacv1.ClusterRoleBinding{}, "clusterrolebindings"
		default:
			require.Fail(c.t, "not for kubectl apply, or no right", "%s", doc)
		}
		require.NoError(c.t, yaml.UnmarshalStrict(doc, typed), "%s", doc)
		assert.Equal(c.t, version, is.APIVersion, "%s", doc)
		switch binding := typed.(type) {
		case *rbacv1.RoleBinding:
			assert.Equal(c.t, rbacv1.GroupName, binding.RoleRef.APIGroup)
			subjects = binding.Subjects
		case *rbacv1.ClusterRoleBinding:
			assert.Equal(c.t, rbacv1.GroupName, binding.RoleRef.APIGroup)
			subjects = binding.Subjects
		}
		for _, s := range subjects {
			assert.Equal(c.t, account(s.Namespace, s.Name), s)
			assert.NotEmpty(c.t, s.Namespace, "%s", doc)
		}
		path := "/api/v1/"
		if version != "v1" {
			path = rbacPath
		}
		clusterWide := strings.HasPrefix(is.Kind, "Cluster")
		assert.Equal(c.t, clusterWide, typed.GetNamespace() == "", "the namespace of a %s: %s", is.Kind, doc)
		if !clusterWide {
			path += "namespaces/" + typed.GetNamespace() + "/"
		}
		path += resource + "/" + typed.GetName()
		assert.NotContains(c.t, file, path, "printed twice")
		file[path] = typed
	}
}

// kubectlApply puts file into the cluster. A role gets the rules of the file in
// place of its own, and a binding cannot change its role.
func (c *shopCluster) kubectlApply(file rightsFile) {
	c.t.Helper()
	for path, typed := range file {
		before := c.objects[path]
		c.store(path, typed)
		if before != nil && before["roleRef"] != nil {
			assert.Equal(c.t, before["roleRef"], c.objects[path]["roleRef"], "roleRef cannot change: %s", path)
		}
	}
}

// names are the objects of the file, as "RoleBinding shop/shop-applier-edit".
func (f rightsFile) names() []string {
	names := make([]string, 0, len(f))
	for _, typed := range f {
		obj, ok := typed.(metav1.Object)
		if !ok {
			continue
		}
		name := obj.GetName()
		if obj.GetNamespace() != "" {
			name = obj.GetNamespace() + "/" + name
		}
		names = append(names, strings.TrimPrefix(fmt.Sprintf("%T ", typed), "*v1.")+name)
	}
	return names
}

// rights are what the roles of the file grant, one for each verb, in the form
// of eachOf.
func (f rightsFile) rights() []string {
	all := make([]string, 0, len(f))
	for _, typed := range f {
		var rules []rbacv1.PolicyRule
		switch role := typed.(type) {
		case *rbacv1.Role:
			rules = role.Rules
		case *rbacv1.ClusterRole:
			rules = role.Rules
		}
		all = append(all, eachOf(rules...)...)
	}
	return all
}

// eachOf are the single rights of rules, such as "get deployments.apps" and
// "bind clusterroles.rbac.authorization.k8s.io view".
func eachOf(rules ...rbacv1.PolicyRule) []string {
	all := make([]string, 0, len(rules))
	for _, rule := range rules {
		var on []string
		for _, group := range rule.APIGroups {
			for _, resource := range rule.Resources {
				if group != "" {
					resource += "." + group
				}
				if len(rule.ResourceNames) == 0 {
					on = append(on, resource)
				}
				for _, name := range rule.ResourceNames {
					on = append(on, resource+" "+name)
				}
			}
		}
		for _, verb := range rule.Verbs {
			for _, what := range append(on, rule.NonResourceURLs...) {
				if right := verb + " " + what; !slices.Contains(all, right) {
					all = append(all, right)
				}
			}
		}
	}
	return all
}
