package exportdir

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/port"
)

func TestDir_Write(t *testing.T) {
	t.Parallel()
	parent := t.TempDir()
	d, err := Open(filepath.Join(parent, "out"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	where, err := d.Write(t.Context(), "a.svg", []byte("first"))
	if err != nil || where != filepath.Join(parent, "out", "a.svg") {
		t.Fatalf("Write = %q, %v", where, err)
	}
	if _, err := d.Write(t.Context(), "a.svg", []byte("second")); !errors.Is(err, port.ErrExists) {
		t.Errorf("second Write = %v, want ErrExists", err)
	}
	if got, err := os.ReadFile(where); err != nil || string(got) != "first" {
		t.Errorf("file = %q, %v; want it untouched", got, err)
	}
	if _, err := d.Write(t.Context(), "../b.svg", nil); err == nil {
		t.Error("Write followed .. out of the directory")
	}
}
