package apply

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes/kubetest"
	"github.com/open-platform-model/cli/internal/output"
)

const (
	markPath = ".metadata.annotations.opmodel.dev/keep"
	// markDatabase is the command that marks the claim of these tests.
	markDatabase = "kubectl annotate persistentvolumeclaims shop-data -n default opmodel.dev/keep=true"
	// unset is a keep annotation that is not there.
	unset = "no annotation"
	// knowsMarks is a controller that keeps marked objects.
	knowsMarks = "v1.8.0"
)

// marking is obj with the keep annotation, and without it for unset.
func marking(obj *unstructured.Unstructured, keep string) *unstructured.Unstructured {
	if keep != unset {
		obj.SetAnnotations(map[string]string{opmlabels.AnnotationKeep: keep})
	}
	return obj
}

// database is the claim "shop-data" as a build gives it.
func database(keep string) *unstructured.Unstructured {
	return marking(&unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "v1", "kind": "PersistentVolumeClaim",
		"metadata": map[string]any{"name": "shop-data", "namespace": "default"},
		"spec":     map[string]any{"accessModes": []any{"ReadWriteOnce"}},
	}}, keep)
}

// runs is obj in the cluster, as manager applied it.
func runs(t *testing.T, obj *unstructured.Unstructured, manager string) *unstructured.Unstructured {
	t.Helper()
	live := kubetest.Applied(t, nil, obj, manager)
	live.SetResourceVersion("3")
	return live
}

// byKubectl is live after a person gave the keep annotation the value keep.
func byKubectl(t *testing.T, live *unstructured.Unstructured, keep string) *unstructured.Unstructured {
	t.Helper()
	return kubetest.Annotated(t, live, opmlabels.AnnotationKeep, keep)
}

// databaseIn is the claim of the cluster in each state of its mark.
func databaseIn(t *testing.T) map[string]*unstructured.Unstructured {
	t.Helper()
	plain := runs(t, database(unset), opmlabels.ManagedByController)
	unrecorded := marking(plain.DeepCopy(), "true")
	unrecorded.SetManagedFields(nil)
	module := runs(t, database("true"), opmlabels.ManagedByController)
	return map[string]*unstructured.Unstructured{
		"no mark":                       plain,
		"true by hand":                  byKubectl(t, plain, "true"),
		"another keeping value by hand": byKubectl(t, plain, "ture"),
		"false by hand":                 byKubectl(t, plain, "false"),
		"true, held by nobody known":    unrecorded,
		"true of the module":            module,
		"true of the module, applied by both": kubetest.Applied(t, runs(t, database("true"), opmlabels.ManagedByCLI),
			database("true"), opmlabels.ManagedByController),
		"false of the module": runs(t, database("false"), opmlabels.ManagedByController),
	}
}

// markCluster is movedCluster with a controller of version, which deletes what
// the module no longer has.
func markCluster(version string, objs ...*unstructured.Unstructured) *applyCluster {
	mi := ofController(inventory.OwnerController)
	mi.Object["spec"].(map[string]any)["prune"] = true
	return diskCluster(append(objs, mi, makePlatform(version))...)
}

// inEachMode runs do for an apply and its dry run, each with and without
// --force.
func inEachMode(t *testing.T, do func(t *testing.T, opts Options)) {
	t.Helper()
	for name, opts := range map[string]Options{
		"apply": {}, "apply, forced": {Force: true}, "dry run": {DryRun: true}, "dry run, forced": {DryRun: true, Force: true},
	} {
		t.Run(name, func(t *testing.T) { do(t, opts) })
	}
}

// runWith is run with the flags of opts.
func (a *filesApply) runWith(opts Options) (said string, err error) {
	a.t.Helper()
	a.req.Options.DryRun, a.req.Options.Force = opts.DryRun, opts.Force
	return a.run()
}

// assertStopped asserts that the apply ended with code and wrote nothing.
func (a *filesApply) assertStopped(said string, err error, code int) {
	a.t.Helper()
	require.Error(a.t, err, said)
	requireExitCode(a.t, err, code)
	assert.Empty(a.t, a.cluster.writes(), "nothing is written")
	assert.Equal(a.t, "v1.0.0", a.cluster.storedRecord(a.t).ModuleVersion, "the instance is as before")
}

// assertWentOn asserts that the apply did what it does without a mark.
func (a *filesApply) assertWentOn(said string, err error) {
	a.t.Helper()
	require.NoError(a.t, err, said)
	if a.req.Options.DryRun {
		assert.Empty(a.t, a.cluster.writes())
		return
	}
	a.assertOnlyTheSpecWritten()
}

