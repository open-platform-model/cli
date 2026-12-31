package instance

import (
	"context"
	"errors"
	"io"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	k8sfake "k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	"github.com/open-platform-model/cli/internal/cmdutil"
	"github.com/open-platform-model/cli/internal/config"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/output"
)

// What the question of a controller-managed delete says of the resources.
const (
	saysTheyStay = "the controller leaves its tracked resources running"
	saysTheyGo   = "the controller deletes its tracked resources"
	saysTheyMay  = "may delete"
)

// decided is what a controller-managed instance says about pruning.
type decided struct {
	spec *bool
	// value, from and message are status.prune; an empty from leaves it out,
	// as a controller without the field does.
	value         bool
	from, message string
	// unseen is a change of the spec that the controller has not looked at.
	unseen bool
}

// decidedScenario is the claim scenario with a controller-managed instance
// that the controller holds, and whose PersistentVolumeClaims go with it.
func decidedScenario(t *testing.T, d decided) *claimScenario {
	t.Helper()
	s := newClaimScenario()
	s.controllerManaged(t, false, dataPolicyDelete)
	s.installController(t, moduleInstanceCRD(true))
	s.changeRecord(t, func(mi *unstructured.Unstructured) { d.write(t, mi) })
	return s
}

func (d decided) write(t *testing.T, mi *unstructured.Unstructured) {
	t.Helper()
	unstructured.RemoveNestedField(mi.Object, "spec", "prune")
	if d.spec != nil {
		require.NoError(t, unstructured.SetNestedField(mi.Object, *d.spec, "spec", "prune"))
	}
	mi.SetGeneration(2)
	observed := int64(2)
	if d.unseen {
		observed = 1
	}
	require.NoError(t, unstructured.SetNestedField(mi.Object, observed, "status", "observedGeneration"))
	if d.from == "" {
		return
	}
	status := map[string]any{"value": d.value, "from": d.from}
	if d.message != "" {
		status["message"] = d.message
	}
	require.NoError(t, unstructured.SetNestedMap(mi.Object, status, "status", "prune"))
}

func (s *claimScenario) changeRecord(t *testing.T, change func(*unstructured.Unstructured)) {
	t.Helper()
	obj, err := s.fake.Tracker().Get(inventory.ModuleInstanceGVR, "apps", "demo")
	require.NoError(t, err)
	mi, ok := obj.(*unstructured.Unstructured)
	require.True(t, ok)
	change(mi)
	require.NoError(t, s.fake.Tracker().Update(inventory.ModuleInstanceGVR, mi, "apps"))
}

// annotateNamespace puts a Namespace with the annotations into the cluster,
// for a read through either client.
func (s *claimScenario) annotateNamespace(t *testing.T, name string, annotations map[string]string) {
	t.Helper()
	ns := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "v1", "kind": "Namespace", "metadata": map[string]any{"name": name},
	}}
	ns.SetAnnotations(annotations)
	require.NoError(t, s.fake.Tracker().Add(ns))
	s.client.Clientset = k8sfake.NewClientset(&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name, Annotations: annotations}})
}

// assertNamesAnnotation checks that out names the annotation and, beside it,
// the namespace.
func assertNamesAnnotation(t *testing.T, out, annotation, namespace string) { //nolint:unparam // the namespace reads beside the annotation at every call
	t.Helper()
	key, ns := regexp.QuoteMeta(annotation), `\b`+regexp.QuoteMeta(namespace)+`\b`
	assert.Regexp(t, key+`[^\n]{0,90}`+ns+`|`+ns+`[^\n]{0,90}`+key, out)
}

// captureStreams runs fn and returns what it wrote to standard output and,
// apart from it, to standard error, the logger included.
func captureStreams(t *testing.T, fn func()) (stdout, stderr string) {
	t.Helper()
	origOut, origErr := os.Stdout, os.Stderr
	defer func() {
		os.Stdout, os.Stderr = origOut, origErr
		output.SetLogWriter(origErr)
	}()
	open := func() (w *os.File, read func() string) {
		file, err := os.CreateTemp(t.TempDir(), "stream")
		require.NoError(t, err)
		return file, func() string {
			_, err := file.Seek(0, io.SeekStart)
			require.NoError(t, err)
			data, err := io.ReadAll(file)
			require.NoError(t, err)
			require.NoError(t, file.Close())
			return string(data)
		}
	}
	outFile, readOut := open()
	errFile, readErr := open()
	os.Stdout, os.Stderr = outFile, errFile
	output.SetLogWriter(errFile)
	fn()
	return readOut(), readErr()
}

