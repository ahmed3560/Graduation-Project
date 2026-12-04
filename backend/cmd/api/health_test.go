package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ahmed3560/Graduation-Project/backend/internal/config"
	"github.com/ahmed3560/Graduation-Project/backend/internal/db"
)

// fakeDB answers Ping with err and remembers the deadline it was given.
type fakeDB struct {
	err         error
	deadline    time.Time
	hadDeadline bool
}

func (f *fakeDB) Ping(ctx context.Context) error {
	f.deadline, f.hadDeadline = ctx.Deadline()
	return f.err
}

var discard = slog.New(slog.DiscardHandler)

func get(t *testing.T, h http.Handler, path string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("GET %s: body is not JSON: %v (%q)", path, err, rec.Body.String())
	}
	return rec, body
}

func errorCodeOf(body map[string]any) string {
	e, _ := body["error"].(map[string]any)
	code, _ := e["code"].(string)
	return code
}

func TestHealthz_AlwaysOK(t *testing.T) {
	for name, database := range map[string]pinger{
		"database up":   &fakeDB{},
		"database down": &fakeDB{err: errors.New("connection refused")},
	} {
		t.Run(name, func(t *testing.T) {
			rec, body := get(t, newRouter(discard, database, nil), "/healthz")
			if rec.Code != http.StatusOK || body["status"] != "ok" {
				t.Errorf("got %d %v, want 200 status ok", rec.Code, body)
			}
		})
	}
}

func TestReadyz_DatabaseUp(t *testing.T) {
	database := &fakeDB{}
	rec, body := get(t, newRouter(discard, database, nil), "/readyz")

	if rec.Code != http.StatusOK || body["status"] != "ok" {
		t.Errorf("got %d %v, want 200 status ok", rec.Code, body)
	}
	if !database.hadDeadline {
		t.Fatal("Ping got a context without a deadline")
	}
	if left := time.Until(database.deadline); left <= 0 || left > readyTimeout {
		t.Errorf("Ping deadline is %s away, want within %s", left, readyTimeout)
	}
}

func TestReadyz_DatabaseDown(t *testing.T) {
	rec, body := get(t, newRouter(discard, &fakeDB{err: context.DeadlineExceeded}, nil), "/readyz")

	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503", rec.Code)
	}
	if code := errorCodeOf(body); code != "db_unavailable" {
		t.Errorf("code = %q, want db_unavailable", code)
	}
}

// TestReadyz_RealPoolUnreachable uses a real pgx pool pointed at a port with nothing
// listening. pgxpool.New does not connect up front, so only the ping fails.
func TestReadyz_RealPoolUnreachable(t *testing.T) {
	pool, err := pgxpool.New(context.Background(), "postgres://u:p@127.0.0.1:1/db?sslmode=disable&connect_timeout=1")
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	defer pool.Close()

	start := time.Now()
	rec, body := get(t, newRouter(discard, pool, nil), "/readyz")

	if rec.Code != http.StatusServiceUnavailable || errorCodeOf(body) != "db_unavailable" {
		t.Errorf("got %d %v, want 503 db_unavailable", rec.Code, body)
	}
	if elapsed := time.Since(start); elapsed > readyTimeout+time.Second {
		t.Errorf("/readyz took %s, want at most about %s", elapsed, readyTimeout)
	}
}

func TestReadyz_RealDatabase(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping database tests")
	}
	var cfg config.Config
	cfg.DB.URL = url
	pool, err := db.New(context.Background(), cfg)
	if err != nil {
		t.Fatalf("db.New: %v", err)
	}
	defer pool.Close()

	router := newRouter(discard, pool, nil)
	if rec, body := get(t, router, "/readyz"); rec.Code != http.StatusOK {
		t.Errorf("/readyz = %d %v, want 200", rec.Code, body)
	}

	// Once the pool is closed, the same router must report not ready while /healthz stays up.
	pool.Close()
	if rec, _ := get(t, router, "/readyz"); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("/readyz after close = %d, want 503", rec.Code)
	}
	if rec, _ := get(t, router, "/healthz"); rec.Code != http.StatusOK {
		t.Errorf("/healthz after close = %d, want 200", rec.Code)
	}
}

func TestRouter_RequestIDAndJSONErrors(t *testing.T) {
	router := newRouter(discard, &fakeDB{}, nil)

	rec, body := get(t, router, "/no-such-route")
	if rec.Code != http.StatusNotFound || errorCodeOf(body) != "not_found" {
		t.Errorf("unknown route: got %d %v, want 404 not_found", rec.Code, body)
	}
	if rec.Header().Get("X-Request-ID") == "" {
		t.Error("response has no X-Request-ID")
	}

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/healthz", nil))
	var body405 map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body405)
	if rec.Code != http.StatusMethodNotAllowed || errorCodeOf(body405) != "method_not_allowed" {
		t.Errorf("wrong method: got %d %s, want 405 method_not_allowed", rec.Code, rec.Body.String())
	}
}

// TestRouter_CORSPreflightIsAnsweredBeforeRouting checks that CORS is mounted in
// front of chi: without it, OPTIONS /healthz would get chi's 405.
func TestRouter_CORSPreflightIsAnsweredBeforeRouting(t *testing.T) {
	router := newRouter(discard, &fakeDB{}, []string{"http://localhost:5173"})

	r := httptest.NewRequest(http.MethodOptions, "/healthz", nil)
	r.Header.Set("Origin", "http://localhost:5173")
	r.Header.Set("Access-Control-Request-Method", http.MethodGet)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, r)

	if rec.Code != http.StatusNoContent {
		t.Errorf("status = %d, want 204", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Errorf("Allow-Origin = %q", got)
	}
	if rec.Header().Get("X-Request-ID") == "" {
		t.Error("preflight has no X-Request-ID")
	}
}
