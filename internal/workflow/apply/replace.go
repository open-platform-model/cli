package apply

import (
	"context"
	"fmt"
	"time"

	"github.com/charmbracelet/log"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
)

// ReplacedReason is why a one-time task is replaced.
const ReplacedReason = "the finished task changed"

// JobVerdict says what an apply does with a refused object: whether it is the
// finished one-time task of this instance, which the apply replaces, or a
// running one, which it leaves alone. err is the API server's refusal of the
// dry run; only a change to fixed fields can be answered by a new object.
func JobVerdict(ctx context.Context, client *kubernetes.Client, rendered *unstructured.Unstructured, err error, identities ...string) (kubernetes.Replaceable, *unstructured.Unstructured, error) {
	if rendered == nil || !kubernetes.IsJob(rendered) || !onlyFixedFields(err) {
		return kubernetes.ReplaceNever, nil, nil
	}
	return kubernetes.JudgeReplacement(ctx, client, rendered, identities...)
}

// runningTaskLine says why a changed task that has not finished stops an
// apply, and what to do.
func runningTaskLine(namespace, name string) string {
	return fmt.Sprintf("Job/%s/%s: the task still runs (or is suspended, or shows no result yet), and a running task is never touched. "+
		"Wait until it has finished and apply again, or delete it yourself: kubectl delete job %s -n %s", namespace, name, name, namespace)
}

// takeReplacements removes from result the refusals that a replacement of a
// finished task answers, and returns the live Jobs to replace. A running task
// stays refused, with its own line.
func takeReplacements(ctx context.Context, client *kubernetes.Client, result *kubernetes.ApplyResult, identities []string, instanceLog *log.Logger) ([]*unstructured.Unstructured, error) {
	var replace []*unstructured.Unstructured
	kept := result.Errors[:0]
	for i := range result.Errors {
		e := result.Errors[i]
		verdict, live, err := JobVerdict(ctx, client, e.Object, e.Err, identities...)
		if err != nil {
			return nil, fmt.Errorf("reading Job/%s/%s: %w", e.Namespace, e.Name, err)
		}
		if verdict == kubernetes.ReplaceFinished {
			replace = append(replace, live)
			continue
		}
		if verdict == kubernetes.ReplaceRunning {
			instanceLog.Error(runningTaskLine(e.Namespace, e.Name))
			// Not again as a change to a fixed field, whose remedy deletes
			// the running task.
			e.Said = true
		}
		kept = append(kept, e)
	}
	result.Errors = kept
	return replace, nil
}

// replaceTasks deletes each finished task, so that the apply that follows
// creates the new one.
func replaceTasks(ctx context.Context, client *kubernetes.Client, jobs []*unstructured.Unstructured, timeout time.Duration, instanceLog *log.Logger) error {
	for _, job := range jobs {
		if err := kubernetes.DeleteForReplace(ctx, client, job, timeout); err != nil {
			return fmt.Errorf("replacing Job/%s/%s: %w", job.GetNamespace(), job.GetName(), err)
		}
		instanceLog.Info(output.FormatResourceLine("Job", job.GetNamespace(), job.GetName(), output.StatusReplaced), "reason", ReplacedReason)
	}
	return nil
}

// logWouldReplace lists the tasks a real apply replaces.
func logWouldReplace(jobs []*unstructured.Unstructured, instanceLog *log.Logger) {
	for _, job := range jobs {
		instanceLog.Info(output.FormatResourceLine("Job", job.GetNamespace(), job.GetName(), output.StatusWouldReplace), "reason", ReplacedReason)
	}
}

// identitiesOf is the identities the instance's objects may carry, the
// render's first.
func identitiesOf(instanceUUID string, recorded ...string) []string {
	ids := []string{instanceUUID}
	for _, id := range recorded {
		if id != "" && id != instanceUUID {
			ids = append(ids, id)
		}
	}
	return ids
}
