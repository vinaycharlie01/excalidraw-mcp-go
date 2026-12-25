package toolkit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
)

func TestWrap(t *testing.T) {
	t.Parallel()
	errKnown := errors.New("known")
	classify := func(err error) string {
		if errors.Is(err, errKnown) {
			return CodeNotFound
		}

		return ""
	}
	for want, err := range map[string]error{
		CodeNotFound:     fmt.Errorf("x: %w", errKnown),
		CodeTimeout:      fmt.Errorf("x: %w", context.DeadlineExceeded),
		CodeUpstream:     errors.New(`say "hi"`),
		CodeInvalidInput: fmt.Errorf("x: %w", Invalid("bad %d", 1)),
	} {
		var env struct {
			Error ToolError `json:"error"`
		}
		if jsonErr := json.Unmarshal([]byte(Wrap(err, classify).Error()), &env); jsonErr != nil || env.Error.Code != want || env.Error.Message == "" {
			t.Errorf("Wrap(%v) = %+v, %v; want code %s", err, env, jsonErr, want)
		}
	}
	if Wrap(nil, nil) != nil {
		t.Error("Wrap(nil) is not nil")
	}
}

func TestLimit(t *testing.T) {
	t.Parallel()
	for in, want := range map[int]int{0: 20, 1: 1, 100: 100, -1: 0, 101: 0} {
		if got, err := Limit("limit", in, 20, 100); got != want || (err != nil) != (want == 0) {
			t.Errorf("Limit(%d) = %d, %v", in, got, err)
		}
	}
}
