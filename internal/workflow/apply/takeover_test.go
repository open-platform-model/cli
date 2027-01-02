package apply

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	authorizationv1 "k8s.io/api/authorization/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/kubernetes"
)

const (
	byCLI        = "opm-cli"
	byController = "opm-controller"
	byEdit       = "kubectl-edit"
	byOther      = "some-ui"
)

// shop builds an object of the instance as it is rendered.
func shop(apiVersion, kind string, spec map[string]any) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": apiVersion, "kind": kind,
		"metadata": map[string]any{"name": "shop", "namespace": "default", "labels": map[string]any{
			"app.kubernetes.io/managed-by": "opm-cli", "module-instance.opmodel.dev/uuid": "uuid-1",
		}},
		"spec": spec,
	}}
}

func deployment(port int64) *unstructured.Unstructured {
	labels := map[string]any{"app": "shop"}
	return shop("apps/v1", "Deployment", map[string]any{
		"selector": map[string]any{"matchLabels": labels},
		"template": map[string]any{
			"metadata": map[string]any{"labels": labels},
			"spec": map[string]any{"containers": []any{map[string]any{
				"name": "web", "image": "shop:1", "ports": []any{map[string]any{"name": "http", "containerPort": port}},
			}}},
		},
	})
}

func service(port int64) *unstructured.Unstructured {
	return shop("v1", "Service", map[string]any{
		"selector": map[string]any{"app": "shop"},
		"ports":    []any{map[string]any{"name": "http", "port": port}},
	})
}

// numberKey is the field that holds the number of a port of obj.
func numberKey(obj *unstructured.Unstructured) string {
	if obj.GetKind() == "Service" {
		return "port"
	}
	return "containerPort"
}

// setPort is an edit of the number of the first port.
func setPort(number int64) func(*unstructured.Unstructured) {
	return func(obj *unstructured.Unstructured) {
		portsOf(obj)[0].(map[string]any)[numberKey(obj)] = number
	}
}

// addPort is an edit that adds a port.
func addPort(name string, number int64) func(*unstructured.Unstructured) {
	return func(obj *unstructured.Unstructured) {
		ports := append(portsOf(obj), map[string]any{"name": name, numberKey(obj): number, "protocol": "TCP"})
		if obj.GetKind() == "Service" {
			specOf(obj)["ports"] = ports
			return
		}
		containersOf(obj)[0].(map[string]any)["ports"] = ports
	}
}

// entryField is a port as Kubernetes prints it in a conflict.
func entryField(obj *unstructured.Unstructured, port int64) string {
	if obj.GetKind() == "Service" {
		return fmt.Sprintf(`.spec.ports[port=%d,protocol="TCP"]`, port)
	}
	return fmt.Sprintf(`.spec.template.spec.containers[name="web"].ports[containerPort=%d,protocol="TCP"]`, port)
}

func tookLine(obj *unstructured.Unstructured, port int64, manager string) string {
	return fmt.Sprintf("%s/shop: took %s back from %s", obj.GetKind(), entryField(obj, port), manager)
}

// assertPorts checks the names and numbers of the ports in the cluster.
func (c *managedCluster) assertPorts(like *unstructured.Unstructured, want map[string]int64) {
	c.t.Helper()
	got := map[string]int64{}
	ports := portsOf(c.stands(like))
	for _, p := range ports {
		port := p.(map[string]any)
		got[port["name"].(string)] = port[numberKey(like)].(int64)
	}
	assert.Equal(c.t, want, got, like.GetKind())
	assert.Len(c.t, ports, len(want), like.GetKind())
}

func (c *managedCluster) execute(opts Options, objs ...*unstructured.Unstructured) error {
	c.t.Helper()
	req := c.request(opts)
	req.Result.Resources = objs
	if opts.Timeout == 0 {
		req.Options.Timeout = time.Second
	}
	return Execute(context.Background(), req)
}

// unchangedBy runs do and checks that it changed neither a value nor the
// ownership of objs.
func (c *managedCluster) unchangedBy(do func(), objs ...*unstructured.Unstructured) {
	c.t.Helper()
	before := make([]*unstructured.Unstructured, 0, len(objs))
	for _, obj := range objs {
		before = append(before, c.stands(obj))
	}
	do()
	for i, obj := range objs {
		assert.Equal(c.t, before[i], c.stands(obj), "%s is as before", obj.GetKind())
	}
}

func tookLines(log *bytes.Buffer) int { return strings.Count(log.String(), ": took ") }

func TestExecute_AChangedPortIsTakenBack(t *testing.T) {
	withReleasedCLIVersion(t)
	for name, tc := range map[string]struct {
		// before is what happened to the object that the CLI renders.
		before  func(c *managedCluster, render func(int64) *unstructured.Unstructured)
		apply   int64
		took    int64
		manager string
	}{
		"kubectl edit, then a new port": {
			before: func(c *managedCluster, render func(int64) *unstructured.Unstructured) {
				c.applyAs(byCLI, render(80))
				c.editAs(byEdit, render(80), setPort(8080))
			},
			apply: 9090, took: 8080, manager: byEdit,
		},
		"kubectl edit, then the port of before": {
			before: func(c *managedCluster, render func(int64) *unstructured.Unstructured) {
				c.applyAs(byCLI, render(80))
				c.editAs(byEdit, render(80), setPort(8080))
			},
			apply: 80, took: 8080, manager: byEdit,
		},
		"kubectl edit, the same port applied, then a new one": {
			before: func(c *managedCluster, render func(int64) *unstructured.Unstructured) {
				c.applyAs(byCLI, render(80))
				c.editAs(byEdit, render(80), setPort(8080))
				c.applyAs(byCLI, render(8080))
			},
			apply: 9090, took: 8080, manager: byEdit,
		},
		"kubectl rollout undo": {
			before: func(c *managedCluster, render func(int64) *unstructured.Unstructured) {
				c.applyAs(byCLI, render(80))
				c.applyAs(byCLI, render(9090))
				c.editAs("kubectl", render(80), setPort(80))
			},
			apply: 7070, took: 80, manager: "kubectl",
		},
		"back from the controller": {
			before: func(c *managedCluster, render func(int64) *unstructured.Unstructured) {
				c.applyAs(byController, render(80))
			},
			apply: 9090, took: 80, manager: byController,
		},
	} {
		t.Run(name, func(t *testing.T) {
			logBuf := captureLog(t)
			cluster := newManagedCluster(t)
			tc.before(cluster, deployment)
			tc.before(cluster, service)

			require.NoError(t, cluster.execute(Options{}, deployment(tc.apply), service(tc.apply)), logBuf.String())

			for _, obj := range []*unstructured.Unstructured{deployment(tc.apply), service(tc.apply)} {
				cluster.assertPorts(obj, map[string]int64{"http": tc.apply})
				assert.Contains(t, logBuf.String(), tookLine(obj, tc.took, tc.manager))
			}
			assert.Equal(t, 2, tookLines(logBuf), logBuf.String())
		})
	}
}

