package rollback

import (
	"context"
	"errors"
	"fmt"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/library/opm/k8s/ownership"
	"github.com/open-platform-model/library/opm/k8s/revisions"

	"github.com/open-platform-model/cli/internal/cmdutil"
	"github.com/open-platform-model/cli/internal/controller"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
	"github.com/open-platform-model/cli/internal/workflow/render"
)

const nothingChanged = "\nNothing was changed"

func refused(code int, format string, args ...any) error {
	return &opmexit.ExitError{Code: code, Err: fmt.Errorf(format+nothingChanged, args...)}
}

// refuseWriter refuses an instance whose version is changed in another way.
func refuseWriter(rec *inventory.Record) error {
	if rec.Name == controller.ControllerInstanceName && rec.Namespace == controller.ControllerNamespace {
		return refused(opmexit.ExitValidationError, "%q is the controller itself. An earlier one comes back with 'opm controller install --version <version>'", rec.Name)
	}
	if writer := inventory.GitWriter(rec); writer != "" {
		return refused(opmexit.ExitValidationError, "%s writes the ModuleInstance %q from Git, and would bring the newer version again. Change the version there", writer, rec.Name)
	}
	return nil
}

// refuseFiles refuses a version whose files held more than the record does.
func refuseFiles(rec *inventory.Record, to *revisions.Revision) error {
	why := ""
	switch to.Restore {
	case revisions.LocalModule:
		why = "its module came from files and not from a registry"
	case revisions.PackageFields:
		why = "its files set what the ModuleInstance does not hold"
		for _, field := range to.PackageFields {
			why += "\n  " + field
		}
	case revisions.Exact, revisions.TooLarge:
		return nil
	default:
		return nil
	}
	return refused(opmexit.ExitValidationError, "revision %d of instance %q cannot be brought back: %s\n"+
		"Apply that version from its files, or name another revision", to.Number, rec.Name, why)
}

// notBuilt says that the version cannot be built. What the registry or the
// platform does not have is a refusal; no answer and no permission keep their
// exit codes.
func (req *Request) notBuilt(err error) error {
	code := opmexit.ExitGeneralError
	exit := (*opmexit.ExitError)(nil)
	if errors.As(err, &exit) {
		code = exit.Code
	}
	if code == opmexit.ExitNotFound {
		code = opmexit.ExitValidationError
	}
	to := req.Target.To.Number
	if exit != nil && exit.Printed {
		return refused(code, "revision %d of instance %q cannot be brought back: it cannot be built any more", to, req.Record.Name)
	}
	return refused(code, "revision %d of instance %q cannot be brought back: %w", to, req.Record.Name, err)
}

// compare looks at a version whose objects are not those of that time. One that
// was checked gets other objects only from another platform or catalog.
func (req *Request) compare(asThen bool) error {
	to := &req.Target.To
	switch {
	case asThen:
	case to.Restore == revisions.Exact:
		output.DetailLine("The objects are not quite the same as then, because the platform or its catalogs are others now.")
	default:
		return refused(opmexit.ExitValidationError, "revision %d of instance %q cannot be brought back: its objects would not be the same as then, and nobody knows why. "+
			"Its files can have set more than the values, or the catalog is another one\n"+
			"Apply that version from its files, or name another revision", to.Number, req.Record.Name)
	}
	return nil
}

// guardMarks refuses a way back that would take the keep mark off an object when
// only the files of the version that runs set it: no record holds that mark. One
// that the newer version of the module brought is named, and goes.
func (req *Request) guardMarks(ctx context.Context, result *render.Result) error {
	lost, err := req.lostMarks(ctx, result)
	if err != nil || len(lost) == 0 {
		return err
	}
	names := func(objects []*unstructured.Unstructured) []string {
		out := make([]string, 0, len(objects))
		for _, obj := range objects {
			out = append(out, render.MarkOf(obj).Short(req.Record.Namespace))
		}
		return out
	}

	build := req.Build
	build.Record, build.Catalogs = req.Record, req.Target.From.Catalogs
	running, err := BuildRecord(ctx, build)
	if err != nil {
		code := opmexit.ExitValidationError
		if exit := (*opmexit.ExitError)(nil); errors.As(err, &exit) && exit.Code != opmexit.ExitNotFound {
			code = exit.Code
		}
		return refused(code, "going back would take this mark off, and nobody can tell whether the module or the files set it, because the version that runs cannot be built:\n  %s",
			strings.Join(names(lost), "\n  "))
	}
	marked := render.FileOnlyMarks(&render.Result{Resources: lost}, running)
	if len(marked) > 0 {
		return refused(opmexit.ExitValidationError, "going back would take off what keeps an object from being deleted, and only the files of the instance set it:\n  %s\n"+
			"Apply the earlier version from its files, with the mark in them", strings.Join(names(marked), "\n  "))
	}
	for _, name := range names(lost) {
		output.DetailLine("That version of the module does not set " + name + ", so the mark goes.")
	}
	return nil
}

// lostMarks are the objects of the cluster whose mark an apply of result takes
// off.
func (req *Request) lostMarks(ctx context.Context, result *render.Result) ([]*unstructured.Unstructured, error) {
	var lost []*unstructured.Unstructured
	for _, obj := range result.Resources {
		if ownership.MarkedKeep(obj.GetAnnotations()) {
			continue
		}
		live, err := kubernetes.ReadLive(ctx, req.Client, obj)
		if apierrors.IsNotFound(err) {
			continue
		}
		if err != nil {
			return nil, refused(cmdutil.ExitCodeFromK8sError(err), "%s/%s cannot be read, so nobody can tell whether going back takes a mark off: %w", obj.GetKind(), obj.GetName(), err)
		}
		if ownership.MarkedKeep(live.GetAnnotations()) && !kubernetes.MarkedByHand(live) {
			lost = append(lost, live)
		}
	}
	return lost, nil
}
