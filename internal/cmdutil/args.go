package cmdutil

import (
	"fmt"

	"github.com/spf13/cobra"
)

// NoArgs refuses any argument of a command that takes none: an argument that
// is ignored lets the user believe the command acted on it.
func NoArgs(c *cobra.Command, args []string) error {
	if len(args) == 0 {
		return nil
	}
	return fmt.Errorf("%q takes no argument, got %q", c.CommandPath(), args[0])
}