// annotateCommands are the kubectl commands in said that mark an object.
func annotateCommands(said string) []string {
	found := regexp.MustCompile(`kubectl annotate [^\n]*`).FindAllString(said, -1)
	for i := range found {
		found[i] = strings.TrimSpace(found[i])
	}
	return found
}

// assertMarkLater asserts that said tells to take the mark out of the files, to
// apply and to mark the object then: a command to mark it now would not help.
func assertMarkLater(t *testing.T, said string) {
	t.Helper()
	assert.Regexp(t, `(?is)out of the files.*apply.*(mark|annotate)`, said)
	if command := strings.Index(said, "kubectl annotate"); command >= 0 {
		assert.Greater(t, command, strings.Index(said, "out of the files"), said)
	}
}

// The controller would not see the mark, and the user would believe the object
// to be safe. So nothing is applied, and the text says how to mark it.
func TestExecute_RefusesAMarkThatOnlyTheFilesSet(t *testing.T) {
	for name, tc := range map[string]struct {
		live          string
		files, module string
		command       string
	}{
		"no mark in the cluster":         {live: "no mark", files: "true", module: unset, command: markDatabase},
		"a wrong value keeps it as well": {live: "no mark", files: "ture", module: unset, command: markDatabase},
		"the module has another value":   {live: "false of the module", files: "true", module: "false", command: markDatabase + " --overwrite"},
		"marked with false by hand":      {live: "false by hand", files: "true", module: unset, command: markDatabase + " --overwrite"},
	} {
		t.Run(name, func(t *testing.T) {
			texts := map[string]bool{}
			inEachMode(t, func(t *testing.T, opts Options) {
				cluster := markCluster(knowsMarks, databaseIn(t)[tc.live])
				a := newFilesApply(t, cluster, objects(web(nil), database(tc.files)), objects(web(nil), database(tc.module)))

				said, err := a.runWith(opts)

				a.assertStopped(said, err, opmexit.ExitValidationError)
				assert.Contains(t, said, "PersistentVolumeClaim/shop-data")
				assert.Contains(t, said, "opmodel.dev/keep")
				assert.Equal(t, []string{tc.command}, annotateCommands(said), said)
				assert.NotContains(t, said, "deletes marked objects", "this controller keeps them")
				texts[err.Error()] = true
			})
			assert.Len(t, texts, 1, "the dry run has the same text, and --force too")
		})
	}
}

// A mark that came with the module goes with it, and kubectl does not take
// over a value that is there already. One that is not there cannot be marked.
func TestExecute_RefusesAMarkThatNobodyCanSetYet(t *testing.T) {
	for name, live := range map[string]string{
		"the module had it":                  "true of the module",
		"the module had it, applied by both": "true of the module, applied by both",
		"the object is not there yet":        "",
	} {
		t.Run(name, func(t *testing.T) {
			inEachMode(t, func(t *testing.T, opts Options) {
				var objs []*unstructured.Unstructured
				if live != "" {
					objs = objects(databaseIn(t)[live])
				}
				a := newFilesApply(t, markCluster(knowsMarks, objs...), objects(web(nil), database("true")), objects(web(nil), database(unset)))

				said, err := a.runWith(opts)

				a.assertStopped(said, err, opmexit.ExitValidationError)
				assert.Contains(t, said, "PersistentVolumeClaim/shop-data")
				assertMarkLater(t, said)
			})
		})
	}
}

// Each object that is not safe is named with its command, and one that is safe
// has none. The name of a kind is the one that kubectl finds.
func TestExecute_NamesEachObjectWithAMarkOfTheFiles(t *testing.T) {
	reader := func() *unstructured.Unstructured {
		return &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": "rbac.authorization.k8s.io/v1", "kind": "ClusterRole", "metadata": map[string]any{"name": "reader"}}}
	}
	inEachMode(t, func(t *testing.T, opts Options) {
		of := opmlabels.ManagedByController
		cluster := markCluster(knowsMarks, runs(t, database(unset), of), runs(t, web(nil), of), runs(t, reader(), of),
			byKubectl(t, runs(t, renderedConfigMap("safe"), of), "true"))
		a := newFilesApply(t, cluster,
			objects(database("true"), marking(web(nil), "true"), marking(reader(), "true"), marking(renderedConfigMap("safe"), "true")),
			objects(database(unset), web(nil), reader(), renderedConfigMap("safe")))

		said, err := a.runWith(opts)

		a.assertStopped(said, err, opmexit.ExitValidationError)
		for _, object := range []string{"PersistentVolumeClaim/shop-data", "Deployment/web", "ClusterRole/reader"} {
			assert.Contains(t, err.Error(), object)
		}
		assert.ElementsMatch(t, []string{
			markDatabase,
			"kubectl annotate deployments.apps web -n default opmodel.dev/keep=true",
			"kubectl annotate clusterroles.rbac.authorization.k8s.io reader opmodel.dev/keep=true",
		}, annotateCommands(said), said)
	})
}