// A Service with a fixed node port is refused with an internal error, which
// reads like no answer.
func TestExecute_AFixedNodePortIsTakenBack(t *testing.T) {
	withReleasedCLIVersion(t)
	nodePort := func(port int64) *unstructured.Unstructured {
		obj := service(port)
		portsOf(obj)[0].(map[string]any)["nodePort"] = int64(30080)
		return obj
	}
	for name, conflicts := range map[string]int{"at once": 0, "after a write in between": 1} {
		t.Run(name, func(t *testing.T) {
			logBuf := captureLog(t)
			cluster := newManagedCluster(t)
			cluster.applyAs(byCLI, nodePort(80))
			cluster.editAs(byEdit, nodePort(80), setPort(8080))
			cluster.beforeTakeover = func(attempt int) {
				if attempt <= conflicts {
					cluster.writeInBetween(attempt)
				}
			}

			require.NoError(t, cluster.execute(Options{}, nodePort(9090)), logBuf.String())

			cluster.assertPorts(service(9090), map[string]int64{"http": 9090})
			assert.Contains(t, logBuf.String(), tookLine(service(9090), 8080, byEdit))
			assert.Equal(t, 1, tookLines(logBuf), logBuf.String())
		})
	}
}

// The entry itself is rendered, and only a field in it is in the way.
func TestExecute_AVariableFromASecretIsTakenBack(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	withEnv := func(variable map[string]any) func(*unstructured.Unstructured) {
		return func(obj *unstructured.Unstructured) {
			containersOf(obj)[0].(map[string]any)["env"] = []any{variable}
		}
	}
	rendered := deployment(80)
	withEnv(map[string]any{"name": "MODE", "value": "a"})(rendered)
	cluster := newManagedCluster(t)
	cluster.applyAs(byCLI, rendered)
	cluster.editAs(byEdit, rendered, withEnv(map[string]any{
		"name": "MODE", "valueFrom": map[string]any{"secretKeyRef": map[string]any{"name": "s", "key": "k"}},
	}))
	const field = `.spec.template.spec.containers[name="web"].env[name="MODE"].valueFrom`

	require.NoError(t, cluster.execute(Options{DryRun: true}, rendered), logBuf.String())
	assert.Contains(t, logBuf.String(), "Deployment/shop: would take "+field+" back from "+byEdit)

	require.NoError(t, cluster.execute(Options{}, rendered), logBuf.String())
	assert.Equal(t, []any{map[string]any{"name": "MODE", "value": "a"}},
		containersOf(cluster.stands(rendered))[0].(map[string]any)["env"])
	assert.Contains(t, logBuf.String(), "Deployment/shop: took "+field+" back from "+byEdit)
}

// Only the port in the way goes. What was added by hand beside it stays, with
// its owner, also when one edit did both, and a second apply does nothing.
func TestExecute_WhatWasAddedByHandStays(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	cluster := newManagedCluster(t)
	cluster.applyAs(byCLI, deployment(80), service(80))
	for _, obj := range []*unstructured.Unstructured{deployment(80), service(80)} {
		cluster.editAs(byEdit, obj, func(live *unstructured.Unstructured) {
			setPort(8080)(live)
			addPort("metrics", 9100)(live)
		})
	}
	extra := []any{map[string]any{"name": "EXTRA", "value": "1"}}
	cluster.editAs("kubectl-set", deployment(80), func(live *unstructured.Unstructured) {
		containersOf(live)[0].(map[string]any)["env"] = extra
	})
	assertStands := func() {
		cluster.assertPorts(deployment(9090), map[string]int64{"http": 9090, "metrics": 9100})
		cluster.assertPorts(service(9090), map[string]int64{"http": 9090, "metrics": 9100})
		assert.Equal(t, extra, containersOf(cluster.stands(deployment(9090)))[0].(map[string]any)["env"])
	}

	require.NoError(t, cluster.execute(Options{}, deployment(9090), service(9090)), logBuf.String())

	assertStands()
	assert.Equal(t, 2, tookLines(logBuf), logBuf.String())
	managed := cluster.stands(deployment(9090)).GetManagedFields()
	managers := make([]string, 0, len(managed))
	for _, e := range managed {
		managers = append(managers, e.Manager)
	}
	assert.ElementsMatch(t, []string{byCLI, byEdit, "kubectl-set"}, managers, "what was added by hand keeps its owner")

	logBuf.Reset()
	cluster.dyn.ClearActions()
	cluster.unchangedBy(func() {
		require.NoError(t, cluster.execute(Options{}, deployment(9090), service(9090)))
	}, deployment(9090), service(9090))

	assertStands()
	assert.Zero(t, tookLines(logBuf), logBuf.String())
	assert.NotEmpty(t, logLine(logBuf.String(), "Deployment/default/shop", "unchanged"), logBuf.String())
	assert.NotEmpty(t, logLine(logBuf.String(), "Service/default/shop", "unchanged"), logBuf.String())
}

