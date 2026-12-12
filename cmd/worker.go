package cmd

import (
	"fmt"
	"log/slog"
	"os"

	"github.com/manuelgilm/tubectl/internal/worker"
	"github.com/spf13/cobra"
)

var workerArgs struct {
	dryRun      bool
	migrateOnly bool
	videoID     string
}

// workerCmd is the entrypoint used by the scheduled Container Apps Job. It
// executes one cycle and exits; the platform schedule controls repetition.
var workerCmd = &cobra.Command{
	Use:   "worker",
	Short: "Run one scheduled YouTube automation worker cycle",
	Long: `Runs one worker cycle: sync the registered videos, poll comments,
upsert them into Azure SQL, draft replies, and post them.

The worker is designed to run to completion and exit. The Container Apps Job
schedule determines how often it runs.

Configuration comes from environment variables:
  DATABASE_URL (local development) or the Key Vault secret database-url
  AZURE_CLIENT_ID, KEY_VAULT_URI
  MLFLOW_SERVER_URL, WORKER_MODEL, PROMPT_NAME
  REGISTERED_VIDEOS_FILE, TRANSCRIPT_LANGUAGE
  BACKFILL_DAYS, MAX_PAGES, MAX_REPLIES_PER_RUN, MAX_REPLIES_PER_DAY`,
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := worker.ConfigFromEnv()
		if err != nil {
			return err
		}
		cfg.DryRun = workerArgs.dryRun
		cfg.MigrateOnly = workerArgs.migrateOnly
		cfg.VideoID = workerArgs.videoID

		logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
			Level: slog.LevelInfo,
		}))
		slog.SetDefault(logger)

		if err := worker.Run(cmd.Context(), cfg, logger); err != nil {
			return fmt.Errorf("worker run: %w", err)
		}
		return nil
	},
}

func init() {
	rootCmd.AddCommand(workerCmd)
	workerCmd.Flags().BoolVar(&workerArgs.dryRun, "dry-run", false, "Generate replies but do not post them")
	workerCmd.Flags().BoolVar(&workerArgs.migrateOnly, "migrate-only", false, "Apply database migrations and exit")
	workerCmd.Flags().StringVar(&workerArgs.videoID, "video-id", "", "Process only this video (for local testing)")
}
