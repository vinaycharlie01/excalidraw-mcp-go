package excalidrawcom

import (
	_ "embed"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/domain/diagram"
	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/port"
)

// The fixture was produced by the encryption code of the original TypeScript
// server, which proves both implementations speak the same format.
var (
	//go:embed testdata/upstream.bin
	upstreamPayload []byte
	//go:embed testdata/upstream.url
	upstreamLink string
)

func TestFetch_ReadsUpstreamFormat(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/fixture1" {
			http.NotFound(w, r)

			return
		}
		_, _ = w.Write(upstreamPayload)
	}))
	t.Cleanup(srv.Close)
	c := New(srv.URL, srv.Client())
	got, err := c.Fetch(t.Context(), upstreamLink)
	if want := `{"type":"excalidraw","elements":[{"id":"ä","type":"rectangle"}]}`; err != nil || string(got) != want {
		t.Errorf("Fetch = %q, %v", got, err)
	}

	_, wrongKey := c.Fetch(t.Context(), "https://excalidraw.com/#json=fixture1,"+strings.Repeat("A", 22))
	if _, ok := errors.AsType[*diagram.InvalidError](wrongKey); !ok {
		t.Errorf("Fetch with a wrong key = %v, want *InvalidError", wrongKey)
	}
	if _, err := c.Fetch(t.Context(), "https://excalidraw.com/#json=gone,"+strings.Repeat("A", 22)); !errors.Is(err, port.ErrNotFound) {
		t.Errorf("Fetch of a missing id = %v, want ErrNotFound", err)
	}
}

func TestShare_RoundTrip(t *testing.T) {
	t.Parallel()
	var stored []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/post/" {
			stored, _ = io.ReadAll(r.Body)
			_, _ = w.Write([]byte(`{"id":"abc"}`))

			return
		}
		_, _ = w.Write(stored)
	}))
	t.Cleanup(srv.Close)
	c := New(srv.URL, srv.Client())
	link, err := c.Share(t.Context(), []byte("top secret document"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(link, "https://excalidraw.com/#json=abc,") {
		t.Errorf("link = %q", link)
	}
	if strings.Contains(string(stored), "secret") {
		t.Error("the document was uploaded in the clear")
	}
	if got, err := c.Fetch(t.Context(), link); err != nil || string(got) != "top secret document" {
		t.Errorf("Fetch = %q, %v", got, err)
	}
}

func TestFetch_RefusesOtherLinks(t *testing.T) {
	t.Parallel()
	c := New("http://127.0.0.1:1", http.DefaultClient) // must not be called
	key := strings.Repeat("A", 22)
	for _, link := range []string{
		"http://169.254.169.254/latest", "https://evil.example/#json=a," + key, "https://excalidraw.com/#json=../x," + key,
		"https://excalidraw.com/#room=a," + key, "https://excalidraw.com/#json=a,short", "https://excalidraw.com.evil/#json=a," + key,
	} {
		if _, err := c.Fetch(t.Context(), link); err == nil || !strings.Contains(err.Error(), "share link") {
			t.Errorf("Fetch(%q) = %v", link, err)
		}
	}
}

func TestShare_Errors(t *testing.T) {
	t.Parallel()
	for status, body := range map[int]string{http.StatusRequestEntityTooLarge: "", http.StatusBadGateway: "", http.StatusOK: "{}"} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}))
		_, err := New(srv.URL, srv.Client()).Share(t.Context(), []byte("{}"))
		srv.Close()
		if err == nil || errors.Is(err, port.ErrTooLarge) != (status == http.StatusRequestEntityTooLarge) {
			t.Errorf("Share on status %d = %v", status, err)
		}
	}
}

func FuzzOpen(f *testing.F) {
	f.Add(upstreamPayload)
	f.Add([]byte{0, 0, 0, 1, 255, 255, 255, 255})
	f.Fuzz(func(_ *testing.T, data []byte) {
		_, _ = open(data, make([]byte, keySize)) // must not panic
	})
}
