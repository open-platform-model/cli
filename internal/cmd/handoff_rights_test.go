package cmd

import (
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	rbacv1 "k8s.io/api/rbac/v1"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
)

const (
	shopRoles    = rbacPath + "namespaces/shop/roles/"
	shopBindings = rbacPath + "namespaces/shop/rolebindings/"
	shopCRD      = "/apis/apiextensions.k8s.io/v1/customresourcedefinitions/carts.example.com"

	deployments  = "deployments.apps"
	roles        = "roles.rbac.authorization.k8s.io"
	roleBindings = "rolebindings.rbac.authorization.k8s.io"
	clusterRoles = "clusterroles.rbac.authorization.k8s.io"
	// clusterBindings binds a role in the whole cluster.
	clusterBindings = "clusterrolebindings.rbac.authorization.k8s.io"
	definitions     = "customresourcedefinitions.apiextensions.k8s.io"

	editBinding = "RoleBinding shop/shop-applier-edit"
	// secondRole is the name of what edit lacks for shop.
	secondRole = "shop:shop-applier:shop"
)

// withoutAccount is the move to the controller that names no account.
var withoutAccount = []string{"--to", "controller", "--timeout", "30s"}

// newRightsCluster is a shop that runs as its module says, with an account
// shop-applier that may do nothing. The move ends well when it begins.
func newRightsCluster(t *testing.T) *shopCluster {
	t.Helper()
	c := newShopCluster(t, inventory.OwnerCLI)
	c.forbid(shopApplier)
	c.controller = then(c.applied)
	return c
}

// handoffRights runs `opm instance handoff shop -n shop` with args and reads
// what it printed on standard output.
func (c *shopCluster) handoffRights(args ...string) (code int, file rightsFile, said string) {
	c.t.Helper()
	code, printed, said := c.run(append([]string{"instance", "handoff", "shop", "-n", "shop"}, args...)...)
	return code, c.parseRights(printed), said
}

// refusedRights runs a move that a missing right stops, and returns its YAML.
func (c *shopCluster) refusedRights(args ...string) (file rightsFile, said string) {
	c.t.Helper()
	code, file, said := c.handoffRights(args...)
	c.assertRefused(code, said)
	require.NotEmpty(c.t, file, "the YAML is on standard output: %s", said)
	return file, said
}

// assertGives applies file and asserts that the same command finds no right
// missing then.
func (c *shopCluster) assertGives(file rightsFile, args ...string) {
	c.t.Helper()
	c.kubectlApply(file)
	code, said := c.handoff(args...)
	assert.Equal(c.t, 0, code, said)
	assert.Equal(c.t, "controller", c.spec()["owner"])
}

// assertRightsPass runs the move and asserts that the rights of shop-applier
// were checked and that none is missing.
func (c *shopCluster) assertRightsPass(args ...string) {
	c.t.Helper()
	code, said := c.handoff(args...)
	assert.Equal(c.t, 0, code, said)
	assert.Equal(c.t, "controller", c.spec()["owner"])
	assert.NotEmpty(c.t, c.reviews, "the cluster was asked")
	assert.Contains(c.t, strings.Join(checkLines(said), "\n"), "shop-applier", said)
	assert.Empty(c.t, marked(said, "[!]"), said)
}

// marked is the text of the checks with mark, with the lines that belong to
// them.
func marked(said, mark string) string {
	var text strings.Builder
	in := false
	for line := range strings.Lines(said) {
		switch {
		case strings.HasPrefix(line, mark+" "):
			in = true
		case !strings.HasPrefix(line, "      "):
			in = false
		}
		if in {
			text.WriteString(line)
		}
	}
	return text.String()
}

// missingVerbs are the verbs that text says are missing for resource in the
// namespace shop.
func missingVerbs(text, resource string) []string {
	line := regexp.MustCompile(`(?m)^(?:.*[\s,])?` + regexp.QuoteMeta(resource) + `[\s,].*\bnamespace shop: (.+)$`)
	lines := line.FindAllStringSubmatch(text, -1)
	verbs := make([]string, 0, len(lines))
	for _, found := range lines {
		verbs = append(verbs, strings.Split(found[1], ", ")...)
	}
	return verbs
}

func assertMissing(t *testing.T, said, resource, verbs string) {
	t.Helper()
	assert.ElementsMatch(t, strings.Split(verbs, ","), missingVerbs(said, resource), "%s in: %s", resource, said)
}

// except is list without what.
func except(list, what string) string {
	return strings.Join(slices.DeleteFunc(strings.Split(list, ","), func(s string) bool { return s == what }), ",")
}