func yes() *bool { return output.BoolPtr(true) }
func no() *bool  { return output.BoolPtr(false) }

// The question says what the controller does, by what the controller reports,
// and names what decided it.
func TestDelete_QuestionFollowsWhatTheControllerReports(t *testing.T) {
	tests := []struct {
		name       string
		d          decided
		says, not  string
		annotation bool
		names      string
	}{
		{"the annotation keeps", decided{spec: yes(), value: false, from: "Namespace"}, saysTheyStay, saysTheyGo, true, ""},
		{"the annotation deletes", decided{value: true, from: "Namespace"}, saysTheyGo, saysTheyStay, true, ""},
		{"the default deletes", decided{value: true, from: "Default"}, saysTheyGo, saysTheyStay, false, `(?i)controller[^\n]*default|default[^\n]*controller`},
		{"the default keeps", decided{value: false, from: "Default"}, saysTheyStay, saysTheyGo, false, `spec\.prune|(?i)default`},
		{"the spec deletes", decided{spec: yes(), value: true, from: "Spec"}, saysTheyGo, saysTheyStay, false, `spec\.prune`},
		{"the spec keeps", decided{spec: no(), value: false, from: "Spec"}, saysTheyStay, saysTheyGo, false, `spec\.prune[^\n]*false`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := decidedScenario(t, tt.d)

			out, err := s.confirm(t, "demo", deleteFlags{}, "n\n")

			require.NoError(t, err, out)
			assert.Contains(t, out, "[y/N]")
			assert.Contains(t, out, tt.says)
			assert.NotContains(t, out, tt.not)
			assert.NotContains(t, out, saysTheyMay)
			if tt.annotation {
				assertNamesAnnotation(t, out, opmlabels.AnnotationPrune, "apps")
			} else {
				assert.NotContains(t, out, opmlabels.AnnotationPrune)
			}
			assert.Regexp(t, tt.names, out)
			assert.True(t, s.exists(inventory.ModuleInstanceGVR, "demo"), "a no deletes nothing")
		})
	}
}

// The dry run promises what the delete does.
func TestDelete_DryRunFollowsWhatTheControllerReports(t *testing.T) {
	s := decidedScenario(t, decided{spec: yes(), value: false, from: "Namespace"})
	out, err := s.confirm(t, "demo", deleteFlags{DryRun: true}, "")
	require.NoError(t, err, out)
	assert.Contains(t, out, "left running")
	assert.NotContains(t, out, "would prune")
	assertNamesAnnotation(t, out, opmlabels.AnnotationPrune, "apps")

	s = decidedScenario(t, decided{value: true, from: "Default"})
	out, err = s.confirm(t, "demo", deleteFlags{DryRun: true}, "")
	require.NoError(t, err, out)
	assert.Contains(t, out, "would prune")
	assert.NotContains(t, out, "left running")
	assert.Regexp(t, `(?i)default`, out)
	assert.True(t, s.exists(inventory.ModuleInstanceGVR, "demo"))
}

// When the annotation kept the resources, setting spec.prune would not have
// removed them: the remedy is the annotation.
func TestDelete_RemedyIsWhatKeptTheResources(t *testing.T) {
	const setSpecPrune = `"prune":true`

	s := decidedScenario(t, decided{spec: yes(), value: false, from: "Namespace"})
	out, err := s.confirm(t, "demo", deleteFlags{SkipConfirm: true, Timeout: 5 * time.Second}, "")
	require.NoError(t, err, out)
	assert.False(t, s.exists(inventory.ModuleInstanceGVR, "demo"))
	assert.Contains(t, out, "left running")
	assert.NotContains(t, out, "pruned")
	assert.NotContains(t, out, setSpecPrune)
	assert.NotContains(t, out, "spec.prune is not set")
	_, closing, found := strings.Cut(out, "left running")
	require.True(t, found, out)
	assertNamesAnnotation(t, closing, opmlabels.AnnotationPrune, "apps")

	s = decidedScenario(t, decided{value: false, from: "Default"})
	out, err = s.confirm(t, "demo", deleteFlags{SkipConfirm: true, Timeout: 5 * time.Second}, "")
	require.NoError(t, err, out)
	assert.Contains(t, out, "left running")
	assert.Contains(t, out, setSpecPrune, "without an annotation spec.prune is the remedy, as before")
}

