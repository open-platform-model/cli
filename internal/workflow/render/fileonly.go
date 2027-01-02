package render

import (
	"context"
	"fmt"
	"slices"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/k8s/ownership"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
)

// WithoutFiles builds what the controller builds for the instance of files: its
// module and its values, without what else the files set. It takes the platform of
// files. Of opts it reads K8sConfig, Config and RuntimeName, which is that of the
// controller when it is empty.
func WithoutFiles(ctx context.Context, files *Result, opts RecordOpts) (*Result, error) {
	if files.ValuesError != nil {
		return nil, &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: fmt.Errorf("the values cannot be recorded: %w", files.ValuesError)}
	}
	path, version := CanonicalModuleRef(files.Module)
	opts.Record = &inventory.Record{
		Name: files.Instance.Name, Namespace: files.Instance.Namespace,
		ModulePath: path, ModuleVersion: version, SpecValues: files.Values,
	}
	opts.sameAs = files
	if opts.RuntimeName == "" {
		opts.RuntimeName = opmlabels.ManagedByController
	}
	return FromRecord(ctx, opts)
}

// keepMark keeps an object from being deleted. Losing it costs the most.
const keepMark = ".metadata.annotations.opmodel.dev/keep"

// Keeps reports that f is the mark that keeps its object from being deleted.
func (f Field) Keeps() bool { return f.Path == keepMark }

// MarkOf is the mark that keeps obj from being deleted.
func MarkOf(obj *unstructured.Unstructured) Field {
	gvk := obj.GroupVersionKind()
	return Field{Group: gvk.Group, Kind: gvk.Kind, Namespace: obj.GetNamespace(), Name: obj.GetName(), Path: keepMark}
}

// In names the field and its object in the output about an instance in
// namespace, which shows only another namespace.
func (f Field) In(namespace string) string { return f.named(namespace, "  ") }

// Short is In as status.revisions holds it.
func (f Field) Short(namespace string) string { return f.named(namespace, " ") }

func (f Field) named(namespace, gap string) string {
	name := f.Kind + "/" + f.Name
	if f.Namespace != "" && f.Namespace != namespace {
		name = f.Kind + "/" + f.Namespace + "/" + f.Name
	}
	if f.Path == "" {
		return name
	}
	return name + gap + f.Path
}

// FileOnlyMarks are the objects of files that its keep annotation holds, and
// that record does not have or does not hold.
func FileOnlyMarks(files, record *Result) []*unstructured.Unstructured {
	var marked []*unstructured.Unstructured
	for _, obj := range files.Resources {
		if ownership.MarkedKeep(obj.GetAnnotations()) && !slices.ContainsFunc(record.Resources, func(other *unstructured.Unstructured) bool {
			return sameObject(other, obj) && ownership.MarkedKeep(other.GetAnnotations())
		}) {
			marked = append(marked, obj)
		}
	}
	return marked
}

// FileOnlyFields are the fields of files that record does not have, or has with
// another value, and the objects that it does not have. Both are builds of the
// same version and values, so that only what the files set beside the values
// differs. The marks that keep an object come first.
func FileOnlyFields(files, record *Result) []Field {
	var fields []Field
	for _, obj := range files.Resources {
		gvk := obj.GroupVersionKind()
		field := Field{Group: gvk.Group, Kind: gvk.Kind, Namespace: obj.GetNamespace(), Name: obj.GetName()}
		at := slices.IndexFunc(record.Resources, func(other *unstructured.Unstructured) bool { return sameObject(other, obj) })
		if at < 0 {
			fields = append(fields, field)
			continue
		}
		for _, field.Path = range kubernetes.FieldsOnlyIn(obj, record.Resources[at]) {
			fields = append(fields, field)
		}
	}
	slices.SortStableFunc(fields, func(a, b Field) int {
		switch {
		case a.Keeps() == b.Keeps():
			return 0
		case a.Keeps():
			return -1
		}
		return 1
	})
	return fields
}