func TestHandoff_AnAccountWithoutRights(t *testing.T) {
	for name, args := range map[string][]string{
		"the move": toController, "with force": forced, "a dry run": append([]string{"--dry-run"}, toController...),
	} {
		t.Run(name, func(t *testing.T) {
			c := newRightsCluster(t)

			file, said := c.refusedRights(args...)

			assert.Contains(t, marked(said, "[ ]"), "shop-applier")
			assertMissing(t, said, deployments, six)
			assertMissing(t, said, "services", six)
			assert.NotContains(t, said, "apiVersion", "the YAML goes to standard output only")
			assert.ElementsMatch(t, []string{editBinding}, file.names(), "edit has all that the app needs")
			binding, ok := file[shopBindings+"shop-applier-edit"].(*rbacv1.RoleBinding)
			require.True(t, ok)
			assert.Equal(t, rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: "edit"}, binding.RoleRef)
			assert.Equal(t, []rbacv1.Subject{shopApplier}, binding.Subjects)

			c.assertGives(file, toController...)
			c.assertOnlyTheRecordWritten()
		})
	}
}

func TestHandoff_AnAccountWithTheRights(t *testing.T) {
	objects := may(six, deployments, "services")
	for name, prepare := range map[string]func(c *shopCluster){
		"for each kind": func(c *shopCluster) { c.allow(shopApplier, "shop", objects...) },
		// A token of an account carries its groups.
		"by the group of its namespace": func(c *shopCluster) {
			c.allow(rbacv1.Subject{Kind: rbacv1.GroupKind, Name: "system:serviceaccounts:shop"}, "shop", objects...)
		},
		"by the group of all accounts": func(c *shopCluster) {
			c.allow(rbacv1.Subject{Kind: rbacv1.GroupKind, Name: "system:serviceaccounts"}, "shop", objects...)
		},
		"by the group of whoever is known": func(c *shopCluster) {
			c.allow(rbacv1.Subject{Kind: rbacv1.GroupKind, Name: "system:authenticated"}, "shop", objects...)
		},
		// The controller registers a provider as itself.
		"and the app is a provider": func(c *shopCluster) {
			c.allow(shopApplier, "shop", objects...)
			c.app.give(shopProvider, rendered(shopProvider, "opmodel.dev/v1alpha1", "TransformerRegistration"))
		},
		// What the move leaves alone needs no right.
		"and a claim that the module no longer has": func(c *shopCluster) {
			c.allow(shopApplier, "shop", objects...)
			c.add(shopClaims+"/data", "v1", "PersistentVolumeClaim", nil)
			c.app.drop(shopClaims + "/data")
		},
	} {
		t.Run(name, func(t *testing.T) {
			c := newRightsCluster(t)
			prepare(c)

			c.assertRightsPass(toController...)
		})
	}
	t.Run("an admin costs one request", func(t *testing.T) {
		c := newShopCluster(t, inventory.OwnerCLI)
		c.controller = then(c.applied)

		c.assertRightsPass(toController...)

		assert.Len(t, c.reviews, 1)
	})
}

// Rights in another namespace, or another account's, are none here.
func TestHandoff_RightsThatDoNotCount(t *testing.T) {
	for name, give := range map[string]func(c *shopCluster){
		"in another namespace":           func(c *shopCluster) { c.allow(shopApplier, "blog", everything()...) },
		"of an account with this name":   func(c *shopCluster) { c.allow(account("blog", "shop-applier"), "", everything()...) },
		"of the kind in another group":   func(c *shopCluster) { c.allow(shopApplier, "shop", may(six, "deployments.extensions", "services")...) },
		"for one of two kinds":           func(c *shopCluster) { c.allow(shopApplier, "shop", may(six, "services")...) },
		"for other objects by the names": func(c *shopCluster) { c.allow(shopApplier, "shop", mayNamed(six, deployments, "blog")...) },
	} {
		t.Run(name, func(t *testing.T) {
			c := newRightsCluster(t)
			give(c)

			file, said := c.refusedRights(toController...)

			assertMissing(t, said, deployments, six)
			c.assertGives(file, toController...)
		})
	}
}

func TestHandoff_TheRightToDelete(t *testing.T) {
	noDelete := may(except(six, "delete"), deployments, "services")
	for name, spec := range map[string]object{"prune not set": nil, "prune on": {"prune": true}} {
		t.Run(name, func(t *testing.T) {
			c := newRightsCluster(t)
			c.edit("spec", spec)
			c.allow(shopApplier, "shop", noDelete...)

			file, said := c.refusedRights(toController...)

			assertMissing(t, said, deployments, "delete")
			assertMissing(t, said, "services", "delete")
			c.assertGives(file, toController...)
		})
	}
	t.Run("prune off", func(t *testing.T) {
		c := newRightsCluster(t)
		c.edit("spec", object{"prune": false})
		c.allow(shopApplier, "shop", noDelete...)

		code, file, said := c.handoffRights(toController...)

		assert.Equal(t, 0, code, said)
		assert.Equal(t, "controller", c.spec()["owner"])
		assertMissing(t, marked(said, "[!]"), deployments, "delete")
		assert.NotEmpty(t, file, "the warning names a repair")
	})
}

