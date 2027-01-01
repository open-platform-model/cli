package instance

import (
	"time"

	"github.com/spf13/cobra"

	"github.com/open-platform-model/cli/internal/cmdutil"
	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/inventory"
)

// NewInstanceRollbackCmd creates the instance rollback command.
func NewInstanceRollbackCmd(cfg *config.GlobalConfig) *cobra.Command {
	_ = cfg
	var (
		kf             cmdutil.K8sFlags
		namespace      string
		platform       string
		skipUnprovided bool
		dryRun         bool
		timeout        time.Duration
	)

	c := &cobra.Command{
		Use:   "rollback <name> <revision>",
		Short: "Bring an earlier version of an instance back with its values",
		Args:  cobra.ExactArgs(2),
		RunE:  func(*cobra.Command, []string) error { return nil },
	}

	kf.AddTo(c)
	c.Flags().StringVarP(&namespace, "namespace", "n", "", "Target namespace")
	c.Flags().StringVar(&platform, "platform", "", "Platform module directory (overrides the cluster Platform)")
	c.Flags().BoolVar(&skipUnprovided, "skip-unprovided", false, "Skip what needs a provider that the platform does not have")
	c.Flags().BoolVar(&dryRun, "dry-run", false, "Show what would change, and change nothing")
	c.Flags().DurationVar(&timeout, "timeout", inventory.DefaultReconcileTimeout, "How long to wait until the app is healthy")

	return c
}
