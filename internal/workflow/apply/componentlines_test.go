package apply

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	opmexit "github.com/open-platform-model/cli/internal/exit"
)

const (
	replicasLine = ".spec.replicas"
	typingError  = ".spec.replica"
)

// ofComponent is obj as the component renders it, with the lines that the
// module gives to the component.
func ofComponent(component string, obj *unstructured.Unstructured, lines ...string) *unstructured.Unstructured {
	out := obj
	if len(lines) > 0 {
		out = naming(obj, lines...)
	}
	labels := out.GetLabels()
	labels[opmlabels.ComponentName] = component
	out.SetLabels(labels)
	return out
}

func ignoredLine(kind, line string) string {
	return kind + `/shop: opmodel.dev/unmanaged-fields holds "` + line + `", which names no field that OPM can leave alone`
}

// requireWarnings checks that log holds each of want once, as a warning, and no
// other warning about a line of the annotation.
func requireWarnings(t *testing.T, log string, want ...string) {
	t.Helper()
	assert.Equal(t, len(want), strings.Count(log, "which names no field"), log)
	for _, line := range want {
		assert.Equal(t, 1, strings.Count(log, line), "%s once in:\n%s", line, log)
		assert.Contains(t, logLine(log, line), "WARN")
	}
}

// A module sets the annotation on a component, and each object of the component
// gets it. The Service is applied before the Deployment.
func TestExecute_ALineThatFitsAnotherObjectOfTheComponent(t *testing.T) {
	withReleasedCLIVersion(t)
	render := func(component string, lines ...string) []*unstructured.Unstructured {
		return []*unstructured.Unstructured{
			ofComponent("web", web(2, "shop:2"), lines...), ofComponent(component, service(80), lines...),
		}
	}
	// Both stand, and the Deployment was scaled by hand.
	both := func(c *managedCluster, objs []*unstructured.Unstructured) {
		c.applyAs(byCLI, objs...)
		c.editAs(byEdit, web(0, ""), scale(5))
	}
	typed := service(80)
	specOf(typed)["type"] = "ClusterIP"
	for name, tc := range map[string]struct {
		before   func(c *managedCluster, objs []*unstructured.Unstructured)
		render   []*unstructured.Unstructured
		warnings []string
		leaves   []string
	}{
		"a Service beside a Deployment": {
			before: both, render: render("web", replicasLine), leaves: []string{replicasLine},
		},
		"a Deployment beside a Service": {
			before: both,
			render: []*unstructured.Unstructured{ofComponent("web", web(5, "shop:2"), ".spec.type"), ofComponent("web", typed, ".spec.type")},
		},
		"the Deployment does not exist yet": {
			before: func(c *managedCluster, objs []*unstructured.Unstructured) { c.applyAs(byCLI, objs[1]) },
			render: render("web", replicasLine),
		},
		"no object of the component has the field": {
			before: both, render: render("web", typingError),
			warnings: []string{ignoredLine("Service", typingError), ignoredLine("Deployment", typingError)},
		},
		"a right line and a typing error": {
			before: both, render: render("web", replicasLine, typingError), leaves: []string{replicasLine},
			warnings: []string{ignoredLine("Service", typingError), ignoredLine("Deployment", typingError)},
		},
		"the line was set by hand": {
			before: func(c *managedCluster, objs []*unstructured.Unstructured) {
				both(c, objs)
				c.editAs(byAnnotate, service(80), setUnmanaged(replicasLine))
			},
			render: []*unstructured.Unstructured{ofComponent("web", web(2, "shop:2"), replicasLine), ofComponent("web", service(80))},
			leaves: []string{replicasLine}, warnings: []string{ignoredLine("Service", replicasLine)},
		},
		"another component has the field": {
			before: both, render: render("front", replicasLine), leaves: []string{replicasLine},
			warnings: []string{ignoredLine("Service", replicasLine)},
		},
	} {
		t.Run(name, func(t *testing.T) {
			logBuf := captureLog(t)
			cluster := newManagedCluster(t)
			tc.before(cluster, tc.render)

			for _, dryRun := range []bool{true, false} {
				logBuf.Reset()
				require.NoError(t, cluster.execute(Options{DryRun: dryRun}, tc.render...), logBuf.String())

				requireWarnings(t, logBuf.String(), tc.warnings...)
				requireLeaves(t, logBuf.String(), web(0, ""), tc.leaves...)
			}
		})
	}
}

