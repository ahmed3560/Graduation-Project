// Command worker runs background jobs: work that must not happen inside a web request,
// such as asking Paymob for a payment session or cancelling orders that were never paid.
//
// Right now it only starts, waits, and stops cleanly. The job loop is added in Phase 5.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/ahmed3560/Graduation-Project/backend/internal/config"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	// ctx is cancelled on Ctrl+C (SIGINT) or on SIGTERM, which Docker sends on stop.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, logger); err != nil {
		logger.Error("worker exited with error", "err", err)
		os.Exit(1)
	}
}

// run does the real work and returns an error instead of exiting, so it can be tested.
func run(ctx context.Context, logger *slog.Logger) error {
	// The worker needs the database settings, but not the API's JWT settings.
	cfg, err := config.LoadDB()
	if err != nil {
		return err
	}
	logger.Info("worker starting", "env", cfg.Env)

	// Phase 5 starts the job loop here: read pending rows from the outbox table,
	// do each job, and mark it done. For now there is nothing to do except wait.
	<-ctx.Done()

	logger.Info("worker stopped")
	return nil
}
