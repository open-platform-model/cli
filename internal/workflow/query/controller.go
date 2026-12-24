package query

import (
	"strings"

	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
)

// controllerStatus is the controller's verdict on rec; nil when the CLI
// applies the instance.
func controllerStatus(rec *inventory.Record) *kubernetes.ControllerStatus {
	if inventory.ResolveOwnership(rec) != inventory.ModeControllerOwned {
		return nil
	}
	status := &kubernetes.ControllerStatus{
		Ready:   inventory.ConditionUnknown,
		Waiting: true,
		// The controller records the applied version without the "v" the
		// spec carries.
		AppliedVersion: withV(rec.LastAppliedVersion),
		WantedVersion:  withV(rec.ModuleVersion),
	}
	if ready := rec.ReadyCondition(); ready != nil && !rec.Stale(ready) {
		status.Waiting = false
		status.Ready, status.Reason, status.Message = ready.Status, ready.Reason, ready.Message
	}
	for i := range rec.Conditions {
		c := &rec.Conditions[i]
		status.Conditions = append(status.Conditions, kubernetes.StatusCondition{
			Type: c.Type, Status: c.Status, Reason: c.Reason, Message: c.Message, Stale: rec.Stale(c),
		})
	}
	return status
}

// withV is a module version in the form people read, with the leading "v".
func withV(version string) string {
	if version == "" || strings.HasPrefix(version, "v") {
		return version
	}
	return "v" + version
}