// The module no longer has an object that the instance tracks, and --force
// accepts that the controller deletes it.
func TestHandoff_TheRightToDeleteWhatTheModuleNoLongerHas(t *testing.T) {
	prepare := func(t *testing.T) *shopCluster {
		c := newRightsCluster(t)
		c.addSettings(object{"MODE": "fast"})
		c.app.drop(shopSettings)
		c.allow(shopApplier, "shop", may(six, deployments, "services")...)
		return c
	}
	t.Run("missing", func(t *testing.T) {
		c := prepare(t)
		c.allow(shopApplier, "shop", may(except(six, "delete"), "configmaps")...)

		file, said := c.refusedRights(forced...)

		assertMissing(t, said, "configmaps", "delete")
		c.assertGives(file, forced...)
	})
	t.Run("there", func(t *testing.T) {
		c := prepare(t)
		c.allow(shopApplier, "shop", may(six, "configmaps")...)

		c.assertRightsPass(forced...)
	})
	t.Run("prune off", func(t *testing.T) {
		c := prepare(t)
		c.edit("spec", object{"prune": false})

		c.assertRightsPass(toController...)
	})
}

func TestHandoff_MissingRightsBesideOtherReasons(t *testing.T) {
	c := newRightsCluster(t)
	suspend(c)
	c.scaleByHand()

	_, said := c.refusedRights(toController...)

	for _, s := range []string{"suspend", scaledTo3} {
		assert.Contains(t, said, s)
	}
	assertMissing(t, said, deployments, six)
}

// A request that fails is no answer, neither yes nor no, and nobody knows
// then what a YAML would have to hold.
func TestHandoff_AQuestionForARightGetsNoAnswer(t *testing.T) {
	for name, fail := range map[string]func(c *shopCluster){
		"none":               func(c *shopCluster) { c.askingFails(cutOff, 0, subjectReviews, namespaceReviews) },
		"none in shop":       func(c *shopCluster) { c.askingFails(cutOff, 0, namespaceReviews) },
		"only the first two": func(c *shopCluster) { c.askingFails(cutOff, 2, namespaceReviews) },
	} {
		t.Run(name, func(t *testing.T) {
			c := newRightsCluster(t)
			fail(c)

			code, file, said := c.handoffRights(toController...)

			assert.Equal(t, opmexit.ExitConnectivityError, code, said)
			c.assertNothingWritten(said)
			assert.Empty(t, file)
		})
	}
	t.Run("whether the account exists", func(t *testing.T) {
		c := newRightsCluster(t)
		c.allow(shopApplier, "", everything()...)
		c.reading(shopAccounts+"shop-applier", cutOff)

		code, file, said := c.handoffRights(toController...)

		assert.Equal(t, opmexit.ExitConnectivityError, code, said)
		c.assertNothingWritten(said)
		assert.Empty(t, file)
	})
	t.Run("the cluster has an error", func(t *testing.T) {
		c := newRightsCluster(t)
		c.askingFails(http.StatusInternalServerError, 0, subjectReviews, namespaceReviews)

		code, file, said := c.handoffRights(toController...)

		assert.Equal(t, opmexit.ExitGeneralError, code, said)
		c.assertNothingWritten(said)
		assert.Empty(t, file)
	})
}

// The controller watches the objects only where hand edits are reported or
// undone.
func TestHandoff_OnlyListAndWatchAreMissing(t *testing.T) {
	c := newRightsCluster(t)
	c.allow(shopApplier, "shop", may("get,create,patch,delete", deployments, "services")...)

	code, file, said := c.handoffRights(append([]string{"--dry-run"}, toController...)...)

	assert.Equal(t, 0, code, said)
	assert.Empty(t, marked(said, "[ ]"))
	assertMissing(t, marked(said, "[!]"), deployments, "list,watch")
	assertMissing(t, marked(said, "[!]"), "services", "list,watch")
	assert.NotEmpty(t, file, "the warning names a repair")

	code, again, said := c.handoffRights(toController...)
	assert.Equal(t, 0, code, said)
	assert.Equal(t, "controller", c.spec()["owner"])
	assert.ElementsMatch(t, file.names(), again.names())

	c = newRightsCluster(t)
	c.allow(shopApplier, "shop", may("get,create,patch,delete", deployments, "services")...)
	c.kubectlApply(file)
	c.assertRightsPass(toController...)
}

func TestHandoff_RightsByName(t *testing.T) {
	byName := func(c *shopCluster) {
		c.allow(shopApplier, "shop", may(six, "services")...)
		c.allow(shopApplier, "shop", may("list,watch,create", deployments)...)
		c.allow(shopApplier, "shop", mayNamed("get,patch,delete", deployments, "shop")...)
	}
	t.Run("for every object", func(t *testing.T) {
		c := newRightsCluster(t)
		byName(c)

		c.assertRightsPass(toController...)
	})
	t.Run("not for one of them", func(t *testing.T) {
		c := newRightsCluster(t)
		byName(c)
		c.add(shopWorker, "apps/v1", "Deployment", object{"replicas": 1, "template": podTemplate("worker:1")})

		file, said := c.refusedRights(toController...)

		assertMissing(t, said, deployments, "get,patch,delete")
		c.assertGives(file, toController...)
	})
}

