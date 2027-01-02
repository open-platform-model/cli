package apply

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	k8stesting "k8s.io/client-go/testing"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/kubernetes"
	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
)

const (
	byAnnotate   = "kubectl-annotate"
	byAutoscaler = "kube-controller-manager"
)

// web is the rendered Deployment with its replicas and its image.
func web(replicas int64, image string) *unstructured.Unstructured {
	obj := deployment(80)
	specOf(obj)["replicas"] = replicas
	containersOf(obj)[0].(map[string]any)["image"] = image
	return obj
}

// naming is obj with the annotation that leaves the fields in lines alone.
func naming(obj *unstructured.Unstructured, lines ...string) *unstructured.Unstructured {
	out := obj.DeepCopy()
	setUnmanaged(lines...)(out)
	return out
}

// setUnmanaged is an edit that sets the annotation.
func setUnmanaged(lines ...string) func(*unstructured.Unstructured) {
	return func(obj *unstructured.Unstructured) {
		annotations := obj.GetAnnotations()
		if annotations == nil {
			annotations = map[string]string{}
		}
		annotations[opmlabels.AnnotationUnmanagedFields] = strings.Join(lines, "\n")
		obj.SetAnnotations(annotations)
	}
}

// scale is an edit of the replicas.
func scale(replicas int64) func(*unstructured.Unstructured) {
	return func(obj *unstructured.Unstructured) { specOf(obj)["replicas"] = replicas }
}

func leavesLine(obj *unstructured.Unstructured, field string) string {
	return fmt.Sprintf("%s/%s: leaves %s alone (opmodel.dev/unmanaged-fields)", obj.GetKind(), obj.GetName(), field)
}

// requireLeaves checks that log names each of fields of obj once, and no other
// field.
func requireLeaves(t *testing.T, log string, obj *unstructured.Unstructured, fields ...string) {
	t.Helper()
	for _, field := range fields {
		assert.Equal(t, 1, strings.Count(log, leavesLine(obj, field)), "%s once in:\n%s", field, log)
	}
	assert.Equal(t, len(fields), strings.Count(log, ": leaves "), log)
}

// sentApplies is the body of each server-side apply of the command for the
// object, of the dry runs or of the writes.
func (c *applyCluster) sentApplies(t *testing.T, like *unstructured.Unstructured, dryRun bool) []*unstructured.Unstructured {
	t.Helper()
	var out []*unstructured.Unstructured
	for _, a := range c.dyn.Actions() {
		patch, ok := a.(k8stesting.PatchActionImpl)
		if !ok || patch.GetPatchType() != types.ApplyPatchType || isDryRun(a) != dryRun || patch.GetName() != like.GetName() {
			continue
		}
		sent := &unstructured.Unstructured{}
		require.NoError(t, sent.UnmarshalJSON(patch.GetPatch()))
		if sent.GetKind() == like.GetKind() {
			out = append(out, sent)
		}
	}
	return out
}

func (c *managedCluster) assertWeb(replicas int64, image string) {
	c.t.Helper()
	live := c.stands(web(0, ""))
	assert.Equal(c.t, replicas, specOf(live)["replicas"], "replicas")
	assert.Equal(c.t, image, containersOf(live)[0].(map[string]any)["image"], "image")
}

