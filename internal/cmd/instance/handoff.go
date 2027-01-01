package instance

import (
	"errors"
	"time"

	"github.com/spf13/cobra"

	"github.com/open-platform-model/cli/internal/cmdutil"
	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/inventory"
)

// NewInstanceHandoffCmd creates the instance handoff command.
func NewInstanceHandoffCmd(_ *config.GlobalConfig) *cobra.Command {
	var (
		kf                            cmdutil.K8sFlags
		namespace, to, serviceAccount string
		timeout                       time.Duration
	)

	c := &cobra.Command{
		Use:   "handoff <name> --to controller|cli",
		Short: "Move an instance between the CLI and the controller",
		Args:  cobra.ExactArgs(1),
		RunE: func(*cobra.Command, []string) error {
			return errors.New("instance handoff is not implemented")
		},
	}

	kf.AddTo(c)
	c.Flags().StringVarP(&namespace, "namespace", "n", "", "Target namespace")
	c.Flags().StringVar(&to, "to", "", "Who looks after the instance afterwards: controller or cli")
	c.Flags().StringVar(&serviceAccount, "service-account", "", "ServiceAccount that the controller uses for this instance")
	c.Flags().DurationVar(&timeout, "timeout", inventory.DefaultReconcileTimeout, "How long to wait for the controller")

	return c
}
