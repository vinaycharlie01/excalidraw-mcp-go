package transport

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const initialize = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}`

func TestNewHandler_Origins(t *testing.T) {
	t.Parallel()
	s := mcp.NewServer(&mcp.Implementation{Name: "t", Version: "0"}, nil)
	tests := []struct {
		name, method, origin string
		allowed              []string
		status               int
	}{
		{"no browser", http.MethodPost, "", nil, http.StatusOK},
		{"unknown origin", http.MethodPost, "https://evil.example", nil, http.StatusForbidden},
		{"unknown preflight", http.MethodOptions, "https://evil.example", []string{"https://ok.example"}, http.StatusForbidden},
		{"allowed origin", http.MethodPost, "https://ok.example", []string{"https://ok.example"}, http.StatusOK},
		{"allowed preflight", http.MethodOptions, "https://ok.example", []string{"https://ok.example"}, http.StatusNoContent},
		{"any origin", http.MethodPost, "https://x.example", []string{"*"}, http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			srv := httptest.NewServer(NewHandler(s, tt.allowed, slog.New(slog.DiscardHandler)))
			t.Cleanup(srv.Close)
			req, err := http.NewRequestWithContext(t.Context(), tt.method, srv.URL+"/mcp", strings.NewReader(initialize))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Accept", "application/json, text/event-stream")
			if tt.origin != "" {
				req.Header.Set("Origin", tt.origin)
			}
			res, err := srv.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = res.Body.Close() }()
			if res.StatusCode != tt.status {
				t.Errorf("status = %d, want %d", res.StatusCode, tt.status)
			}
			want := tt.origin
			if tt.status == http.StatusForbidden {
				want = ""
			}
			if got := res.Header.Get("Access-Control-Allow-Origin"); got != want {
				t.Errorf("Access-Control-Allow-Origin = %q, want %q", got, want)
			}
		})
	}
}

func TestRunHTTP_StopsWithContext(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- RunHTTP(ctx, "127.0.0.1:0", http.NotFoundHandler(), slog.New(slog.DiscardHandler)) }()
	cancel()
	select {
	case err := <-done:
		if err != nil && !strings.Contains(err.Error(), "canceled") { // cancelled before it listened
			t.Errorf("RunHTTP = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("RunHTTP did not stop")
	}
}
