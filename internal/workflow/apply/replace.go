package apply

import (
	"context"
	"fmt"
	"strings"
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

// RefusalLine words the API server's refusal of obj. A change to a fixed field
// is one short line, without the dump of the object that the server sends.
func RefusalLine(obj *unstructured.Unstructured, err error) string {
	if field, resource := immutableField(err); field != "" {
		if resource == "" {
			resource = strings.ToLower(obj.GetKind())
		}
		return fixedFieldLine(obj.GetKind(), obj.GetNamespace(), obj.GetName(), field, resource)
	}
	return fmt.Sprintf("%s/%s: %v", obj.GetKind(), obj.GetName(), err)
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
			// The old Job goes only when the new one would be accepted.
			probeErr := kubernetes.ProbeCreate(ctx, client, e.Object)
			if probeErr == nil || result.NoVerdict(probeErr) {
				replace = append(replace, live)
				continue
			}
			e.Err, e.Unanswered = probeErr, kubernetes.Unanswered(probeErr)
			instanceLog.Error(fmt.Sprintf("Job/%s/%s: the finished task changed, but the cluster does not accept the new one, so the old one is kept", e.Namespace, e.Name))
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

// replaceBefore deletes, in the turn of a Job that replaces a finished one,
// the old Job, so that the apply that follows creates the new one.
func replaceBefore(client *kubernetes.Client, jobs []*unstructured.Unstructured, timeout time.Duration, instanceLog *log.Logger) func(context.Context, *unstructured.Unstructured) error {
	if len(jobs) == 0 {
		return nil
	}
	return func(ctx context.Context, obj *unstructured.Unstructured) error {
		if !kubernetes.IsJob(obj) {
			return nil
		}
		for _, job := range jobs {
			if job.GetNamespace() != obj.GetNamespace() || job.GetName() != obj.GetName() {
				continue
			}
			if err := kubernetes.DeleteForReplace(ctx, client, job, timeout); err != nil {
				return fmt.Errorf("replacing the finished task: %w", err)
			}
			instanceLog.Info(output.FormatResourceLine("Job", job.GetNamespace(), job.GetName(), output.StatusReplaced), "reason", ReplacedReason)
		}
		return nil
	}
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