// The dry run says the same as the apply, the named field keeps the value of
// the cluster, the rest is that of the module, and a second apply changes
// nothing.
func TestExecute_LeavesTheNamedFieldsAlone(t *testing.T) {
	withReleasedCLIVersion(t)
	const image = `.spec.template.spec.containers[name="web"].image`
	for name, tc := range map[string]struct {
		before func(c *managedCluster)
		render *unstructured.Unstructured
		leaves []string
		// What stands in the cluster afterwards.
		replicas int64
		image    string
	}{
		"scaled by hand, the annotation set by hand": {
			before: func(c *managedCluster) {
				c.applyAs(byCLI, web(2, "shop:1"))
				c.editAs(byEdit, web(0, ""), scale(5))
				c.editAs(byAnnotate, web(0, ""), setUnmanaged(".spec.replicas"))
			},
			render: web(2, "shop:2"), leaves: []string{".spec.replicas"}, replicas: 5, image: "shop:2",
		},
		"the module sets the annotation": {
			before: func(c *managedCluster) {
				c.applyAs(byCLI, web(2, "shop:1"))
				c.editAs(byEdit, web(0, ""), scale(5))
			},
			render: naming(web(2, "shop:2"), ".spec.replicas"), leaves: []string{".spec.replicas"}, replicas: 5, image: "shop:2",
		},
		"two fields by two people": {
			before: func(c *managedCluster) {
				c.applyAs(byCLI, naming(web(2, "shop:1"), ".spec.replicas", image))
				c.editAs(byEdit, web(0, ""), scale(5))
				c.editAs("kubectl-set", web(0, ""), func(live *unstructured.Unstructured) {
					containersOf(live)[0].(map[string]any)["image"] = "shop:night"
				})
			},
			render: naming(web(2, "shop:2"), ".spec.replicas", image), leaves: []string{".spec.replicas", image}, replicas: 5, image: "shop:night",
		},
		"one of two named fields is the one of the module": {
			before: func(c *managedCluster) {
				c.applyAs(byCLI, naming(web(2, "shop:1"), ".spec.replicas", image))
				c.editAs(byEdit, web(0, ""), scale(5))
			},
			render: naming(web(2, "shop:1"), ".spec.replicas", image), leaves: []string{".spec.replicas"}, replicas: 5, image: "shop:1",
		},
		"an autoscaler scales it": {
			before: func(c *managedCluster) {
				c.applyAs(byCLI, naming(web(2, "shop:1"), ".spec.replicas"))
				c.editAs(byAutoscaler, web(0, ""), scale(5))
			},
			render: naming(web(2, "shop:2"), ".spec.replicas"), leaves: []string{".spec.replicas"}, replicas: 5, image: "shop:2",
		},
		"back from the controller": {
			before: func(c *managedCluster) {
				c.applyAs(byController, naming(web(2, "shop:1"), ".spec.replicas"))
				c.editAs(byEdit, web(0, ""), scale(5))
			},
			render: naming(web(2, "shop:2"), ".spec.replicas"), leaves: []string{".spec.replicas"}, replicas: 5, image: "shop:2",
		},
	} {
		t.Run(name, func(t *testing.T) {
			logBuf := captureLog(t)
			cluster := newManagedCluster(t)
			tc.before(cluster)

			require.NoError(t, cluster.dryRun([]*unstructured.Unstructured{tc.render}, tc.render), logBuf.String())
			requireLeaves(t, logBuf.String(), tc.render, tc.leaves...)

			logBuf.Reset()
			require.NoError(t, cluster.execute(Options{}, tc.render), logBuf.String())
			cluster.assertWeb(tc.replicas, tc.image)
			requireLeaves(t, logBuf.String(), tc.render, tc.leaves...)

			logBuf.Reset()
			cluster.unchangedBy(func() {
				require.NoError(t, cluster.execute(Options{}, tc.render), logBuf.String())
			}, tc.render)
			assert.NotEmpty(t, logLine(logBuf.String(), "Deployment/default/shop", "unchanged"), logBuf.String())
			requireLeaves(t, logBuf.String(), tc.render, tc.leaves...)
		})
	}
}

// Without the annotation, and for an object that is not there yet, the apply
// sends what is rendered, whatever was written in between.
func TestExecute_SendsTheRenderWhereNothingIsLeftAlone(t *testing.T) {
	withReleasedCLIVersion(t)
	scaledByHand := func(c *managedCluster) {
		c.applyAs(byCLI, web(2, "shop:1"))
		c.editAs(byEdit, web(0, ""), scale(5))
	}
	for name, tc := range map[string]struct {
		before      func(c *managedCluster)
		beforeWrite func(c *managedCluster)
		render      *unstructured.Unstructured
	}{
		"no annotation": {before: scaledByHand, render: web(2, "shop:2")},
		"no annotation, and a write in between": {
			before:      scaledByHand,
			beforeWrite: func(c *managedCluster) { c.editAs(byEdit, web(0, ""), scale(7)) },
			render:      web(2, "shop:2"),
		},
		"a new object": {before: func(*managedCluster) {}, render: naming(web(2, "shop:2"), ".spec.replicas")},
	} {
		t.Run(name, func(t *testing.T) {
			logBuf := captureLog(t)
			cluster := newManagedCluster(t)
			tc.before(cluster)
			if tc.beforeWrite != nil {
				cluster.beforeWrite = func(int) { tc.beforeWrite(cluster) }
			}

			require.NoError(t, cluster.execute(Options{}, tc.render), logBuf.String())

			cluster.assertWeb(2, "shop:2")
			for _, dryRun := range []bool{true, false} {
				sent := cluster.sentApplies(t, tc.render, dryRun)
				require.Len(t, sent, 1)
				assert.Equal(t, tc.render.Object, sent[0].Object)
			}
			requireLeaves(t, logBuf.String(), tc.render)
			assert.NotContains(t, logBuf.String(), opmlabels.AnnotationUnmanagedFields)
		})
	}
}

