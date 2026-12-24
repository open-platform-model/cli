package cmd

import (
	"bytes"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"

	opmexit "github.com/open-platform-model/cli/internal/exit"
)

// groups lists the command path of every command group under c.
func groups(c *cobra.Command, path []string) [][]string {
	var out [][]string
	for _, sub := range c.Commands() {
		if sub.Name() == "help" || !sub.HasSubCommands() {
			continue
		}
		p := append(append([]string{}, path...), sub.Name())
		out = append(out, p)
		out = append(out, groups(sub, p)...)
	}
	return out
}

// allGroups lists the groups of the command tree as Run builds it.
func allGroups() [][]string {
	root := NewRootCmd()
	root.InitDefaultCompletionCmd()
	return groups(root, nil)
}

func TestRun_UnknownSubcommandIsAUsageError(t *testing.T) {
	all := allGroups()
	assert.Contains(t, all, []string{"module", "version"})
	assert.Contains(t, all, []string{"completion"})

	for _, group := range all {
		var stderr bytes.Buffer
		code := Run(append(append([]string{}, group...), "bogus"), &stderr)
		assert.Equal(t, opmexit.ExitGeneralError, code, group)
		assert.Contains(t, stderr.String(), `unknown command "bogus"`, group)
	}
}

func TestRun_UnknownSubcommandSuggestsTheNearestName(t *testing.T) {
	var stderr bytes.Buffer
	Run([]string{"module", "vett"}, &stderr)
	assert.Contains(t, stderr.String(), "Did you mean this?\n\tvet")
}

func TestRun_GroupAlonePrintsHelp(t *testing.T) {
	// A broken config file does not stand between a user and the help.
	t.Setenv("OPM_CONFIG", t.TempDir())
	for _, group := range allGroups() {
		var stderr bytes.Buffer
		assert.Equal(t, opmexit.ExitSuccess, Run(group, &stderr), "%v: %s", group, stderr.String())
	}
}
