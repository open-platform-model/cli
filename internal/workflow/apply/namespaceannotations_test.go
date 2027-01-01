package apply

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	k8sfake "k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/module"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/output"
)

// shopCluster is an applyCluster whose instance "demo" is in the namespace
// "shop", with the log as it was at each write.
type shopCluster struct {
	*applyCluster
	log *bytes.Buffer
	// logAt is the log before the first write of each kind: "patch" for a
	// stored one, "delete".
	logAt map[string]string
}

func newShop(t *testing.T, objs ...*unstructured.Unstructured) *shopCluster {
	t.Helper()
	withReleasedCLIVersion(t)
	c := &shopCluster{applyCluster: newApplyCluster(objs...), log: captureLog(t), logAt: map[string]string{}}
	c.dyn.PrependReactor("patch", "configmaps", func(action k8stesting.Action) (bool, runtime.Object, error) {
		return true, shopConfigMap(action.(k8stesting.PatchAction).GetName()), nil
	})
	c.dyn.PrependReactor("*", "*", func(a k8stesting.Action) (bool, runtime.Object, error) {
		verb := a.GetVerb()
		if verb == "delete" || (verb == "patch" && !isDryRun(a)) {
			if _, seen := c.logAt[verb]; !seen {
				c.logAt[verb] = c.log.String()
			}
		}
		return false, nil, nil
	})
	return c
}

func shopConfigMap(name string) *unstructured.Unstructured {
	cm := renderedConfigMap(name)
	cm.SetNamespace("shop")
	return cm
}

// cliShop is a shop whose instance the CLI owns: it tracks the ConfigMaps
// "keep" and "stale", both in the cluster.
func cliShop(t *testing.T, annotations map[string]string) *shopCluster {
	t.Helper()
	mi := cliOwnedInstance("demo", "shop", "keep", "stale")
	mi.SetUID("uid-1")
	mi.SetResourceVersion("7")
	c := newShop(t, mi, shopConfigMap("keep"), shopConfigMap("stale"))
	c.annotate(t, "shop", annotations)
	return c
}

// controllerShop is a shop whose instance the controller owns. prune is
// status.prune, nil for a controller without the field; ready is the reason
// of its Ready condition, which is True for ReconciliationSucceeded only.
func controllerShop(t *testing.T, specPrune any, prune map[string]any, ready string, annotations map[string]string) *shopCluster {
	t.Helper()
	mi := cliOwnedInstance("demo", "shop", "keep", "stale")
	mi.SetUID("uid-1")
	mi.SetResourceVersion("7")
	mi.SetGeneration(2)
	mi.Object["spec"] = map[string]any{"owner": inventory.OwnerController}
	if specPrune != nil {
		require.NoError(t, unstructured.SetNestedField(mi.Object, specPrune, "spec", "prune"))
	}
	if prune != nil {
		require.NoError(t, unstructured.SetNestedMap(mi.Object, prune, "status", "prune"))
	}
	status := "False"
	if ready == "ReconciliationSucceeded" {
		status = "True"
	}
	require.NoError(t, unstructured.SetNestedField(mi.Object, int64(2), "status", "observedGeneration"))
	require.NoError(t, unstructured.SetNestedSlice(mi.Object, []any{map[string]any{
		"type": "Ready", "status": status, "reason": ready, "observedGeneration": int64(2),
	}}, "status", "conditions"))
	controller := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "apps/v1", "kind": "Deployment",
		"metadata": map[string]any{"name": inventory.ControllerDeploymentName, "namespace": inventory.ControllerNamespace},
	}}
	c := newShop(t, mi, shopConfigMap("keep"), shopConfigMap("stale"), controller)
	c.annotate(t, "shop", annotations)
	return c
}

// annotate puts a Namespace with the annotations into the cluster, for a read
// through either client.
func (c *shopCluster) annotate(t *testing.T, name string, annotations map[string]string) {
	t.Helper()
	ns := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "v1", "kind": "Namespace", "metadata": map[string]any{"name": name},
	}}
	ns.SetAnnotations(annotations)
	require.NoError(t, c.dyn.Tracker().Add(ns))
	require.NoError(t, c.typed(t).Tracker().Add(&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name, Annotations: annotations}}))
}

func (c *shopCluster) typed(t *testing.T) *k8sfake.Clientset {
	t.Helper()
	cs, ok := c.client.Clientset.(*k8sfake.Clientset)
	require.True(t, ok)
	return cs
}