// An apply that the cluster accepts sends the requests it always sent.
func TestExecute_AnAcceptedApplySendsNothingInAddition(t *testing.T) {
	withReleasedCLIVersion(t)
	captureLog(t)
	cluster := newManagedCluster(t)
	cluster.applyAs(byCLI, deployment(80), service(80))
	// A change by hand that is not in the way.
	cluster.editAs(byEdit, deployment(80), addPort("metrics", 9100))

	require.NoError(t, cluster.execute(Options{}, deployment(9090), service(9090)))

	count := map[string]int{}
	for _, a := range cluster.dyn.Actions() {
		for _, resource := range managedResources {
			if a.GetResource().Resource == resource {
				verb := a.GetVerb()
				if isDryRun(a) {
					verb = "dry run"
				}
				count[verb+" "+resource]++
			}
		}
	}
	assert.Equal(t, map[string]int{
		// The reads of the ownership guard, of the check before the first
		// write and right before the apply.
		"get deployments": 3, "dry run deployments": 1, "patch deployments": 1,
		"get services": 3, "dry run services": 1, "patch services": 1,
		// The annotations of the namespace.
		"get namespaces": 1,
	}, count)
	assert.Zero(t, cluster.takeovers)
}

// editedShop is a Deployment and a Service whose port kubectl changed.
func editedShop(t *testing.T) *managedCluster {
	t.Helper()
	cluster := newManagedCluster(t)
	cluster.applyAs(byCLI, deployment(80), service(80))
	cluster.editAs(byEdit, deployment(80), setPort(8080))
	cluster.editAs(byEdit, service(80), setPort(8080))
	return cluster
}

// When one object stays refused, nothing is taken for the other one either.
// The apply after it, without the fault, shows that the other one was only
// waiting.
func TestExecute_NothingIsTakenWhenOneObjectStaysRefused(t *testing.T) {
	withReleasedCLIVersion(t)

	noImage := deployment(9090)
	delete(containersOf(noImage)[0].(map[string]any), "image")
	down := apierrors.NewInternalError(errors.New("etcd leader changed"))

	for name, tc := range map[string]struct {
		deployment *unstructured.Unstructured
		fault      func(c *managedCluster)
		says       []string
	}{
		"a mistake in the module": {
			deployment: noImage,
			fault:      func(*managedCluster) {},
			says:       []string{"containers[0].image", `spec.ports[1].name: Duplicate value: "http"`},
		},
		"a policy denies it": {
			deployment: deployment(9090),
			fault: func(c *managedCluster) {
				// The port of the render, so that only the policy refuses.
				c.editAs(byEdit, deployment(80), setPort(9090))
				c.policy = func(obj *unstructured.Unstructured) error {
					if obj.GetKind() != "Deployment" {
						return nil
					}
					return apierrors.NewForbidden(schema.GroupResource{Group: "apps", Resource: "deployments"}, "shop", errors.New("not on a Friday"))
				}
			},
			says: []string{"not on a Friday", `spec.ports[1].name: Duplicate value: "http"`},
		},
		"no answer to the check": {
			deployment: deployment(9090),
			fault: func(c *managedCluster) {
				c.noAnswer = func(verb, resource string) error {
					if verb == "patch" && resource == "deployments" {
						return down
					}
					return nil
				}
			},
			says: []string{"etcd leader changed", `spec.ports[1].name: Duplicate value: "http"`},
		},
		"no answer to the read before the takeover": {
			deployment: deployment(9090),
			fault: func(c *managedCluster) {
				c.noAnswer = func(verb, resource string) error {
					if verb == "get" && resource == "deployments" && c.refused == 2 {
						return down
					}
					return nil
				}
			},
			says: []string{`spec.ports[1].name: Duplicate value: "http"`},
		},
	} {
		t.Run(name, func(t *testing.T) {
			logBuf := captureLog(t)
			cluster := editedShop(t)
			tc.fault(cluster)

			cluster.unchangedBy(func() {
				err := cluster.execute(Options{}, tc.deployment, service(9090))
				requireExitCode(t, err, opmexit.ExitGeneralError)
			}, deployment(80), service(80))

			assert.Empty(t, cluster.storedOf(), "nothing is taken and nothing is applied")
			assert.Zero(t, tookLines(logBuf), logBuf.String())
			for _, s := range tc.says {
				assert.Contains(t, logBuf.String(), s)
			}

			cluster.policy, cluster.noAnswer = nil, nil
			require.NoError(t, cluster.execute(Options{}, deployment(9090), service(9090)), "without the fault the apply goes through")
			cluster.assertPorts(service(9090), map[string]int64{"http": 9090})
			assert.Contains(t, logBuf.String(), tookLine(service(9090), 8080, byEdit))
		})
	}
}

// The apply would stop at an object that the user may not write, with the other
// one changed.
func TestExecute_NothingIsTakenWhenTheUserMayNotWriteOneObject(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	cluster := newManagedCluster(t)
	cluster.applyAs(byCLI, deployment(80), service(80))
	cluster.editAs(byEdit, deployment(80), setPort(8080))
	rights := fake.NewClientset()
	rights.PrependReactor("create", "selfsubjectaccessreviews", func(action k8stesting.Action) (bool, runtime.Object, error) {
		review := action.(k8stesting.CreateAction).GetObject().(*authorizationv1.SelfSubjectAccessReview).DeepCopy()
		review.Status.Allowed = review.Spec.ResourceAttributes.Resource != "services"
		return true, review, nil
	})
	cluster.client.Clientset = rights
	cluster.noAnswer = func(verb, resource string) error {
		if verb == "patch" && resource == "services" {
			return apierrors.NewForbidden(schema.GroupResource{Resource: "services"}, "shop", errors.New("no right to patch"))
		}
		return nil
	}

	cluster.unchangedBy(func() {
		requireExitCode(t, cluster.execute(Options{}, deployment(9090), service(9090)), opmexit.ExitGeneralError)
	}, deployment(80), service(80))

	assert.Empty(t, cluster.storedOf(), "nothing is taken and nothing is applied")
	assert.Contains(t, logBuf.String(), "no right to patch")
	assert.Contains(t, logBuf.String(), "before any change")
	assert.Zero(t, tookLines(logBuf), logBuf.String())
}