// A delete that the default of the controller allows reports by reading what
// is left, and never that the resources were left running on purpose.
func TestDelete_ReportsTheCleanupOfTheDefault(t *testing.T) {
	s := decidedScenario(t, decided{value: true, from: "Default"})
	out, err := s.confirm(t, "demo", deleteFlags{SkipConfirm: true, Timeout: 5 * time.Second}, "")
	require.NoError(t, err, out)
	assert.Contains(t, out, "0 of 2 tracked resource(s) are gone")
	assert.NotContains(t, out, "left running")
	assert.NotContains(t, out, "spec.prune is not set")
}

// The report of the controller about a value that is not allowed is a warning
// in each way to run the delete.
func TestDelete_WarnsOfAValueTheControllerDoesNotAllow(t *testing.T) {
	const message = `The value "yes" of the annotation opmodel.dev/prune on the namespace apps is not allowed: set "true" or "false". Until then nothing is deleted`
	for name, flags := range map[string]deleteFlags{
		"question": {},
		"--yes":    {SkipConfirm: true, Timeout: 5 * time.Second},
		"--dry-run": {
			DryRun: true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := decidedScenario(t, decided{spec: yes(), value: false, from: "Namespace", message: message})
			out, err := s.confirm(t, "demo", flags, "y\n")
			require.NoError(t, err, out)
			out = strings.ReplaceAll(out, `\"`, `"`)

			assert.NotEmpty(t, lineWith(out, "WARN", message), out)
			if name == "question" {
				assert.Less(t, strings.Index(out, message), strings.Index(out, "[y/N]"), "said before the question: %s", out)
			}
		})
	}
}

// A controller without status.prune ignores the annotation, so spec.prune
// alone decides what opm says, also when the spec has not been looked at.
func TestDelete_AnOlderControllerFollowsSpecPruneAlone(t *testing.T) {
	for name, tt := range map[string]struct {
		d         decided
		says, not string
	}{
		"spec.prune true":         {decided{spec: yes()}, saysTheyGo, saysTheyStay},
		"spec.prune true, unseen": {decided{spec: yes(), unseen: true}, saysTheyGo, saysTheyStay},
		"spec.prune not set":      {decided{}, saysTheyStay, saysTheyGo},
	} {
		t.Run(name, func(t *testing.T) {
			s := decidedScenario(t, tt.d)
			s.annotateNamespace(t, "apps", map[string]string{opmlabels.AnnotationPrune: "false"})
			out, err := s.confirm(t, "demo", deleteFlags{}, "n\n")
			require.NoError(t, err, out)
			assert.Contains(t, out, tt.says)
			assert.NotContains(t, out, tt.not)
			assert.NotContains(t, out, saysTheyMay)
			assert.Contains(t, out, "spec.prune")
			assert.NotContains(t, out, opmlabels.AnnotationPrune)
		})
	}
}

// Before a delete that cannot be undone, a report older than the spec is not
// believed when it says that the resources stay.
func TestDelete_SaysThatTheControllerHasNotSeenTheLastChange(t *testing.T) {
	for name, d := range map[string]decided{
		"spec.prune set a moment ago":     {spec: yes(), value: false, from: "Default", unseen: true},
		"spec.prune removed a moment ago": {value: false, from: "Spec", unseen: true},
		"another change of the spec":      {value: true, from: "Default", unseen: true},
	} {
		t.Run(name, func(t *testing.T) {
			for _, flags := range []deleteFlags{{}, {DryRun: true}} {
				s := decidedScenario(t, d)
				out, err := s.confirm(t, "demo", flags, "n\n")
				require.NoError(t, err, out)
				assert.Contains(t, out, saysTheyMay)
				assert.NotContains(t, out, saysTheyStay)
				assert.NotContains(t, out, "left running")
			}

			s := decidedScenario(t, d)
			out, err := s.confirm(t, "demo", deleteFlags{SkipConfirm: true, Timeout: 5 * time.Second}, "")
			require.NoError(t, err, out)
			assert.Contains(t, out, saysTheyMay)
			assert.Contains(t, out, "0 of 2 tracked resource(s) are gone", "what is left is read")
			assert.NotContains(t, out, "left running")
			assert.False(t, s.exists(inventory.ModuleInstanceGVR, "demo"))
		})
	}
}

