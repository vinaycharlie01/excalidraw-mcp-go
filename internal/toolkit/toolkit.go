// Package toolkit holds the error every MCP tool returns.
package toolkit

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Kinds of errors.
const (
	CodeInvalidInput  = "invalid_input"
	CodeNotFound      = "not_found"
	CodeNotConfigured = "not_configured"
	CodeTooLarge      = "too_large"
	CodeTimeout       = "timeout"
	CodeUpstream      = "upstream_error"
)

// ToolError is the error every tool returns. People read its message, so it is
// a plain sentence; the code is for the server's own use.
type ToolError struct {
	Code    string
	Message string
}

func (e *ToolError) Error() string {
	switch e.Code {
	case CodeTimeout:
		return "That took too long. Please try again in a moment. (" + e.Message + ")"
	case CodeUpstream:
		return "Something outside this server failed, so trying again may help. (" + e.Message + ")"
	}

	return sentence(e.Message)
}

// sentence starts s with a capital letter and ends it with a period.
func sentence(s string) string {
	first, size := utf8.DecodeRuneInString(s)
	if size == 0 {
		return s
	}
	s = string(unicode.ToUpper(first)) + s[size:]
	if !strings.ContainsAny(s[len(s)-1:], ".!?") {
		s += "."
	}

	return s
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
