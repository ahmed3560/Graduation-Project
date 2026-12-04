package httpx

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newTestLogger(buf *bytes.Buffer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(buf, nil))
}

// findLog returns the first JSON log line whose "msg" is msg.
func findLog(t *testing.T, buf *bytes.Buffer, msg string) map[string]any {
	t.Helper()
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		if line == "" {
			continue
		}
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("log line is not JSON: %v (%q)", err, line)
		}
		if entry["msg"] == msg {
			return entry
		}
	}
	t.Fatalf("no log line with msg %q in:\n%s", msg, buf.String())
	return nil
}

func TestRequestID_GeneratesWhenMissing(t *testing.T) {
	var seen string
	h := RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = RequestIDFrom(r.Context())
	}))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	got := rec.Header().Get(RequestIDHeader)
	if len(got) != 32 || !validRequestID(got) {
		t.Errorf("generated ID = %q, want 32 hex characters", got)
	}
	if seen != got {
		t.Errorf("ID in context = %q, in response = %q; want the same", seen, got)
	}

	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec2.Header().Get(RequestIDHeader) == got {
		t.Error("two requests got the same generated ID")
	}
}

func TestRequestID_KeepsSafeIncomingID(t *testing.T) {
	for _, id := range []string{"req-123_ABC", strings.Repeat("a", maxRequestIDLen)} {
		var seen string
		h := RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			seen = RequestIDFrom(r.Context())
		}))
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set(RequestIDHeader, id)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if got := rec.Header().Get(RequestIDHeader); got != id || seen != id {
			t.Errorf("incoming %q: response %q, context %q; want it kept", id, got, seen)
		}
	}
}

func TestRequestID_ReplacesUnsafeIncomingID(t *testing.T) {
	tests := map[string]string{
		"too long":  strings.Repeat("a", maxRequestIDLen+1),
		"space":     "abc def",
		"markup":    "<script>",
		"non-ascii": "abcé",
		"dot":       "a.b",
		"quote":     `a"b`,
	}
	for name, id := range tests {
		t.Run(name, func(t *testing.T) {
			h := RequestID(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Header.Set(RequestIDHeader, id)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			got := rec.Header().Get(RequestIDHeader)
			if got == id || len(got) != 32 {
				t.Errorf("incoming %q: got %q, want a new 32-character ID", id, got)
			}
		})
	}
}

func TestRequestIDFrom_EmptyWithoutMiddleware(t *testing.T) {
	if id := RequestIDFrom(httptest.NewRequest(http.MethodGet, "/", nil).Context()); id != "" {
		t.Errorf("RequestIDFrom = %q, want empty", id)
	}
}

func TestAccessLog_RecordsRequest(t *testing.T) {
	var buf bytes.Buffer
	h := RequestID(AccessLog(newTestLogger(&buf))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("hello"))
	})))

	req := httptest.NewRequest(http.MethodPost, "/v1/things?secret=x", nil)
	req.Header.Set(RequestIDHeader, "abc-1")
	h.ServeHTTP(httptest.NewRecorder(), req)

	entry := findLog(t, &buf, "http request")
	want := map[string]any{
		"method":     "POST",
		"path":       "/v1/things", // the query string is left out on purpose
		"status":     float64(201),
		"bytes":      float64(5),
		"request_id": "abc-1",
	}
	for k, v := range want {
		if entry[k] != v {
			t.Errorf("%s = %v, want %v", k, entry[k], v)
		}
	}
	if d, ok := entry["duration_ms"].(float64); !ok || d < 0 {
		t.Errorf("duration_ms = %v, want a non-negative number", entry["duration_ms"])
	}
}

func TestAccessLog_NoWriteMeans200(t *testing.T) {
	var buf bytes.Buffer
	h := AccessLog(newTestLogger(&buf))(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

	if status := findLog(t, &buf, "http request")["status"]; status != float64(200) {
		t.Errorf("status = %v, want 200", status)
	}
}

func TestRecover_PanicReturns500JSONAndLogsStack(t *testing.T) {
	var buf bytes.Buffer
	h := RequestID(Recover(newTestLogger(&buf))(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	})))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/explode", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	if code := errorCode(t, rec.Body.Bytes()); code != CodeInternal {
		t.Errorf("code = %q, want %q", code, CodeInternal)
	}

	entry := findLog(t, &buf, "panic recovered")
	if entry["level"] != "ERROR" {
		t.Errorf("level = %v, want ERROR", entry["level"])
	}
	if entry["panic"] != "boom" {
		t.Errorf("panic = %v, want boom", entry["panic"])
	}
	if stack, _ := entry["stack"].(string); !strings.Contains(stack, "goroutine") {
		t.Errorf("stack = %q, want a stack trace", stack)
	}
	if entry["request_id"] != rec.Header().Get(RequestIDHeader) {
		t.Errorf("request_id = %v, want %q", entry["request_id"], rec.Header().Get(RequestIDHeader))
	}
	if entry["path"] != "/explode" {
		t.Errorf("path = %v, want /explode", entry["path"])
	}
}