func (c *shopCluster) namespaceReads(t *testing.T) int {
	t.Helper()
	n := 0
	for _, a := range append(c.dyn.Actions(), c.typed(t).Actions()...) {
		if a.GetVerb() == "get" && a.GetResource().Resource == "namespaces" {
			n++
		}
	}
	return n
}

// apply applies the instance with the named ConfigMaps rendered, and returns
// the log with its quotes as they were written.
func (c *shopCluster) apply(opts Options, configMaps ...string) (string, error) {
	opts.WarnUnrecorded = true
	req := c.request(opts, configMaps...)
	req.Result.Instance.Namespace = "shop"
	req.Result.Module = module.ModuleMetadata{
		ModulePath: "testing.opmodel.dev/modules/cli/podinfo@v0", Name: "podinfo", Version: "0.1.4",
	}
	for _, r := range req.Result.Resources {
		r.SetNamespace("shop")
	}
	err := Execute(context.Background(), req)
	return unquoted(c.log.String()), err
}

func unquoted(log string) string { return strings.ReplaceAll(log, `\"`, `"`) }

// assertWarnsOf checks that a warning names the annotation and, beside it, the
// namespace "shop", and returns the line.
func assertWarnsOf(t *testing.T, log, annotation string) string {
	t.Helper()
	line := logLine(log, "WARN", annotation)
	key := regexp.QuoteMeta(annotation)
	assert.Regexp(t, key+`[^\n]{0,90}\bshop\b|\bshop\b[^\n]{0,90}`+key, line, "log:\n%s", log)
	return line
}

func suspended() map[string]string { return map[string]string{opmlabels.AnnotationSuspend: "true"} }
func protected() map[string]string { return map[string]string{opmlabels.AnnotationPrune: "false"} }

// An apply of the CLI in a suspended namespace is warned about before the
// first write, on standard error, and goes on.
func TestExecute_WarnsInASuspendedNamespace(t *testing.T) {
	c := cliShop(t, suspended())
	var log string
	var err error
	stdout := captureStdout(t, func() { log, err = c.apply(Options{}, "keep", "stale") })

	require.NoError(t, err, log)
	assertWarnsOf(t, unquoted(c.logAt["patch"]), opmlabels.AnnotationSuspend)
	assert.Contains(t, c.stored(), "patch configmaps keep", "it applies all the same")
	assert.Contains(t, c.stored(), "patch moduleinstances/status demo")
	assert.NotContains(t, stdout, opmlabels.AnnotationSuspend)
	assert.Equal(t, 1, countLines(log, opmlabels.AnnotationSuspend), "said once: %s", log)

	c = cliShop(t, suspended())
	log, err = c.apply(Options{DryRun: true}, "keep", "stale")
	require.NoError(t, err, log)
	assertWarnsOf(t, log, opmlabels.AnnotationSuspend)
	assert.Empty(t, c.stored())
}

// The first install of an app is warned about as well: it is what somebody
// does who does not know that the namespace is suspended.
func TestExecute_WarnsOfAFirstInstallInASuspendedNamespace(t *testing.T) {
	c := newShop(t)
	c.annotate(t, "shop", suspended())
	log, err := c.apply(Options{}, "keep")
	require.NoError(t, err, log)
	assertWarnsOf(t, unquoted(c.logAt["patch"]), opmlabels.AnnotationSuspend)
	assert.Contains(t, c.stored(), "patch configmaps keep")
}

// For an app of the controller the record is written, and the warning says
// that the controller applies nothing. The exit code stays what the wait for
// the controller gives.
func TestExecute_WarnsInASuspendedNamespaceForAnAppOfTheController(t *testing.T) {
	c := controllerShop(t, nil, nil, "Suspended", suspended())
	log, err := c.apply(Options{Timeout: 5 * time.Second}, "keep", "stale")

	requireExitCode(t, err, opmexit.ExitGeneralError)
	assert.Contains(t, assertWarnsOf(t, unquoted(c.logAt["patch"]), opmlabels.AnnotationSuspend), "controller")
	assert.Equal(t, []string{"patch moduleinstances demo"}, c.stored(), log)

	c = controllerShop(t, nil, nil, "Suspended", suspended())
	log, err = c.apply(Options{DryRun: true}, "keep", "stale")
	require.NoError(t, err, log)
	assert.Contains(t, assertWarnsOf(t, log, opmlabels.AnnotationSuspend), "controller")
	assert.Empty(t, c.stored())
}