// The check gives no verdict on an object, whose apply may then be refused with
// the other one changed.
func TestExecute_NothingIsTakenWhenOneObjectGotNoVerdict(t *testing.T) {
	withReleasedCLIVersion(t)
	deployments := schema.GroupResource{Group: "apps", Resource: "deployments"}
	edited := func(t *testing.T, live ...*unstructured.Unstructured) (*managedCluster, *bytes.Buffer) {
		logBuf := captureLog(t)
		cluster := newManagedCluster(t)
		cluster.applyAs(byCLI, append(live, service(80))...)
		cluster.editAs(byEdit, service(80), setPort(8080))
		return cluster, logBuf
	}
	deny := func(answer error) func(*unstructured.Unstructured) error {
		return func(obj *unstructured.Unstructured) error {
			if obj.GetKind() == "Deployment" {
				return answer
			}
			return nil
		}
	}

	t.Run("a policy denies a new object", func(t *testing.T) {
		cluster, logBuf := edited(t)
		cluster.policy = deny(apierrors.NewForbidden(deployments, "shop", errors.New("not on a Friday")))

		cluster.unchangedBy(func() {
			requireExitCode(t, cluster.execute(Options{}, deployment(9090), service(9090)), opmexit.ExitGeneralError)
		}, service(80))

		assert.Empty(t, cluster.storedOf(), "nothing is taken and nothing is applied")
		assert.Contains(t, logBuf.String(), "not on a Friday")
		assert.Contains(t, logBuf.String(), "before any change: the cluster would refuse 2 of 2 resource(s)")
	})

	t.Run("a conflict", func(t *testing.T) {
		cluster, logBuf := edited(t, deployment(80))
		cluster.policy = deny(apierrors.NewConflict(deployments, "shop", errors.New("somebody else writes")))

		cluster.unchangedBy(func() {
			requireExitCode(t, cluster.execute(Options{}, deployment(9090), service(9090)), opmexit.ExitGeneralError)
		}, deployment(80), service(80))

		assert.Empty(t, cluster.storedOf(), "nothing is taken and nothing is applied")
		assert.Contains(t, logBuf.String(), "somebody else writes")
	})

	// It never gets a verdict, so it would keep the apply from ever going on.
	t.Run("a webhook without dry-run support does not count", func(t *testing.T) {
		cluster, logBuf := edited(t, deployment(80))
		cluster.lose(func(_ context.Context, resource string, _ types.PatchType, opts metav1.PatchOptions) error {
			if resource == "deployments" && len(opts.DryRun) > 0 {
				return apierrors.NewBadRequest("admission webhook \"w\" does not support dry run")
			}
			return nil
		})

		require.NoError(t, cluster.execute(Options{}, deployment(9090), service(9090)), logBuf.String())

		cluster.assertPorts(service(9090), map[string]int64{"http": 9090})
		cluster.assertPorts(deployment(9090), map[string]int64{"http": 9090})
	})
}

// kubectl changes the port again after the check accepted the object: it is
// taken back once more, and no third time.
func TestExecute_ChangedAgainBeforeTheApply(t *testing.T) {
	withReleasedCLIVersion(t)
	// Of the patches of the Service, these two are its applies: a dry run, a
	// takeover and a second dry run come before each.
	const firstApply, secondApply = 4, 7
	changedBefore := func(t *testing.T, changes map[int]int64) (*managedCluster, *bytes.Buffer) {
		logBuf := captureLog(t)
		cluster := newManagedCluster(t)
		cluster.applyAs(byCLI, service(80))
		cluster.editAs(byEdit, service(80), setPort(8080))
		patches := 0
		cluster.noAnswer = func(verb, _ string) error {
			if verb == "patch" {
				patches++
				if port, ok := changes[patches]; ok {
					cluster.editAs(byEdit, service(80), setPort(port))
				}
			}
			return nil
		}
		return cluster, logBuf
	}

	t.Run("once", func(t *testing.T) {
		cluster, logBuf := changedBefore(t, map[int]int64{firstApply: 8081})

		require.NoError(t, cluster.execute(Options{}, service(9090)), logBuf.String())

		cluster.assertPorts(service(9090), map[string]int64{"http": 9090})
		assert.Equal(t, 2, cluster.takeovers)
		assert.Contains(t, logBuf.String(), tookLine(service(9090), 8080, byEdit))
		assert.Contains(t, logBuf.String(), tookLine(service(9090), 8081, byEdit))
	})

	t.Run("each time", func(t *testing.T) {
		cluster, logBuf := changedBefore(t, map[int]int64{firstApply: 8081, secondApply: 8082})

		requireExitCode(t, cluster.execute(Options{}, service(9090)), opmexit.ExitGeneralError)

		assert.Equal(t, 2, cluster.takeovers, "no third time")
		cluster.assertPorts(service(80), map[string]int64{"http": 8082})
		assert.Contains(t, logBuf.String(), "Duplicate value")
	})
}

// lostAnswers answers a patch with what instead returns, when that is not nil,
// while the cluster judges and stores the patch.
type lostAnswers struct {
	dynamic.Interface
	instead func(ctx context.Context, resource string, pt types.PatchType, opts metav1.PatchOptions) error
}

func (l lostAnswers) Resource(gvr schema.GroupVersionResource) dynamic.NamespaceableResourceInterface {
	return lostResource{l.Interface.Resource(gvr), gvr.Resource, l}
}

type lostResource struct {
	dynamic.NamespaceableResourceInterface
	resource string
	answers  lostAnswers
}

func (l lostResource) Namespace(namespace string) dynamic.ResourceInterface {
	return lostPatch{l.NamespaceableResourceInterface.Namespace(namespace), l.resource, l.answers}
}

type lostPatch struct {
	dynamic.ResourceInterface
	resource string
	answers  lostAnswers
}

// lose makes instead answer in place of the cluster.
func (c *managedCluster) lose(instead func(ctx context.Context, resource string, pt types.PatchType, opts metav1.PatchOptions) error) {
	c.client.Dynamic = lostAnswers{c.client.Dynamic, instead}
}