// An annotation that only OPM set goes with the module that drops it, and the
// same apply sets the fields again.
func TestExecute_TheModuleDropsTheAnnotation(t *testing.T) {
	withReleasedCLIVersion(t)
	for _, manager := range []string{byCLI, byController} {
		t.Run(manager, func(t *testing.T) {
			logBuf := captureLog(t)
			cluster := newManagedCluster(t)
			cluster.applyAs(manager, naming(web(2, "shop:1"), ".spec.replicas"))
			cluster.editAs(byEdit, web(0, ""), scale(5))

			require.NoError(t, cluster.execute(Options{}, web(2, "shop:2")), logBuf.String())

			cluster.assertWeb(2, "shop:2")
			assert.NotContains(t, cluster.stands(web(0, "")).GetAnnotations(), opmlabels.AnnotationUnmanagedFields)
			requireLeaves(t, logBuf.String(), web(0, ""))
		})
	}
}

// Who else holds the field meets no conflict at its next write: the apply does
// not send the field, neither to the check nor to the cluster.
func TestExecute_DoesNotSendWhatAnAutoscalerHolds(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	cluster := newManagedCluster(t)
	render := naming(web(2, "shop:2"), ".spec.replicas")
	cluster.applyAs(byCLI, naming(web(2, "shop:1"), ".spec.replicas"))
	cluster.editAs(byAutoscaler, render, scale(5))

	require.NoError(t, cluster.execute(Options{}, render), logBuf.String())

	for _, dryRun := range []bool{true, false} {
		sent := cluster.sentApplies(t, render, dryRun)
		require.NotEmpty(t, sent)
		for _, obj := range sent {
			assert.NotContains(t, specOf(obj), "replicas", "dry run: %t", dryRun)
		}
	}
	var holders []string
	managed := cluster.stands(render).GetManagedFields()
	for i := range managed {
		if strings.Contains(string(managed[i].FieldsV1.GetRawBytes()), `"f:replicas"`) {
			holders = append(holders, managed[i].Manager)
		}
	}
	assert.Equal(t, []string{byAutoscaler}, holders)
}

// A field that the module had and dropped stays too, also where the apply
// takes over what the controller applied and removes the rest.
func TestExecute_KeepsANamedFieldThatTheModuleDropped(t *testing.T) {
	withReleasedCLIVersion(t)
	for _, manager := range []string{byCLI, byController} {
		t.Run(manager, func(t *testing.T) {
			logBuf := captureLog(t)
			cluster := newManagedCluster(t)
			before := web(2, "shop:1")
			specOf(before)["minReadySeconds"] = int64(30)
			cluster.applyAs(manager, before)
			cluster.editAs(byAnnotate, before, setUnmanaged(".spec.minReadySeconds"))

			require.NoError(t, cluster.execute(Options{}, web(2, "shop:2")), logBuf.String())

			cluster.assertWeb(2, "shop:2")
			assert.Equal(t, int64(30), specOf(cluster.stands(before))["minReadySeconds"])
			requireLeaves(t, logBuf.String(), before, ".spec.minReadySeconds")
			assert.NotContains(t, logBuf.String(), "removes ")
		})
	}
}

// The check before the first write asks about what the apply sends.
func TestExecute_TheCheckJudgesWhatTheApplySends(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	cluster := newManagedCluster(t)
	render := naming(web(2, "shop:2"), ".spec.replicas")
	cluster.applyAs(byCLI, naming(web(2, "shop:1"), ".spec.replicas"))
	cluster.editAs(byEdit, render, scale(5))
	cluster.policy = func(obj *unstructured.Unstructured) error {
		if specOf(obj)["replicas"] != int64(5) {
			return apierrors.NewForbidden(schema.GroupResource{Group: "apps", Resource: "deployments"}, "shop", errors.New("at least five"))
		}
		return nil
	}

	require.NoError(t, cluster.execute(Options{}, render), logBuf.String())

	cluster.assertWeb(5, "shop:2")
}

