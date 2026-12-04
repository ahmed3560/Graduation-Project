package httpx

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

const allowedOrigin = "http://localhost:5173"

// corsHandler is RequestID then CORS, the order cmd/api uses, in front of a
// handler that records whether it ran.
func corsHandler(origins []string, reached *bool) http.Handler {
	return RequestID(CORS(origins)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		*reached = true
		w.WriteHeader(http.StatusOK)
	})))
}

func preflight(origin string) *http.Request {
	r := httptest.NewRequest(http.MethodOptions, "/v1/things", nil)
	r.Header.Set("Origin", origin)
	r.Header.Set("Access-Control-Request-Method", http.MethodPost)
	r.Header.Set("Access-Control-Request-Headers", "authorization, content-type")
	return r
}

func hasVary(h http.Header, value string) bool {
	return slices.Contains(h.Values("Vary"), value)
}

func TestCORS_PreflightFromAllowedOrigin(t *testing.T) {
	var reached bool
	rec := httptest.NewRecorder()
	corsHandler([]string{allowedOrigin}, &reached).ServeHTTP(rec, preflight(allowedOrigin))

	if rec.Code != http.StatusNoContent {
		t.Errorf("status = %d, want 204", rec.Code)
	}
	if reached {
		t.Error("preflight reached the next handler")
	}
	h := rec.Header()
	if got := h.Get("Access-Control-Allow-Origin"); got != allowedOrigin {
		t.Errorf("Allow-Origin = %q, want %q", got, allowedOrigin)
	}
	if got := h.Get("Access-Control-Allow-Methods"); got != "GET, POST, PUT, PATCH, DELETE, OPTIONS" {
		t.Errorf("Allow-Methods = %q", got)
	}
	if got := h.Get("Access-Control-Allow-Headers"); got != "Authorization, Content-Type, Idempotency-Key, X-Org-Id" {
		t.Errorf("Allow-Headers = %q", got)
	}
	if !hasVary(h, "Origin") {
		t.Errorf("Vary = %v, want Origin", h.Values("Vary"))
	}
}

func TestCORS_PreflightFromOtherOriginGetsNoCORSHeaders(t *testing.T) {
	var reached bool
	rec := httptest.NewRecorder()
	corsHandler([]string{allowedOrigin}, &reached).ServeHTTP(rec, preflight("https://evil.example"))

	if reached {
		t.Error("preflight reached the next handler")
	}
	for _, k := range []string{"Access-Control-Allow-Origin", "Access-Control-Allow-Methods", "Access-Control-Allow-Headers"} {
		if v := rec.Header().Get(k); v != "" {
			t.Errorf("%s = %q, want none", k, v)
		}
	}
	if !hasVary(rec.Header(), "Origin") {
		t.Errorf("Vary = %v, want Origin", rec.Header().Values("Vary"))
	}
}

func TestCORS_SimpleGetEchoesOriginAndExposesRequestID(t *testing.T) {
	var reached bool
	r := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	r.Header.Set("Origin", allowedOrigin)
	rec := httptest.NewRecorder()
	corsHandler([]string{allowedOrigin}, &reached).ServeHTTP(rec, r)

	if !reached || rec.Code != http.StatusOK {
		t.Fatalf("reached = %v, status = %d; want the handler to run", reached, rec.Code)
	}
	h := rec.Header()
	if got := h.Get("Access-Control-Allow-Origin"); got != allowedOrigin {
		t.Errorf("Allow-Origin = %q, want %q", got, allowedOrigin)
	}
	if got := h.Get("Access-Control-Expose-Headers"); got != "X-Request-ID, Retry-After" {
		t.Errorf("Expose-Headers = %q, want X-Request-ID, Retry-After", got)
	}
	if h.Get(RequestIDHeader) == "" {
		t.Error("no X-Request-ID on the response")
	}
	if !hasVary(h, "Origin") {
		t.Errorf("Vary = %v, want Origin", h.Values("Vary"))
	}
}

func TestCORS_SimpleGetFromOtherOriginStillServedWithoutCORSHeaders(t *testing.T) {
	var reached bool
	r := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	r.Header.Set("Origin", "https://evil.example")
	rec := httptest.NewRecorder()
	corsHandler([]string{allowedOrigin}, &reached).ServeHTTP(rec, r)

	if !reached {
		t.Error("handler did not run; CORS must leave enforcement to the browser")
	}
	if v := rec.Header().Get("Access-Control-Allow-Origin"); v != "" {
		t.Errorf("Allow-Origin = %q, want none", v)
	}
}

func TestCORS_WildcardEchoesAnyOrigin(t *testing.T) {
	var reached bool
	rec := httptest.NewRecorder()
	corsHandler([]string{"*"}, &reached).ServeHTTP(rec, preflight("https://anything.example"))

	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://anything.example" {
		t.Errorf("Allow-Origin = %q, want the request origin", got)
	}
}

func TestCORS_OptionsWithoutPreflightHeaderPassesThrough(t *testing.T) {
	var reached bool
	r := httptest.NewRequest(http.MethodOptions, "/healthz", nil)
	r.Header.Set("Origin", allowedOrigin)
	corsHandler([]string{allowedOrigin}, &reached).ServeHTTP(httptest.NewRecorder(), r)

	if !reached {
		t.Error("a plain OPTIONS request (no Access-Control-Request-Method) should reach the router")
	}
}
