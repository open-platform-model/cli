package apply

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/log"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/open-platform-model/cli/internal/kubernetes"
)

// logApplyErrors reports each refused object once. A missing namespace is
// one line for all of its objects, which names --create-namespace only for the
// instance's own (instanceNamespace), the one that flag creates, and a change Kubernetes forbids is one
// short line with the field and the command that solves it, without the dump
// of values the API server sends.
func logApplyErrors(result *kubernetes.ApplyResult, instanceNamespace string, instanceLog *log.Logger) {
	var missing []string
	for i := range result.Errors {
		e := &result.Errors[i]
		if e.Said {
			continue
		}
		if ns := missingNamespace(e.Err); ns != "" {
			if !slices.Contains(missing, ns) {
				missing = append(missing, ns)
				remedy := fmt.Sprintf("run 'kubectl create namespace %s'", ns)
				if ns == instanceNamespace {
					remedy = "pass --create-namespace, or " + remedy
				}
				instanceLog.Error(fmt.Sprintf("namespace %q does not exist: %s", ns, remedy))
			}
			continue
		}
		if field, resource := immutableField(e.Err); field != "" {
			if resource == "" {
				resource = strings.ToLower(e.Kind)
			}
			instanceLog.Error(fixedFieldLine(e.Kind, e.Namespace, e.Name, field, resource))
			continue
		}
		instanceLog.Error(e.Error())
		for _, f := range e.HeldBy {
			instanceLog.Error(fmt.Sprintf("%s/%s: %s holds %s, and OPM takes back only what kubectl changed", e.Kind, e.Name, f.Manager, f.Field))
		}
	}
}

// fixedFieldLine words a change to a field that is fixed once the object
// exists. For a definition or a namespace it suggests no delete, which would
// take everything of it along, and for the disks of a StatefulSet neither: the
// new one would not find the data.
func fixedFieldLine(kind, namespace, name, field, resource string) string {
	object, where := kind+"/"+name, ""
	if namespace != "" {
		object, where = kind+"/"+namespace+"/"+name, " -n "+namespace
	}
	line := fmt.Sprintf("%s: %s cannot be changed on an existing object", object, field)
	switch kind {
	case "CustomResourceDefinition":
		return line + "; deleting the CustomResourceDefinition would delete every object of that kind, so restore the field instead"
	case "Namespace":
		return line + "; deleting the Namespace would delete everything in it, so restore the field instead"
	case "StatefulSet":
		// An older server reports the whole spec, with no word on which field.
		if field == "spec" || strings.HasPrefix(field, "spec.volumeClaimTemplates") {
			return line + "; do not delete it and apply again yet: if its disks change, the application can start on a new, empty disk. " +
				"The docs page \"Move to catalog 5\" says how to move or change a disk and keep the data"
		}
	}
	line += fmt.Sprintf("; delete it and apply again: kubectl delete %s %s%s", resource, name, where)
	if kind == "PersistentVolumeClaim" || kind == "PersistentVolume" {
		line += " (data can be lost)"
	}
	return line
}

// missingNamespace is the namespace err says does not exist; empty for any
// other error.
func missingNamespace(err error) string {
	var status apierrors.APIStatus
	if !apierrors.IsNotFound(err) || !errors.As(err, &status) {
		return ""
	}
	details := status.Status().Details
	if details == nil || details.Kind != "namespaces" || details.Group != "" {
		return ""
	}
	return details.Name
}

// immutableMessages are what the API server says in the cause of a change to
// a field that is fixed once the object exists. The cause has no type of its
// own for it: an invalid value and a forbidden update look like any other.
var immutableMessages = []string{
	"is immutable",
	"may not change once set",
	"cannot change roleRef",
	"updates to statefulset spec for fields other than",
}

// immutableField is the field of a refused change to a fixed field, and the
// kubectl name of the object's resource when the error names it.
func immutableField(err error) (field, resource string) {
	details, fixed := fixedCauses(err)
	if len(fixed) == 0 {
		return "", ""
	}
	resource = strings.ToLower(details.Kind)
	if resource != "" && details.Group != "" {
		resource += "." + details.Group
	}
	return fixed[0].Field, resource
}

// onlyFixedFields reports a refusal whose every cause is a change to a fixed
// field, so that a new object would be accepted.
func onlyFixedFields(err error) bool {
	details, fixed := fixedCauses(err)
	return len(fixed) > 0 && len(fixed) == len(details.Causes)
}

// fixedCauses is the causes of err that refuse a change to a fixed field,
// with the details that hold them.
func fixedCauses(err error) (*metav1.StatusDetails, []metav1.StatusCause) {
	var status apierrors.APIStatus
	if !apierrors.IsInvalid(err) || !errors.As(err, &status) {
		return nil, nil
	}
	details := status.Status().Details
	if details == nil {
		return nil, nil
	}
	var fixed []metav1.StatusCause
	for _, c := range details.Causes {
		if slices.ContainsFunc(immutableMessages, func(m string) bool { return strings.Contains(c.Message, m) }) {
			fixed = append(fixed, c)
		}
	}
	return details, fixed
}