// The API server refuses the port that kubectl changed. To take it back does
// not touch the named field beside it. In a namespace that the apply changes,
// the check is left out and the repair comes in the turn of the object.
func TestExecute_TakesAPortBackBesideANamedField(t *testing.T) {
	withReleasedCLIVersion(t)
	namespace := func(label string) *unstructured.Unstructured {
		ns := shop("v1", "Namespace", nil)
		delete(ns.Object, "spec")
		ns.SetName("default")
		ns.SetNamespace("")
		ns.SetLabels(map[string]string{"app.kubernetes.io/managed-by": "opm-cli", "module-instance.opmodel.dev/uuid": "uuid-1", "policy": label})
		return ns
	}
	rendered := func(port int64) *unstructured.Unstructured {
		obj := deployment(port)
		specOf(obj)["replicas"] = int64(2)
		return naming(obj, ".spec.replicas")
	}
	for name, objs := range map[string][]*unstructured.Unstructured{
		"before the first write":    {rendered(9090)},
		"in the turn of the object": {namespace("closed"), rendered(9090)},
	} {
		t.Run(name, func(t *testing.T) {
			logBuf := captureLog(t)
			cluster := newManagedCluster(t)
			cluster.applyAs(byCLI, namespace("open"), rendered(80))
			cluster.editAs(byEdit, rendered(80), func(live *unstructured.Unstructured) {
				setPort(8080)(live)
				scale(5)(live)
			})

			require.NoError(t, cluster.dryRun([]*unstructured.Unstructured{rendered(80)}, objs...), logBuf.String())
			assert.Contains(t, logBuf.String(), wouldTakeLine(rendered(80), 8080, byEdit))
			requireLeaves(t, logBuf.String(), rendered(80), ".spec.replicas")

			logBuf.Reset()
			require.NoError(t, cluster.execute(Options{}, objs...), logBuf.String())

			cluster.assertPorts(rendered(9090), map[string]int64{"http": 9090})
			assert.Equal(t, int64(5), specOf(cluster.stands(rendered(80)))["replicas"])
			assert.Contains(t, logBuf.String(), tookLine(rendered(80), 8080, byEdit))
			assert.Equal(t, 1, tookLines(logBuf), logBuf.String())
			requireLeaves(t, logBuf.String(), rendered(80), ".spec.replicas")
		})
	}
}

// Somebody writes the object between its read and the takeover of what the
// controller applied. The apply reads it again, and what it reads then counts.
func TestExecute_JudgesTheFieldsOnTheReadAfterAFailedTakeover(t *testing.T) {
	withReleasedCLIVersion(t)
	for name, tc := range map[string]struct {
		before, between func(*unstructured.Unstructured)
	}{
		"scaled once more": {
			before: func(live *unstructured.Unstructured) {
				setUnmanaged(".spec.replicas")(live)
				scale(5)(live)
			},
			between: scale(7),
		},
		"annotated and scaled only then": {
			before: func(*unstructured.Unstructured) {},
			between: func(live *unstructured.Unstructured) {
				setUnmanaged(".spec.replicas")(live)
				scale(7)(live)
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			logBuf := captureLog(t)
			cluster := newManagedCluster(t)
			cluster.applyAs(byController, web(2, "shop:1"))
			cluster.editAs(byEdit, web(0, ""), tc.before)
			cluster.beforeTakeover = func(attempt int) {
				if attempt == 1 {
					cluster.editAs(byEdit, web(0, ""), tc.between)
				}
			}

			require.NoError(t, cluster.execute(Options{}, web(2, "shop:2")), logBuf.String())

			require.GreaterOrEqual(t, cluster.takeovers, 2, "the first one met the write in between")
			cluster.assertWeb(7, "shop:2")
			requireLeaves(t, logBuf.String(), web(0, ""), ".spec.replicas")
		})
	}
}

// Somebody changes the named field between the read and the apply. The cluster
// answers with a conflict, and the newer value stays.
func TestExecute_KeepsAValueWrittenRightBeforeTheApply(t *testing.T) {
	withReleasedCLIVersion(t)
	for name, writes := range map[string]int{"once": 1, "twice": 2} {
		t.Run(name, func(t *testing.T) {
			logBuf := captureLog(t)
			cluster := newManagedCluster(t)
			render := naming(web(2, "shop:2"), ".spec.replicas")
			cluster.applyAs(byCLI, naming(web(2, "shop:1"), ".spec.replicas"))
			cluster.editAs(byEdit, render, scale(5))
			cluster.beforeWrite = func(attempt int) {
				if attempt <= writes {
					cluster.editAs(byEdit, render, scale(10+int64(attempt)))
				}
			}

			require.NoError(t, cluster.execute(Options{}, render), logBuf.String())

			cluster.assertWeb(10+int64(writes), "shop:2")
			requireLeaves(t, logBuf.String(), render, ".spec.replicas")
			for _, asked := range cluster.sentApplies(t, render, true) {
				assert.Empty(t, asked.GetResourceVersion(), "a dry run holds for no version")
			}
		})
	}
}