// Whether another object has the field is known only when all were read, so the
// warnings come after the last object.
func TestExecute_TheWarningsComeAfterTheLastObject(t *testing.T) {
	withReleasedCLIVersion(t)
	render := []*unstructured.Unstructured{
		ofComponent("web", web(2, "shop:2"), typingError), ofComponent("web", service(80), typingError),
	}
	for name, dryRun := range map[string]bool{"apply": false, "dry run": true} {
		t.Run(name, func(t *testing.T) {
			logBuf := captureLog(t)
			cluster := newManagedCluster(t)
			cluster.applyAs(byCLI, render...)

			require.NoError(t, cluster.execute(Options{DryRun: dryRun}, render...), logBuf.String())

			log := logBuf.String()
			last := max(strings.LastIndex(log, "Deployment/default/shop"), strings.LastIndex(log, "Service/default/shop"))
			require.Positive(t, last, log)
			assert.Greater(t, strings.Index(log, "which names no field"), last, log)
		})
	}
}

// A dry run judges an object again that the apply would take back from kubectl.
// The rule is the same for it, whichever of the two it is.
func TestExecute_ALineThatFitsAnotherObjectBesideAPortTakenBack(t *testing.T) {
	withReleasedCLIVersion(t)
	for name, edited := range map[string]*unstructured.Unstructured{"of the Service": service(80), "of the Deployment": deployment(80)} {
		for line, warnings := range map[string][]string{
			replicasLine: nil,
			typingError:  {ignoredLine("Service", typingError), ignoredLine("Deployment", typingError)},
		} {
			t.Run(name+", "+line, func(t *testing.T) {
				logBuf := captureLog(t)
				cluster := newManagedCluster(t)
				render := func(port int64) []*unstructured.Unstructured {
					workload := deployment(port)
					specOf(workload)["replicas"] = int64(2)
					return []*unstructured.Unstructured{ofComponent("web", workload, line), ofComponent("web", service(port), line)}
				}
				cluster.applyAs(byCLI, render(80)...)
				cluster.editAs(byEdit, edited, setPort(8080))

				require.NoError(t, cluster.execute(Options{DryRun: true}, render(9090)...), logBuf.String())
				assert.Contains(t, logBuf.String(), wouldTakeLine(edited, 8080, byEdit))
				requireWarnings(t, logBuf.String(), warnings...)

				logBuf.Reset()
				require.NoError(t, cluster.execute(Options{}, render(9090)...), logBuf.String())
				assert.Contains(t, logBuf.String(), tookLine(edited, 8080, byEdit))
				requireWarnings(t, logBuf.String(), warnings...)
			})
		}
	}
}

// An object that fails in its turn still counts: one that could not be read may
// have the field, and one that the cluster refuses has it.
func TestExecute_ALineThatFitsAnObjectThatFailsInItsTurn(t *testing.T) {
	withReleasedCLIVersion(t)
	for name, fail := range map[string]func(c *managedCluster){
		"it cannot be read": func(c *managedCluster) { failingInItsTurn(c, func(int) bool { return true }) },
		"it is refused": func(c *managedCluster) {
			c.beforeWrite = func(int) {
				c.policy = func(obj *unstructured.Unstructured) error {
					if obj.GetKind() != "Deployment" {
						return nil
					}
					return apierrors.NewForbidden(schema.GroupResource{Group: "apps", Resource: "deployments"}, "shop", errors.New("closed"))
				}
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			withItsOwnClock(t, func(t *testing.T) {
				logBuf := captureLog(t)
				cluster := newManagedCluster(t)
				cluster.applyAs(byCLI, ofComponent("web", web(2, "shop:1"), replicasLine), ofComponent("web", service(80), replicasLine))
				fail(cluster)

				err := cluster.execute(Options{}, ofComponent("web", web(2, "shop:2"), replicasLine), ofComponent("web", service(9090), replicasLine))

				requireExitCode(t, err, opmexit.ExitGeneralError)
				cluster.assertPorts(service(9090), map[string]int64{"http": 9090})
				cluster.assertWeb(2, "shop:1")
				requireWarnings(t, logBuf.String())
			})
		})
	}
}