func (l lostPatch) Patch(ctx context.Context, name string, pt types.PatchType, data []byte, opts metav1.PatchOptions, sub ...string) (*unstructured.Unstructured, error) {
	out, err := l.ResourceInterface.Patch(ctx, name, pt, data, opts, sub...)
	if lost := l.answers.instead(ctx, l.resource, pt, opts); lost != nil {
		return nil, lost
	}
	return out, err
}

// The cluster stores the takeover and its answer is lost: the object says
// whether the field was taken, and the output names it.
func TestExecute_TheAnswerToTheTakeoverIsLost(t *testing.T) {
	withReleasedCLIVersion(t)
	reset := errors.New("connection reset by peer")
	conflict := apierrors.NewConflict(schema.GroupResource{Resource: "services"}, "shop", errors.New("the object has been modified"))
	edited := func(t *testing.T, answer error) (*managedCluster, *bytes.Buffer) {
		logBuf := captureLog(t)
		cluster := newManagedCluster(t)
		cluster.applyAs(byCLI, service(80))
		cluster.editAs(byEdit, service(80), setPort(8080))
		cluster.lose(func(_ context.Context, _ string, pt types.PatchType, _ metav1.PatchOptions) error {
			if pt == types.MergePatchType {
				return answer
			}
			return nil
		})
		return cluster, logBuf
	}

	// The API server answers a request that a proxy repeats with a conflict.
	for name, answer := range map[string]error{"no answer": reset, "a conflict with itself": conflict} {
		t.Run(name+", and it was stored", func(t *testing.T) {
			cluster, logBuf := edited(t, answer)

			require.NoError(t, cluster.execute(Options{}, service(9090)), logBuf.String())

			assert.Equal(t, 1, cluster.takeovers)
			cluster.assertPorts(service(9090), map[string]int64{"http": 9090})
			assert.Contains(t, logBuf.String(), tookLine(service(9090), 8080, byEdit))
		})
	}

	t.Run("and it was not stored", func(t *testing.T) {
		cluster, logBuf := edited(t, nil)
		cluster.noAnswer = func(verb, _ string) error {
			if verb == "patch" && cluster.refused > 0 {
				return reset
			}
			return nil
		}

		cluster.unchangedBy(func() { require.Error(t, cluster.execute(Options{}, service(9090))) }, service(80))

		assert.Contains(t, logBuf.String(), "connection reset by peer")
		assert.Contains(t, logBuf.String(), "before any change")
		assert.NotContains(t, logBuf.String(), "the ownership of "+entryField(service(80), 8080))
	})

	t.Run("and the object cannot be read", func(t *testing.T) {
		cluster, logBuf := edited(t, reset)
		cluster.noAnswer = func(verb, _ string) error {
			if verb == "get" && cluster.takeovers > 0 {
				return reset
			}
			return nil
		}

		require.Error(t, cluster.execute(Options{}, service(9090)))

		cluster.assertPorts(service(80), map[string]int64{"http": 8080})
		assert.NotEmpty(t, logLine(logBuf.String(), "Service/shop: the cluster gave no answer", entryField(service(80), 8080)+" may have changed", byEdit), logBuf.String())
		assert.NotContains(t, logBuf.String(), "before any change")
	})
}

// The check after the takeover gets no answer: that is no refusal.
func TestExecute_NoAnswerAfterTheTakeover(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	cluster := newManagedCluster(t)
	cluster.applyAs(byCLI, service(80))
	cluster.editAs(byEdit, service(80), setPort(8080))
	cluster.noAnswer = func(verb, _ string) error {
		if verb == "patch" && cluster.takeovers > 0 {
			return apierrors.NewInternalError(errors.New("etcd leader changed"))
		}
		return nil
	}

	require.Error(t, cluster.execute(Options{}, service(9090)))

	cluster.assertPorts(service(80), map[string]int64{"http": 8080})
	assert.Contains(t, logBuf.String(), "try again")
	assert.Contains(t, logBuf.String(), "only the ownership of")
	assert.NotContains(t, logBuf.String(), "nothing was written")
}

// What was taken when a signal arrives is named, because no later apply would.
func TestExecute_InterruptedDuringTheTakeover(t *testing.T) {
	withReleasedCLIVersion(t)
	for name, objects := range map[string]int{"of the first of two objects": 2, "of the last object": 1} {
		t.Run(name, func(t *testing.T) {
			logBuf := captureLog(t)
			cluster := editedShop(t)
			// A canceled request loses its answer, while the cluster stores it.
			cluster.lose(func(ctx context.Context, _ string, _ types.PatchType, _ metav1.PatchOptions) error { return ctx.Err() })
			arrived := make(chan os.Signal, 1)
			signal.Notify(arrived, syscall.SIGTERM)
			defer signal.Stop(arrived)
			cluster.beforeTakeover = func(int) {
				require.NoError(t, syscall.Kill(syscall.Getpid(), syscall.SIGTERM))
				<-arrived
				time.Sleep(200 * time.Millisecond) // the apply hears it at about the same time
			}

			err := cluster.execute(Options{}, []*unstructured.Unstructured{service(9090), deployment(9090)}[:objects]...)

			require.ErrorContains(t, err, "apply interrupted: nothing was applied")
			assert.Equal(t, 1, cluster.takeovers)
			assert.Len(t, cluster.storedOf(), 1, "nothing is applied")
			assert.Equal(t, 1, strings.Count(logBuf.String(), "only the ownership of"), logBuf.String())
			assert.Zero(t, tookLines(logBuf), logBuf.String())
		})
	}
}

