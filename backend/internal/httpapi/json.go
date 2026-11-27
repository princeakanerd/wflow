package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"

	"pehli-saans/backend/internal/fault"
)

func jsonReply(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func (a *api) respondError(w http.ResponseWriter, err error) {
	var failure *fault.Error
	id := w.Header().Get(requestIDHeader)
	if !errors.As(err, &failure) {
		if a.config.Log != nil {
			a.config.Log(err)
		}
		// Only the error type is logged: messages may echo request content.
		a.logger().Error("internal error", "request_id", id, "type", fmt.Sprintf("%T", err))
		failure = &fault.Error{Status: 500, Code: "INTERNAL_ERROR", Message: "The request could not be completed."}
	}
	body := map[string]any{"error": failure}
	if id != "" {
		body["requestId"] = id
	}
	jsonReply(w, failure.Status, body)
}

func requestBody(w http.ResponseWriter, r *http.Request, limit int64) ([]byte, error) {
	if r.ContentLength > limit {
		return nil, fault.New(413, "BODY_TOO_LARGE", "Request payload exceeds the limit.")
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	var over *http.MaxBytesError
	if errors.As(err, &over) {
		return nil, fault.New(413, "BODY_TOO_LARGE", "Request payload exceeds the limit.")
	}
	if err != nil {
		return nil, fault.New(400, "BODY_UNAVAILABLE", "The request body could not be read.")
	}
	return data, nil
}

func jsonBody(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || kind != "application/json" {
		return nil, fault.New(415, "JSON_REQUIRED", "Content-Type must be application/json.")
	}
	return requestBody(w, r, 65_536)
}
