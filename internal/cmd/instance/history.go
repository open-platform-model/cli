package instance

import (
	"github.com/spf13/cobra"

	"github.com/open-platform-model/cli/internal/cmdutil"
	"github.com/open-platform-model/cli/internal/config"
)

// NewInstanceHistoryCmd creates the instance history command.
func NewInstanceHistoryCmd(cfg *config.GlobalConfig) *cobra.Command {
	_ = cfg
	var (
		kf         cmdutil.K8sFlags
		namespace  string
		outputFlag string
		revision   int64
	)

	c := &cobra.Command{
		Use:   "history <name>",
		Short: "Show the versions of an instance that were applied",
		Args:  cobra.ExactArgs(1),
		RunE:  func(*cobra.Command, []string) error { return nil },
	}

	kf.AddTo(c)
	c.Flags().StringVarP(&namespace, "namespace", "n", "", "Target namespace")
	c.Flags().Int64Var(&revision, "revision", 0, "Show this revision with its values")
	c.Flags().StringVarP(&outputFlag, "output", "o", "table", "Output format (table, wide, yaml, json)")

	return c
}
