package kubernetes

import (
	"testing"

	"github.com/open-platform-model/library/opm/k8s/health"
	"github.com/stretchr/testify/assert"
)

func TestMissingStatus(t *testing.T) {
	assert.Equal(t, health.Missing, missingStatus(MissingResource{Kind: "Job"}))
	assert.Equal(t, health.Complete, missingStatus(MissingResource{Kind: "Job", Finished: true}))
}
