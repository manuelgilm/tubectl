package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

// workerCmd is the entrypoint used by the scheduled Container Apps Job. It is a
// placeholder until the polling loop is implemented; running it must exit 0 so
// the scheduled execution is reported as successful.
var workerCmd = &cobra.Command{
	Use:   "worker",
	Short: "Run the scheduled YouTube automation worker",
	Long: `Runs one worker cycle: poll for new comments, decide whether a reply is
needed, generate it, and record the result.

This command is currently a placeholder used to validate the container image
and the scheduled Container Apps Job.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		fmt.Fprintln(cmd.OutOrStdout(), "tubectl worker: dummy run (polling not implemented yet)")
		return nil
	},
}

func init() {
	rootCmd.AddCommand(workerCmd)
}