// An object that changes before each try is given up after a few, and the
// others are applied.
func TestExecute_AnObjectThatAlwaysChangesIsNotApplied(t *testing.T) {
	withReleasedCLIVersion(t)
	withItsOwnClock(t, func(t *testing.T) {
		logBuf := captureLog(t)
		cluster := newManagedCluster(t)
		render := naming(web(2, "shop:2"), ".spec.replicas")
		cluster.applyAs(byCLI, naming(web(2, "shop:1"), ".spec.replicas"))
		last := int64(0)
		cluster.beforeWrite = func(attempt int) {
			require.LessOrEqual(t, attempt, 10, "a few tries")
			last = 10 + int64(attempt)
			cluster.editAs(byEdit, render, scale(last))
		}

		err := cluster.execute(Options{}, render, renderedConfigMap("one"))

		requireExitCode(t, err, opmexit.ExitGeneralError)
		cluster.assertWeb(last, "shop:1")
		assert.Greater(t, last, int64(11), "it is tried again")
		assert.NotEmpty(t, logLine(logBuf.String(), "ERRO", "Deployment/shop"), logBuf.String())
		assert.Contains(t, logBuf.String(), "1 of 2 resource(s)")
		assert.Contains(t, cluster.stored(), "patch configmaps one")
		requireLeaves(t, logBuf.String(), render)
	})
}

// A line that names no field is reported once and stops nothing. The lines
// beside it count.
// A list without keys names an entry by its value, which no line prints. Who
// copies such a line into the annotation gets a warning and no failed apply.
func TestExecute_NamesAnEntryWithoutItsValue(t *testing.T) {
	withReleasedCLIVersion(t)
	const value, printed = "example.com/s3cret", ".metadata.finalizers[an entry]"
	logBuf := captureLog(t)
	cluster := newManagedCluster(t)
	cluster.applyAs(byCLI, web(2, "shop:1"))
	cluster.editAs(byEdit, web(0, ""), func(live *unstructured.Unstructured) { live.SetFinalizers([]string{value}) })

	require.NoError(t, cluster.execute(Options{}, naming(web(2, "shop:2"), `.metadata.finalizers[="`+value+`"]`)), logBuf.String())

	requireLeaves(t, logBuf.String(), web(0, ""), printed)
	assert.NotContains(t, logBuf.String(), "s3cret")

	logBuf.Reset()
	require.NoError(t, cluster.execute(Options{}, naming(web(2, "shop:3"), printed)), logBuf.String())

	assert.Contains(t, logLine(logBuf.String(), `holds "`+printed+`", which names no field`), "WARN")
	requireLeaves(t, logBuf.String(), web(0, ""))
	assert.Equal(t, []string{value}, cluster.stands(web(0, "")).GetFinalizers())
	cluster.assertWeb(2, "shop:3")
}

func TestExecute_WarnsAboutALineThatNamesNoField(t *testing.T) {
	withReleasedCLIVersion(t)
	warning := `Deployment/shop: opmodel.dev/unmanaged-fields holds ".spec.replica", which names no field that OPM can leave alone`
	for name, tc := range map[string]struct {
		lines    []string
		leaves   []string
		replicas int64
	}{
		"alone":               {lines: []string{".spec.replica"}, replicas: 2},
		"beside a right line": {lines: []string{".spec.replica", ".spec.replicas"}, leaves: []string{".spec.replicas"}, replicas: 5},
	} {
		for _, dryRun := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, dry run %t", name, dryRun), func(t *testing.T) {
				logBuf := captureLog(t)
				cluster := newManagedCluster(t)
				cluster.applyAs(byCLI, naming(web(2, "shop:1"), tc.lines...))
				cluster.editAs(byEdit, web(0, ""), scale(5))

				require.NoError(t, cluster.execute(Options{DryRun: dryRun}, naming(web(2, "shop:2"), tc.lines...)), logBuf.String())

				assert.Equal(t, 1, strings.Count(logBuf.String(), warning), logBuf.String())
				assert.Contains(t, logLine(logBuf.String(), warning), "WARN")
				requireLeaves(t, logBuf.String(), web(0, ""), tc.leaves...)
				if !dryRun {
					cluster.assertWeb(tc.replicas, "shop:2")
				}
			})
		}
	}
}

