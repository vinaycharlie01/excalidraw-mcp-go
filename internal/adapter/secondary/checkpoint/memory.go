package checkpoint

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/domain/diagram"
	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/port"
)

type memoryEntry struct {
	data    []byte
	savedAt time.Time
}

// Memory keeps checkpoints in the process and evicts the oldest ones. Entries
// are stored encoded, so callers never share element maps.
type Memory struct {
	keep int

	mu      sync.Mutex
	entries map[string]memoryEntry
	order   []string // ids by last save, oldest first
}

var (
	_ port.CheckpointStore  = (*Memory)(nil)
	_ port.CheckpointLister = (*Memory)(nil)
)

// NewMemory returns a store keeping at most keep checkpoints.
func NewMemory(keep int) *Memory {
	return &Memory{keep: keep, entries: map[string]memoryEntry{}}
}

// Save implements port.CheckpointStore.
func (m *Memory) Save(_ context.Context, id string, s diagram.Scene) error {
	data, err := encode(s)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.forget(id)
	m.entries[id] = memoryEntry{data: data, savedAt: time.Now()}
	m.order = append(m.order, id)
	for len(m.order) > m.keep {
		m.forget(m.order[0])
	}

	return nil
}

// forget drops id. The caller holds mu.
func (m *Memory) forget(id string) {
	if _, ok := m.entries[id]; !ok {
		return
	}
	delete(m.entries, id)
	m.order = slices.DeleteFunc(m.order, func(o string) bool { return o == id })
}

// Load implements port.CheckpointStore.
func (m *Memory) Load(_ context.Context, id string) (diagram.Scene, error) {
	m.mu.Lock()
	e, ok := m.entries[id]
	m.mu.Unlock()
	if !ok {
		return diagram.Scene{}, port.ErrNotFound
	}

	return decode(e.data)
}

// Delete implements port.CheckpointStore.
func (m *Memory) Delete(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.entries[id]; !ok {
		return port.ErrNotFound
	}
	m.forget(id)

	return nil
}

// List implements port.CheckpointLister.
func (m *Memory) List(context.Context) ([]port.CheckpointInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	list := make([]port.CheckpointInfo, 0, len(m.order))
	for _, id := range slices.Backward(m.order) {
		list = append(list, port.CheckpointInfo{ID: id, SavedAt: m.entries[id].savedAt})
	}

	return list, nil
}
