package apply

import (
	"context"
	"slices"

	"github.com/charmbracelet/log"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/library/opm/k8s/health"
	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"

	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
	workflowrender "github.com/open-platform-model/cli/internal/workflow/render"
)

// expiringJobs names the rendered Jobs the cluster deletes after they finish.
func expiringJobs(result *workflowrender.Result) []string {
	var jobs []string
	for _, r := range result.Resources {
		if health.ExpiresAfterFinish(r) {
			jobs = append(jobs, r.GetNamespace()+"/"+r.GetName())
		}
	}
	return jobs
}

// WithoutFinishedTasks leaves out of resources each Job that is gone because
// it finished and the cluster cleaned it up: the record lists it, the last
// apply finished, and it applied this same render. Creating it again would run
// the task a second time. Its entry stays in the record. A Job that cannot be
// read is left in.
func WithoutFinishedTasks(ctx context.Context, client *kubernetes.Client, resources []*unstructured.Unstructured,
	rec *inventory.Record, renderDigest string, instanceLog *log.Logger) []*unstructured.Unstructured {
	if rec == nil || renderDigest == "" || rec.LastAppliedRenderDigest != renderDigest {
		return resources
	}
	return slices.DeleteFunc(slices.Clone(resources), func(obj *unstructured.Unstructured) bool {
		if !health.ExpiresAfterFinish(obj) {
			return false
		}
		entry := k8sinventory.NewEntry(obj)
		if !slices.ContainsFunc(rec.Inventory.Entries, func(e k8sinventory.Entry) bool { return k8sinventory.SameObject(e, entry) }) {
			return false
		}
		live, err := client.ResourceClientFor(ctx, obj.GroupVersionKind(), obj.GetNamespace())
		if err != nil {
			return false
		}
		if _, err := live.Get(ctx, obj.GetName(), metav1.GetOptions{}); !apierrors.IsNotFound(err) {
			return false
		}
		instanceLog.Info(output.FormatResourceLine(entry.Kind, entry.Namespace, entry.Name, output.StatusUnchanged),
			"reason", "the task finished and was cleaned up; it does not run again")
		return true
	})
}