// The line about a key of a Secret names the key. No output holds a value.
func TestExecute_LeavesAKeyOfASecretAloneWithoutItsValue(t *testing.T) {
	withReleasedCLIVersion(t)
	const ofTheModule, byHand = "bW9kdWxl", "YnktaGFuZA=="
	access := func(password, token string) *unstructured.Unstructured {
		obj := shop("v1", "Secret", nil)
		delete(obj.Object, "spec")
		obj.Object["data"] = map[string]any{"password": password, "token": token}
		return naming(obj, ".data.password")
	}
	logBuf := captureLog(t)
	cluster := newManagedCluster(t)
	cluster.applyAs(byCLI, access(ofTheModule, "b25l"))
	cluster.editAs(byEdit, access("", ""), func(live *unstructured.Unstructured) {
		live.Object["data"].(map[string]any)["password"] = byHand
	})

	var asked, applied string
	stdout := captureStdout(t, func() {
		require.NoError(t, cluster.execute(Options{DryRun: true}, access(ofTheModule, "dHdv")))
		asked = logBuf.String()
		logBuf.Reset()
		require.NoError(t, cluster.execute(Options{}, access(ofTheModule, "dHdv")))
		applied = logBuf.String()
	})

	assert.Equal(t, map[string]any{"password": byHand, "token": "dHdv"}, cluster.stands(access("", "")).Object["data"])
	requireLeaves(t, asked, access("", ""), ".data.password")
	requireLeaves(t, applied, access("", ""), ".data.password")
	for _, value := range []string{ofTheModule, byHand, "by-hand"} {
		assert.NotContains(t, asked+applied+stdout, value)
	}
}

// taskNaming is the task of migrationJob with a parallelism, which it names.
func taskNaming(image string, parallelism int64, status []any) *unstructured.Unstructured {
	job := migrationJob(image, status)
	specOf(job)["parallelism"] = parallelism
	return naming(job, ".spec.parallelism")
}

// The new task has the values of the module, and no line says otherwise. The
// check before it is about the old task, which would keep its value.
func TestExecute_AReplacedTaskHasTheValuesOfTheModule(t *testing.T) {
	withReleasedCLIVersion(t)
	for _, dryRun := range []bool{true, false} {
		t.Run(fmt.Sprintf("dry run %t", dryRun), func(t *testing.T) {
			logBuf := captureLog(t)
			cluster := jobCluster(t, taskNaming("v1", 5, finishedConditions))
			req := jobRequest(cluster, Options{DryRun: dryRun, Timeout: time.Second})
			render := taskNaming("v2", 1, nil)
			req.Result.Resources = []*unstructured.Unstructured{render}

			require.NoError(t, Execute(t.Context(), req), logBuf.String())

			asked := cluster.sentApplies(t, render, true)
			require.NotEmpty(t, asked)
			assert.Equal(t, int64(5), specOf(asked[0])["parallelism"], "an apply over the old task")
			requireLeaves(t, logBuf.String(), render)
			if dryRun {
				assert.Empty(t, cluster.deletes())
				return
			}
			assert.Equal(t, []string{"jobs/migrate"}, cluster.deletes())
			sent := cluster.sentApplies(t, render, false)
			require.Len(t, sent, 1)
			assert.Equal(t, render.Object, sent[0].Object)
		})
	}
}

// The old task is deleted when the read before the new one fails, so the new
// one is made whatever the read says.
func TestExecute_AReplacedTaskIsMadeWhenItCannotBeRead(t *testing.T) {
	withReleasedCLIVersion(t)
	withItsOwnClock(t, func(t *testing.T) {
		logBuf := captureLog(t)
		cluster := jobCluster(t, taskNaming("v1", 5, finishedConditions))
		// The first read after the deletion finds the old task gone.
		deleted, gone, made := false, false, false
		cluster.dyn.PrependReactor("*", "jobs", func(action k8stesting.Action) (bool, runtime.Object, error) {
			switch action.GetVerb() {
			case "delete":
				deleted = true
			case "patch":
				made = deleted && !isDryRun(action)
			case "get":
				if deleted && !gone {
					gone = true
					return false, nil, nil
				}
				if deleted && !made {
					return true, nil, apierrors.NewInternalError(errors.New("etcd leader changed"))
				}
			}
			return false, nil, nil
		})
		req := jobRequest(cluster, Options{Timeout: time.Minute})
		render := taskNaming("v2", 1, nil)
		req.Result.Resources = []*unstructured.Unstructured{render}

		require.NoError(t, Execute(t.Context(), req), logBuf.String())

		sent := cluster.sentApplies(t, render, false)
		require.Len(t, sent, 1)
		assert.Equal(t, render.Object, sent[0].Object)
	})
}

