package inventory

import "k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

// Task is one entry of status.tasks: the digest of a Job as it was applied.
type Task struct {
	Namespace string
	Name      string
	Digest    string
}

// tasksFromUnstructured reads status.tasks of a ModuleInstance.
func tasksFromUnstructured(obj *unstructured.Unstructured) []Task {
	list, _, _ := unstructured.NestedSlice(obj.Object, "status", "tasks") //nolint:errcheck // a wrong type reads as no record
	var tasks []Task
	for _, item := range list {
		if m, ok := item.(map[string]any); ok {
			tasks = append(tasks, Task{Namespace: wireString(m, "namespace"), Name: wireString(m, "name"), Digest: wireString(m, "digest")})
		}
	}
	return tasks
}

// tasksToWire is tasks as status.tasks holds them.
func tasksToWire(tasks []Task) []any {
	out := make([]any, 0, len(tasks))
	for _, t := range tasks {
		out = append(out, map[string]any{"namespace": t.Namespace, "name": t.Name, "digest": t.Digest})
	}
	return out
}
