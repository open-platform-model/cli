package apply

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/k8s/ownership"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/cli/internal/cmdutil"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/findings"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	workflowrender "github.com/open-platform-model/cli/internal/workflow/render"
)

// Dropped is what the controller will not apply of the files of an instance.
type Dropped struct {
	// Text names the fields and objects, empty when there is nothing.
	Text string
	// Marked are the objects that only the files mark to be kept, or all that
	// they mark when nobody can tell.
	Marked []*unstructured.Unstructured
	// Unknown is why nobody can tell, and nil else.
	Unknown error
}

// ControllerBuild is files with the objects that the controller applies for it:
// those that build gives, which builds the module and the values alone. When
// build fails, the result is files. The error is an interrupt.
func ControllerBuild(ctx context.Context, files *workflowrender.Result, build func(context.Context) (*workflowrender.Result, error),
) (result *workflowrender.Result, dropped Dropped, err error) {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	context.AfterFunc(ctx, stop) // a second signal kills the command
	built, err := build(ctx)
	if ctx.Err() != nil {
		return nil, Dropped{}, &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: errors.New("interrupted; nothing was changed")}
	}
	if err != nil {
		return files, Dropped{Marked: workflowrender.FileOnlyMarks(files, &workflowrender.Result{}), Unknown: err}, nil
	}
	controllers := *files
	controllers.Resources, controllers.RenderDigest = built.Resources, built.RenderDigest
	return &controllers, Dropped{Text: droppedText(files, built), Marked: workflowrender.FileOnlyMarks(files, built)}, nil
}

// Warning says that nobody can tell what the controller will not apply, with
// what follows from it. It is empty when that is known.
func (d Dropped) Warning(consequence string) string {
	if d.Unknown == nil {
		return ""
	}
	return d.because(consequence).Error()
}

func (d Dropped) because(consequence string) error {
	text := "could not build the instance from its module and values alone, as the controller does: " + consequence
	// What is printed already may also quote a value.
	if exit := (*opmexit.ExitError)(nil); errors.As(d.Unknown, &exit) && exit.Printed {
		return errors.New(text)
	}
	return findings.Wrap(text, d.Unknown)
}

// refuseMarks is an error when the files of the instance mark an object that is
// not safe without them: the controller would not see the mark. rec is the
// instance.
func (d Dropped) refuseMarks(ctx context.Context, req Request, rec *inventory.Record) error {
	var refused refusedMarks
	for _, obj := range d.Marked {
		if err := refused.judge(ctx, req, obj, d); err != nil {
			return err
		}
	}
	if len(refused.names) == 0 {
		return nil
	}
	text := refused.text()
	if support := inventory.KeepSupportOf(ctx, req.K8sClient, rec); support.Known && !support.Knows {
		text += "\n" + support.UnknownMark() + " Upgrade it first"
	}
	return &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: errors.New(text)}
}

// refusedMarks are the objects that the controller would leave without the mark
// of the files.
type refusedMarks struct {
	names []string
	// now are the commands that mark them, and later those that work only after
	// an apply, for the objects that wait names.
	now, later, wait []string
}

// judge adds obj when nothing but the files holds it. The error is what keeps
// that from being known.
func (r *refusedMarks) judge(ctx context.Context, req Request, obj *unstructured.Unstructured, d Dropped) error {
	name := workflowrender.MarkOf(obj).In(req.Result.Instance.Namespace)
	live, err := kubernetes.ReadLive(ctx, req.K8sClient, obj)
	missing := apierrors.IsNotFound(err)
	if err != nil && !missing {
		return &opmexit.ExitError{Code: cmdutil.ExitCodeFromK8sError(err), Err: fmt.Errorf(
			"nothing was applied: the controller would not see a mark that only the files set, and whether the object has it is not known:\n  %s: %w", name, err)}
	}
	marked := !missing && ownership.MarkedKeep(live.GetAnnotations())
	switch {
	case d.Unknown != nil && marked:
		return nil
	case d.Unknown != nil:
		return &opmexit.ExitError{Code: exitCodeOf(d.Unknown), Err: d.because(
			"nothing was applied, because nobody can tell whether the controller would see this mark of the files:\n  " + name)}
	case missing && !contains(req.Result.Resources, obj):
		return nil // the controller creates no such object, so there is nothing to lose
	case !missing && kubernetes.MarkedByHand(live):
		return nil
	}
	r.names = append(r.names, "  "+name)
	args := kubernetes.KubectlArgsOf(ctx, req.K8sClient, obj)
	command := fmt.Sprintf("  kubectl annotate %s %s=true", args, opmlabels.AnnotationKeep)
	if missing || marked {
		r.wait, r.later = append(r.wait, obj.GetKind()+"/"+obj.GetName()), append(r.later, command)
		return nil
	}
	if _, set := live.GetAnnotations()[opmlabels.AnnotationKeep]; set {
		command = fmt.Sprintf("  kubectl annotate %s %s=true --overwrite", args, opmlabels.AnnotationKeep)
	}
	r.now = append(r.now, command)
	return nil
}

func (r *refusedMarks) text() string {
	these, objects := "this mark", "the object"
	if len(r.names) > 1 {
		these, objects = "these marks", "the objects"
	}
	lines := append([]string{fmt.Sprintf("nothing was applied. The controller would not see %s of the files, and a delete could remove %s:", these, objects)}, r.names...)
	if len(r.now) > 0 {
		lines = append(append(lines, "Put it into the module, or onto the object:"), r.now...)
	}
	if len(r.later) > 0 {
		lines = append(lines,
			fmt.Sprintf("kubectl cannot mark %s yet: not in the cluster, or marked by an earlier version of the module.", strings.Join(r.wait, ", ")),
			"Put the mark into the module. Or take it out of the files, run 'opm instance apply', and then mark the object:")
		lines = append(lines, r.later...)
	}
	return strings.Join(lines, "\n")
}

func exitCodeOf(err error) int {
	if exit := (*opmexit.ExitError)(nil); errors.As(err, &exit) {
		return exit.Code
	}
	return opmexit.ExitGeneralError
}

// contains reports that obj is one of objects, whatever its version is.
func contains(objects []*unstructured.Unstructured, obj *unstructured.Unstructured) bool {
	entries := CurrentInventoryEntries(objects)
	return len(ComputeStaleInventorySet(CurrentInventoryEntries([]*unstructured.Unstructured{obj}), entries)) == 0
}

// droppedText names what only files has, one line for each field or object.
func droppedText(files, built *workflowrender.Result) string {
	all := workflowrender.FileOnlyFields(files, built)
	if len(all) == 0 {
		return ""
	}
	objects := 0
	lines := make([]string, 1, len(all)+2)
	for _, field := range all {
		if field.Path == "" {
			objects++
		}
		lines = append(lines, "  "+field.In(files.Instance.Namespace))
	}
	var counts []string
	for _, c := range []struct {
		n    int
		what string
	}{{len(all) - objects, "field"}, {objects, "object"}} {
		switch c.n {
		case 0:
		case 1:
			counts = append(counts, "1 "+c.what)
		default:
			counts = append(counts, fmt.Sprintf("%d %ss", c.n, c.what))
		}
	}
	lines[0] = fmt.Sprintf("the controller will not apply %s that only the files of %s set:", strings.Join(counts, " and "), files.Instance.Name)
	lines = append(lines, "The ModuleInstance holds the module and its values only. Make this a setting of the module, or take it out of the files")
	return strings.Join(lines, "\n")
}