// An apply that only leaves a changed field alone changes nothing, and says
// so, as its dry run does.
func TestExecute_LeavingAnEditAloneIsNoChange(t *testing.T) {
	withReleasedCLIVersion(t)
	render := naming(web(2, "shop:1"), ".spec.replicas")
	for _, dryRun := range []bool{true, false} {
		t.Run(fmt.Sprintf("dry run %t", dryRun), func(t *testing.T) {
			logBuf := captureLog(t)
			cluster := newManagedCluster(t)
			cluster.applyAs(byCLI, render)
			cluster.editAs(byEdit, web(0, ""), scale(5))

			require.NoError(t, cluster.execute(Options{DryRun: dryRun}, render), logBuf.String())

			assert.NotEmpty(t, logLine(logBuf.String(), "Deployment/default/shop", "unchanged"), logBuf.String())
			requireLeaves(t, logBuf.String(), render, ".spec.replicas")
			cluster.assertWeb(5, "shop:1")
		})
	}
}

// A finished task that differs in a named field only has not changed for the
// apply, so it does not run again.
func TestExecute_ATaskThatDiffersInANamedFieldIsNotReplaced(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	const field = ".spec.template.spec.image"
	live := naming(migrationJob("v1", finishedConditions), field)
	cluster := jobCluster(t, live)
	cluster.dyn.PrependReactor("patch", "jobs", func(action k8stesting.Action) (bool, runtime.Object, error) {
		sent := &unstructured.Unstructured{}
		if err := sent.UnmarshalJSON(action.(k8stesting.PatchAction).GetPatch()); err != nil {
			return true, nil, err
		}
		// The API server accepts a template that is the one of the live Job.
		image, _, err := unstructured.NestedString(sent.Object, "spec", "template", "spec", "image")
		return image == "v1", live.DeepCopy(), err
	})
	req := jobRequest(cluster, Options{Timeout: time.Second})
	req.Result.Resources = []*unstructured.Unstructured{naming(migrationJob("v2", nil), field)}

	require.NoError(t, Execute(t.Context(), req), logBuf.String())

	assert.Empty(t, cluster.deletes(), logBuf.String())
	requireLeaves(t, logBuf.String(), live, field)
}

// The disk guard judges the claim that the apply keeps, not the one of the
// module. It still refuses what the apply would change.
func TestExecute_TheDiskGuardJudgesWhatTheApplySends(t *testing.T) {
	withReleasedCLIVersion(t)
	const field = `.spec.template.spec.volumes[name="data"].persistentVolumeClaim.claimName`
	claimOf := func(set *unstructured.Unstructured) any {
		volumes, _, err := unstructured.NestedSlice(set.Object, "spec", "template", "spec", "volumes")
		require.NoError(t, err)
		return volumes[0].(map[string]any)["persistentVolumeClaim"].(map[string]any)["claimName"]
	}
	moved := diskSet(false)
	require.NoError(t, unstructured.SetNestedSlice(moved.Object, []any{
		map[string]any{"name": "data", "persistentVolumeClaim": map[string]any{"claimName": "moved-data"}},
	}, "spec", "template", "spec", "volumes"))

	for name, tc := range map[string]struct {
		live    *unstructured.Unstructured
		refused bool
	}{
		"the field is named":                 {live: naming(moved, field)},
		"no annotation":                      {live: moved, refused: true},
		"the annotation names another field": {live: naming(moved, ".spec.serviceName"), refused: true},
	} {
		for _, dryRun := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, dry run %t", name, dryRun), func(t *testing.T) {
				logBuf := captureLog(t)
				cluster := diskCluster(cliOwnedInstance("demo", "default"), tc.live, diskClaim("moved-data"), diskClaim(namedClaim))

				err := Execute(t.Context(), diskRequest(cluster, Options{DryRun: dryRun, Timeout: time.Second}, false))

				if tc.refused {
					requireExitCode(t, err, opmexit.ExitValidationError)
					var refusal *kubernetes.DiskRefusalError
					require.ErrorAs(t, err, &refusal)
					assert.Empty(t, cluster.stored())
					return
				}
				require.NoError(t, err, logBuf.String())
				sent := cluster.sentApplies(t, moved, dryRun)
				require.NotEmpty(t, sent)
				assert.Equal(t, "moved-data", claimOf(sent[len(sent)-1]))
				requireLeaves(t, logBuf.String(), moved, field)
			})
		}
	}
}

