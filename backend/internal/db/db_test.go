package db

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ahmed3560/Graduation-Project/backend/internal/config"
)

func cfgWithURL(url string) config.Config {
	var cfg config.Config
	cfg.DB.URL = url
	return cfg
}

func TestNew_InvalidURLDoesNotLeakPassword(t *testing.T) {
	pool, err := New(context.Background(), cfgWithURL("postgres://user:s3cretpw@%zz/db"))
	if err == nil {
		pool.Close()
		t.Fatal("New should fail on an invalid URL")
	}
	if strings.Contains(err.Error(), "s3cretpw") {
		t.Errorf("error leaks the password: %v", err)
	}
}

func TestNew_UnreachableDatabaseFailsFast(t *testing.T) {
	// Port 1 on loopback has nothing listening, so the connection is refused.
	url := "postgres://user:s3cretpw@127.0.0.1:1/db?sslmode=disable&connect_timeout=2"

	start := time.Now()
	pool, err := New(context.Background(), cfgWithURL(url))
	if err == nil {
		pool.Close()
		t.Fatal("New should fail when the database is unreachable")
	}
	if elapsed := time.Since(start); elapsed > startupPingTimeout+time.Second {
		t.Errorf("New took %s, want it to give up within about %s", elapsed, startupPingTimeout)
	}
	if strings.Contains(err.Error(), "s3cretpw") {
		t.Errorf("error leaks the password: %v", err)
	}
}

func testDatabaseURL(t *testing.T) string {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping database tests")
	}
	return url
}

func TestNew_AppliesPoolSettings(t *testing.T) {
	cfg := cfgWithURL(testDatabaseURL(t))
	cfg.DB.MaxConns = 3
	cfg.DB.MinConns = 1
	cfg.DB.MaxConnLifetime = 7 * time.Minute

	pool, err := New(context.Background(), cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer pool.Close()

	got := pool.Config()
	if got.MaxConns != 3 || got.MinConns != 1 || got.MaxConnLifetime != 7*time.Minute {
		t.Errorf("pool settings = max %d min %d lifetime %s, want 3 1 7m0s",
			got.MaxConns, got.MinConns, got.MaxConnLifetime)
	}

	var one int
	if err := pool.QueryRow(context.Background(), "SELECT 1").Scan(&one); err != nil || one != 1 {
		t.Errorf("SELECT 1 = %d, %v", one, err)
	}
}

func TestNew_ZeroSettingsKeepPgxDefaults(t *testing.T) {
	// config.LoadDB fills only the URL, so the pool settings arrive as zero.
	pool, err := New(context.Background(), cfgWithURL(testDatabaseURL(t)))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer pool.Close()

	if got := pool.Config().MaxConns; got < 1 {
		t.Errorf("MaxConns = %d, want pgx's default (at least 1)", got)
	}
}
