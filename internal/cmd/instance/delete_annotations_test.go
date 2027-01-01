package instance

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/runtime"
	k8sfake "k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	"github.com/open-platform-model/cli/internal/inventory"
)

func bothAnnotations() map[string]string {
	return map[string]string{opmlabels.AnnotationSuspend: "true", opmlabels.AnnotationPrune: "false"}
}

// namespaceReads counts the reads of a Namespace, through either client.
func (s *claimScenario) namespaceReads() int {
	actions := s.fake.Actions()
	if cs, ok := s.client.Clientset.(*k8sfake.Clientset); ok {
		actions = append(actions, cs.Actions()...)
	}
	n := 0
	for _, a := range actions {
		if a.GetVerb() == "get" && a.GetResource().Resource == "namespaces" {
			n++
		}
	}
	return n
}

// Both annotations speak against the delete of an app the CLI owns: the
// question names them, and the answer decides.
func TestDelete_QuestionNamesTheAnnotationsOfTheNamespace(t *testing.T) {
	for _, answer := range []string{"y\n", "n\n"} {
		s := newClaimScenario()
		s.annotateNamespace(t, "apps", bothAnnotations())

		_, stderr, err := s.deleteWith(t, deleteFlags{}, answer)

		require.NoError(t, err, stderr)
		before, _, asked := strings.Cut(stderr, "[y/N]")
		require.True(t, asked, stderr)
		assertNamesAnnotation(t, before, opmlabels.AnnotationSuspend, "apps")
		assertNamesAnnotation(t, before, opmlabels.AnnotationPrune, "apps")
		assert.Equal(t, answer == "n\n", s.exists(inventory.ModuleInstanceGVR, "demo"), "the answer decides")
		assert.Equal(t, answer == "n\n", s.exists(configMapGVR, "web"))
		assert.Equal(t, 1, s.namespaceReads(), "one read for both")
	}
}

// Without a question they are warnings on standard error, and the command goes
// on.
func TestDelete_WarnsOfTheAnnotationsWithoutAQuestion(t *testing.T) {
	for name, flags := range map[string]deleteFlags{"--yes": {SkipConfirm: true}, "--dry-run": {DryRun: true}} {
		t.Run(name, func(t *testing.T) {
			s := newClaimScenario()
			s.annotateNamespace(t, "apps", bothAnnotations())

			stdout, stderr, err := s.deleteWith(t, flags, "")

			require.NoError(t, err, stderr)
			for _, annotation := range []string{opmlabels.AnnotationSuspend, opmlabels.AnnotationPrune} {
				assertNamesAnnotation(t, lineWith(stderr, "WARN", annotation), annotation, "apps")
				assert.NotContains(t, stdout, annotation)
			}
			assert.NotContains(t, stderr, "[y/N]")
			assert.Equal(t, flags.DryRun, s.exists(inventory.ModuleInstanceGVR, "demo"))
			assert.Equal(t, flags.DryRun, s.exists(configMapGVR, "web"))
		})
	}
}

// A value that is not allowed speaks against the delete as well. It is named,
// with the values that are allowed.
func TestDelete_NamesAValueThatIsNotAllowed(t *testing.T) {
	for name, tt := range map[string]struct{ annotation, value string }{
		"suspend":           {opmlabels.AnnotationSuspend, "ture"},
		"prune":             {opmlabels.AnnotationPrune, "yes-please"},
		"in capitals":       {opmlabels.AnnotationPrune, "TRUE"},
		"stored with empty": {opmlabels.AnnotationSuspend, ""},
	} {
		t.Run(name, func(t *testing.T) {
			for _, flags := range []deleteFlags{{SkipConfirm: true}, {}} {
				s := newClaimScenario()
				s.annotateNamespace(t, "apps", map[string]string{tt.annotation: tt.value})

				_, stderr, err := s.deleteWith(t, flags, "y\n")

				require.NoError(t, err, stderr)
				said, _, _ := strings.Cut(stderr, "[y/N]")
				assertNamesAnnotation(t, said, tt.annotation, "apps")
				assert.Contains(t, said, tt.value)
				assert.Contains(t, said, `"true"`)
				assert.Contains(t, said, `"false"`)
				assert.False(t, s.exists(inventory.ModuleInstanceGVR, "demo"), "it does not refuse")
			}
		})
	}
}

// Only an annotation that speaks against the delete is named.
func TestDelete_NamesOnlyWhatSpeaksAgainstIt(t *testing.T) {
	s := newClaimScenario()
	s.annotateNamespace(t, "apps", map[string]string{opmlabels.AnnotationSuspend: "true", opmlabels.AnnotationPrune: "true"})

	_, stderr, err := s.deleteWith(t, deleteFlags{SkipConfirm: true}, "")

	require.NoError(t, err, stderr)
	assert.Contains(t, stderr, opmlabels.AnnotationSuspend)
	assert.NotContains(t, stderr, opmlabels.AnnotationPrune)
}

// Nothing that speaks against the delete, or a Namespace that cannot be read,
// leaves the output and the exit code as they are.
func TestDelete_SaysNothingWithoutAnAnnotationAgainstIt(t *testing.T) {
	for name, prepare := range map[string]func(*testing.T, *claimScenario){
		"no annotation": func(t *testing.T, s *claimScenario) { s.annotateNamespace(t, "apps", nil) },
		"both allow it": func(t *testing.T, s *claimScenario) {
			s.annotateNamespace(t, "apps", map[string]string{opmlabels.AnnotationSuspend: "false", opmlabels.AnnotationPrune: "true"})
		},
		"on another namespace": func(t *testing.T, s *claimScenario) { s.annotateNamespace(t, "other", bothAnnotations()) },
		"no right to read it": func(t *testing.T, s *claimScenario) {
			s.annotateNamespace(t, "apps", bothAnnotations())
			refuse := func(k8stesting.Action) (bool, runtime.Object, error) {
				return true, nil, forbiddenRead("namespaces", "apps")
			}
			s.fake.PrependReactor("get", "namespaces", refuse)
			cs, ok := s.client.Clientset.(*k8sfake.Clientset)
			require.True(t, ok)
			cs.PrependReactor("get", "namespaces", refuse)
		},
	} {
		t.Run(name, func(t *testing.T) {
			for _, flags := range []deleteFlags{{}, {SkipConfirm: true}, {DryRun: true}} {
				wantOut, wantErr, err := newClaimScenario().deleteWith(t, flags, "y\n")
				require.NoError(t, err)
				s := newClaimScenario()
				prepare(t, s)

				stdout, stderr, err := s.deleteWith(t, flags, "y\n")

				require.NoError(t, err)
				assert.Equal(t, wantOut, stdout)
				assert.Equal(t, logClock.ReplaceAllString(wantErr, ""), logClock.ReplaceAllString(stderr, ""))
				assert.Equal(t, flags.DryRun, s.exists(inventory.ModuleInstanceGVR, "demo"))
			}
		})
	}
}
