package kubernetes

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/log"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/dynamic"

	"github.com/open-platform-model/library/opm/k8s/fieldowner"
	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	"github.com/open-platform-model/cli/internal/output"
)

// LeftAlone is what an apply leaves alone on one object, because the object
// names it in opmodel.dev/unmanaged-fields.
type LeftAlone struct {
	Kind, Namespace, Name string
	// Fields differ from the module and keep the value of the cluster.
	Fields []string
	// Ignored are the lines that name no field that can be left alone.
	Ignored []string
}

// judgedObject is a rendered object with what its apply leaves alone.
type judgedObject struct {
	rendered *unstructured.Unstructured
	left     *LeftAlone
}

// dropComponentLines takes from all the ignored lines that another object of
// the component has from the module too, and can follow: a module sets the
// annotation on a component, which gives it to each of its objects. An object
// that was not judged against a live one counts as one that can follow its
// lines.
func dropComponentLines(all []judgedObject) {
	type key struct{ component, line string }
	followed := map[key]bool{}
	for _, o := range all {
		component := o.rendered.GetLabels()[opmlabels.ComponentName]
		for _, line := range linesFromModule(o.rendered) {
			if component != "" && !slices.Contains(o.left.Ignored, line) {
				followed[key{component, line}] = true
			}
		}
	}
	for _, o := range all {
		component, fromModule := o.rendered.GetLabels()[opmlabels.ComponentName], linesFromModule(o.rendered)
		o.left.Ignored = slices.DeleteFunc(slices.Clone(o.left.Ignored), func(line string) bool {
			return slices.Contains(fromModule, line) && followed[key{component, line}]
		})
	}
}

// linesFromModule are the lines of the annotation in a render, as the library
// returns them.
func linesFromModule(rendered *unstructured.Unstructured) []string {
	var lines []string
	for line := range strings.Lines(rendered.GetAnnotations()[opmlabels.AnnotationUnmanagedFields]) {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// Lines words the fields, a line for each.
func (l LeftAlone) Lines() []string {
	lines := make([]string, 0, len(l.Fields))
	for _, field := range l.Fields {
		lines = append(lines, fmt.Sprintf("%s/%s: leaves %s alone (%s)", l.Kind, l.Name, printedField(field), opmlabels.AnnotationUnmanagedFields))
	}
	return lines
}

// Warnings words the lines that were ignored.
func (l LeftAlone) Warnings() []string {
	lines := make([]string, 0, len(l.Ignored))
	for _, line := range l.Ignored {
		line = printedField(line)
		quoted := `"` + line + `"`
		if !strconv.CanBackquote(line) {
			// Anybody may have written it: no control character reaches the terminal.
			quoted = strconv.Quote(line)
		}
		lines = append(lines, fmt.Sprintf("%s/%s: %s holds %s, which names no field that OPM can leave alone",
			l.Kind, l.Name, opmlabels.AnnotationUnmanagedFields, quoted))
	}
	return lines
}

// Print logs each line.
func (l LeftAlone) Print(to *log.Logger) {
	l.printLines(to)
	l.printWarnings(to)
}

func (l LeftAlone) printLines(to *log.Logger) {
	for _, line := range l.Lines() {
		to.Info(line)
	}
}

func (l LeftAlone) printWarnings(to *log.Logger) {
	for _, line := range l.Warnings() {
		to.Warn(line)
	}
}

// leaveUnmanaged is what the apply of rendered over live sends, and what it
// leaves alone. live is nil for an object that does not exist. The result is
// rendered itself when no field is named, and else a copy.
func leaveUnmanaged(rendered, live *unstructured.Unstructured) (*unstructured.Unstructured, LeftAlone) {
	left := LeftAlone{Kind: rendered.GetKind(), Namespace: rendered.GetNamespace(), Name: rendered.GetName()}
	if live == nil {
		return rendered, left
	}
	kept := fieldowner.KeepUnmanaged(fieldowner.Input{Live: live, Rendered: rendered, Managers: runtimeManagers})
	left.Fields, left.Ignored = kept.Differs, kept.NotFound
	return kept.Apply, left
}

// keptFieldError is the refusal of an object that keeps fields that differ
// from the module, which can be what makes it invalid.
type keptFieldError struct {
	err    error
	fields []string
}

func (e *keptFieldError) Error() string {
	fields := make([]string, len(e.fields))
	for i, field := range e.fields {
		fields[i] = printedField(field)
	}
	return fmt.Sprintf("%v (the object keeps %s, named in %s: look there first)",
		e.err, strings.Join(fields, ", "), opmlabels.AnnotationUnmanagedFields)
}

func (e *keptFieldError) Unwrap() error { return e.err }

// pointToKept adds the fields that the apply kept to an error that says that
// the object is not valid.
func (l LeftAlone) pointToKept(err error) error {
	if len(l.Fields) == 0 || !apierrors.IsInvalid(err) {
		return err
	}
	return &keptFieldError{err: err, fields: l.Fields}
}

// rereadWaits are the pauses before the reads that follow one without an
// answer, and rereadBudget is how long all objects of one apply may wait so.
var rereadWaits = []time.Duration{250 * time.Millisecond, 500 * time.Millisecond, time.Second, 2 * time.Second}

const rereadBudget = 10 * time.Second

// rereads is the time that the objects of one apply have left for reads that
// follow one without an answer.
type rereads struct {
	left time.Duration
	// canceled ends each pause: the caller of the apply gave up. The requests
	// run in a context that outlives that.
	canceled <-chan struct{}
}

func newRereads(ctx context.Context) *rereads {
	return &rereads{left: rereadBudget, canceled: ctx.Done()}
}

// pause waits for d, and reports whether the whole of it was left.
func (r *rereads) pause(ctx context.Context, d time.Duration) bool {
	if r.left < d {
		return false
	}
	r.left -= d
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-r.canceled:
	case <-ctx.Done():
	}
	return false
}

// unreadError is an object that was not applied because it could not be read:
// it may name fields that the apply has to leave alone.
type unreadError struct{ err error }

func (e *unreadError) Error() string {
	return fmt.Sprintf("could not be read, so it was not applied: %v", e.err)
}

func (e *unreadError) Unwrap() error { return e.err }

// isUnread reports an object that was not applied because it was not read.
func isUnread(err error) bool {
	var unread *unreadError
	return errors.As(err, &unread)
}

// readForApply reads the object that an apply is about to write, and nil when
// it does not exist. It asks again when the cluster gives no answer. Any other
// failure, and one that lasts, is an *unreadError.
func readForApply(ctx context.Context, resources dynamic.ResourceInterface, name string, again *rereads) (*unstructured.Unstructured, error) {
	for attempt := 0; ; attempt++ {
		live, err := resources.Get(ctx, name, metav1.GetOptions{})
		switch {
		case err == nil:
			return live, nil
		case apierrors.IsNotFound(err):
			return nil, nil
		case !Unanswered(err) || attempt == len(rereadWaits) || !again.pause(ctx, rereadWaits[attempt]):
			return nil, &unreadError{err: err}
		}
		output.Debug("reading the object again before its apply", "name", name, "error", err)
	}
}

// asked is the answer of an optional question, false without one.
func asked(question func() bool) bool { return question != nil && question() }