// Without the finalizer of the controller a delete removes the record alone.
// So a delete that may remove the resources waits for it, and refuses.
func TestDelete_WaitsForTheControllerThatHasNotSeenTheLastChange(t *testing.T) {
	shortTakeoverPoll(t)
	s := decidedScenario(t, decided{value: false, from: "Default", unseen: true})
	s.changeRecord(t, func(mi *unstructured.Unstructured) { mi.SetFinalizers(nil) })

	out, err := s.confirm(t, "demo", deleteFlags{SkipConfirm: true, Timeout: 40 * time.Millisecond}, "")

	requireExitCode(t, err, opmexit.ExitValidationError)
	assert.Contains(t, err.Error(), "did not take over", out)
	assert.True(t, s.exists(inventory.ModuleInstanceGVR, "demo"))
}

// spec.prune false is a no whatever the controller reported before it.
func TestDelete_BelievesASpecThatSaysNoAtOnce(t *testing.T) {
	d := decided{spec: no(), value: true, from: "Namespace", unseen: true}
	s := decidedScenario(t, d)
	out, err := s.confirm(t, "demo", deleteFlags{}, "n\n")
	require.NoError(t, err, out)
	assert.Contains(t, out, saysTheyStay)
	assert.NotContains(t, out, saysTheyMay)
	assert.Regexp(t, `spec\.prune[^\n]*false`, out)

	s = decidedScenario(t, d)
	out, err = s.confirm(t, "demo", deleteFlags{SkipConfirm: true, Timeout: 5 * time.Second}, "")
	require.NoError(t, err, out)
	assert.Contains(t, out, "left running")
	assert.NotContains(t, out, saysTheyMay)
	assert.NotContains(t, out, "spec.prune is not set", "it is set, to false")
}

// diff says of each orphan what the controller does with it, by the same
// answer, and what decided it.
func TestDiff_OrphansFollowWhatTheControllerReports(t *testing.T) {
	diff := func(t *testing.T, d decided) string {
		t.Helper()
		s := decidedScenario(t, d)
		return captureOutput(t, func() {
			require.NoError(t, executeInstanceDiff(context.Background(), s.client, nil, "demo", "apps", "uuid-demo", output.InstanceLogger("demo")))
		})
	}

	out := diff(t, decided{spec: yes(), value: false, from: "Namespace"})
	for _, orphan := range []string{"ConfigMap/web", "PersistentVolumeClaim/data"} {
		line := lineWith(out, orphan, "orphaned")
		assert.Contains(t, line, "kept", out)
		assert.Contains(t, line, opmlabels.AnnotationPrune, out)
	}
	assert.NotContains(t, out, "the controller removes it")

	out = diff(t, decided{value: true, from: "Default"})
	line := lineWith(out, "ConfigMap/web", "orphaned")
	assert.Contains(t, line, "the controller removes it", out)
	assert.Regexp(t, `(?i)default`, line)

	out = diff(t, decided{value: true, from: "Namespace"})
	line = lineWith(out, "ConfigMap/web", "orphaned")
	assert.Contains(t, line, "the controller removes it", out)
	assert.Contains(t, line, opmlabels.AnnotationPrune)

	// An older controller.
	assert.NotEmpty(t, lineWith(diff(t, decided{spec: yes()}), "ConfigMap/web", "the controller removes it"))
	assert.NotEmpty(t, lineWith(diff(t, decided{}), "ConfigMap/web", "kept", "spec.prune"))
}

