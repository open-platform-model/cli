package apply

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/log"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/cli/internal/cmdutil"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
)

// newNamespacesOf names the namespace --create-namespace creates.
func newNamespacesOf(create bool, namespace string) []string {
	if !create {
		return nil
	}
	return []string{namespace}
}

// preflight stops the apply before the first write when the API server would
// refuse one of resources, and names each refused object as the apply does.
// It returns the finished tasks the apply replaces, whose refusal a new
// object answers, and the unchanged tasks it leaves as they are.
func preflight(ctx context.Context, req Request, resources []*unstructured.Unstructured, newNamespaces, identities []string,
	prevRecord *inventory.Record, nothingChanged bool,
) (replace, unchanged []*unstructured.Unstructured, err error) {
	if len(resources) == 0 {
		return nil, nil, nil
	}
	namespace := req.Result.Instance.Namespace
	refused, sent, err := kubernetes.Preflight(ctx, req.K8sClient, resources, kubernetes.ApplyOptions{NewNamespaces: newNamespaces})
	if err != nil {
		return nil, nil, &opmexit.ExitError{Code: cmdutil.ExitCodeFromK8sError(err), Err: fmt.Errorf("%w\n%s", err, stoppedLine(nothingChanged))}
	}
	unchanged = takeUnchangedTasks(refused, prevRecord, req.Result.RenderDigest)
	replace, err = takeReplacements(ctx, req.K8sClient, refused, identities, req.Log)
	if err != nil {
		return nil, nil, &opmexit.ExitError{Code: cmdutil.ExitCodeFromK8sError(err), Err: fmt.Errorf("%w\n%s", err, stoppedLine(nothingChanged))}
	}
	if len(refused.Errors) == 0 {
		return replace, unchanged, nil
	}
	logApplyErrors(refused, namespace, req.Log)
	explainSelectors(ctx, req.K8sClient, refused, req.Log)
	failure := fmt.Errorf("%s: the cluster would refuse %d of %d resource(s)", stoppedLine(nothingChanged), len(refused.Errors), sent)
	req.Log.Error(failure.Error())
	return nil, nil, &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: failure, Printed: true}
}

// explainSelectors adds, for each refused change of a selector that a changed
// label explains, the labels that did it. A component's labels go into the
// selector of its workload, which nobody reads off the refusal.
func explainSelectors(ctx context.Context, client *kubernetes.Client, result *kubernetes.ApplyResult, instanceLog *log.Logger) {
	for i := range result.Errors {
		e := &result.Errors[i]
		if field, _ := immutableField(e.Err); field != "spec.selector" || e.Object == nil {
			continue
		}
		resources, err := client.ResourceClientFor(ctx, e.Object.GroupVersionKind(), e.Namespace)
		if err != nil {
			continue
		}
		live, err := resources.Get(ctx, e.Name, metav1.GetOptions{})
		if err != nil {
			continue
		}
		if changes := selectorChanges(live, e.Object); changes != "" {
			instanceLog.Error(fmt.Sprintf("%s/%s: the selector is different because the labels of its component changed (%s). "+
				"A label of a component goes into its selector: undo that change to keep the running object",
				e.Kind, e.Name, changes))
		}
	}
}

// selectorChanges words how the matchLabels of rendered differ from those of
// live; empty when they do not.
func selectorChanges(live, rendered *unstructured.Unstructured) string {
	before, _, _ := unstructured.NestedStringMap(live.Object, "spec", "selector", "matchLabels")    //nolint:errcheck // no map is no difference
	after, _, _ := unstructured.NestedStringMap(rendered.Object, "spec", "selector", "matchLabels") //nolint:errcheck // no map is no difference
	var changes []string
	for key, value := range after {
		switch old, ok := before[key]; {
		case !ok:
			changes = append(changes, "added "+key+"="+value)
		case old != value:
			changes = append(changes, "changed "+key+" from "+old+" to "+value)
		}
	}
	for key := range before {
		if _, ok := after[key]; !ok {
			changes = append(changes, "removed "+key)
		}
	}
	slices.Sort(changes)
	return strings.Join(changes, ", ")
}