// A finished task is refused as well and has its own answer: it does not
// stand in the way of the takeover.
func TestExecute_AFinishedTaskDoesNotStopTheTakeover(t *testing.T) {
	withReleasedCLIVersion(t)
	for name, tc := range map[string]struct {
		ran     string
		deletes []string
	}{
		"it changed and is replaced":        {ran: "v1", deletes: []string{"jobs/migrate"}},
		"it is unchanged and is left alone": {ran: "v2"},
	} {
		t.Run(name, func(t *testing.T) {
			logBuf := captureLog(t)
			// A policy rewrote the image at creation, so that the cluster
			// refuses the unchanged one too.
			jobs := jobCluster(t, migrationJob("mirrored", finishedConditions))
			recordingTasks(t, jobs, migrationJob(tc.ran, nil))
			cluster := manageFields(t, jobs)
			cluster.applyAs(byCLI, service(80))
			cluster.editAs(byEdit, service(80), setPort(8080))

			require.NoError(t, cluster.execute(Options{}, migrationJob("v2", nil), service(9090)), logBuf.String())

			assert.Equal(t, tc.deletes, cluster.deletes())
			cluster.assertPorts(service(9090), map[string]int64{"http": 9090})
			assert.Contains(t, logBuf.String(), tookLine(service(9090), 8080, byEdit))
		})
	}
}

// A port that another program holds is not taken, and the refusal says who
// holds it. The port that kubectl changed on the other object waits.
func TestExecute_ARefusalNamesTheOtherProgram(t *testing.T) {
	withReleasedCLIVersion(t)
	for name, change := range map[string]func(c *managedCluster){
		"it changed the port": func(c *managedCluster) {
			c.editAs(byOther, service(80), setPort(8080))
		},
		"it holds the port that kubectl changed as well": func(c *managedCluster) {
			c.editAs(byEdit, service(80), setPort(8080))
			ports := shop("v1", "Service", map[string]any{"ports": []any{map[string]any{"name": "http", "port": int64(8080)}}})
			c.applyAs(byOther, ports)
		},
		"it holds only a detail of the port that kubectl changed": func(c *managedCluster) {
			c.editAs(byEdit, service(80), setPort(8080))
			c.editAs(byOther, service(80), func(live *unstructured.Unstructured) {
				portsOf(live)[0].(map[string]any)["appProtocol"] = "kubernetes.io/h2c"
			})
		},
	} {
		t.Run(name, func(t *testing.T) {
			logBuf := captureLog(t)
			cluster := newManagedCluster(t)
			cluster.applyAs(byCLI, deployment(80), service(80))
			cluster.editAs(byEdit, deployment(80), setPort(8080))
			change(cluster)

			cluster.unchangedBy(func() {
				err := cluster.execute(Options{}, deployment(9090), service(9090))
				requireExitCode(t, err, opmexit.ExitGeneralError)
			}, deployment(80), service(80))

			assert.Empty(t, cluster.storedOf(), "nothing is taken and nothing is applied")
			assert.Contains(t, logBuf.String(), `spec.ports[1].name: Duplicate value: "http"`, "the refusal stays")
			assert.NotEmpty(t, logLine(logBuf.String(), "Service/shop",
				byOther+" holds "+entryField(service(80), 8080)+", and OPM takes back only what kubectl changed"), logBuf.String())
			assert.NotContains(t, logBuf.String(), byEdit+" holds", "OPM would take it from kubectl")
			assert.Zero(t, tookLines(logBuf), logBuf.String())
		})
	}
}

// The refusal of a fixed node port reads like no answer, and trying again would
// never help.
func TestExecute_AFixedNodePortOfAnotherProgramIsRefused(t *testing.T) {
	withReleasedCLIVersion(t)
	nodePort := func(port int64) *unstructured.Unstructured {
		obj := service(port)
		portsOf(obj)[0].(map[string]any)["nodePort"] = int64(30080)
		return obj
	}
	logBuf := captureLog(t)
	cluster := newManagedCluster(t)
	cluster.applyAs(byCLI, nodePort(80))
	cluster.editAs(byOther, nodePort(80), setPort(8080))

	cluster.unchangedBy(func() {
		requireExitCode(t, cluster.execute(Options{}, nodePort(9090)), opmexit.ExitGeneralError)
	}, service(80))

	assert.NotEmpty(t, logLine(logBuf.String(), "Service/shop", byOther+" holds "+entryField(service(80), 8080)), logBuf.String())
	assert.Contains(t, logBuf.String(), "the cluster would refuse 1 of 1 resource(s)")
	assert.NotContains(t, logBuf.String(), "try again")
}

// writeInBetween is a write of another program that has nothing to do with
// the port.
func (c *managedCluster) writeInBetween(attempt int) {
	c.editAs("kube-controller-manager", service(80), func(live *unstructured.Unstructured) {
		live.SetAnnotations(map[string]string{"seen": fmt.Sprint(attempt)})
	})
}

// withProtocol renders the protocol too, so that opm holds all that kubectl edit
// holds of the port.
func withProtocol(obj *unstructured.Unstructured) *unstructured.Unstructured {
	for _, p := range portsOf(obj) {
		p.(map[string]any)["protocol"] = "TCP"
	}
	return obj
}

