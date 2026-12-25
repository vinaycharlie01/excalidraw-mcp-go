// Package toolkit holds the error envelope every MCP tool returns.
package toolkit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

// Error codes returned in the error envelope.
const (
	CodeInvalidInput  = "invalid_input"
	CodeNotFound      = "not_found"
	CodeNotConfigured = "not_configured"
	CodeTooLarge      = "too_large"
	CodeTimeout       = "timeout"
	CodeUpstream      = "upstream_error"
)

// ToolError is the error every tool returns. Its message is a JSON envelope
// {"error":{"code":"...","message":"..."}} so clients can parse it.
type ToolError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *ToolError) Error() string {
	b, _ := json.Marshal(map[string]*ToolError{"error": e}) // two strings always marshal

	return string(b)
}

// Invalid returns an invalid_input error.
func Invalid(format string, args ...any) error {
	return &ToolError{Code: CodeInvalidInput, Message: fmt.Sprintf(format, args...)}
}

// Classifier maps application errors to a code ("" = not matched).
type Classifier func(error) string

// Wrap converts err into a ToolError using classify, falling back to timeout
// or upstream_error.
func Wrap(err error, classify Classifier) error {
	if err == nil {
		return nil
	}
	if te, ok := errors.AsType[*ToolError](err); ok {
		return te
	}
	code := ""
	if classify != nil {
		code = classify(err)
	}
	if code == "" {
		code = CodeUpstream
		if errors.Is(err, context.DeadlineExceeded) {
			code = CodeTimeout
		}
	}

	return &ToolError{Code: code, Message: err.Error()}
}

// Limit applies a default and validates 1..maxV.
func Limit(field string, v, def, maxV int) (int, error) {
	if v == 0 {
		return def, nil
	}
	if v < 0 || v > maxV {
		return 0, Invalid("%s must be between 1 and %d", field, maxV)
	}

	return v, nil
}