// Kubernetes lets nobody grant a right that they do not hold.
func TestHandoff_ARoleOfTheApp(t *testing.T) {
	const inNamespace, inCluster = shopRoles + "reader", rbacPath + "clusterroles/reader"
	secrets := may("get", "secrets")
	for name, tc := range map[string]struct {
		path  string
		rules []rbacv1.PolicyRule
		// has is what the account may do beside the objects of the app.
		has func(c *shopCluster)
		// missing is what the output says is missing, empty when nothing is.
		missing string
	}{
		"its rights are missing": {path: inNamespace, rules: secrets, missing: "secrets"},
		"its rights are there": {path: inNamespace, rules: secrets,
			has: func(c *shopCluster) { c.allow(shopApplier, "shop", secrets...) }},
		"escalate on it": {path: inNamespace, rules: secrets,
			has: func(c *shopCluster) { c.allow(shopApplier, "shop", mayNamed("escalate", roles, "reader")...) }},
		"escalate on another": {path: inNamespace, rules: secrets, missing: "secrets",
			has: func(c *shopCluster) { c.allow(shopApplier, "shop", mayNamed("escalate", roles, "writer")...) }},
		"one object by its name": {path: inNamespace, rules: mayNamed("get", "secrets", "login"),
			has: func(c *shopCluster) { c.allow(shopApplier, "shop", mayNamed("get", "secrets", "login")...) }},
		"every object, held by one name": {path: inNamespace, rules: secrets, missing: "secrets",
			has: func(c *shopCluster) { c.allow(shopApplier, "shop", mayNamed("get", "secrets", "login")...) }},
		"a part of a resource": {path: inNamespace, rules: may("get", "pods/log"), missing: "pods/log",
			has: func(c *shopCluster) { c.allow(shopApplier, "shop", may("get", "pods")...) }},
		"every verb, held one by one": {path: inNamespace, rules: may("*", "configmaps"), missing: "configmaps",
			has: func(c *shopCluster) {
				c.allow(shopApplier, "shop", may("get,list,watch,create,update,patch,delete,deletecollection", "configmaps")...)
			}},
		"in the whole cluster": {path: inCluster, rules: secrets, missing: "secrets"},
		"in the whole cluster, held in the namespace": {path: inCluster, rules: secrets, missing: "secrets",
			has: func(c *shopCluster) { c.allow(shopApplier, "shop", secrets...) }},
		"in the whole cluster, held there": {path: inCluster, rules: secrets,
			has: func(c *shopCluster) { c.allow(shopApplier, "", secrets...) }},
		"a URL": {path: inCluster, missing: "/metrics",
			rules: []rbacv1.PolicyRule{{Verbs: []string{"get"}, NonResourceURLs: []string{"/metrics"}}}},
		"a URL, held": {path: inCluster,
			rules: []rbacv1.PolicyRule{{Verbs: []string{"get"}, NonResourceURLs: []string{"/metrics"}}},
			has: func(c *shopCluster) {
				c.allow(shopApplier, "", rbacv1.PolicyRule{Verbs: []string{"get"}, NonResourceURLs: []string{"/metrics"}})
			}},
	} {
		t.Run(name, func(t *testing.T) {
			c := newRightsCluster(t)
			c.allow(shopApplier, "shop", may(six, deployments, "services", roles)...)
			c.allow(shopApplier, "", may(six, clusterRoles)...)
			if tc.has != nil {
				tc.has(c)
			}
			kind := "Role"
			if tc.path == inCluster {
				kind = "ClusterRole"
			}
			c.addRole(tc.path, kind, tc.rules...)

			if tc.missing == "" {
				c.assertRightsPass(toController...)
				return
			}
			file, said := c.refusedRights(toController...)
			refusal := marked(said, "[ ]")
			assert.Contains(t, refusal, "reader")
			assert.Contains(t, refusal, tc.missing)
			c.assertGives(file, toController...)
		})
	}
}

// Who may escalate a role may write it, and not bind it.
func TestHandoff_ARoleThatTheAccountMayOnlyEscalate(t *testing.T) {
	c := newRightsCluster(t)
	c.allow(shopApplier, "shop", may(six, deployments, "services", roles, "rolebindings.rbac.authorization.k8s.io")...)
	c.allow(shopApplier, "shop", mayNamed("escalate", roles, "reader")...)
	c.addRole(shopRoles+"reader", "Role", may("get", "secrets")...)
	c.addBinding(shopBindings+"reader", "RoleBinding", "Role", "reader")

	file, said := c.refusedRights(toController...)

	assert.Contains(t, marked(said, "[ ]"), "Role/reader")
	assert.Contains(t, file.rights(), "bind "+roles+" reader")
	assert.NotContains(t, file.rights(), "get secrets")
	c.assertGives(file, toController...)
}

