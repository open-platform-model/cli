package apply

import (
	"cmp"
	"encoding/json"
	"slices"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"
	"github.com/open-platform-model/library/opm/k8s/object"

	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
)

// taskDigest is the digest of a rendered Job as the record of applied tasks
// holds it: of its identity and its whole spec. Labels and annotations stay
// out, so that a new module version alone changes no task. The controller
// computes the same one. Empty when it cannot be computed.
func taskDigest(job *unstructured.Unstructured) string {
	metadata := map[string]any{"name": job.GetName()}
	if ns := job.GetNamespace(); ns != "" {
		metadata["namespace"] = ns
	}
	content := map[string]any{"apiVersion": job.GetAPIVersion(), "kind": job.GetKind(), "metadata": metadata}
	if spec, ok := job.Object["spec"]; ok {
		content["spec"] = spec
	}
	data, err := json.Marshal(content)
	if err != nil {
		return ""
	}
	digest, err := k8sinventory.RenderDigest([]object.Exported{{JSON: data, Object: &unstructured.Unstructured{Object: content}}})
	if err != nil {
		return ""
	}
	return digest
}

// taskEntry is the recorded digest of the Job namespace/name.
func taskEntry(rec *inventory.Record, namespace, name string) (string, bool) {
	if rec == nil {
		return "", false
	}
	for _, t := range rec.Tasks {
		if t.Namespace == namespace && t.Name == name {
			return t.Digest, true
		}
	}
	return "", false
}

// TaskUnchanged reports that the record shows obj, a Job, as applied just as
// it is rendered now: by its own digest, and without an entry by the digest of
// the whole render.
func TaskUnchanged(rec *inventory.Record, obj *unstructured.Unstructured, renderDigest string) bool {
	if rec == nil || obj == nil || !kubernetes.IsJob(obj) {
		return false
	}
	if digest, ok := taskEntry(rec, obj.GetNamespace(), obj.GetName()); ok {
		return digest != "" && digest == taskDigest(obj)
	}
	return renderDigest != "" && rec.LastAppliedRenderDigest == renderDigest
}

// takeUnchangedTasks removes from result the refused updates of tasks that did
// not change, and returns those tasks. The live Job stays as it is: what the
// API server refuses is not a change of the author's, for example a policy
// that rewrote the Job when it was created.
func takeUnchangedTasks(result *kubernetes.ApplyResult, rec *inventory.Record, renderDigest string) []*unstructured.Unstructured {
	var unchanged []*unstructured.Unstructured
	kept := result.Errors[:0]
	for i := range result.Errors {
		if e := result.Errors[i]; !e.Unanswered && TaskUnchanged(rec, e.Object, renderDigest) {
			unchanged = append(unchanged, e.Object)
			continue
		}
		kept = append(kept, result.Errors[i])
	}
	result.Errors = kept
	return unchanged
}

// withoutObjects is objects without those of leave.
func withoutObjects(objects, leave []*unstructured.Unstructured) []*unstructured.Unstructured {
	return slices.DeleteFunc(slices.Clone(objects), func(obj *unstructured.Unstructured) bool {
		return slices.Contains(leave, obj)
	})
}

// countUnchanged adds the tasks left alone to the counts of result.
func countUnchanged(result *kubernetes.ApplyResult, tasks []*unstructured.Unstructured, log func(msg any, keyvals ...any)) {
	for _, job := range tasks {
		log(output.FormatResourceLine(job.GetKind(), job.GetNamespace(), job.GetName(), output.StatusUnchanged))
	}
	result.Applied += len(tasks)
	result.Unchanged += len(tasks)
}

// appliedTasks is the record of applied tasks after an apply that created or
// updated applied, for a record that lists entries: what prevRecord held for a
// Job this apply did not touch stays, and a Job the record lists no more goes.
// Never nil, so that an empty record is written.
func appliedTasks(prevRecord *inventory.Record, applied []*unstructured.Unstructured, entries []k8sinventory.Entry) []inventory.Task {
	digests := map[[2]string]string{}
	if prevRecord != nil {
		for _, t := range prevRecord.Tasks {
			digests[[2]string{t.Namespace, t.Name}] = t.Digest
		}
	}
	for _, obj := range applied {
		if kubernetes.IsJob(obj) {
			digests[[2]string{obj.GetNamespace(), obj.GetName()}] = taskDigest(obj)
		}
	}
	tasks := []inventory.Task{}
	for _, e := range entries {
		key := [2]string{e.Namespace, e.Name}
		if digest, ok := digests[key]; ok && digest != "" && e.Group == "batch" && e.Kind == "Job" {
			tasks = append(tasks, inventory.Task{Namespace: e.Namespace, Name: e.Name, Digest: digest})
		}
	}
	slices.SortFunc(tasks, func(a, b inventory.Task) int {
		return cmp.Or(cmp.Compare(a.Namespace, b.Namespace), cmp.Compare(a.Name, b.Name))
	})
	return tasks
}