// An object that only the files have carries its mark with it: the controller
// has neither, and it removes an object that it tracked before.
func TestExecute_RefusesAMarkedObjectThatOnlyTheFilesHave(t *testing.T) {
	inEachMode(t, func(t *testing.T, opts Options) {
		a := newFilesApply(t, markCluster(knowsMarks, databaseIn(t)["no mark"]), objects(web(nil), database("true")), objects(web(nil)))

		said, err := a.runWith(opts)

		a.assertStopped(said, err, opmexit.ExitValidationError)
		assert.Contains(t, said, "PersistentVolumeClaim/shop-data")
		assert.Equal(t, []string{markDatabase}, annotateCommands(said), said)
	})
}

// Somebody made the object safe by hand, or the mark does not come from the
// files alone, or it keeps nothing: that is a field like any other.
func TestExecute_GoesOnWithAMarkThatTakesNothingAway(t *testing.T) {
	for name, tc := range map[string]struct {
		live, files, module string
		named               bool
	}{
		"marked by hand too":                 {live: "true by hand", files: "true", module: unset, named: true},
		"marked by hand with a wrong value":  {live: "another keeping value by hand", files: "true", module: unset, named: true},
		"nobody knows who marked it":         {live: "true, held by nobody known", files: "true", module: unset, named: true},
		"a value that keeps nothing":         {live: "no mark", files: "false", module: unset, named: true},
		"the files take the mark off":        {live: "true of the module", files: "false", module: "true", named: true},
		"the module keeps it as well":        {live: "no mark", files: "ture", module: "true", named: true},
		"the mark comes with the module":     {live: "no mark", files: "true", module: "true"},
		"the module has the mark as before":  {live: "true of the module", files: "true", module: "true"},
		"the module takes its own mark away": {live: "true of the module", files: unset, module: unset},
	} {
		t.Run(name, func(t *testing.T) {
			inEachMode(t, func(t *testing.T, opts Options) {
				a := newFilesApply(t, markCluster(knowsMarks, databaseIn(t)[tc.live]),
					objects(web(nil), database(tc.files)), objects(web(nil), database(tc.module)))

				said, err := a.runWith(opts)

				a.assertWentOn(said, err)
				assert.Empty(t, annotateCommands(said))
				if !tc.named {
					assert.NotContains(t, said, willNotApply)
					assert.NotContains(t, said, markPath)
					return
				}
				assert.NotEmpty(t, logLine(said, "WARN", willNotApply), said)
				assert.Equal(t, 1, linesWith(said, "PersistentVolumeClaim/shop-data", markPath), said)
			})
		})
	}
}

// Nobody can tell whether the object is safe, and to go on would say that it
// is.
func TestExecute_RefusesAMarkWhenTheObjectCannotBeRead(t *testing.T) {
	for name, tc := range map[string]struct {
		failure error
		code    int
	}{
		"denied":    {apierrors.NewForbidden(configMapGR, "notes", errors.New("kim may not read it")), opmexit.ExitPermissionDenied},
		"no answer": {&url.Error{Op: "Get", URL: "https://cluster.example.com", Err: syscall.ECONNREFUSED}, opmexit.ExitConnectivityError},
	} {
		t.Run(name, func(t *testing.T) {
			inEachMode(t, func(t *testing.T, opts Options) {
				cluster := markCluster(knowsMarks, runs(t, renderedConfigMap("notes"), opmlabels.ManagedByController))
				cluster.dyn.PrependReactor("get", "configmaps", func(action k8stesting.Action) (bool, runtime.Object, error) {
					return action.(k8stesting.GetAction).GetName() == "notes", nil, tc.failure
				})
				a := newFilesApply(t, cluster, objects(web(nil), marking(renderedConfigMap("notes"), "true")), objects(web(nil), renderedConfigMap("notes")))

				said, err := a.runWith(opts)

				a.assertStopped(said, err, tc.code)
				assert.Contains(t, said, "ConfigMap/notes")
			})
		})
	}
}