// The cluster fills in the rights of such a role, so Kubernetes asks for all.
func TestHandoff_ARoleThatTakesItsRightsFromOthers(t *testing.T) {
	c := newRightsCluster(t)
	c.allow(shopApplier, "shop", may(six, deployments, "services")...)
	c.allow(shopApplier, "", may(six, clusterRoles)...)
	c.addRBAC(rbacPath+"clusterroles/sum", "ClusterRole", object{"aggregationRule": object{
		"clusterRoleSelectors": []any{object{"matchLabels": object{"sum": "yes"}}},
	}})

	file, said := c.refusedRights(toController...)

	assert.Contains(t, marked(said, "[ ]"), "ClusterRole/sum")
	assert.Contains(t, file.rights(), "escalate "+clusterRoles+" sum")
	c.assertGives(file, toController...)
}

// The binding gives the rights of a role that the app does not bring.
func TestHandoff_ABindingToARoleOfTheCluster(t *testing.T) {
	const delegator = "system:auth-delegator"
	delegated := may("create", "tokenreviews.authentication.k8s.io", "subjectaccessreviews.authorization.k8s.io")
	prepare := func(t *testing.T) *shopCluster {
		c := newRightsCluster(t)
		c.allow(shopApplier, "shop", may(six, deployments, "services")...)
		c.allow(shopApplier, "", may(six, clusterBindings)...)
		c.addBinding(rbacPath+"clusterrolebindings/shop", "ClusterRoleBinding", "ClusterRole", delegator)
		return c
	}
	t.Run("neither bind nor its rights", func(t *testing.T) {
		c := prepare(t)

		file, said := c.refusedRights(toController...)

		assert.Contains(t, marked(said, "[ ]"), delegator)
		assert.Contains(t, file.rights(), "bind "+clusterRoles+" "+delegator)
		assert.NotContains(t, file.rights(), "bind "+clusterRoles, "for no other role")
		c.assertGives(file, toController...)
	})
	t.Run("the role cannot be read", func(t *testing.T) {
		c := prepare(t)
		c.reading(rbacPath+"clusterroles/"+delegator, http.StatusForbidden)

		file, said := c.refusedRights(toController...)

		assert.Contains(t, marked(said, "[ ]"), delegator)
		c.assertGives(file, toController...)
	})
	t.Run("bind on it", func(t *testing.T) {
		c := prepare(t)
		c.allow(shopApplier, "", mayNamed("bind", clusterRoles, delegator)...)

		c.assertRightsPass(toController...)
	})
	t.Run("its rights", func(t *testing.T) {
		c := prepare(t)
		c.allow(shopApplier, "", delegated...)

		c.assertRightsPass(toController...)
	})
	t.Run("its rights in the namespace only", func(t *testing.T) {
		c := prepare(t)
		c.allow(shopApplier, "shop", delegated...)

		_, said := c.refusedRights(toController...)

		assert.Contains(t, marked(said, "[ ]"), delegator)
	})
	t.Run("in one namespace", func(t *testing.T) {
		for name, rules := range map[string][]rbacv1.PolicyRule{
			"bind on it": mayNamed("bind", clusterRoles, "edit"),
			"its rights": everything(),
		} {
			t.Run(name, func(t *testing.T) {
				c := newRightsCluster(t)
				c.allow(shopApplier, "shop", may(six, deployments, "services", roleBindings)...)
				c.allow(shopApplier, "shop", rules...)
				c.addBinding(shopBindings+"editor", "RoleBinding", "ClusterRole", "edit")

				c.assertRightsPass(toController...)
			})
		}
	})
	t.Run("a role of the app", func(t *testing.T) {
		c := newRightsCluster(t)
		c.allow(shopApplier, "shop", may(six, deployments, "services", roles, roleBindings)...)
		c.allow(shopApplier, "shop", may("get", "secrets")...)
		c.addRole(shopRoles+"reader", "Role", may("get", "secrets")...)
		c.addBinding(shopBindings+"reader", "RoleBinding", "Role", "reader")

		c.assertRightsPass(toController...)
	})
}