// A controller that reports no status.prune can be older than the annotation,
// and then it applies the change. The warning promises nothing for it.
func TestExecute_SuspendWarningForAControllerThatCanBeOlder(t *testing.T) {
	const older = "older than the annotation"
	log, err := controllerShop(t, nil, nil, "Suspended", suspended()).apply(Options{DryRun: true}, "keep", "stale")
	require.NoError(t, err, log)
	assert.Contains(t, log, older)

	log, err = controllerShop(t, nil, statusPrune(false, "Default"), "Suspended", suspended()).apply(Options{DryRun: true}, "keep", "stale")
	require.NoError(t, err, log)
	assertWarnsOf(t, log, opmlabels.AnnotationSuspend)
	assert.NotContains(t, log, older)
}

// A value that is not allowed suspends. The warning names it, and the values
// that are allowed.
func TestExecute_NamesASuspendValueThatIsNotAllowed(t *testing.T) {
	for _, value := range []string{"ture", "True", ""} {
		for name, newCluster := range map[string]func(map[string]string) *shopCluster{
			"cli":        func(a map[string]string) *shopCluster { return cliShop(t, a) },
			"controller": func(a map[string]string) *shopCluster { return controllerShop(t, nil, nil, "Suspended", a) },
		} {
			t.Run(name+" "+value, func(t *testing.T) {
				c := newCluster(map[string]string{opmlabels.AnnotationSuspend: value})
				log, err := c.apply(Options{DryRun: true}, "keep", "stale")
				require.NoError(t, err, log)
				assertWarnsOf(t, log, opmlabels.AnnotationSuspend)
				assert.Contains(t, log, value)
				assert.Contains(t, log, `"true"`)
				assert.Contains(t, log, `"false"`)
			})
		}
	}
}

// Objects that the annotation protects are removed after a warning.
func TestExecute_WarnsBeforeItRemovesProtectedObjects(t *testing.T) {
	c := cliShop(t, protected())
	log, err := c.apply(Options{}, "keep")
	require.NoError(t, err, log)
	require.Contains(t, c.writes(), "delete configmaps stale", "it removes the object all the same")
	assertWarnsOf(t, unquoted(c.logAt["delete"]), opmlabels.AnnotationPrune)
	assert.NotContains(t, log, opmlabels.AnnotationSuspend)

	c = cliShop(t, protected())
	log, err = c.apply(Options{DryRun: true}, "keep")
	require.NoError(t, err, log)
	assertWarnsOf(t, log, opmlabels.AnnotationPrune)
	assert.Contains(t, log, "would prune 1 stale resource(s)")
	assert.NotContains(t, c.writes(), "delete configmaps stale")
}

// A value that is not allowed protects as well, and is named.
func TestExecute_NamesAPruneValueThatIsNotAllowed(t *testing.T) {
	c := cliShop(t, map[string]string{opmlabels.AnnotationPrune: "yes-please"})
	log, err := c.apply(Options{}, "keep")
	require.NoError(t, err, log)
	said := unquoted(c.logAt["delete"])
	assertWarnsOf(t, said, opmlabels.AnnotationPrune)
	assert.Contains(t, said, "yes-please")
	assert.Contains(t, said, `"true"`)
	assert.Contains(t, said, `"false"`)
}

// Both annotations are one read of the Namespace.
func TestExecute_ReadsTheNamespaceOnce(t *testing.T) {
	c := cliShop(t, map[string]string{opmlabels.AnnotationSuspend: "true", opmlabels.AnnotationPrune: "false"})
	log, err := c.apply(Options{}, "keep")
	require.NoError(t, err, log)
	assertWarnsOf(t, log, opmlabels.AnnotationSuspend)
	assertWarnsOf(t, log, opmlabels.AnnotationPrune)
	assert.Equal(t, 1, c.namespaceReads(t))
}

