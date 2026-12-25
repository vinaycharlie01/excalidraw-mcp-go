package toolkit

import (
	"context"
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
	tests := []struct {
		err        error
		code, text string
	}{
		{fmt.Errorf("the page was %w", errKnown), CodeNotFound, "The page was known."},
		{fmt.Errorf("x: %w", context.DeadlineExceeded), CodeTimeout, "That took too long. Please try again in a moment. (x: context deadline exceeded)"},
		{errors.New("offline"), CodeUpstream, "Something outside this server failed, so trying again may help. (offline)"},
		{fmt.Errorf("x: %w", Invalid("Bad %d!", 1)), CodeInvalidInput, "Bad 1!"},
		{Invalid(""), CodeInvalidInput, ""},
	}
	for _, tt := range tests {
		te, ok := errors.AsType[*ToolError](Wrap(tt.err, classify))
		if !ok || te.Code != tt.code || te.Error() != tt.text {
			t.Errorf("Wrap(%v) = %+v %q, want %s %q", tt.err, te, te, tt.code, tt.text)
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
