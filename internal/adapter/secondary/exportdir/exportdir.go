// Package exportdir is the adapter of port.ExportSink that writes files into
// one directory chosen by the operator.
package exportdir

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/port"
)

// Dir writes exports into a directory. os.Root keeps every name inside it.
type Dir struct{ root *os.Root }

var _ port.ExportSink = (*Dir)(nil)

// Open creates path if needed and returns a sink for it.
func Open(path string) (*Dir, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolving export directory: %w", err)
	}
	if err := os.MkdirAll(abs, 0o750); err != nil {
		return nil, fmt.Errorf("creating export directory: %w", err)
	}
	root, err := os.OpenRoot(abs)
	if err != nil {
		return nil, fmt.Errorf("opening export directory: %w", err)
	}

	return &Dir{root: root}, nil
}

// Close releases the directory handle.
func (d *Dir) Close() error { return d.root.Close() }

// Write implements port.ExportSink. An existing file is never overwritten.
func (d *Dir) Write(_ context.Context, name string, data []byte) (string, error) {
	f, err := d.root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if os.IsExist(err) {
		return "", fmt.Errorf("file %q %w", name, port.ErrExists)
	}
	if err != nil {
		return "", fmt.Errorf("creating file: %w", err)
	}
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", fmt.Errorf("writing file: %w", err)
	}

	return filepath.Join(d.root.Name(), name), nil
}