func TestExecute_AWriteBeforeTheTakeover(t *testing.T) {
	withReleasedCLIVersion(t)

	edited := func(t *testing.T) (*managedCluster, *bytes.Buffer) {
		logBuf := captureLog(t)
		cluster := newManagedCluster(t)
		cluster.applyAs(byCLI, service(80))
		cluster.editAs(byEdit, service(80), setPort(8080))
		return cluster, logBuf
	}

	t.Run("once, and the object is read again", func(t *testing.T) {
		cluster, logBuf := edited(t)
		cluster.beforeTakeover = func(attempt int) {
			if attempt == 1 {
				cluster.writeInBetween(attempt)
			}
		}

		require.NoError(t, cluster.execute(Options{}, service(9090)), logBuf.String())

		assert.Equal(t, 2, cluster.takeovers)
		cluster.assertPorts(service(9090), map[string]int64{"http": 9090})
		assert.Equal(t, "1", cluster.stands(service(9090)).GetAnnotations()["seen"], "the other write stays")
		assert.Equal(t, 1, tookLines(logBuf), logBuf.String())
	})

	// opm holds the port together with kubectl, so what opm holds is the same
	// before and after the takeover.
	shared := func(t *testing.T) (*managedCluster, *bytes.Buffer) {
		cluster, logBuf := edited(t)
		cluster.applyAs(byCLI, withProtocol(service(8080)))
		cluster.beforeTakeover = func(attempt int) {
			if attempt == 1 {
				cluster.writeInBetween(attempt)
			}
		}
		return cluster, logBuf
	}

	t.Run("and opm shares the port already", func(t *testing.T) {
		cluster, logBuf := shared(t)

		require.NoError(t, cluster.execute(Options{}, withProtocol(service(9090))), logBuf.String())

		assert.Equal(t, 2, cluster.takeovers)
		cluster.assertPorts(service(9090), map[string]int64{"http": 9090})
		assert.Equal(t, 1, tookLines(logBuf), logBuf.String())
	})

	t.Run("opm shares the port already, and the answer is lost", func(t *testing.T) {
		cluster, logBuf := shared(t)
		cluster.lose(func(_ context.Context, _ string, pt types.PatchType, _ metav1.PatchOptions) error {
			if pt == types.MergePatchType {
				return errors.New("connection reset by peer")
			}
			return nil
		})

		require.Error(t, cluster.execute(Options{}, withProtocol(service(9090))))

		assert.NotEmpty(t, logLine(logBuf.String(), entryField(service(80), 8080)+" may have changed"), logBuf.String())
		assert.NotContains(t, logBuf.String(), "only the ownership")
	})

	t.Run("that took the port out of the way", func(t *testing.T) {
		cluster, logBuf := edited(t)
		cluster.beforeTakeover = func(int) { cluster.editAs(byEdit, service(80), setPort(9090)) }

		require.NoError(t, cluster.execute(Options{}, service(9090)), logBuf.String())

		assert.Equal(t, 1, cluster.takeovers, "the check is accepted, so nothing is left to take")
		cluster.assertPorts(service(9090), map[string]int64{"http": 9090})
		assert.Zero(t, tookLines(logBuf), logBuf.String())
	})

	t.Run("each time", func(t *testing.T) {
		cluster, logBuf := edited(t)
		cluster.beforeTakeover = cluster.writeInBetween

		err := cluster.execute(Options{}, service(9090))

		require.Error(t, err)
		var exitErr *opmexit.ExitError
		require.ErrorAs(t, err, &exitErr)
		assert.NotZero(t, exitErr.Code)
		assert.Equal(t, 3, cluster.takeovers)
		cluster.assertPorts(service(80), map[string]int64{"http": 8080})
		for _, w := range cluster.storedOf() {
			assert.NotContains(t, w, "apply-patch", "nothing is applied")
		}
		assert.Zero(t, tookLines(logBuf), logBuf.String())
	})
}

// A second refusal has another cause. The apply ends with it, and says that
// no value changed.
func TestExecute_RefusedAgainAfterTheTakeover(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	cluster := newManagedCluster(t)
	cluster.applyAs(byCLI, service(80))
	cluster.editAs(byEdit, service(80), setPort(8080))
	// A policy is asked only about a valid object, so it is not heard before
	// the takeover.
	cluster.policy = func(obj *unstructured.Unstructured) error {
		if portsOf(obj)[0].(map[string]any)["port"] != int64(9090) {
			return nil
		}
		return apierrors.NewForbidden(schema.GroupResource{Resource: "services"}, "shop", errors.New("port 9090 is not allowed"))
	}

	err := cluster.execute(Options{}, service(9090))

	requireExitCode(t, err, opmexit.ExitGeneralError)
	assert.Equal(t, 1, cluster.takeovers, "no second takeover")
	assert.Equal(t, []string{"application/merge-patch+json services shop"}, cluster.storedOf(), "nothing is applied")
	cluster.assertPorts(service(80), map[string]int64{"http": 8080})
	said := logBuf.String() + err.Error()
	assert.Contains(t, said, "port 9090 is not allowed")
	assert.Contains(t, said, "only the ownership", "the user is told that no value changed")
	assert.Contains(t, said, entryField(service(80), 8080))
}

// The first object was taken over when the second one is refused again: the
// output says so for both, and nothing is applied.
func TestExecute_ASecondRefusalAfterAnotherTakeover(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	cluster := editedShop(t)
	cluster.policy = func(obj *unstructured.Unstructured) error {
		// Heard only once the object is valid, so after the takeover.
		if obj.GetKind() != "Deployment" || portsOf(obj)[0].(map[string]any)["containerPort"] != int64(9090) {
			return nil
		}
		return apierrors.NewForbidden(schema.GroupResource{Group: "apps", Resource: "deployments"}, "shop", errors.New("not on a Friday"))
	}

	err := cluster.execute(Options{}, deployment(9090), service(9090))

	requireExitCode(t, err, opmexit.ExitGeneralError)
	cluster.assertPorts(service(80), map[string]int64{"http": 8080})
	cluster.assertPorts(deployment(80), map[string]int64{"http": 8080})
	for _, obj := range []*unstructured.Unstructured{deployment(80), service(80)} {
		assert.NotEmpty(t, logLine(logBuf.String(), obj.GetKind()+"/shop: only the ownership", entryField(obj, 8080)), logBuf.String())
	}
	assert.Contains(t, logBuf.String(), "not on a Friday")
	assert.NotContains(t, logBuf.String(), "before any change")
	assert.Zero(t, tookLines(logBuf), logBuf.String())
}

