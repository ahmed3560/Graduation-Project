package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/go-chi/chi/v5"

	"github.com/ahmed3560/Graduation-Project/backend/internal/config"
	"github.com/ahmed3560/Graduation-Project/backend/internal/db"
	"github.com/ahmed3560/Graduation-Project/backend/internal/httpx"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger) // packages that log through slog's default (httpx.WriteJSON) use this logger too

	if err := run(logger); err != nil {
		logger.Error("api exited with error", "err", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	// ctx is cancelled on Ctrl+C (SIGINT) or on SIGTERM, which Docker sends on stop.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.New(ctx, cfg)
	if err != nil {
		return err
	}
	defer pool.Close()

	srv := &http.Server{
		Addr:         ":" + cfg.Server.Port,
		Handler:      newRouter(logger, pool, cfg.CORS.AllowedOrigins),
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
		IdleTimeout:  cfg.Server.IdleTimeout,
	}

	serverErr := make(chan error, 1)
	go func() {
		logger.Info("api starting", "port", cfg.Server.Port, "env", cfg.Env)
		serverErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serverErr:
		// The server stopped on its own, which means it failed to start or crashed.
		return err
	case <-ctx.Done():
	}

	logger.Info("shutting down", "timeout", cfg.Server.ShutdownTimeout.String())

	// Stop accepting new connections and wait for in-flight requests to finish.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}

	// After Shutdown, ListenAndServe returns http.ErrServerClosed. That's expected, not a failure.
	if err := <-serverErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}

	logger.Info("api stopped")
	return nil
}

// newRouter builds the API's handler. CORS sits right after RequestID so a
// preflight is answered before routing. The access log sits outside Recover, so
// a panic is logged with the 500 that was actually sent.
func newRouter(logger *slog.Logger, database pinger, corsOrigins []string) http.Handler {
	r := chi.NewRouter()
	r.Use(
		httpx.RequestID,
		httpx.CORS(corsOrigins),
		httpx.AccessLog(logger),
		httpx.Recover(logger),
		httpx.BodyLimit(httpx.MaxBodyBytes),
	)
	r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteError(w, http.StatusNotFound, httpx.CodeNotFound, "route not found")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteError(w, http.StatusMethodNotAllowed, httpx.CodeMethodNotAllowed, "method not allowed")
	})

	r.Get("/healthz", healthz)
	r.Get("/readyz", readyz(database, logger))
	return r
}
