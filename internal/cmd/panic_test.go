package cmd

import (
	"bytes"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"

	opmexit "github.com/open-platform-model/cli/internal/exit"
)

// A panic of the evaluator ends in one sentence; the trace needs --verbose.
func TestRun_APanicIsOneSentence(t *testing.T) {
	for name, args := range map[string][]string{"plain": {"boom"}, "verbose": {"boom", "--verbose"}} {
		t.Run(name, func(t *testing.T) {
			var verbose bool
			root := &cobra.Command{Use: "opm"}
			root.PersistentFlags().BoolVar(&verbose, "verbose", false, "")
			root.AddCommand(&cobra.Command{Use: "boom", Run: func(*cobra.Command, []string) { panic("adjacent conjuncts") }})
			root.SetArgs(args)
			var stderr bytes.Buffer

			code := runRecovered(root, &stderr)

			assert.Equal(t, opmexit.ExitGeneralError, code)
			assert.Contains(t, stderr.String(), "internal error")
			if name == "verbose" {
				assert.Contains(t, stderr.String(), "adjacent conjuncts")
				assert.Contains(t, stderr.String(), "goroutine")
			} else {
				assert.NotContains(t, stderr.String(), "adjacent conjuncts")
				assert.NotContains(t, stderr.String(), "goroutine")
			}
		})
	}
}
