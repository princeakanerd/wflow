package input

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"

	"pehli-saans/backend/internal/fault"
)

func Label(value string, max int) bool {
	size := len([]rune(strings.TrimSpace(value)))
	return size > 0 && size <= max && !strings.ContainsFunc(value, func(r rune) bool { return r < 32 || r == 127 })
}

func ID(value string) bool {
	if len(value) == 0 || len(value) > 100 {
		return false
	}
	for i, c := range value {
		letterOrDigit := c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9'
		if !letterOrDigit && (i == 0 || !strings.ContainsRune("._:-", c)) {
			return false
		}
	}
	return true
}

func Decode[T any](data []byte) (T, error) {
	var value T
	if !json.Valid(data) {
		return value, fault.New(400, "INVALID_JSON", "The request body is not valid JSON.")
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return value, fault.Invalid("INVALID_OBJECT", "Expected a JSON object.")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&value); err != nil {
		return value, fault.Invalid("INVALID_FIELDS", "A field is unknown or has an invalid value.")
	}
	if err := dec.Decode(new(any)); !errors.Is(err, io.EOF) {
		return value, fault.New(400, "INVALID_JSON", "Send one JSON object.")
	}
	return value, nil
}