// What is in a namespace that the same apply changes is not checked before,
// so it is repaired in its turn.
func TestExecute_AnObjectThatWasNotCheckedIsRepairedInItsTurn(t *testing.T) {
	withReleasedCLIVersion(t)
	namespace := func(label string) *unstructured.Unstructured {
		ns := shop("v1", "Namespace", nil)
		delete(ns.Object, "spec")
		ns.SetName("default")
		ns.SetNamespace("")
		labels := ns.GetLabels()
		labels["policy"] = label
		ns.SetLabels(labels)
		return ns
	}

	t.Run("kubectl changed the port", func(t *testing.T) {
		logBuf := captureLog(t)
		cluster := newManagedCluster(t)
		cluster.applyAs(byCLI, namespace("open"), service(80))
		cluster.editAs(byEdit, service(80), setPort(8080))

		require.NoError(t, cluster.execute(Options{}, namespace("closed"), service(9090)), logBuf.String())

		assert.Equal(t, "closed", cluster.stands(namespace("")).GetLabels()["policy"])
		cluster.assertPorts(service(9090), map[string]int64{"http": 9090})
		assert.Contains(t, logBuf.String(), tookLine(service(9090), 8080, byEdit))
	})

	t.Run("it came back from the controller, with a port that is gone", func(t *testing.T) {
		logBuf := captureLog(t)
		cluster := newManagedCluster(t)
		cluster.applyAs(byCLI, namespace("open"))
		old := service(80)
		addPort("old", 7000)(old)
		cluster.applyAs(byController, old)
		cluster.editAs(byEdit, service(80), setPort(8080))

		require.NoError(t, cluster.execute(Options{}, namespace("closed"), service(9090)), logBuf.String())

		cluster.assertPorts(service(9090), map[string]int64{"http": 9090})
		assert.Contains(t, logBuf.String(), tookLine(service(9090), 8080, byEdit))
		removes := logLine(logBuf.String(), "Service/shop: removes", "7000", "which the controller applied")
		assert.NotEmpty(t, removes, logBuf.String())
		assert.Equal(t, 1, strings.Count(logBuf.String(), "removes "), logBuf.String())
	})

	t.Run("refused again for another reason", func(t *testing.T) {
		logBuf := captureLog(t)
		cluster := newManagedCluster(t)
		cluster.applyAs(byCLI, namespace("open"), service(80))
		cluster.editAs(byEdit, service(80), setPort(8080))
		cluster.policy = func(obj *unstructured.Unstructured) error {
			if obj.GetKind() != "Service" || portsOf(obj)[0].(map[string]any)["port"] != int64(9090) {
				return nil
			}
			return apierrors.NewForbidden(schema.GroupResource{Resource: "services"}, "shop", errors.New("not on a Friday"))
		}

		err := cluster.execute(Options{}, namespace("closed"), service(9090))

		requireExitCode(t, err, opmexit.ExitGeneralError)
		assert.Contains(t, logBuf.String(), "not on a Friday")
		assert.NotEmpty(t, logLine(logBuf.String(), "Service/shop: only the ownership", entryField(service(80), 8080)), logBuf.String())
		assert.Zero(t, tookLines(logBuf), logBuf.String())
	})

	t.Run("and the answer to its apply is lost", func(t *testing.T) {
		logBuf := captureLog(t)
		cluster := newManagedCluster(t)
		cluster.applyAs(byCLI, namespace("open"), service(80))
		cluster.editAs(byEdit, service(80), setPort(8080))
		cluster.lose(func(_ context.Context, resource string, pt types.PatchType, opts metav1.PatchOptions) error {
			if resource == "services" && pt == types.ApplyPatchType && len(opts.DryRun) == 0 && cluster.takeovers > 0 {
				return errors.New("connection reset by peer")
			}
			return nil
		})

		require.Error(t, cluster.execute(Options{}, namespace("closed"), service(9090)))

		cluster.assertPorts(service(9090), map[string]int64{"http": 9090})
		assert.NotEmpty(t, logLine(logBuf.String(), tookLine(service(9090), 8080, byEdit), "the value may have changed"), logBuf.String())
		assert.NotContains(t, logBuf.String(), "no value changed")
	})

	t.Run("and the object after it stays refused", func(t *testing.T) {
		logBuf := captureLog(t)
		cluster := newManagedCluster(t)
		cluster.applyAs(byCLI, namespace("open"), service(80), deployment(80))
		cluster.editAs(byEdit, service(80), setPort(8080))
		cluster.editAs(byOther, deployment(80), setPort(8080))

		requireExitCode(t, cluster.execute(Options{}, namespace("closed"), service(9090), deployment(9090)), opmexit.ExitGeneralError)

		assert.Equal(t, "closed", cluster.stands(namespace("")).GetLabels()["policy"])
		cluster.assertPorts(service(9090), map[string]int64{"http": 9090})
		cluster.assertPorts(deployment(80), map[string]int64{"http": 8080})
		assert.Contains(t, logBuf.String(), "1 of 3 resource(s) refused, 2 applied and recorded")
	})

	t.Run("another program changed the port", func(t *testing.T) {
		logBuf := captureLog(t)
		cluster := newManagedCluster(t)
		cluster.applyAs(byCLI, namespace("open"), service(80))
		cluster.editAs(byOther, service(80), setPort(8080))

		cluster.unchangedBy(func() {
			err := cluster.execute(Options{}, namespace("closed"), service(9090))
			requireExitCode(t, err, opmexit.ExitGeneralError)
		}, service(80))

		assert.NotEmpty(t, logLine(logBuf.String(), "Service/shop", byOther+" holds "+entryField(service(80), 8080)), logBuf.String())
	})
}

// A dry run writes nothing, a takeover included.
func TestExecute_DryRunTakesNothing(t *testing.T) {
	withReleasedCLIVersion(t)
	captureLog(t)
	cluster := editedShop(t)

	cluster.unchangedBy(func() {
		// What it reports is not the matter of this test.
		_ = cluster.execute(Options{DryRun: true}, deployment(9090), service(9090))
	}, deployment(80), service(80))

	assert.Empty(t, cluster.stored())
}

// The render itself uses a name twice, and the object does not exist yet:
// there is nobody to take anything from.
func TestExecute_ANewObjectWithAMistakeStaysRefused(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	cluster := newManagedCluster(t)
	twice := service(80)
	addPort("http", 8080)(twice)

	err := cluster.execute(Options{}, twice)

	requireExitCode(t, err, opmexit.ExitGeneralError)
	assert.Contains(t, logBuf.String(), `spec.ports[1].name: Duplicate value: "http"`)
	assert.Empty(t, cluster.stored())
}

// `opm controller install` applies its own objects one by one, and takes
// nothing back.
func TestApplyOne_TakesNothingBack(t *testing.T) {
	cluster := editedShop(t)

	cluster.unchangedBy(func() {
		_, err := kubernetes.ApplyOne(context.Background(), cluster.client, service(9090), kubernetes.ApplyOptions{})
		assert.True(t, apierrors.IsInvalid(err), "%v", err)
	}, service(80))
}
