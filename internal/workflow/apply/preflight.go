package apply

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"

	"github.com/charmbracelet/log"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/cli/internal/cmdutil"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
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
// Where kubectl or the controller owns what makes it refuse, it takes that
// over instead, which changes no value.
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
	// The checks took their time, and a move of the instance does not wait. What
	// follows changes objects, the takeover first. A namespace that this apply
	// creates holds no instance yet.
	if len(newNamespaces) == 0 {
		if err := checkOwner(ctx, req, nothingChanged); err != nil {
			return nil, nil, err
		}
	}
	if len(refused.Errors) == 0 {
		return replace, unchanged, nil
	}
	taken, stopped := takeOver(ctx, req.K8sClient, refused)
	if len(refused.Errors) == 0 && !stopped {
		for _, t := range taken {
			logLines(req.Log.Info, t.TookLines())
		}
		return replace, unchanged, nil
	}
	for _, t := range taken {
		logLines(req.Log.Warn, t.OwnershipLines())
		nothingChanged = false
	}
	if stopped {
		return nil, nil, interrupted(req.Log, "nothing was applied")
	}
	if refused.OnlyUnanswered() {
		return nil, nil, noAnswer(req.Log, refused, sent, nothingChanged)
	}
	logApplyErrors(refused, namespace, req.Log)
	explainSelectors(ctx, req.K8sClient, refused, req.Log)
	failure := fmt.Errorf("%s: the cluster would refuse %d of %d resource(s)", stoppedLine(nothingChanged), len(refused.Errors), sent)
	req.Log.Error(failure.Error())
	if req.Restore != nil {
		req.Log.Error("where a line says to apply again, " + req.again())
	}
	return nil, nil, &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: failure, Printed: true}
}

// takeOver is TakeOverRefused that SIGINT and SIGTERM stop between two objects
// instead of killing the process, so that each takeover is named. A second
// signal kills it.
func takeOver(ctx context.Context, client *kubernetes.Client, refused *kubernetes.ApplyResult) (taken []kubernetes.TakenOver, stopped bool) {
	ctx, stopSignals := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stopSignals()
	context.AfterFunc(ctx, stopSignals)
	taken = kubernetes.TakeOverRefused(ctx, client, refused)
	return taken, ctx.Err() != nil
}

// previewTakeOver says in a dry run what the preflight of the apply takes over,
// counts the objects it does that for as applied, and reports their wrong keep
// annotations.
func previewTakeOver(ctx context.Context, client *kubernetes.Client, result *kubernetes.ApplyResult, support inventory.KeepSupport, instanceLog *log.Logger) {
	plan, ok := kubernetes.PlanTakeOver(ctx, client, result, opmlabels.ManagedByCLI)
	if !ok || len(plan) == 0 {
		return
	}
	for _, t := range plan {
		logLines(instanceLog.Info, t.WouldTakeLines())
	}
	warnWrongMarks(kubernetes.WrongMarksAfterTakeOver(ctx, client, result), support, instanceLog)
	result.Applied += len(plan)
	result.Errors = nil
}

func logLines(say func(any, ...any), lines []string) {
	for _, line := range lines {
		say(line)
	}
}

// noAnswer is the failure of a check that got no answer about some objects:
// nothing is removed or written on the strength of it. The exit code is that
// of the cause, a connectivity one before a general one.
func noAnswer(instanceLog *log.Logger, result *kubernetes.ApplyResult, sent int, nothingChanged bool) error {
	code := opmexit.ExitGeneralError
	for i := range result.Errors {
		e := &result.Errors[i]
		instanceLog.Error(e.Error())
		if c := cmdutil.ExitCodeFromK8sError(e.Err); c != opmexit.ExitGeneralError && code == opmexit.ExitGeneralError {
			code = c
		}
	}
	written := ""
	if nothingChanged {
		written = " and nothing was written"
	}
	failure := fmt.Errorf("%s%s: the cluster gave no answer about %d of %d resource(s); try again", stoppedLine(nothingChanged), written, len(result.Errors), sent)
	instanceLog.Error(failure.Error())
	return &opmexit.ExitError{Code: code, Err: failure, Printed: true}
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