// An apply that removes nothing says nothing of the annotation prune.
func TestExecute_NoPruneWarningWhenNothingIsRemoved(t *testing.T) {
	kept := func(t *testing.T) *shopCluster {
		t.Helper()
		claim := liveClaim("data")
		claim.SetNamespace("shop")
		entry := claimEntry("data")
		entry["namespace"] = "shop"
		mi := cliOwnedInstanceWith("demo", "shop", append([]any{entry}, protectedEntries()...)...)
		mi.SetUID("uid-1")
		mi.SetResourceVersion("7")
		c := newShop(t, mi, claim)
		c.annotate(t, "shop", protected())
		return c
	}
	gone := func(t *testing.T) *shopCluster {
		t.Helper()
		c := cliShop(t, protected())
		require.NoError(t, c.dyn.Tracker().Delete(configMapGVR, "shop", "stale"))
		return c
	}
	for name, tt := range map[string]struct {
		cluster func(*testing.T) *shopCluster
		opts    Options
		render  []string
	}{
		"nothing left the render":          {func(t *testing.T) *shopCluster { t.Helper(); return cliShop(t, protected()) }, Options{}, []string{"keep", "stale"}},
		"--no-prune":                       {func(t *testing.T) *shopCluster { t.Helper(); return cliShop(t, protected()) }, Options{NoPrune: true}, []string{"keep"}},
		"the object is gone already":       {gone, Options{}, []string{"keep"}},
		"only what is kept or left behind": {kept, Options{}, []string{"keep"}},
		"the annotation allows it": {func(t *testing.T) *shopCluster {
			t.Helper()
			return cliShop(t, map[string]string{opmlabels.AnnotationPrune: "true"})
		}, Options{}, []string{"keep"}},
	} {
		for _, dryRun := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, dry run %t", name, dryRun), func(t *testing.T) {
				c := tt.cluster(t)
				opts := tt.opts
				opts.DryRun = dryRun
				log, err := c.apply(opts, tt.render...)
				require.NoError(t, err, log)
				assert.NotContains(t, log, opmlabels.AnnotationPrune)
			})
		}
	}
}

// Without an annotation that counts, or without the right to read the
// Namespace, the output and the exit code are what they were.
func TestExecute_SaysNothingWithoutAnAnnotationThatCounts(t *testing.T) {
	both := map[string]string{opmlabels.AnnotationSuspend: "true", opmlabels.AnnotationPrune: "false"}
	run := func(t *testing.T, prepare func(*shopCluster), dryRun bool) (log string, writes []string) {
		t.Helper()
		mi := cliOwnedInstance("demo", "shop", "keep", "stale")
		mi.SetUID("uid-1")
		mi.SetResourceVersion("7")
		c := newShop(t, mi, shopConfigMap("keep"), shopConfigMap("stale"))
		prepare(c)
		log, err := c.apply(Options{DryRun: dryRun}, "keep")
		require.NoError(t, err, log)
		return regexp.MustCompile(`\d{2}:\d{2}:\d{2} `).ReplaceAllString(log, ""), c.writes()
	}
	for name, prepare := range map[string]func(*shopCluster){
		"no annotation": func(c *shopCluster) { c.annotate(t, "shop", nil) },
		"both allow it": func(c *shopCluster) {
			c.annotate(t, "shop", map[string]string{opmlabels.AnnotationSuspend: "false", opmlabels.AnnotationPrune: "true"})
		},
		"on another namespace": func(c *shopCluster) { c.annotate(t, "other", both) },
		"no right to read it": func(c *shopCluster) {
			c.annotate(t, "shop", both)
			refuse := func(k8stesting.Action) (bool, runtime.Object, error) {
				return true, nil, apierrors.NewForbidden(schema.GroupResource{Resource: "namespaces"}, "shop", errors.New("no access"))
			}
			c.dyn.PrependReactor("get", "namespaces", refuse)
			c.typed(t).PrependReactor("get", "namespaces", refuse)
		},
	} {
		t.Run(name, func(t *testing.T) {
			for _, dryRun := range []bool{false, true} {
				wantLog, wantWrites := run(t, func(*shopCluster) {}, dryRun)
				log, writes := run(t, prepare, dryRun)
				assert.Equal(t, wantLog, log)
				assert.Equal(t, wantWrites, writes)
			}
		})
	}
}

func statusPrune(value bool, from string) map[string]any {
	return map[string]any{"value": value, "from": from}
}

