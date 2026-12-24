package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/open-platform-model/cli/internal/cmdutil"
)

// refuseUnknownSubcommands makes every command group under c fail on a word
// that names no subcommand. Cobra does so for the root only: a group without
// its own run prints help and succeeds, so a typo in a script counts as done.
// A group alone still prints its help, without loading the config file.
func refuseUnknownSubcommands(c *cobra.Command) {
	for _, sub := range c.Commands() {
		if !sub.HasSubCommands() {
			continue
		}
		refuseUnknownSubcommands(sub)
		if sub.Runnable() {
			continue
		}
		sub.Args = unknownSubcommand
		sub.RunE = func(group *cobra.Command, _ []string) error { return group.Help() }
		if sub.Annotations == nil {
			sub.Annotations = map[string]string{}
		}
		sub.Annotations[cmdutil.SkipConfigLoadAnnotation] = "true"
	}
}

// unknownSubcommand refuses any argument of a command group, naming the
// nearest subcommand as cobra does for the root.
func unknownSubcommand(c *cobra.Command, args []string) error {
	// "help" prints the group's help, as it did before groups refused words.
	if len(args) == 0 || args[0] == "help" {
		return nil
	}
	if c.SuggestionsMinimumDistance <= 0 {
		c.SuggestionsMinimumDistance = 2
	}
	var suggestion strings.Builder
	if names := c.SuggestionsFor(args[0]); len(names) > 0 {
		suggestion.WriteString("\n\nDid you mean this?")
		for _, name := range names {
			suggestion.WriteString("\n\t" + name)
		}
	}
	return fmt.Errorf("unknown command %q for %q%s\n\nRun '%s --help' for its commands",
		args[0], c.CommandPath(), suggestion.String(), c.CommandPath())
}