// The YAML binds edit, and the second role holds what edit lacks.
func TestHandoff_WhatTheYAMLHolds(t *testing.T) {
	withRole := func(c *shopCluster) { c.addRole(shopRoles+"reader", "Role", may("get", "pods")...) }
	secondInShop := []string{"Role shop/" + secondRole, "RoleBinding shop/" + secondRole}
	secondInCluster := []string{"ClusterRole " + secondRole, "ClusterRoleBinding " + secondRole}
	for name, tc := range map[string]struct {
		prepare func(c *shopCluster)
		names   []string
		rights  []string
	}{
		"what edit gives": {func(*shopCluster) {}, []string{editBinding}, nil},
		"a role of the app": {withRole, append([]string{editBinding}, secondInShop...),
			eachOf(may(six, roles)...)},
		"only what edit lacks is missing": {func(c *shopCluster) {
			withRole(c)
			c.allow(shopApplier, "shop", may(six, deployments, "services")...)
			c.allow(shopApplier, "shop", may("get", "pods")...)
		}, secondInShop, eachOf(may(six, roles)...)},
		// An apply of the role replaces its rules, so it says all of it.
		"a part of what edit lacks is there": {func(c *shopCluster) {
			withRole(c)
			c.allow(shopApplier, "shop", may("get,list", roles)...)
		}, append([]string{editBinding}, secondInShop...), eachOf(may(six, roles)...)},
		"an object without a namespace": {func(c *shopCluster) {
			c.add(shopCRD, "apiextensions.k8s.io/v1", "CustomResourceDefinition", nil)
		}, append([]string{editBinding}, secondInCluster...), eachOf(may(six, definitions)...)},
		"edit cannot be read": {func(c *shopCluster) { c.reading(editRolePath, http.StatusForbidden) },
			append([]string{editBinding}, secondInShop...), eachOf(may(six, deployments, "services")...)},
		// Clusters add rules to edit.
		"edit has more in this cluster": {func(c *shopCluster) {
			withRole(c)
			role := as[rbacv1.ClusterRole](c, c.objects[editRolePath])
			role.Rules = append(role.Rules, may("*", roles)...)
			c.store(editRolePath, role)
		}, []string{editBinding}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			c := newRightsCluster(t)
			tc.prepare(c)

			file, said := c.refusedRights(toController...)

			assert.ElementsMatch(t, tc.names, file.names(), said)
			assert.ElementsMatch(t, tc.rights, file.rights())
			c.assertGives(file, toController...)
		})
	}
}

// The account stays in its own namespace, and its rights are those of the
// namespace of the object.
func TestHandoff_AnObjectInAnotherNamespace(t *testing.T) {
	c := newRightsCluster(t)
	const path = "/api/v1/namespaces/extra/configmaps/settings"
	settings := rendered(path, "v1", "ConfigMap")
	settings["metadata"].(object)["namespace"] = "extra"
	settings["data"] = object{"MODE": "fast"}
	c.addObject(path, settings)
	c.allow(shopApplier, "shop", may(six, deployments, "services", "configmaps")...)

	file, said := c.refusedRights(toController...)

	assert.Regexp(t, `configmaps.* namespace extra`, said)
	assert.ElementsMatch(t, []string{"RoleBinding extra/shop:shop-applier-edit"}, file.names())
	c.assertGives(file, toController...)
}

// kubectl apply replaces the rules of a role.
func TestHandoff_TheYAMLTakesNothingBack(t *testing.T) {
	t.Run("a second instance", func(t *testing.T) {
		const blogPath = "/apis/opmodel.dev/v1alpha1/namespaces/shop/moduleinstances/blog"
		c := newRightsCluster(t)
		c.addRole(shopRoles+"reader", "Role", may("get", "pods")...)
		first, _ := c.refusedRights(toController...)
		c.kubectlApply(first)

		// The blog needs something else from a role of its own.
		c.addBinding(shopBindings+"editor", "RoleBinding", "ClusterRole", "edit")
		blog := clone(t, c.objects[shopPath])
		blog["metadata"].(object)["name"] = "blog"
		c.objects[blogPath] = blog
		role := c.app.objects[shopRoles+"reader"]
		c.app.drop(shopRoles + "reader")
		code, printed, said := c.run(append([]string{"instance", "handoff", "blog", "-n", "shop", "--dry-run"}, forced...)...)
		c.assertRefused(code, said)
		second := c.parseRights(printed)
		assert.Contains(t, second.names(), "Role shop/shop:shop-applier:blog")
		c.kubectlApply(second)

		c.app.give(shopRoles+"reader", role)
		c.app.drop(shopBindings + "editor")
		code, said = c.handoff(append([]string{"--dry-run"}, forced...)...)
		assert.Equal(t, 0, code, "the rights for the first are still there: %s", said)
	})
	t.Run("the same instance with more objects", func(t *testing.T) {
		c := newRightsCluster(t)
		c.addRole(shopRoles+"reader", "Role", may("get", "pods")...)
		first, _ := c.refusedRights(toController...)
		c.kubectlApply(first)
		c.addBinding(shopBindings+"reader", "RoleBinding", "Role", "reader")

		second, said := c.refusedRights(toController...)

		assertMissing(t, said, roleBindings, six)
		assert.ElementsMatch(t, eachOf(may(six, roles, roleBindings)...), second.rights())
		c.assertGives(second, toController...)
	})
}

