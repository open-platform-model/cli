package apply

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
)

// keepValue is the keep annotation of the object in the cluster that is like
// obj, and "" without one.
func (c *managedCluster) keepValue(like *unstructured.Unstructured) string {
	return c.stands(like).GetAnnotations()[opmlabels.AnnotationKeep]
}

// markAnd is an edit that sets the keep annotation and then does edit.
func markAnd(value string, edit func(*unstructured.Unstructured)) func(*unstructured.Unstructured) {
	return func(obj *unstructured.Unstructured) {
		annotations := obj.GetAnnotations()
		if annotations == nil {
			annotations = map[string]string{}
		}
		annotations[opmlabels.AnnotationKeep] = value
		obj.SetAnnotations(annotations)
		if edit != nil {
			edit(obj)
		}
	}
}

// One command of kubectl may hold both the mark and the port. The apply takes
// the port back and leaves the mark, also in the applies after it.
func TestExecute_ATakeoverLeavesAMarkSetByHand(t *testing.T) {
	withReleasedCLIVersion(t)
	for name, before := range map[string]func(c *managedCluster){
		"one edit": func(c *managedCluster) {
			c.editAs(byEdit, deployment(80), markAnd("true", setPort(8080)))
		},
		"two commands": func(c *managedCluster) {
			c.editAs("kubectl-annotate", deployment(80), markAnd("true", nil))
			c.editAs(byEdit, deployment(80), setPort(8080))
		},
	} {
		for _, says := range []string{"", "false"} {
			t.Run(name+", the module says "+says, func(t *testing.T) {
				render := func(port int64) *unstructured.Unstructured {
					if says == "" {
						return deployment(port)
					}
					return keeping(deployment(port), says)
				}
				c := newManagedCluster(t)
				c.applyAs(byCLI, render(80))
				before(c)

				log := captureLog(t)
				require.NoError(t, c.execute(Options{DryRun: true}, render(9090)))
				assert.Contains(t, log.String(), wouldTakeLine(deployment(80), 8080, byEdit))
				log.Reset()
				for _, port := range []int64{9090, 7070, 80} {
					require.NoError(t, c.execute(Options{}, render(port)))
					c.assertPorts(deployment(80), map[string]int64{"http": port})
					assert.Equal(t, "true", c.keepValue(deployment(80)))
				}
				assert.Equal(t, 1, tookLines(log))
			})
		}
	}
}

// So does the repair of an object that could not be checked before the first
// write, here one in a namespace that the same apply changes.
func TestExecute_ATakeoverInTurnLeavesAMarkSetByHand(t *testing.T) {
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
	for _, value := range []string{"true", "ture"} {
		t.Run(value, func(t *testing.T) {
			c := newManagedCluster(t)
			c.applyAs(byCLI, namespace("open"), keeping(service(80), "false"))
			c.editAs(byEdit, service(80), markAnd(value, setPort(8080)))

			log := captureLog(t)
			require.NoError(t, c.execute(Options{}, namespace("closed"), keeping(service(9090), "false")))

			assert.Contains(t, log.String(), tookLine(service(80), 8080, byEdit))
			c.assertPorts(service(80), map[string]int64{"http": 9090})
			assert.Equal(t, value, c.keepValue(service(80)))
			if value == "ture" {
				assertReports(t, log.String(), wrongValue("Service/default/shop", value, untilCorrect))
			}
		})
	}
}

// The mark of the module goes with the port that is taken back: nobody else
// wants it.
func TestExecute_ATakeoverTakesOffTheMarkOfTheModule(t *testing.T) {
	withReleasedCLIVersion(t)
	c := newManagedCluster(t)
	c.applyAs(byCLI, keeping(deployment(80), "true"))
	c.editAs(byEdit, deployment(80), setPort(8080))

	require.NoError(t, c.execute(Options{}, keeping(deployment(9090), "false")))

	c.assertPorts(deployment(80), map[string]int64{"http": 9090})
	assert.Equal(t, "false", c.keepValue(deployment(80)))
}