// A script that reads the list sees nothing of the annotations.
func TestList_StructuredOutputStaysAsItIs(t *testing.T) {
	list := func(t *testing.T, s *claimScenario, format output.Format) string {
		t.Helper()
		stdout, _ := captureStreams(t, func() {
			records, err := inventory.ListRecords(context.Background(), s.client, "apps")
			require.NoError(t, err)
			require.NoError(t, showInstanceList(context.Background(), s.client, records, format, "apps", false))
		})
		return stdout
	}
	for _, format := range []output.Format{output.FormatJSON, output.FormatYAML} {
		plain := decidedScenario(t, decided{spec: yes()})
		marked := decidedScenario(t, decided{spec: yes(), value: false, from: "Namespace", message: "not allowed"})
		marked.annotateNamespace(t, "apps", map[string]string{opmlabels.AnnotationSuspend: "true", opmlabels.AnnotationPrune: "yes"})

		want := list(t, plain, format)
		require.Contains(t, want, "demo")
		assert.Equal(t, want, list(t, marked, format))
	}
}

// The help says what the annotations of a namespace do to the command.
func TestInstanceHelp_NamesTheAnnotations(t *testing.T) {
	for name, long := range map[string]string{
		"apply":  NewInstanceApplyCmd(&config.GlobalConfig{}).Long,
		"delete": NewInstanceDeleteCmd(&config.GlobalConfig{}).Long,
	} {
		assert.Contains(t, long, opmlabels.AnnotationSuspend, name)
		assert.Contains(t, long, opmlabels.AnnotationPrune, name)
	}
	assert.Contains(t, NewInstanceDeleteCmd(&config.GlobalConfig{}).Long, "status.prune")
}

// deleteWith runs the delete with standard output and standard error apart.
func (s *claimScenario) deleteWith(t *testing.T, flags deleteFlags, answer string) (stdout, stderr string, err error) {
	t.Helper()
	stdout, stderr = captureStreams(t, func() {
		err = confirmAndDelete(context.Background(), s.client, &cmdutil.InstanceSelectorFlags{InstanceName: "demo"}, "apps",
			flags, strings.NewReader(answer), output.InstanceLogger("demo"))
	})
	return stdout, strings.ReplaceAll(stderr, `\"`, `"`), err
}

// A controller that reports status.prune and has not looked at the instance at
// all, as right after its upgrade, is not taken for an older one.
func TestDelete_SaysThatTheControllerHasNotLookedAtAll(t *testing.T) {
	scenario := func(d decided) *claimScenario {
		s := newClaimScenario()
		s.controllerManaged(t, false, dataPolicyDelete)
		s.installController(t, withPruneReport(t, moduleInstanceCRD(true)))
		s.changeRecord(t, func(mi *unstructured.Unstructured) { d.write(t, mi) })
		return s
	}
	for _, flags := range []deleteFlags{{}, {DryRun: true}} {
		s := scenario(decided{})
		out, err := s.confirm(t, "demo", flags, "n\n")
		require.NoError(t, err, out)
		assert.Contains(t, out, saysTheyMay)
		assert.NotContains(t, out, saysTheyStay)
		assert.NotContains(t, out, "left running")
	}

	out, err := scenario(decided{spec: no()}).confirm(t, "demo", deleteFlags{}, "n\n")
	require.NoError(t, err, out)
	assert.Contains(t, out, saysTheyStay, "spec.prune false is a no at once")
}

func withPruneReport(t *testing.T, crd *unstructured.Unstructured) *unstructured.Unstructured {
	t.Helper()
	versions, found, err := unstructured.NestedSlice(crd.Object, "spec", "versions")
	require.NoError(t, err)
	require.True(t, found)
	version, ok := versions[0].(map[string]any)
	require.True(t, ok)
	require.NoError(t, unstructured.SetNestedMap(version, map[string]any{"type": "object"},
		"schema", "openAPIV3Schema", "properties", "status", "properties", "prune"))
	require.NoError(t, unstructured.SetNestedSlice(crd.Object, versions, "spec", "versions"))
	return crd
}

// The value that is not allowed is named also when spec.prune says no.
func TestDelete_WarnsOfAWrongValueThatDidNotDecide(t *testing.T) {
	s := decidedScenario(t, decided{spec: no(), value: false, from: "Spec", message: "the value is not allowed"})
	out, err := s.confirm(t, "demo", deleteFlags{DryRun: true}, "")
	require.NoError(t, err, out)
	assert.NotEmpty(t, lineWith(out, "WARN", "the value is not allowed"), out)
	assert.Contains(t, out, "spec.prune is false")
}