// The flag goes before the instance.
func TestHandoff_WhichAccountIsChecked(t *testing.T) {
	old := account("shop", "old-applier")
	t.Run("the one of the instance", func(t *testing.T) {
		c := newRightsCluster(t)
		c.edit("spec", object{"serviceAccountName": "old-applier"})
		c.forbid(old)

		file, said := c.refusedRights(withoutAccount...)

		assert.Contains(t, marked(said, "[ ]"), "old-applier")
		assert.ElementsMatch(t, []string{"RoleBinding shop/old-applier-edit"}, file.names())
		c.assertGives(file, withoutAccount...)
	})
	t.Run("the one of the flag", func(t *testing.T) {
		c := newShopCluster(t, inventory.OwnerCLI)
		c.controller = then(c.applied)
		c.edit("spec", object{"serviceAccountName": "old-applier"})
		c.forbid(old)

		c.assertRightsPass(toController...)
	})
}

// runsAs sets the account and the arguments of the controller's pods.
func (c *shopCluster) runsAs(name string, args ...any) {
	pod := object{"containers": []any{object{"name": "manager", "command": []any{"/manager"}, "args": append([]any{"--leader-elect"}, args...)}}}
	if name != "" {
		pod["serviceAccountName"] = name
	}
	c.objects[controllerPath]["spec"] = object{"replicas": 1, "template": object{"spec": pod}}
}

// assertRecommends asserts that the output says as whom the controller works,
// and how to give the app an account of its own.
func assertRecommends(t *testing.T, said, who string) {
	t.Helper()
	assert.Contains(t, said, who)
	assert.Contains(t, said, "--service-account")
}

func TestHandoff_TheDefaultAccountOfTheController(t *testing.T) {
	applier := account("shop", "applier")
	for name, args := range map[string][]any{
		"with =":        {"--default-service-account=applier"},
		"as two":        {"--default-service-account", "applier"},
		"with one dash": {"-default-service-account=applier"},
	} {
		t.Run(name, func(t *testing.T) {
			c := newRightsCluster(t)
			c.runsAs(controllerAccount.Name, args...)
			c.forbid(controllerAccount)
			c.withAccount(applier)

			file, said := c.refusedRights(withoutAccount...)
			assertRecommends(t, said, "applier")
			assertMissing(t, said, deployments, six)
			assert.ElementsMatch(t, []string{"RoleBinding shop/applier-edit"}, file.names())

			c.kubectlApply(file)
			code, said := c.handoff(withoutAccount...)
			assert.Equal(t, 0, code, said)
			assertRecommends(t, said, "applier")
			assert.NotContains(t, c.spec(), "serviceAccountName", "the instance still names none")
		})
	}
	t.Run("it is not there", func(t *testing.T) {
		c := newRightsCluster(t)
		c.runsAs(controllerAccount.Name, "--default-service-account=applier")

		file, _ := c.refusedRights(withoutAccount...)

		assert.Contains(t, file.names(), "ServiceAccount shop/applier")
	})
	t.Run("empty", func(t *testing.T) {
		c := newRightsCluster(t)
		c.runsAs(controllerAccount.Name, "--default-service-account=")

		code, said := c.handoff(withoutAccount...)

		assert.Equal(t, 0, code, said)
		assertRecommends(t, said, controllerAccount.Name)
	})
	t.Run("the instance names one", func(t *testing.T) {
		c := newRightsCluster(t)
		c.runsAs(controllerAccount.Name, "--default-service-account=applier")

		_, said := c.refusedRights(toController...)

		assert.Contains(t, marked(said, "[ ]"), "shop-applier")
	})
}

func TestHandoff_TheRightsOfTheControllerItself(t *testing.T) {
	t.Run("an admin", func(t *testing.T) {
		c := newRightsCluster(t)

		code, said := c.handoff(withoutAccount...)

		assert.Equal(t, 0, code, said)
		assertRecommends(t, said, controllerAccount.Name)
		assert.Equal(t, "controller", c.spec()["owner"])
		assert.NotContains(t, c.spec(), "serviceAccountName")
	})
	t.Run("none", func(t *testing.T) {
		c := newRightsCluster(t)
		c.forbid(controllerAccount)

		file, said := c.refusedRights(withoutAccount...)

		assertRecommends(t, said, controllerAccount.Name)
		assert.ElementsMatch(t, []string{"RoleBinding shop/opm-system:controller-runner-edit"}, file.names())
		c.assertGives(file, withoutAccount...)
	})
	t.Run("the account that every pod gets", func(t *testing.T) {
		c := newRightsCluster(t)
		c.runsAs("")
		c.allow(account("opm-system", "default"), "", everything()...)

		code, said := c.handoff(withoutAccount...)

		assert.Equal(t, 0, code, said)
		assertRecommends(t, said, "default")
	})
	t.Run("nobody can see it", func(t *testing.T) {
		c := newRightsCluster(t)
		c.reading(controllerPath, http.StatusForbidden)

		code, said := c.handoff(withoutAccount...)

		assert.Equal(t, 0, code, said)
		assert.Equal(t, "controller", c.spec()["owner"])
		assert.Contains(t, marked(said, "[!]"), "rights", "they were not checked")
		assert.Empty(t, c.reviews, "nobody knows for whom to ask")
	})
}