// A mark on the object does not help with an older controller.
func TestExecute_TheRefusalOfAMarkNamesAnOldController(t *testing.T) {
	for name, live := range map[string][]string{"the object is there": {"no mark"}, "it is not there yet": nil} {
		t.Run(name, func(t *testing.T) {
			inEachMode(t, func(t *testing.T, opts Options) {
				var objs []*unstructured.Unstructured
				for _, state := range live {
					objs = append(objs, databaseIn(t)[state])
				}
				a := newFilesApply(t, markCluster("v1.6.1", objs...), objects(web(nil), database("true")), objects(web(nil), database(unset)))

				said, err := a.runWith(opts)

				a.assertStopped(said, err, opmexit.ExitValidationError)
				assert.Contains(t, said, "deletes marked objects")
				assert.Contains(t, said, "1.6.1")
			})
		})
	}
}

// Without the second build nobody knows whether the module has the mark. An
// object without one would not be safe, so the reason of the build ends the
// apply.
func TestExecute_TheSecondBuildFailsForAMarkedObject(t *testing.T) {
	failures := map[string]*opmexit.ExitError{
		"no answer":           {Code: opmexit.ExitConnectivityError, Err: errors.New("the registry gives no answer")},
		"values do not fit":   {Code: opmexit.ExitValidationError, Err: errors.New("no setting of that name")},
		"not in the registry": {Code: opmexit.ExitNotFound, Err: errors.New("no such version")},
	}
	for state, stops := range map[string]bool{
		"no mark": true, "false by hand": true, "false of the module": true, "it is not there": true,
		"true by hand": false, "another keeping value by hand": false, "true of the module": false, "true, held by nobody known": false,
	} {
		for reason, failure := range failures {
			t.Run(state+", "+reason, func(t *testing.T) {
				inEachMode(t, func(t *testing.T, opts Options) {
					var objs []*unstructured.Unstructured
					if live := databaseIn(t)[state]; live != nil {
						objs = objects(live)
					}
					a := newFilesApply(t, markCluster(knowsMarks, objs...), objects(web(nil), database("true")), nil)
					a.fails = failure

					said, err := a.runWith(opts)

					assert.Equal(t, 1, a.builds)
					if stops {
						a.assertStopped(said, err, failure.Code)
						assert.Contains(t, said, failure.Err.Error())
						return
					}
					a.assertWentOn(said, err)
					assert.NotEmpty(t, logLine(said, "WARN", willNotApply), said)
					assert.Regexp(t, `(?i)cannot (say|tell)`, said)
				})
			})
		}
	}
}

// A mark that keeps nothing needs no second build.
func TestExecute_TheSecondBuildFailsForAValueThatKeepsNothing(t *testing.T) {
	inEachMode(t, func(t *testing.T, opts Options) {
		a := newFilesApply(t, markCluster(knowsMarks, databaseIn(t)["no mark"]), objects(web(nil), database("false")), nil)
		a.fails = errors.New("no such setting")

		said, err := a.runWith(opts)

		a.assertWentOn(said, err)
		assert.Regexp(t, `(?i)cannot (say|tell)`, said)
	})
}

// The CLI applies what the files say, so the mark arrives.
func TestExecute_AMarkOfTheFilesOfAnInstanceOfTheCLI(t *testing.T) {
	cluster := servingSecrets(recorded("one"))
	a := newFilesApply(t, cluster, objects(colored("red", "true")), objects(demoSecret("db")))

	said, err := a.run()

	require.NoError(t, err, said)
	assert.Zero(t, a.builds)
	assert.Empty(t, annotateCommands(said))
	assert.Equal(t, "true", cluster.db(t).GetAnnotations()[opmlabels.AnnotationKeep])
}

// An interrupt is none of the failures that the mark makes an end of.
func TestExecute_ACanceledApplyOfAMarkedObject(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	a := newFilesApply(t, markCluster(knowsMarks, databaseIn(t)["no mark"]), objects(database("true")), objects(database(unset)))
	a.during = func(context.Context) { cancel() }
	a.req.Log = output.InstanceLogger("demo")
	captureLog(t)

	err := Execute(ctx, a.req)

	a.assertStopped("", err, opmexit.ExitGeneralError)
	assert.Contains(t, err.Error(), "interrupted")
}