// --no-prune is refused when the controller prunes, whatever decided that, and
// the refusal names it. Nothing is written.
func TestThinEditor_NoPruneFollowsWhatTheControllerReports(t *testing.T) {
	deletes := map[string]string{opmlabels.AnnotationPrune: "true"}
	annotation := regexp.QuoteMeta(opmlabels.AnnotationPrune) + `[^\n]{0,90}\bshop\b|\bshop\b[^\n]{0,90}` + regexp.QuoteMeta(opmlabels.AnnotationPrune)
	for name, tt := range map[string]struct {
		prune       map[string]any
		annotations map[string]string
		names       string
	}{
		"the annotation deletes":                   {statusPrune(true, "Namespace"), deletes, annotation},
		"the annotation deletes, not reported yet": {statusPrune(false, "Default"), deletes, annotation},
		"the default deletes":                      {statusPrune(true, "Default"), nil, `(?i)default`},
	} {
		for _, dryRun := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, dry run %t", name, dryRun), func(t *testing.T) {
				c := controllerShop(t, nil, tt.prune, "ReconciliationSucceeded", tt.annotations)
				_, err := c.apply(Options{NoPrune: true, DryRun: dryRun}, "keep")
				requireExitCode(t, err, opmexit.ExitValidationError)
				assert.Contains(t, err.Error(), "--no-prune")
				assert.Regexp(t, tt.names, err.Error())
				assert.Empty(t, c.stored())
			})
		}
	}

	for _, dryRun := range []bool{false, true} {
		c := controllerShop(t, true, statusPrune(false, "Namespace"), "ReconciliationSucceeded", protected())
		log, err := c.apply(Options{NoPrune: true, DryRun: dryRun, Timeout: 5 * time.Second}, "keep")
		require.NoError(t, err, "the annotation keeps the objects, as the flag asks: %s", log)
	}
}

// A render of nothing needs --force when the controller would remove
// everything, and only then.
func TestThinEditor_EmptyRenderFollowsWhatTheControllerReports(t *testing.T) {
	for _, dryRun := range []bool{false, true} {
		c := controllerShop(t, nil, statusPrune(true, "Default"), "ReconciliationSucceeded", nil)
		_, err := c.apply(Options{DryRun: dryRun, Timeout: 5 * time.Second})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "--force")
		assert.Empty(t, c.stored())

		c = controllerShop(t, true, statusPrune(false, "Namespace"), "ReconciliationSucceeded", protected())
		log, err := c.apply(Options{DryRun: dryRun, Timeout: 5 * time.Second})
		require.NoError(t, err, "the annotation keeps the objects: %s", log)
	}
}

// The dry run lists what the controller removes by the same answer.
func TestPreviewThinEditor_FollowsWhatTheControllerReports(t *testing.T) {
	c := controllerShop(t, nil, statusPrune(true, "Default"), "ReconciliationSucceeded", nil)
	log, err := c.apply(Options{DryRun: true}, "keep")
	require.NoError(t, err, log)
	assert.NotEmpty(t, logLine(log, "ConfigMap/shop/stale", output.StatusWouldPrune), log)
	assert.Regexp(t, `(?i)default`, log)

	c = controllerShop(t, true, statusPrune(false, "Namespace"), "ReconciliationSucceeded", protected())
	log, err = c.apply(Options{DryRun: true}, "keep")
	require.NoError(t, err, log)
	assert.NotContains(t, log, output.StatusWouldPrune)
	assert.Contains(t, log, "the controller would keep 1 resource(s)")
	assert.Regexp(t, regexp.QuoteMeta(opmlabels.AnnotationPrune)+`[^\n]{0,90}\bshop\b|\bshop\b[^\n]{0,90}`+regexp.QuoteMeta(opmlabels.AnnotationPrune), log)
}

// A controller without status.prune ignores the annotation: spec.prune alone
// decides what the apply refuses and lists.
func TestThinEditor_AnOlderControllerFollowsSpecPruneAlone(t *testing.T) {
	c := controllerShop(t, true, nil, "ReconciliationSucceeded", protected())
	_, err := c.apply(Options{NoPrune: true}, "keep")
	requireExitCode(t, err, opmexit.ExitValidationError)
	assert.Contains(t, err.Error(), "spec.prune")
	assert.NotContains(t, err.Error(), opmlabels.AnnotationPrune)

	c = controllerShop(t, true, nil, "ReconciliationSucceeded", protected())
	log, err := c.apply(Options{DryRun: true}, "keep")
	require.NoError(t, err, log)
	assert.NotEmpty(t, logLine(log, "ConfigMap/shop/stale", output.StatusWouldPrune), log)
	assert.NotContains(t, log, opmlabels.AnnotationPrune)

	c = controllerShop(t, nil, nil, "ReconciliationSucceeded", map[string]string{opmlabels.AnnotationPrune: "true"})
	log, err = c.apply(Options{DryRun: true, NoPrune: true}, "keep")
	require.NoError(t, err, log)
	assert.Contains(t, log, "the controller would keep 1 resource(s)")
}