// onAnswer runs change when the delete reads the answer to its question.
type onAnswer struct {
	change func()
	answer io.Reader
}

func (a *onAnswer) Read(p []byte) (int, error) {
	if a.change != nil {
		a.change()
		a.change = nil
	}
	return a.answer.Read(p)
}

// What the user agreed to is that the resources stay. When that changes while
// the question is open, nothing is deleted.
func TestDelete_StopsWhenTheAnswerChangesDuringTheQuestion(t *testing.T) {
	keeps := decided{value: false, from: "Default"}
	for name, change := range map[string]func(*testing.T, *claimScenario){
		"the annotation, not reported yet": func(t *testing.T, s *claimScenario) {
			s.annotateNamespace(t, "apps", map[string]string{opmlabels.AnnotationPrune: "true"})
		},
		"the report": func(t *testing.T, s *claimScenario) {
			s.changeRecord(t, func(mi *unstructured.Unstructured) { decided{value: true, from: "Default"}.write(t, mi) })
		},
		"spec.prune": func(t *testing.T, s *claimScenario) {
			s.changeRecord(t, func(mi *unstructured.Unstructured) {
				decided{spec: yes(), value: false, from: "Default", unseen: true}.write(t, mi)
			})
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := decidedScenario(t, keeps)
			in := &onAnswer{change: func() { change(t, s) }, answer: strings.NewReader("y\n")}
			var err error
			out := captureOutput(t, func() {
				err = confirmAndDelete(context.Background(), s.client, &cmdutil.InstanceSelectorFlags{InstanceName: "demo"}, "apps",
					deleteFlags{Timeout: 5 * time.Second}, in, output.InstanceLogger("demo"))
			})
			assert.Contains(t, out, saysTheyStay)
			requireExitCode(t, err, opmexit.ExitValidationError)
			assert.Contains(t, err.Error(), "Nothing was deleted")
			assert.True(t, s.exists(inventory.ModuleInstanceGVR, "demo"))
		})
	}
}

// The controller reports a changed annotation a moment later. Until then the
// report is not believed when the annotation of now says something else.
func TestDelete_HoldsTheReportAgainstTheNamespace(t *testing.T) {
	for name, tc := range map[string]struct {
		d           decided
		annotations map[string]string
		want        string
	}{
		"set to true a moment ago": {decided{value: false, from: "Default"}, map[string]string{opmlabels.AnnotationPrune: "true"}, saysTheyMay},
		"taken off a moment ago":   {decided{spec: yes(), value: false, from: "Namespace"}, nil, saysTheyMay},
		"set to false":             {decided{spec: yes(), value: true, from: "Spec"}, map[string]string{opmlabels.AnnotationPrune: "false"}, saysTheyMay},
		"as reported":              {decided{value: false, from: "Namespace"}, map[string]string{opmlabels.AnnotationPrune: "false"}, saysTheyStay},
		"spec.prune says no":       {decided{spec: no(), value: false, from: "Spec"}, map[string]string{opmlabels.AnnotationPrune: "true"}, saysTheyStay},
	} {
		t.Run(name, func(t *testing.T) {
			s := decidedScenario(t, tc.d)
			s.annotateNamespace(t, "apps", tc.annotations)
			out, err := s.confirm(t, "demo", deleteFlags{}, "n\n")
			require.NoError(t, err, out)
			assert.Contains(t, out, tc.want)
		})
	}
}

// "left running" is said only of resources that are there.
func TestDelete_LooksBeforeItSaysLeftRunning(t *testing.T) {
	s := decidedScenario(t, decided{value: false, from: "Default"})
	s.fake.PrependReactor("delete", "moduleinstances", func(k8stesting.Action) (bool, runtime.Object, error) {
		return false, nil, s.fake.Tracker().Delete(configMapGVR, "apps", "web")
	})
	out, err := s.confirm(t, "demo", deleteFlags{SkipConfirm: true, Timeout: 5 * time.Second}, "")
	require.NoError(t, err, out)
	assert.Contains(t, out, "1 of 2 tracked resource(s) are gone")
	assert.NotContains(t, out, "2 resource(s) left running")
	assert.NotContains(t, out, "orphaned them")
}

