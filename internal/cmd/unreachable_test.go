package cmd

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/open-platform-model/cli/internal/kubernetes"
)

// An unreachable cluster reads the same in every command, without the request
// that failed, and with one hint.
func TestUnreachableClusterReadsTheSame(t *testing.T) {
	for name, args := range clusterCommands() {
		t.Run(name, func(t *testing.T) {
			_, said := run(t, fakeRegistry(t), append(args(t), "--kubeconfig", kubeconfig(t, "https://127.0.0.1:1"))...)

			assert.Contains(t, said, "cannot reach the cluster at https://127.0.0.1:1: connection refused")
			assert.Equal(t, 1, strings.Count(said, kubernetes.UnreachableHint), said)
			for _, request := range []string{`Get "`, `Get \"`, `Post "`, `Patch "`, "dial tcp", "reading cluster Platform"} {
				assert.NotContains(t, said, request)
			}
		})
	}
}