// A wrong value is reported once for an object that the apply takes something
// back on, by the dry run as by the apply.
func TestExecute_ATakeoverReportsAWrongKeepValue(t *testing.T) {
	withReleasedCLIVersion(t)
	for name, tc := range map[string]struct {
		byHand, module string
	}{
		"set by hand":                         {byHand: "ture"},
		"set by hand, the module says false":  {byHand: "ture", module: "false"},
		"set by the module":                   {module: "ture"},
		"set by the module over a hand's own": {byHand: "true", module: "ture"},
	} {
		t.Run(name, func(t *testing.T) {
			render := func(port int64) *unstructured.Unstructured {
				if tc.module == "" {
					return deployment(port)
				}
				return keeping(deployment(port), tc.module)
			}
			c := newManagedCluster(t)
			c.applyAs(byCLI, render(80))
			edit := setPort(8080)
			if tc.byHand != "" {
				edit = markAnd(tc.byHand, edit)
			}
			c.editAs(byEdit, deployment(80), edit)
			want := wrongValue("Deployment/default/shop", "ture", untilCorrect)

			log := captureLog(t)
			require.NoError(t, c.execute(Options{DryRun: true}, render(9090)))
			assertReports(t, log.String(), want)
			log.Reset()
			require.NoError(t, c.execute(Options{}, render(9090)))
			assertReports(t, log.String(), want)
			assert.Equal(t, "ture", c.keepValue(deployment(80)))
		})
	}
}

// A refused apply changes neither the mark nor its ownership, whatever its
// value is.
func TestExecute_ARefusedApplyLeavesTheMark(t *testing.T) {
	withReleasedCLIVersion(t)
	for _, value := range []string{"true", "ture"} {
		t.Run(value, func(t *testing.T) {
			c := newManagedCluster(t)
			c.applyAs(byCLI, keeping(deployment(80), "false"))
			c.editAs("kubectl-annotate", deployment(80), markAnd(value, nil))
			c.editAs(byOther, deployment(80), setPort(8080))

			c.unchangedBy(func() {
				require.Error(t, c.execute(Options{}, keeping(deployment(9090), "false")))
			}, deployment(80))
		})
	}
}

// Somebody marks an object while the apply takes over what the controller
// applied. The apply reads the object again and sees the mark.
func TestExecute_AMarkSetDuringTheWayBackFromTheControllerStays(t *testing.T) {
	withReleasedCLIVersion(t)
	c := newManagedCluster(t)
	c.applyAs(byController, keeping(deployment(80), "false"))
	c.beforeTakeover = func(attempt int) {
		if attempt == 1 {
			c.editAs("kubectl-annotate", deployment(80), markAnd("true", nil))
		}
	}

	require.NoError(t, c.execute(Options{}, keeping(deployment(80), "false")))

	assert.Equal(t, 2, c.takeovers, "the first one conflicts")
	assert.Equal(t, "true", c.keepValue(deployment(80)))
}

// The check before the first write asks about the object that the apply sends:
// one without the value of the module. A policy that protects marks accepts it.
func TestExecute_TheCheckLeavesOutWhatTheApplyLeavesOut(t *testing.T) {
	withReleasedCLIVersion(t)
	for name, edit := range map[string]func(*unstructured.Unstructured){"no port": nil, "a port to take back": setPort(8080)} {
		t.Run(name, func(t *testing.T) {
			c := newManagedCluster(t)
			c.applyAs(byCLI, keeping(deployment(80), "false"))
			c.editAs(byEdit, deployment(80), markAnd("true", edit))
			c.policy = func(obj *unstructured.Unstructured) error {
				if obj.GetAnnotations()[opmlabels.AnnotationKeep] != "false" {
					return nil
				}
				return apierrors.NewForbidden(schema.GroupResource{Group: "apps", Resource: "deployments"}, "shop", errors.New("a mark is not taken off"))
			}

			log := captureLog(t)
			require.NoError(t, c.execute(Options{DryRun: true}, keeping(deployment(9090), "false")), log.String())
			require.NoError(t, c.execute(Options{}, keeping(deployment(9090), "false")), log.String())

			c.assertPorts(deployment(80), map[string]int64{"http": 9090})
			assert.Equal(t, "true", c.keepValue(deployment(80)))
		})
	}
}

// A new version drops the wrong value of the module. The apply takes it off,
// so neither it nor its dry run says that the object is kept.
func TestExecute_ATakeoverDoesNotReportAValueThatTheModuleDrops(t *testing.T) {
	withReleasedCLIVersion(t)
	c := newManagedCluster(t)
	c.applyAs(byCLI, keeping(deployment(80), "ture"))
	c.editAs(byEdit, deployment(80), setPort(8080))

	log := captureLog(t)
	require.NoError(t, c.execute(Options{DryRun: true}, deployment(9090)))
	assert.Contains(t, log.String(), wouldTakeLine(deployment(80), 8080, byEdit))
	require.NoError(t, c.execute(Options{}, deployment(9090)))

	assertReports(t, log.String())
	assert.Empty(t, c.keepValue(deployment(80)))
}
