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
// one line for all of its objects, and a change Kubernetes forbids is one
// short line with the field and the command that solves it, without the dump
// of values the API server sends.
func logApplyErrors(result *kubernetes.ApplyResult, instanceLog *log.Logger) {
	var missing []string
	for i := range result.Errors {
		e := &result.Errors[i]
		if ns := missingNamespace(e.Err); ns != "" {
			if !slices.Contains(missing, ns) {
				missing = append(missing, ns)
				instanceLog.Error(fmt.Sprintf("namespace %q does not exist: pass --create-namespace, or run 'kubectl create namespace %s'", ns, ns))
			}
			continue
		}
		if field, resource := immutableField(e.Err); field != "" {
			if resource == "" {
				resource = strings.ToLower(e.Kind)
			}
			object, where := e.Kind+"/"+e.Name, ""
			if e.Namespace != "" {
				object, where = e.Kind+"/"+e.Namespace+"/"+e.Name, " -n "+e.Namespace
			}
			line := fmt.Sprintf("%s: %s cannot be changed on an existing object; delete it and apply again: kubectl delete %s %s%s",
				object, field, resource, e.Name, where)
			if e.Kind == "PersistentVolumeClaim" {
				line += " (this deletes the data on the volume claim)"
			}
			instanceLog.Error(line)
			continue
		}
		instanceLog.Error(e.Error())
	}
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
	var status apierrors.APIStatus
	if !apierrors.IsInvalid(err) || !errors.As(err, &status) {
		return "", ""
	}
	details := status.Status().Details
	if details == nil {
		return "", ""
	}
	i := slices.IndexFunc(details.Causes, func(c metav1.StatusCause) bool {
		return slices.ContainsFunc(immutableMessages, func(m string) bool { return strings.Contains(c.Message, m) })
	})
	if i < 0 {
		return "", ""
	}
	resource = strings.ToLower(details.Kind)
	if resource != "" && details.Group != "" {
		resource += "." + details.Group
	}
	return details.Causes[i].Field, resource
}
