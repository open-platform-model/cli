package apply

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	opmexit "github.com/open-platform-model/cli/internal/exit"
)

func wouldTakeLine(obj *unstructured.Unstructured, port int64, manager string) string {
	return fmt.Sprintf("%s/shop: would take %s back from %s; the rest of this object is not checked", obj.GetKind(), entryField(obj, port), manager)
}

// dryRun is a dry run, which has to leave every object of live as it is.
func (c *managedCluster) dryRun(live []*unstructured.Unstructured, objs ...*unstructured.Unstructured) error {
	c.t.Helper()
	var err error
	c.unchangedBy(func() { err = c.execute(Options{DryRun: true}, objs...) }, live...)
	assert.Empty(c.t, c.stored(), "a dry run writes nothing")
	assert.Empty(c.t, c.deletes(), "a dry run deletes nothing")
	return err
}

// The dry run says what the apply after it takes back, no more and no less.
func TestExecute_DryRunSaysWhatTheApplyTakesBack(t *testing.T) {
	withReleasedCLIVersion(t)
	withPort := func(obj *unstructured.Unstructured, name string, number int64) *unstructured.Unstructured {
		addPort(name, number)(obj)
		return obj
	}
	nodePort := func(port int64) *unstructured.Unstructured {
		obj := service(port)
		portsOf(obj)[0].(map[string]any)["nodePort"] = int64(30080)
		return obj
	}
	type taken struct {
		from    *unstructured.Unstructured
		port    int64
		manager string
	}
	for name, tc := range map[string]struct {
		before func(c *managedCluster)
		render []*unstructured.Unstructured
		takes  []taken
	}{
		"kubectl changed the port of two objects": {
			before: func(c *managedCluster) {
				c.applyAs(byCLI, deployment(80), service(80))
				c.editAs(byEdit, deployment(80), setPort(8080))
				c.editAs(byEdit, service(80), setPort(8080))
			},
			render: []*unstructured.Unstructured{deployment(9090), service(9090)},
			takes:  []taken{{deployment(80), 8080, byEdit}, {service(80), 8080, byEdit}},
		},
		"the instance came back from the controller": {
			before: func(c *managedCluster) { c.applyAs(byController, service(80)) },
			render: []*unstructured.Unstructured{service(9090)},
			takes:  []taken{{service(80), 80, byController}},
		},
		"two ports of one object": {
			before: func(c *managedCluster) {
				c.applyAs(byCLI, withPort(service(80), "admin", 81))
				c.editAs(byEdit, service(80), setPort(8080))
				c.editAs("kubectl-patch", service(80), func(live *unstructured.Unstructured) {
					portsOf(live)[1].(map[string]any)["port"] = int64(8081)
				})
			},
			render: []*unstructured.Unstructured{withPort(service(9090), "admin", 9091)},
			takes:  []taken{{service(80), 8080, byEdit}, {service(80), 8081, "kubectl-patch"}},
		},
		// The cluster answers with an internal error, which reads like no
		// answer.
		"a fixed node port": {
			before: func(c *managedCluster) {
				c.applyAs(byCLI, nodePort(80))
				c.editAs(byEdit, service(80), setPort(8080))
			},
			render: []*unstructured.Unstructured{nodePort(9090)},
			takes:  []taken{{service(80), 8080, byEdit}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			logBuf := captureLog(t)
			cluster := newManagedCluster(t)
			tc.before(cluster)

			require.NoError(t, cluster.dryRun(tc.render, tc.render...), logBuf.String())

			said := logBuf.String()
			for _, take := range tc.takes {
				assert.Contains(t, said, wouldTakeLine(take.from, take.port, take.manager))
			}
			assert.Equal(t, len(tc.takes), strings.Count(said, "would take"), said)
			assert.Contains(t, said, fmt.Sprintf("dry run complete: %d resources would be applied", len(tc.render)))
			assert.NotContains(t, strings.ToLower(said), "duplicate", "the refusal is answered")
			assert.Zero(t, tookLines(logBuf), "nothing was taken yet")

			logBuf.Reset()
			require.NoError(t, cluster.execute(Options{}, tc.render...), logBuf.String())
			for _, take := range tc.takes {
				assert.Contains(t, logBuf.String(), tookLine(take.from, take.port, take.manager))
			}
			assert.Equal(t, len(tc.takes), tookLines(logBuf), logBuf.String())
		})
	}
}

// A task that finished is refused as well and has its own answer, in the dry
// run as in the apply.
func TestExecute_DryRunWithAFinishedTaskSaysWhatIsTaken(t *testing.T) {
	withReleasedCLIVersion(t)
	for name, tc := range map[string]struct {
		ran, says string
	}{
		"it changed and would be replaced":  {ran: "v1", says: "would replace"},
		"it is unchanged and is left alone": {ran: "v2", says: "unchanged"},
	} {
		t.Run(name, func(t *testing.T) {
			logBuf := captureLog(t)
			jobs := jobCluster(t, migrationJob("mirrored", finishedConditions))
			recordingTasks(t, jobs, migrationJob(tc.ran, nil))
			cluster := manageFields(t, jobs)
			cluster.applyAs(byCLI, service(80))
			cluster.editAs(byEdit, service(80), setPort(8080))

			require.NoError(t, cluster.dryRun([]*unstructured.Unstructured{service(80)}, migrationJob("v2", nil), service(9090)), logBuf.String())

			assert.Contains(t, logBuf.String(), wouldTakeLine(service(80), 8080, byEdit))
			assert.NotEmpty(t, logLine(logBuf.String(), "Job/default/migrate", tc.says), logBuf.String())
		})
	}
}

