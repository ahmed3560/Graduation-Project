package main

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestRun_StaysRunningUntilStopped(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://u:p@localhost:5432/db")
	t.Setenv("APP_ENV", "")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() { done <- run(ctx, quietLogger()) }()

	select {
	case err := <-done:
		t.Fatalf("run returned before it was told to stop: %v", err)
	case <-time.After(100 * time.Millisecond):
		// Good: still running.
	}

	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("run returned an error on a normal stop: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("run did not stop after the context was cancelled")
	}
}

func TestRun_FailsFastWithoutDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")

	err := run(context.Background(), quietLogger())
	if err == nil || !strings.Contains(err.Error(), "DATABASE_URL is required") {
		t.Fatalf("err = %v, want DATABASE_URL is required", err)
	}
}

func TestRun_DoesNotNeedJWTSecret(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://u:p@localhost:5432/db")
	t.Setenv("JWT_SECRET", "")

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // stop immediately; we only care that config loading succeeds

	if err := run(ctx, quietLogger()); err != nil {
		t.Fatalf("worker should not require JWT_SECRET, got: %v", err)
	}
}