// Before a delete that may remove the resources, the question also says what
// happens to the data.
func TestDelete_MayDeleteNamesTheClaims(t *testing.T) {
	s := decidedScenario(t, decided{spec: yes(), value: false, from: "Default", unseen: true})
	out, err := s.confirm(t, "demo", deleteFlags{}, "n\n")
	require.NoError(t, err, out)
	assert.NotEmpty(t, lineWith(out, saysTheyMay, "PersistentVolumeClaims and the data on them included"), out)
}

// Without spec.prune, taking the annotation off is only half of the remedy.
func TestDelete_RemedyNamesSpecPruneToo(t *testing.T) {
	s := decidedScenario(t, decided{value: false, from: "Namespace"})
	out, err := s.confirm(t, "demo", deleteFlags{SkipConfirm: true, Timeout: 5 * time.Second}, "")
	require.NoError(t, err, out)
	_, closing, found := strings.Cut(out, "left running")
	require.True(t, found, out)
	assertNamesAnnotation(t, closing, opmlabels.AnnotationPrune, "apps")
	assert.Contains(t, closing, `"prune":true`)
}

// A report that is gone at the second read, from a controller that has one, is
// no answer that the resources stay.
func TestDelete_StopsWhenTheReportIsGone(t *testing.T) {
	s := newClaimScenario()
	s.controllerManaged(t, false, dataPolicyDelete)
	s.installController(t, withPruneReport(t, moduleInstanceCRD(true)))
	s.changeRecord(t, func(mi *unstructured.Unstructured) { decided{value: false, from: "Default"}.write(t, mi) })
	in := &onAnswer{answer: strings.NewReader("y\n"), change: func() {
		s.changeRecord(t, func(mi *unstructured.Unstructured) {
			unstructured.RemoveNestedField(mi.Object, "status", "prune")
		})
	}}
	err := confirmAndDelete(context.Background(), s.client, &cmdutil.InstanceSelectorFlags{InstanceName: "demo"}, "apps",
		deleteFlags{Timeout: 5 * time.Second}, in, output.InstanceLogger("demo"))
	requireExitCode(t, err, opmexit.ExitValidationError)
	assert.True(t, s.exists(inventory.ModuleInstanceGVR, "demo"))
}

// After the wait for the controller, an instance that it has not reported on is
// still one that it has not looked at.
func TestDelete_StaysUnsettledAfterTheTakeover(t *testing.T) {
	shortTakeoverPoll(t)
	s := newClaimScenario()
	s.controllerManaged(t, false, dataPolicyDelete)
	s.installController(t, withPruneReport(t, moduleInstanceCRD(true)))
	s.changeRecord(t, func(mi *unstructured.Unstructured) {
		decided{}.write(t, mi)
		mi.SetFinalizers(nil)
	})
	reads := 0
	s.fake.PrependReactor("get", "moduleinstances", func(k8stesting.Action) (bool, runtime.Object, error) {
		reads++
		if reads == 3 {
			s.changeRecord(t, func(mi *unstructured.Unstructured) { mi.SetFinalizers([]string{inventory.CleanupFinalizer}) })
		}
		return false, nil, nil
	})
	out, err := s.confirm(t, "demo", deleteFlags{SkipConfirm: true, Timeout: 5 * time.Second}, "")
	require.NoError(t, err, out)
	assert.Contains(t, out, "waiting up to")
	assert.Contains(t, out, saysTheyMay)
	assert.NotContains(t, out, "left running")
}

// Resources that cannot be read afterwards are named, and not counted as left.
func TestDelete_NamesWhatItCouldNotCheck(t *testing.T) {
	s := decidedScenario(t, decided{value: false, from: "Default"})
	s.fake.PrependReactor("get", "configmaps", func(k8stesting.Action) (bool, runtime.Object, error) {
		if s.exists(inventory.ModuleInstanceGVR, "demo") {
			return false, nil, nil
		}
		return true, nil, errors.New("no answer")
	})
	out, err := s.confirm(t, "demo", deleteFlags{SkipConfirm: true, Timeout: 5 * time.Second}, "")
	require.NoError(t, err, out)
	assert.Contains(t, out, "could not check each of them")
	assert.NotEmpty(t, lineWith(out, "ConfigMap/apps/web", "no answer"), out)
	assert.NotContains(t, out, "left running")
}