// The apply does not check what is in a namespace that it changes, and
// repairs it in its turn. The dry run can ask, so it says it.
func TestExecute_DryRunOfAnObjectInAChangedNamespace(t *testing.T) {
	withReleasedCLIVersion(t)
	namespace := func(label string) *unstructured.Unstructured {
		return &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": "v1", "kind": "Namespace",
			"metadata": map[string]any{"name": "default", "labels": map[string]any{
				"app.kubernetes.io/managed-by": "opm-cli", "module-instance.opmodel.dev/uuid": "uuid-1", "policy": label,
			}},
		}}
	}
	logBuf := captureLog(t)
	cluster := newManagedCluster(t)
	cluster.applyAs(byCLI, namespace("open"), service(80))
	cluster.editAs(byEdit, service(80), setPort(8080))

	live := []*unstructured.Unstructured{namespace("open"), service(80)}
	require.NoError(t, cluster.dryRun(live, namespace("closed"), service(9090)), logBuf.String())

	assert.Contains(t, logBuf.String(), wouldTakeLine(service(80), 8080, byEdit))
	assert.Contains(t, logBuf.String(), "dry run complete: 2 resources would be applied")
}

// Where the apply would stop and take nothing, the dry run fails and promises
// nothing.
func TestExecute_DryRunPromisesNothingWhenOneObjectStaysRefused(t *testing.T) {
	withReleasedCLIVersion(t)
	noImage := deployment(9090)
	delete(containersOf(noImage)[0].(map[string]any), "image")

	for name, tc := range map[string]struct {
		deployment *unstructured.Unstructured
		fault      func(c *managedCluster)
		says       string
	}{
		"a mistake in the module": {
			deployment: noImage,
			fault:      func(*managedCluster) {},
			says:       "containers[0].image",
		},
		"no answer about it": {
			deployment: deployment(9090),
			fault: func(c *managedCluster) {
				c.noAnswer = func(verb, resource string) error {
					if verb == "patch" && resource == "deployments" {
						return apierrors.NewInternalError(errors.New("etcd leader changed"))
					}
					return nil
				}
			},
			says: "etcd leader changed",
		},
	} {
		t.Run(name, func(t *testing.T) {
			logBuf := captureLog(t)
			cluster := editedShop(t)
			tc.fault(cluster)

			err := cluster.dryRun([]*unstructured.Unstructured{deployment(80), service(80)}, tc.deployment, service(9090))

			requireExitCode(t, err, opmexit.ExitGeneralError)
			assert.Contains(t, logBuf.String(), tc.says)
			assert.Contains(t, logBuf.String(), `spec.ports[1].name: Duplicate value: "http"`)
			assert.Contains(t, logBuf.String(), "2 of 2 resource(s) would be refused")
			assert.NotContains(t, logBuf.String(), "would take")
		})
	}

	t.Run("a task that still runs", func(t *testing.T) {
		logBuf := captureLog(t)
		cluster := manageFields(t, jobCluster(t, migrationJob("v1", nil)))
		cluster.applyAs(byCLI, service(80))
		cluster.editAs(byEdit, service(80), setPort(8080))

		err := cluster.dryRun([]*unstructured.Unstructured{service(80)}, migrationJob("v2", nil), service(9090))

		requireExitCode(t, err, opmexit.ExitGeneralError)
		assert.Contains(t, logBuf.String(), "the task still runs")
		assert.Contains(t, logBuf.String(), `spec.ports[1].name: Duplicate value: "http"`)
		assert.NotContains(t, logBuf.String(), "would take")
	})
}

// The dry run names the program that OPM does not take from, as the apply
// does.
func TestExecute_DryRunNamesTheOtherProgram(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	cluster := newManagedCluster(t)
	cluster.applyAs(byCLI, deployment(80), service(80))
	cluster.editAs(byEdit, deployment(80), setPort(8080))
	cluster.editAs(byOther, service(80), setPort(8080))

	err := cluster.dryRun([]*unstructured.Unstructured{deployment(80), service(80)}, deployment(9090), service(9090))

	requireExitCode(t, err, opmexit.ExitGeneralError)
	assert.Contains(t, logBuf.String(), `spec.ports[1].name: Duplicate value: "http"`, "the refusal stays")
	assert.NotEmpty(t, logLine(logBuf.String(), "Service/shop",
		byOther+" holds "+entryField(service(80), 8080)+", and OPM takes back only what kubectl changed"), logBuf.String())
	assert.NotContains(t, logBuf.String(), byEdit+" holds", "OPM would take it from kubectl")
	assert.NotContains(t, logBuf.String(), "would take")
}