func TestRecover_PanicWithErrorValue(t *testing.T) {
	var buf bytes.Buffer
	h := Recover(newTestLogger(&buf))(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic(fmt.Errorf("wrapped: %w", io.ErrUnexpectedEOF))
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
	if p := findLog(t, &buf, "panic recovered")["panic"]; p != "wrapped: unexpected EOF" {
		t.Errorf("panic = %v", p)
	}
}

func TestRecover_AfterResponseStartedOnlyLogs(t *testing.T) {
	var buf bytes.Buffer
	h := Recover(newTestLogger(&buf))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte("partial"))
		panic("late")
	}))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusAccepted {
		t.Errorf("status = %d, want the 202 that was already sent", rec.Code)
	}
	if body := rec.Body.String(); body != "partial" {
		t.Errorf("body = %q, want only what the handler wrote", body)
	}
	findLog(t, &buf, "panic recovered")
}

func TestRecover_ErrAbortHandlerIsRethrown(t *testing.T) {
	var buf bytes.Buffer
	h := Recover(newTestLogger(&buf))(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic(http.ErrAbortHandler)
	}))

	defer func() {
		if rec := recover(); rec != http.ErrAbortHandler {
			t.Errorf("recovered %v, want http.ErrAbortHandler to pass through", rec)
		}
	}()
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
}

func TestBodyLimit_DeclaredLengthTooLarge(t *testing.T) {
	called := false
	h := BodyLimit(10)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(strings.Repeat("a", 11))))

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want 413", rec.Code)
	}
	if code := errorCode(t, rec.Body.Bytes()); code != CodeBodyTooLarge {
		t.Errorf("code = %q, want %q", code, CodeBodyTooLarge)
	}
	if called {
		t.Error("handler ran, want it skipped")
	}
}

// decodeHandler is a typical JSON endpoint: decode, or send the decode error.
var decodeHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	var v map[string]any
	if err := DecodeJSON(r, &v); err != nil {
		WriteDecodeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
})

func TestBodyLimit_StreamedBodyTooLarge(t *testing.T) {
	h := BodyLimit(MaxBodyBytes)(decodeHandler)

	body := `{"a":"` + strings.Repeat("x", int(MaxBodyBytes)) + `"}`
	req := httptest.NewRequest(http.MethodPost, "/", io.NopCloser(strings.NewReader(body)))
	req.ContentLength = -1 // unknown length, like a chunked upload

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want 413", rec.Code)
	}
	if code := errorCode(t, rec.Body.Bytes()); code != CodeBodyTooLarge {
		t.Errorf("code = %q, want %q", code, CodeBodyTooLarge)
	}
}

func TestBodyLimit_BodyAtTheLimitIsAllowed(t *testing.T) {
	var n int64
	var readErr error
	h := BodyLimit(10)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n, readErr = io.Copy(io.Discard, r.Body)
	}))

	req := httptest.NewRequest(http.MethodPost, "/", io.NopCloser(strings.NewReader(strings.Repeat("a", 10))))
	req.ContentLength = -1
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if readErr != nil || n != 10 {
		t.Errorf("read %d bytes, err %v; want 10 bytes and no error", n, readErr)
	}
	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rec.Code)
	}
}

// TestStack_PanicIsLoggedAs500 checks the order used in cmd/api: the access log
// sits outside Recover, so a panic is logged with the 500 that was actually sent.
func TestStack_PanicIsLoggedAs500(t *testing.T) {
	var buf bytes.Buffer
	logger := newTestLogger(&buf)
	h := RequestID(AccessLog(logger)(Recover(logger)(BodyLimit(MaxBodyBytes)(
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") }),
	))))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
	access := findLog(t, &buf, "http request")
	if access["status"] != float64(500) {
		t.Errorf("access log status = %v, want 500", access["status"])
	}
	if access["request_id"] != rec.Header().Get(RequestIDHeader) {
		t.Errorf("access log request_id = %v, want %q", access["request_id"], rec.Header().Get(RequestIDHeader))
	}
}
