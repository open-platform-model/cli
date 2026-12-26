package kubernetes

import (
	"fmt"
	"strings"
)

// waitingForController is what status says while no condition describes the
// present spec of the instance.
const waitingForController = "waiting for the controller to reconcile the latest change"

// conditionDrifted is the condition the controller sets when the cluster
// differs from what it applied.
const conditionDrifted = "Drifted"

// The controller's own instance, which `opm controller install` applies.
const (
	ControllerNamespace    = "opm-system"
	ControllerInstanceName = "opm-controller"
)

// UnfinishedApply is what status says of the instance whose last apply by the
// CLI did not finish: the command to run again is the controller install for
// the controller's own instance.
func UnfinishedApply(namespace, name string) string {
	command := "opm instance apply"
	if namespace == ControllerNamespace && name == ControllerInstanceName {
		command = "opm controller install"
	}
	return "the last apply did not finish; run '" + command + "' again"
}

// ControllerStatus is what the controller reports about an instance it
// manages: its verdict on the present spec and the module version it applied.
type ControllerStatus struct {
	// Ready is the status of the Ready condition: True, False or Unknown. It
	// is Unknown while Waiting.
	Ready   string `json:"ready" yaml:"ready"`
	Reason  string `json:"reason,omitempty" yaml:"reason,omitempty"`
	Message string `json:"message,omitempty" yaml:"message,omitempty"`
	// Waiting says that no Ready condition describes the present spec.
	Waiting bool `json:"waiting,omitempty" yaml:"waiting,omitempty"`
	// NotRunning says that no controller runs in the cluster, so what is
	// reported here is the last thing one said.
	NotRunning bool `json:"notRunning,omitempty" yaml:"notRunning,omitempty"`
	// AppliedVersion is the module version the controller last applied, and
	// WantedVersion the one the spec asks for.
	AppliedVersion string `json:"appliedVersion,omitempty" yaml:"appliedVersion,omitempty"`
	WantedVersion  string `json:"wantedVersion,omitempty" yaml:"wantedVersion,omitempty"`
	// Conditions are the conditions of the instance.
	Conditions []StatusCondition `json:"conditions,omitempty" yaml:"conditions,omitempty"`
}

// StatusCondition is one condition of an instance. Stale says that it
// describes an earlier spec.
type StatusCondition struct {
	Type    string `json:"type" yaml:"type"`
	Status  string `json:"status" yaml:"status"`
	Reason  string `json:"reason,omitempty" yaml:"reason,omitempty"`
	Message string `json:"message,omitempty" yaml:"message,omitempty"`
	Stale   bool   `json:"stale,omitempty" yaml:"stale,omitempty"`
}

// OK reports whether the controller says the present spec is ready.
func (c *ControllerStatus) OK() bool {
	return !c.Waiting && c.Ready == "True"
}

// Summary is the reason in words: empty when the controller says Ready.
func (c *ControllerStatus) Summary() string {
	switch {
	case c.OK():
		return ""
	case c.Waiting:
		return waitingForController
	case c.Reason == "":
		return c.Message
	case c.Message == "":
		return c.Reason
	default:
		return c.Reason + ": " + c.Message
	}
}

// headerVersion is the version line of the status header: the wanted version,
// and the applied one beside it when they differ.
func headerVersion(result *StatusResult) string {
	c := result.Controller
	switch {
	case c == nil || c.WantedVersion == "" || c.AppliedVersion == c.WantedVersion:
		return result.Version
	case c.AppliedVersion != "":
		return fmt.Sprintf("%s applied, %s wanted", c.AppliedVersion, c.WantedVersion)
	case result.Summary.Total == 0:
		return c.WantedVersion + " wanted, never applied"
	default:
		return result.Version
	}
}

// writeControllerVerdict adds the reason of a verdict that is not Ready, and
// the conditions, to the status header.
func writeControllerVerdict(sb *strings.Builder, c *ControllerStatus) {
	if c == nil {
		return
	}
	if c.OK() {
		// Drift does not take Ready away, and the message names the objects.
		for _, cond := range c.Conditions {
			if cond.Type == conditionDrifted && cond.Status == conditionStatusTrue && !cond.Stale {
				fmt.Fprintf(sb, "Drifted:    %s\n", cond.Message)
			}
		}
		return
	}
	fmt.Fprintf(sb, "Reason:     %s\n", c.Summary())
	if len(c.Conditions) == 0 {
		return
	}
	sb.WriteString("Conditions:\n")
	for _, cond := range c.Conditions {
		line := fmt.Sprintf("  %s=%s", cond.Type, cond.Status)
		if cond.Reason != "" {
			line += " " + cond.Reason
		}
		if cond.Message != "" {
			line += ": " + cond.Message
		}
		if cond.Stale {
			line += " (about an earlier spec)"
		}
		sb.WriteString(line + "\n")
	}
}

// NoController is what a command says of a controller-managed instance in a
// cluster that runs no controller.
const NoController = "no opm controller is running in this cluster, so nothing applies this instance; " +
	"install it with 'opm controller install'"

// NoControllerDeployment is the warning where no controller Deployment is
// found but one has reported on the cluster before, so that whether one runs
// cannot be told.
const NoControllerDeployment = "found no controller Deployment in this cluster; " +
	"if no controller runs, nothing applies this change: opm controller install"