func TestHandoff_AnAccountThatDoesNotExist(t *testing.T) {
	const newAccount = "ServiceAccount shop/shop-applier"
	gone := func(t *testing.T) *shopCluster {
		c := newRightsCluster(t)
		delete(c.objects, shopAccounts+"shop-applier")
		return c
	}
	for name, args := range map[string][]string{"without force": toController, "with force": forced} {
		t.Run(name, func(t *testing.T) {
			c := gone(t)

			file, said := c.refusedRights(args...)

			assert.Contains(t, marked(said, "[ ]"), "shop-applier")
			assert.ElementsMatch(t, []string{newAccount, editBinding}, file.names())
			c.assertGives(file, args...)
		})
	}
	// A binding can name an account before it is there.
	t.Run("with its rights", func(t *testing.T) {
		c := gone(t)
		c.allow(shopApplier, "shop", may(six, deployments, "services")...)

		file, _ := c.refusedRights(toController...)

		assert.ElementsMatch(t, []string{newAccount}, file.names())
		c.assertGives(file, toController...)
	})
	t.Run("and nobody may ask for its rights", func(t *testing.T) {
		c := gone(t)
		c.askingFails(http.StatusForbidden, 0, subjectReviews, namespaceReviews)

		file, _ := c.refusedRights(toController...)

		assert.ElementsMatch(t, []string{newAccount, editBinding}, file.names())
		c.answer = nil
		c.assertGives(file, toController...)
	})
	t.Run("nobody may look", func(t *testing.T) {
		c := newShopCluster(t, inventory.OwnerCLI)
		c.controller = then(c.applied)
		delete(c.objects, shopAccounts+"shop-applier")
		c.reading(shopAccounts+"shop-applier", http.StatusForbidden)

		code, said := c.handoff(toController...)

		assert.Equal(t, 0, code, said)
		assert.Contains(t, marked(said, "[!]"), "shop-applier", "whether it exists was not checked")
	})
}

// A move that fails goes back by itself, so trying costs a few minutes.
func TestHandoff_ACallerWhoMayNotAskForRights(t *testing.T) {
	t.Run("nowhere", func(t *testing.T) {
		c := newRightsCluster(t)
		c.askingFails(http.StatusForbidden, 0, subjectReviews, namespaceReviews)

		code, said := c.handoff(toController...)

		assert.Equal(t, 0, code, said)
		assert.Equal(t, "controller", c.spec()["owner"])
		assert.Contains(t, marked(said, "[!]"), "shop-applier")
		assert.Contains(t, marked(said, "[!]"), "rights", "they were not checked")
	})

	// Whoever is admin of the namespace may ask there and not for the whole
	// cluster.
	admin := func(t *testing.T) *shopCluster {
		c := newRightsCluster(t)
		c.addRole(rbacPath+"clusterroles/reader", "ClusterRole", may("get", "secrets")...)
		c.askingFails(http.StatusForbidden, 0, subjectReviews)
		return c
	}
	t.Run("only in the namespace", func(t *testing.T) {
		c := admin(t)
		c.allow(shopApplier, "shop", may(six, deployments, "services")...)

		code, said := c.handoff(toController...)

		assert.Equal(t, 0, code, said)
		assert.Equal(t, "controller", c.spec()["owner"])
		assert.NotEmpty(t, c.reviews, "the rights in the namespace are checked")
		assert.Contains(t, marked(said, "[!]"), "whole cluster")
	})
	t.Run("only in the namespace, where one is missing", func(t *testing.T) {
		c := admin(t)

		file, said := c.refusedRights(toController...)

		assertMissing(t, said, deployments, six)
		assert.Contains(t, marked(said, "[!]"), "whole cluster")
		assert.ElementsMatch(t, []string{editBinding, "ClusterRole " + secondRole, "ClusterRoleBinding " + secondRole}, file.names())
		// Whoever may ask finds nothing missing after the apply.
		c.answer = nil
		c.assertGives(file, toController...)
	})
}

// Nothing is asked where the controller gets nothing new to do.
func TestHandoff_MovesThatNeedNoRights(t *testing.T) {
	t.Run("to the CLI", func(t *testing.T) {
		c := newShopCluster(t, inventory.OwnerController)
		c.forbid(shopApplier)
		c.edit("spec", object{"serviceAccountName": "shop-applier"})
		c.controller = then(c.letGo)

		code, said := c.handoff("--to", "cli", "--timeout", "30s")

		assert.Equal(t, 0, code, said)
		assert.Empty(t, c.reviews)
	})
	t.Run("there already", func(t *testing.T) {
		c := newShopCluster(t, inventory.OwnerController)
		c.forbid(controllerAccount)
		c.controller = then(c.applied)
		c.controllerBusy = true

		code, said := c.handoff(withoutAccount...)

		assert.Equal(t, 0, code, said)
		assert.Empty(t, c.reviews)
	})
}