// The annotation could stand on an object that cannot be read, so the command
// stops before the first write, without trying again.
func TestExecute_AnObjectTheCheckCannotReadStopsTheApply(t *testing.T) {
	withReleasedCLIVersion(t)
	for name, failure := range map[string]error{
		"no answer": apierrors.NewInternalError(errors.New("etcd leader changed")),
		"refused":   apierrors.NewForbidden(schema.GroupResource{Group: "apps", Resource: "deployments"}, "shop", errors.New("no access")),
	} {
		t.Run(name, func(t *testing.T) {
			withItsOwnClock(t, func(t *testing.T) {
				logBuf := captureLog(t)
				cluster := newManagedCluster(t)
				cluster.applyAs(byCLI, web(2, "shop:1"), service(80))
				cluster.editAs(byEdit, web(0, ""), scale(5))
				reads := 0
				cluster.noAnswer = func(verb, resource string) error {
					if verb != "get" || resource != "deployments" {
						return nil
					}
					// The guard of the owner reads it first.
					reads++
					if reads == 1 {
						return nil
					}
					return failure
				}
				start := time.Now()

				err := cluster.execute(Options{}, web(2, "shop:2"), service(9090))

				require.Error(t, err)
				assert.Contains(t, err.Error(), "apply stopped before any change")
				assert.Contains(t, logBuf.String()+err.Error(), "Deployment/shop")
				assert.Empty(t, cluster.stored(), "nothing was written, the record included")
				cluster.assertWeb(5, "shop:1")
				assert.Zero(t, time.Since(start), "it reads once")
			})
		})
	}
}

// failingInItsTurn lets the reads of Deployments fail from the first stored
// write of the apply on, as long as again says so. The Service comes first.
func failingInItsTurn(c *managedCluster, again func(read int) bool) {
	reads := 0
	c.noAnswer = func(verb, resource string) error {
		if c.writes == 0 || verb != "get" || resource != "deployments" {
			return nil
		}
		reads++
		if again(reads) {
			return apierrors.NewInternalError(errors.New("etcd leader changed"))
		}
		return nil
	}
}

func TestExecute_AnObjectThatCannotBeReadInItsTurn(t *testing.T) {
	withReleasedCLIVersion(t)
	prepared := func(t *testing.T) *managedCluster {
		t.Helper()
		cluster := newManagedCluster(t)
		cluster.applyAs(byCLI, naming(web(2, "shop:1"), ".spec.replicas"), service(80))
		cluster.editAs(byEdit, web(0, ""), scale(5))
		return cluster
	}
	render := naming(web(2, "shop:2"), ".spec.replicas")

	t.Run("a short failure", func(t *testing.T) {
		withItsOwnClock(t, func(t *testing.T) {
			logBuf := captureLog(t)
			cluster := prepared(t)
			failingInItsTurn(cluster, func(read int) bool { return read == 1 })

			require.NoError(t, cluster.execute(Options{}, render, service(9090)), logBuf.String())

			cluster.assertWeb(5, "shop:2")
			requireLeaves(t, logBuf.String(), render, ".spec.replicas")
			assert.NotContains(t, logBuf.String(), "could not be read")
		})
	})

	t.Run("a lasting failure", func(t *testing.T) {
		withItsOwnClock(t, func(t *testing.T) {
			logBuf := captureLog(t)
			cluster := prepared(t)
			failingInItsTurn(cluster, func(int) bool { return true })

			err := cluster.execute(Options{}, render, service(9090), renderedConfigMap("one"))

			requireExitCode(t, err, opmexit.ExitGeneralError)
			assert.Empty(t, cluster.sentApplies(t, render, false), "the object is not sent")
			cluster.assertWeb(5, "shop:1")
			cluster.assertPorts(service(9090), map[string]int64{"http": 9090})
			assert.Contains(t, cluster.stored(), "patch configmaps one")
			line := logLine(logBuf.String(), "Deployment/shop", "could not be read, so it was not applied: ")
			assert.Contains(t, line, "etcd leader changed", logBuf.String())
			assert.Contains(t, logBuf.String(), "1 of 3 resource(s)")
			assert.NotEmpty(t, cluster.writtenDocument(t, "status"), "what was applied is recorded")
		})
	})
}
