package kubernetes

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// A Ready instance that drifted says so, with the controller's message.
func TestWriteControllerVerdict_Drifted(t *testing.T) {
	status := &ControllerStatus{Ready: "True", Conditions: []StatusCondition{
		{Type: "Ready", Status: "True"},
		{Type: "Drifted", Status: "True", Message: "1 resource drifted: ConfigMap/apps/web"},
	}}
	var sb strings.Builder
	writeControllerVerdict(&sb, status)
	assert.Equal(t, "Drifted:    1 resource drifted: ConfigMap/apps/web\n", sb.String())

	status.Conditions[1].Stale = true
	sb.Reset()
	writeControllerVerdict(&sb, status)
	assert.Empty(t, sb.String())
}
