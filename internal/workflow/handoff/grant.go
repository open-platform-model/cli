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
	"sigs.k8s.io/yaml"

	"github.com/open-platform-model/cli/internal/kubernetes"
)

// editRole is the ClusterRole that Kubernetes brings for who works in a
// namespace. Clusters extend it.
const editRole = "edit"

// document is one object of the YAML.
type document map[string]any

// yaml is what gives the account the missing rights: in each namespace the
// ClusterRole edit where that helps, and a role with what edit lacks. That
// role holds all that the app needs beside edit, not only what is missing:
// kubectl apply replaces the rules of a role, and an earlier YAML may have
// given the others.
// It is empty when nothing is known to be missing.
func (r *rightsCheck) yaml(ctx context.Context, withAccount bool) (string, error) {
	if !withAccount && len(r.lacks)+len(r.unused)+len(r.roles) == 0 {
		return "", nil
	}
	var docs []document
	if withAccount {
		docs = append(docs, document{
			"apiVersion": "v1", "kind": "ServiceAccount",
			"metadata": map[string]any{"name": r.who.Name, "namespace": r.who.Namespace},
		})
	}
	if len(r.missing) > 0 {
		edit, err := r.readEdit(ctx)
		if err != nil {
			return "", err
		}
		for _, namespace := range namespacesOf(r.missing) {
			docs = append(docs, r.grant(namespace, edit)...)
		}
	}
	parts := make([]string, 0, len(docs))
	for _, doc := range docs {
		text, err := yaml.Marshal(doc)
		if err != nil {
			return "", fmt.Errorf("writing the rights as YAML: %w", err)
		}
		parts = append(parts, string(text))
	}
	return strings.Join(parts, "---\n"), nil
}

// editRules are the rules of the ClusterRole edit. seen is false when the
// caller may not read it, and there when the cluster may have it.
type editRules struct {
	rules       []rbacv1.PolicyRule
	seen, there bool
}

func (e editRules) gives(right kubernetes.Right) bool {
	return e.seen && kubernetes.Gives(e.rules, right)
}

func (r *rightsCheck) readEdit(ctx context.Context) (editRules, error) {
	role, err := r.req.Client.Clientset.RbacV1().ClusterRoles().Get(ctx, editRole, metav1.GetOptions{})
	switch {
	case apierrors.IsNotFound(err):
		return editRules{}, nil
	case apierrors.IsForbidden(err):
		return editRules{there: true}, nil
	case err != nil:
		return editRules{}, fmt.Errorf("reading ClusterRole/%s: %w", editRole, err)
	}
	return editRules{rules: role.Rules, seen: true, there: true}, nil
}

// grant gives the account the rights of one namespace, or of the whole cluster
// when it is empty.
func (r *rightsCheck) grant(namespace string, edit editRules) []document {
	in := func(rights []kubernetes.Right) (beside []kubernetes.Right, all int) {
		for _, right := range rights {
			if right.Namespace != namespace {
				continue
			}
			all++
			if namespace == "" || !edit.gives(right) {
				beside = append(beside, right)
			}
		}
		return beside, all
	}
	beside, _ := in(r.needed)
	lacking, all := in(r.missing)
	var docs []document
	if namespace != "" && edit.there && (!edit.seen || len(lacking) < all) {
		docs = append(docs, r.binding(namespace, r.editName(namespace), kindClusterRole, editRole))
	}
	if len(lacking) == 0 {
		return docs
	}
	kind, metadata, name := kindClusterRole, map[string]any{}, r.roleName()
	if namespace != "" {
		kind = kindRole
		metadata["namespace"] = namespace
	}
	metadata["name"] = name
	return append(docs,
		document{"apiVersion": rbacv1.SchemeGroupVersion.String(), "kind": kind, "metadata": metadata, "rules": rulesFor(beside)},
		r.binding(namespace, name, kind, name))
}

func (r *rightsCheck) binding(namespace, name, roleKind, role string) document {
	kind, metadata := "ClusterRoleBinding", map[string]any{"name": name}
	if namespace != "" {
		kind = "RoleBinding"
		metadata["namespace"] = namespace
	}
	return document{
		"apiVersion": rbacv1.SchemeGroupVersion.String(), "kind": kind, "metadata": metadata,
		"roleRef":  map[string]any{"apiGroup": rbacv1.GroupName, "kind": roleKind, "name": role},
		"subjects": []any{map[string]any{"kind": "ServiceAccount", "name": r.who.Name, "namespace": r.who.Namespace}},
	}
}

// accountName tells the controller's own account from one of the namespace.
func (r *rightsCheck) accountName() string {
	if r.who.Namespace == r.req.Record.Namespace {
		return r.who.Name
	}
	return r.who.Namespace + ":" + r.who.Name
}

// editName is the name of the binding of edit, the same for each instance of
// the account.
func (r *rightsCheck) editName(namespace string) string {
	name := r.accountName() + "-edit"
	if namespace != r.req.Record.Namespace {
		return r.req.Record.Namespace + ":" + name
	}
	return name
}

// roleName is a name that no other instance has: the name of a namespace, an
// account or an instance holds no colon.
func (r *rightsCheck) roleName() string {
	return strings.Join([]string{r.req.Record.Namespace, r.accountName(), r.req.Record.Name}, ":")
}

func namespacesOf(rights []kubernetes.Right) []string {
	all := make([]string, 0, len(rights))
	for _, right := range rights {
		all = append(all, right.Namespace)
	}
	slices.Sort(all)
	return slices.Compact(all)
}

// rulesFor writes rights as rules: first the verbs of one resource together,
// then the resources of one group with the same verbs.
func rulesFor(rights []kubernetes.Right) []any {
	type object struct{ group, resource, name, url string }
	verbs := map[object][]string{}
	for _, r := range rights {
		o := object{r.Group, r.Resource, r.Name, r.NonResourceURL}
		if r.Subresource != "" {
			o.resource += "/" + r.Subresource
		}
		verbs[o] = append(verbs[o], r.Verb)
	}
	type rule struct {
		group, name, verbs string
		urls               bool
	}
	members := map[rule][]string{}
	for o, v := range verbs {
		k := rule{group: o.group, name: o.name, verbs: strings.Join(inOrder(v), " "), urls: o.url != ""}
		members[k] = append(members[k], cmp.Or(o.url, o.resource))
	}
	keys := make([]rule, 0, len(members))
	for k := range members {
		slices.Sort(members[k])
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b rule) int {
		return cmp.Or(cmp.Compare(a.group, b.group), slices.Compare(members[a], members[b]), cmp.Compare(a.name, b.name), cmp.Compare(a.verbs, b.verbs))
	})
	rules := make([]any, 0, len(keys))
	for _, k := range keys {
		out := map[string]any{"verbs": strings.Fields(k.verbs)}
		if k.urls {
			out["nonResourceURLs"] = members[k]
		} else {
			out["apiGroups"], out["resources"] = []string{k.group}, members[k]
			if k.name != "" {
				out["resourceNames"] = []string{k.name}
			}
		}
		rules = append(rules, out)
	}
	return rules
}