// The annotation that the namespace has now counts for an apply, also before
// the controller has reported it. It is read once.
func TestThinEditor_FollowsAnAnnotationThatIsNotReportedYet(t *testing.T) {
	c := controllerShop(t, nil, statusPrune(false, "Default"), "ReconciliationSucceeded", map[string]string{opmlabels.AnnotationPrune: "true"})
	log, err := c.apply(Options{DryRun: true}, "keep")
	require.NoError(t, err, log)
	assert.NotEmpty(t, logLine(log, "ConfigMap/shop/stale", output.StatusWouldPrune), log)
	assert.Equal(t, 1, c.namespaceReads(t))

	c = controllerShop(t, nil, statusPrune(false, "Default"), "ReconciliationSucceeded", map[string]string{opmlabels.AnnotationPrune: "true"})
	_, err = c.apply(Options{Timeout: 5 * time.Second})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--force")
	assert.Empty(t, c.stored())

	c = controllerShop(t, true, statusPrune(true, "Spec"), "ReconciliationSucceeded", protected())
	log, err = c.apply(Options{DryRun: true, NoPrune: true}, "keep")
	require.NoError(t, err, log)
	assert.Contains(t, log, "the controller would keep 1 resource(s)")
}

// Right after the upgrade of the controller an instance has no status.prune,
// but the CRD has the field. The annotation counts then too, and without one
// the controller may remove the objects.
func TestThinEditor_AnswersBeforeTheFirstReport(t *testing.T) {
	shop := func(annotations map[string]string) *shopCluster {
		c := controllerShop(t, nil, nil, "ReconciliationSucceeded", annotations)
		c.crdHasPruneReport(t)
		return c
	}
	prune := map[string]string{opmlabels.AnnotationPrune: "true"}

	for name, tt := range map[string]struct {
		annotations map[string]string
		says        string
	}{
		"annotated":     {prune, opmlabels.AnnotationPrune},
		"not annotated": {nil, "may remove"},
	} {
		t.Run(name, func(t *testing.T) {
			c := shop(tt.annotations)
			_, err := c.apply(Options{NoPrune: true, Timeout: 5 * time.Second}, "keep")
			var exit *opmexit.ExitError
			require.ErrorAs(t, err, &exit)
			assert.Equal(t, opmexit.ExitValidationError, exit.Code)
			assert.Contains(t, err.Error(), tt.says)
			assert.Empty(t, c.stored())

			c = shop(tt.annotations)
			_, err = c.apply(Options{Timeout: 5 * time.Second})
			require.Error(t, err)
			assert.Contains(t, err.Error(), "--force")
			assert.Empty(t, c.stored())

			log, err := shop(tt.annotations).apply(Options{DryRun: true}, "keep")
			require.NoError(t, err, log)
			assert.NotEmpty(t, logLine(log, "ConfigMap/shop/stale", output.StatusWouldPrune), log)
		})
	}

	log, err := shop(nil).apply(Options{DryRun: true}, "keep")
	require.NoError(t, err, log)
	assert.Contains(t, log, "the controller may remove 1 resource(s)")

	// An older controller that still runs follows spec.prune and does not know
	// the annotation.
	c := controllerShop(t, true, nil, "ReconciliationSucceeded", protected())
	c.crdHasPruneReport(t)
	_, err = c.apply(Options{NoPrune: true, Timeout: 5 * time.Second}, "keep")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "may remove")
	assert.Contains(t, err.Error(), "Run it again when the controller has looked at the instance")
	assert.Empty(t, c.stored())

	log, err = shop(protected()).apply(Options{DryRun: true, NoPrune: true}, "keep")
	require.NoError(t, err, log)
	assert.Contains(t, log, "the controller would keep 1 resource(s)")
}

// crdHasPruneReport gives the ModuleInstance CRD status.prune, as a controller
// that reports it installs it.
func (c *shopCluster) crdHasPruneReport(t *testing.T) {
	t.Helper()
	got, err := c.dyn.Tracker().Get(crdGVR, "", inventory.CRDNameModuleInstances)
	require.NoError(t, err)
	crd, ok := got.(*unstructured.Unstructured)
	require.True(t, ok)
	versions, found, err := unstructured.NestedSlice(crd.Object, "spec", "versions")
	require.NoError(t, err)
	require.True(t, found)
	version, ok := versions[0].(map[string]any)
	require.True(t, ok)
	require.NoError(t, unstructured.SetNestedMap(version, map[string]any{"type": "object"},
		"schema", "openAPIV3Schema", "properties", "status", "properties", "prune"))
	require.NoError(t, unstructured.SetNestedSlice(crd.Object, versions, "spec", "versions"))
	require.NoError(t, c.dyn.Tracker().Update(crdGVR, crd, ""))
}
