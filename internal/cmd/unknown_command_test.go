package cmd

import (
	"bytes"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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

// help as a word of a group prints that group's help.
func TestRun_HelpWordPrintsTheGroupHelp(t *testing.T) {
	for _, group := range allGroups() {
		var stderr bytes.Buffer
		args := append(append([]string{}, group...), "help")
		assert.Equal(t, opmexit.ExitSuccess, Run(args, &stderr), "%v: %s", args, stderr.String())
	}
}

// A group's help shows only the form that does something.
func TestRun_GroupHelpShowsNoBareUseLine(t *testing.T) {
	for _, group := range allGroups() {
		var out bytes.Buffer
		root := newRunnableRoot(append(append([]string{}, group...), "--help"))
		root.SetOut(&out)
		require.NoError(t, root.Execute())
		path := "opm " + strings.Join(group, " ")
		assert.Contains(t, out.String(), path+" [command]")
		assert.NotContains(t, out.String(), path+" [flags]\n", group)
	}
	var out bytes.Buffer
	root := newRunnableRoot([]string{"module", "build", "--help"})
	root.SetOut(&out)
	require.NoError(t, root.Execute())
	assert.Contains(t, out.String(), "opm module build [path | module-path] [flags]")
}

// Every command whose use line names no argument refuses one.
func TestRun_LeavesWithoutArgumentsRefuseOne(t *testing.T) {
	var leaves [][]string
	var walk func(c *cobra.Command, path []string)
	walk = func(c *cobra.Command, path []string) {
		for _, sub := range c.Commands() {
			p := append(append([]string{}, path...), sub.Name())
			switch {
			case sub.HasSubCommands():
				walk(sub, p)
			case sub.Name() != "help" && !strings.ContainsAny(sub.Use, "[<"):
				leaves = append(leaves, p)
			}
		}
	}
	walk(newRunnableRoot(nil), nil)
	assert.Contains(t, leaves, []string{"version"})
	assert.Contains(t, leaves, []string{"config", "vet"})

	for _, leaf := range leaves {
		var stderr bytes.Buffer
		code := Run(append(append([]string{}, leaf...), "junk"), &stderr)
		assert.Equal(t, opmexit.ExitGeneralError, code, leaf)
		assert.Contains(t, stderr.String(), "junk", leaf)
	}

	var stderr bytes.Buffer
	Run([]string{"config", "vet", "my.cue"}, &stderr)
	assert.Contains(t, stderr.String(), "--config my.cue")
}
