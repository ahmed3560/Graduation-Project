// Package httpx holds the HTTP pieces every handler shares: JSON responses,
// the error format, request decoding, and middleware.
package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
)

// MaxBodyBytes is the largest request body the API accepts (1 MB).
const MaxBodyBytes int64 = 1 << 20

// Stable error codes shared by the helpers in this package. The frontend switches on these.
const (
	CodeInternal         = "internal_error"
	CodeInvalidJSON      = "invalid_json"
	CodeBodyTooLarge     = "body_too_large"
	CodeNotFound         = "not_found"
	CodeMethodNotAllowed = "method_not_allowed"
)

// internalErrorBody is sent when a response cannot be encoded. It is a constant,
// so it can never fail itself.
const internalErrorBody = `{"error":{"code":"internal_error","message":"internal server error"}}` + "\n"

type errorResponse struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	// Fields maps a request field name to a code saying what is wrong with it.
	// It is only sent with validation errors (422).
	Fields map[string]string `json:"fields,omitempty"`
}

// List is the envelope for every list response: {"items":[...],"next_cursor":"..."}.
// NextCursor is null on the last page.
type List[T any] struct {
	Items      []T     `json:"items"`
	NextCursor *string `json:"next_cursor"`
}

// NewList builds a List. A nil items slice is sent as [], never null, and an empty
// nextCursor means there is no next page.
func NewList[T any](items []T, nextCursor string) List[T] {
	if items == nil {
		items = []T{}
	}
	l := List[T]{Items: items}
	if nextCursor != "" {
		l.NextCursor = &nextCursor
	}
	return l
}

// WriteJSON sends v as a JSON response with the given status.
// If v cannot be encoded, that is a bug in the caller: it logs the problem
// and sends a 500 instead of half a body.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		slog.Error("httpx: cannot encode response", "err", err)
		writeRaw(w, http.StatusInternalServerError, []byte(internalErrorBody))
		return
	}
	writeRaw(w, status, append(body, '\n'))
}

// WriteError sends the standard error body: {"error":{"code":"...","message":"..."}}.
// code is stable and meant for programs; message is for people.
func WriteError(w http.ResponseWriter, status int, code, message string) {
	WriteJSON(w, status, errorResponse{Error: errorDetail{Code: code, Message: message}})
}

// WriteFieldErrors sends the standard error body with a "fields" map, for 422
// validation errors: {"error":{"code":"...","message":"...","fields":{"email":"required"}}}.
func WriteFieldErrors(w http.ResponseWriter, status int, code, message string, fields map[string]string) {
	WriteJSON(w, status, errorResponse{Error: errorDetail{Code: code, Message: message, Fields: fields}})
}

func writeRaw(w http.ResponseWriter, status int, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

// DecodeError says why a request body was rejected. Status, Code and Message
// are ready to send with WriteError, which WriteDecodeError does for you.
type DecodeError struct {
	Status  int
	Code    string
	Message string
}

func (e *DecodeError) Error() string { return e.Message }

// DecodeJSON reads exactly one JSON value from the request body into dst.
// It rejects an empty body, malformed JSON, wrong field types, unknown fields,
// anything after the first value, and bodies over MaxBodyBytes (413).
// Every error it returns is a *DecodeError.
func DecodeJSON(r *http.Request, dst any) error {
	if r.Body == nil {
		return badJSON("request body is empty")
	}
	// A second limit here keeps DecodeJSON safe even on a route without the BodyLimit middleware.
	body := http.MaxBytesReader(nil, r.Body, MaxBodyBytes)

	dec := json.NewDecoder(body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		return decodeError(err)
	}

	// The body must end after the first value. Trailing spaces and newlines are fine.
	var extra json.RawMessage
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		if tooLarge(err) {
			return decodeError(err)
		}
		return badJSON("request body must contain a single JSON value")
	}
	return nil
}

// WriteDecodeError sends the response for an error returned by DecodeJSON.
func WriteDecodeError(w http.ResponseWriter, err error) {
	var de *DecodeError
	if errors.As(err, &de) {
		WriteError(w, de.Status, de.Code, de.Message)
		return
	}
	WriteError(w, http.StatusBadRequest, CodeInvalidJSON, "invalid request body")
}

func badJSON(msg string) *DecodeError {
	return &DecodeError{Status: http.StatusBadRequest, Code: CodeInvalidJSON, Message: msg}
}

func tooLarge(err error) bool {
	var mbe *http.MaxBytesError
	return errors.As(err, &mbe)
}

func decodeError(err error) *DecodeError {
	var (
		syntaxErr  *json.SyntaxError
		typeErr    *json.UnmarshalTypeError
		invalidErr *json.InvalidUnmarshalError
		maxErr     *http.MaxBytesError
	)
	switch {
	case errors.As(err, &maxErr):
		return &DecodeError{
			Status:  http.StatusRequestEntityTooLarge,
			Code:    CodeBodyTooLarge,
			Message: fmt.Sprintf("request body must not exceed %d bytes", maxErr.Limit),
		}
	case errors.Is(err, io.EOF):
		return badJSON("request body is empty")
	case errors.Is(err, io.ErrUnexpectedEOF):
		return badJSON("request body is not complete JSON")
	case errors.As(err, &syntaxErr):
		return badJSON(fmt.Sprintf("malformed JSON at byte %d", syntaxErr.Offset))
	case errors.As(err, &typeErr):
		if typeErr.Field != "" {
			return badJSON(fmt.Sprintf("field %q has the wrong type", typeErr.Field))
		}
		return badJSON("a value in the request body has the wrong type")
	case errors.As(err, &invalidErr):
		// dst was not a non-nil pointer: a bug in the handler, not in the request.
		return &DecodeError{Status: http.StatusInternalServerError, Code: CodeInternal, Message: "internal server error"}
	}

	// encoding/json has no error type for unknown fields, only this message.
	const marker = "unknown field "
	if i := strings.Index(err.Error(), marker); i >= 0 {
		return badJSON("request body has an unknown field " + err.Error()[i+len(marker):])
	}
	return badJSON("request body could not be read")
}
