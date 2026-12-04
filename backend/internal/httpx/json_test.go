package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWriteJSON(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteJSON(rec, http.StatusCreated, map[string]string{"status": "ok"})

	if rec.Code != http.StatusCreated {
		t.Errorf("status = %d, want 201", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	if body := rec.Body.String(); body != "{\"status\":\"ok\"}\n" {
		t.Errorf("body = %q", body)
	}
}

func TestWriteJSON_UnencodableValueSends500(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteJSON(rec, http.StatusOK, map[string]any{"bad": make(chan int)})

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
	if code := errorCode(t, rec.Body.Bytes()); code != CodeInternal {
		t.Errorf("code = %q, want %q", code, CodeInternal)
	}
}

func TestWriteError(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteError(rec, http.StatusConflict, "sku_taken", "this SKU is already used")

	if rec.Code != http.StatusConflict {
		t.Errorf("status = %d, want 409", rec.Code)
	}
	want := `{"error":{"code":"sku_taken","message":"this SKU is already used"}}` + "\n"
	if body := rec.Body.String(); body != want {
		t.Errorf("body = %q, want %q", body, want)
	}
}

type sample struct {
	Name string `json:"name"`
	Qty  int    `json:"qty"`
}

func TestDecodeJSON(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		wantStatus int // 0 means no error
		wantCode   string
		want       sample
	}{
		{name: "valid", body: `{"name":"box","qty":3}`, want: sample{Name: "box", Qty: 3}},
		{name: "trailing whitespace is fine", body: "{\"name\":\"box\"}\n\t ", want: sample{Name: "box"}},
		{name: "empty body", body: "", wantStatus: 400, wantCode: CodeInvalidJSON},
		{name: "only whitespace", body: "   ", wantStatus: 400, wantCode: CodeInvalidJSON},
		{name: "malformed", body: `{name:"box"}`, wantStatus: 400, wantCode: CodeInvalidJSON},
		{name: "truncated", body: `{"name":"box"`, wantStatus: 400, wantCode: CodeInvalidJSON},
		{name: "wrong type", body: `{"qty":"three"}`, wantStatus: 400, wantCode: CodeInvalidJSON},
		{name: "unknown field", body: `{"name":"box","price":"9.99"}`, wantStatus: 400, wantCode: CodeInvalidJSON},
		{name: "second JSON value", body: `{"name":"a"}{"name":"b"}`, wantStatus: 400, wantCode: CodeInvalidJSON},
		{name: "trailing garbage", body: `{"name":"a"} junk`, wantStatus: 400, wantCode: CodeInvalidJSON},
		{
			name:       "over the size limit",
			body:       `{"name":"` + strings.Repeat("a", int(MaxBodyBytes)) + `"}`,
			wantStatus: 413,
			wantCode:   CodeBodyTooLarge,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
			var got sample
			err := DecodeJSON(r, &got)

			if tc.wantStatus == 0 {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if got != tc.want {
					t.Errorf("decoded %+v, want %+v", got, tc.want)
				}
				return
			}

			var de *DecodeError
			if !errors.As(err, &de) {
				t.Fatalf("error = %v, want a *DecodeError", err)
			}
			if de.Status != tc.wantStatus || de.Code != tc.wantCode {
				t.Errorf("got %d %q, want %d %q (message: %s)", de.Status, de.Code, tc.wantStatus, tc.wantCode, de.Message)
			}
			if de.Message == "" {
				t.Error("message is empty")
			}
		})
	}
}

func TestDecodeJSON_UnknownFieldNamesTheField(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"price":"1"}`))
	err := DecodeJSON(r, &sample{})
	if err == nil || !strings.Contains(err.Error(), "price") {
		t.Errorf("error = %v, want it to name the field \"price\"", err)
	}
}

func TestDecodeJSON_NonPointerIsServerError(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"box"}`))
	var de *DecodeError
	if err := DecodeJSON(r, sample{}); !errors.As(err, &de) || de.Status != http.StatusInternalServerError {
		t.Errorf("error = %v, want a 500 DecodeError", err)
	}
}

func TestWriteDecodeError(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteDecodeError(rec, &DecodeError{Status: 413, Code: CodeBodyTooLarge, Message: "too big"})
	if rec.Code != 413 || errorCode(t, rec.Body.Bytes()) != CodeBodyTooLarge {
		t.Errorf("got %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	WriteDecodeError(rec, io.ErrUnexpectedEOF)
	if rec.Code != 400 || errorCode(t, rec.Body.Bytes()) != CodeInvalidJSON {
		t.Errorf("non-DecodeError: got %d %s", rec.Code, rec.Body.String())
	}
}

// errorCode returns error.code from a standard error body, failing the test if the shape is wrong.
func errorCode(t *testing.T, body []byte) string {
	t.Helper()
	var resp struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		t.Fatalf("body is not the standard error JSON: %v (%q)", err, body)
	}
	if resp.Error.Message == "" {
		t.Errorf("error.message is empty in %q", body)
	}
	return resp.Error.Code
}

func TestWriteFieldErrors(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteFieldErrors(rec, http.StatusUnprocessableEntity, "validation_failed", "some fields are invalid",
		map[string]string{"email": "required"})

	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("status = %d, want 422", rec.Code)
	}
	want := `{"error":{"code":"validation_failed","message":"some fields are invalid","fields":{"email":"required"}}}` + "\n"
	if body := rec.Body.String(); body != want {
		t.Errorf("body = %q, want %q", body, want)
	}
}

func TestNewList(t *testing.T) {
	tests := []struct {
		name   string
		items  []string
		cursor string
		want   string
	}{
		{"nil items are an empty array, last page is null", nil, "", `{"items":[],"next_cursor":null}`},
		{"next page has a cursor", []string{"a", "b"}, "abc", `{"items":["a","b"],"next_cursor":"abc"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := json.Marshal(NewList(tt.items, tt.cursor))
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}
