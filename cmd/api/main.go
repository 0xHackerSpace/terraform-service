// Command api is the entrypoint of the service. It only wires configuration,
// logging and lifecycle: no business rule lives here.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/0xhackerspace/terraform-service/internal/app"
	"github.com/0xhackerspace/terraform-service/internal/config"
	"github.com/0xhackerspace/terraform-service/internal/observability"
)

func main() {
	if err := run(); err != nil {
		// The logger may not exist yet when configuration fails, so startup
		// failures are reported on stderr and end in a non-zero exit code.
		fmt.Fprintf(os.Stderr, "fatal: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}

	logger := observability.NewLogger(cfg.Log, os.Stdout)

	application, err := app.New(cfg, logger)
	if err != nil {
		return fmt.Errorf("build application: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := application.Run(ctx); err != nil {
		logger.Error("application terminated with error", slog.String("error", err.Error()))
		return err
	}
	return nil
}
