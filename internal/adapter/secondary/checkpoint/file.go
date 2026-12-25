// Package checkpoint holds the adapters of port.CheckpointStore: files, memory
// and Redis over the Upstash REST API.
package checkpoint

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/domain/diagram"
	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/port"
)

const fileExt = ".json"

// File keeps one JSON file per checkpoint and prunes the oldest ones. All
// access goes through os.Root, so no id can reach outside the directory.
type File struct {
	root *os.Root
	keep int
	mu   sync.Mutex // serializes pruning with writes
}

var (
	_ port.CheckpointStore  = (*File)(nil)
	_ port.CheckpointLister = (*File)(nil)
)

// OpenFile creates dir if needed and returns a store keeping at most keep
// checkpoints in it.
func OpenFile(dir string, keep int) (*File, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("creating checkpoint directory: %w", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("opening checkpoint directory: %w", err)
	}

	return &File{root: root, keep: keep}, nil
}

// Close releases the directory handle.
func (f *File) Close() error { return f.root.Close() }

// Save implements port.CheckpointStore. The file is replaced in one step, so a
// reader never sees half a checkpoint.
func (f *File) Save(_ context.Context, id string, s diagram.Scene) error {
	data, err := encode(s)
	if err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	tmp := id + "." + rand.Text() + ".tmp"
	if err := f.root.WriteFile(tmp, data, 0o600); err != nil {
		_ = f.root.Remove(tmp) // best effort: the write error matters more

		return fmt.Errorf("writing checkpoint: %w", err)
	}
	if err := f.root.Rename(tmp, id+fileExt); err != nil {
		_ = f.root.Remove(tmp)

		return fmt.Errorf("replacing checkpoint: %w", err)
	}
	f.prune()

	return nil
}

// Load implements port.CheckpointStore.
func (f *File) Load(_ context.Context, id string) (diagram.Scene, error) {
	file, err := f.root.Open(id + fileExt)
	if errors.Is(err, fs.ErrNotExist) {
		return diagram.Scene{}, port.ErrNotFound
	}
	if err != nil {
		return diagram.Scene{}, fmt.Errorf("opening checkpoint: %w", err)
	}
	defer func() { _ = file.Close() }() // read only: nothing to lose
	data, err := io.ReadAll(io.LimitReader(file, diagram.MaxInputBytes+1))
	if err != nil {
		return diagram.Scene{}, fmt.Errorf("reading checkpoint: %w", err)
	}

	return decode(data)
}

// Delete implements port.CheckpointStore.
func (f *File) Delete(_ context.Context, id string) error {
	err := f.root.Remove(id + fileExt)
	if errors.Is(err, fs.ErrNotExist) {
		return port.ErrNotFound
	}

	return err
}

// List implements port.CheckpointLister.
func (f *File) List(context.Context) ([]port.CheckpointInfo, error) {
	entries, err := fs.ReadDir(f.root.FS(), ".")
	if err != nil {
		return nil, fmt.Errorf("reading checkpoint directory: %w", err)
	}
	list := make([]port.CheckpointInfo, 0, len(entries))
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), fileExt)
		if !ok || e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue // removed since the directory was read
		}
		list = append(list, port.CheckpointInfo{ID: id, SavedAt: info.ModTime()})
	}
	slices.SortFunc(list, func(a, b port.CheckpointInfo) int { return b.SavedAt.Compare(a.SavedAt) })

	return list, nil
}

// prune removes the oldest checkpoints above the limit. It is best effort: a
// failure must not fail the save that triggered it.
func (f *File) prune() {
	list, err := f.List(context.Background())
	if err != nil || len(list) <= f.keep {
		return
	}
	for _, old := range list[f.keep:] {
		_ = f.root.Remove(old.ID + fileExt)
	}
}

func encode(s diagram.Scene) ([]byte, error) {
	data, err := json.Marshal(s)
	if err != nil {
		return nil, fmt.Errorf("encoding checkpoint: %w", err)
	}
	if len(data) > diagram.MaxInputBytes {
		return nil, fmt.Errorf("checkpoint is %w: the limit is %d bytes", port.ErrTooLarge, diagram.MaxInputBytes)
	}

	return data, nil
}

func decode(data []byte) (diagram.Scene, error) {
	var s diagram.Scene
	if err := json.Unmarshal(data, &s); err != nil {
		return diagram.Scene{}, fmt.Errorf("decoding checkpoint: %w", err)
	}

	return s, nil
}
