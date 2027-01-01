package inventory

import (
	"context"
	"fmt"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
)

var namespaceGVR = schema.GroupVersionResource{Version: "v1", Resource: "namespaces"}

// NamespaceMarks is what the annotations of a Namespace say about its apps.
// The zero value says nothing.
type NamespaceMarks struct {
	Namespace string
	Suspend   opmlabels.NamespaceMark
	Prune     opmlabels.NamespaceMark
}

// ReadNamespaceMarks reads the annotations of the namespace. Many users may
// not read a Namespace, so a read that fails stops no command and goes to the
// debug log. There is no warning then, and what the controller reports is not
// compared with the annotations of now.
func ReadNamespaceMarks(ctx context.Context, client *kubernetes.Client, namespace string) NamespaceMarks {
	if client == nil || namespace == "" {
		return NamespaceMarks{}
	}
	marks, err := GetNamespaceMarks(ctx, client, namespace)
	if err != nil {
		output.Debug("the annotations of the namespace are not known", "namespace", namespace, "error", err)
	}
	return marks
}

// GetNamespaceMarks is ReadNamespaceMarks for a caller that does not go on
// without them: it returns the failure of the read.
func GetNamespaceMarks(ctx context.Context, client *kubernetes.Client, namespace string) (NamespaceMarks, error) {
	ns, err := client.Dynamic.Resource(namespaceGVR).Get(ctx, namespace, metav1.GetOptions{})
	if err != nil {
		return NamespaceMarks{}, fmt.Errorf("reading namespace %s: %w", namespace, err)
	}
	return NamespaceMarks{
		Namespace: namespace,
		Suspend:   opmlabels.SuspendMark(ns.GetAnnotations()),
		Prune:     opmlabels.PruneMark(ns.GetAnnotations()),
	}, nil
}

// Suspends reports whether the apps of the namespace are suspended.
func (m NamespaceMarks) Suspends() bool { return m.Suspend.Set && m.Suspend.Value }

// Protects reports whether the objects of the apps of the namespace are to be
// kept.
func (m NamespaceMarks) Protects() bool { return m.Prune.Set && !m.Prune.Value }

// SuspendNotice says that the namespace is suspended, without a full stop.
func (m NamespaceMarks) SuspendNotice() string {
	return m.notice(opmlabels.AnnotationSuspend, m.Suspend, "which suspends its apps")
}

// ProtectNotice says that the objects are to be kept, without a full stop.
func (m NamespaceMarks) ProtectNotice() string {
	return m.notice(opmlabels.AnnotationPrune, m.Prune, "which protects the objects of its apps")
}

func (m NamespaceMarks) notice(annotation string, mark opmlabels.NamespaceMark, effect string) string {
	notice := fmt.Sprintf("the namespace %s has the annotation %s: %q, %s", m.Namespace, annotation, mark.Written, effect)
	if mark.Invalid {
		notice += `, although the value is not allowed: only "true" and "false" are`
	}
	return notice
}
