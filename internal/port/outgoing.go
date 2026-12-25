package port

import (
	"context"
	"errors"
	"time"

	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/domain/diagram"
)

// Errors secondary adapters return, whatever technology is behind them.
var (
	ErrNotFound = errors.New("not found")
	ErrTooLarge = errors.New("too large")
	ErrExists   = errors.New("already exists")
)

// CheckpointStore persists diagram states by id.
type CheckpointStore interface {
	Save(ctx context.Context, id string, s diagram.Scene) error
	// Load returns ErrNotFound when the checkpoint does not exist.
	Load(ctx context.Context, id string) (diagram.Scene, error)
	// Delete returns ErrNotFound when the checkpoint does not exist.
	Delete(ctx context.Context, id string) error
}

// CheckpointInfo identifies a stored checkpoint.
type CheckpointInfo struct {
	ID      string
	SavedAt time.Time
}

// CheckpointLister is implemented by stores that can enumerate their content.
type CheckpointLister interface {
	// List returns the checkpoints, newest first.
	List(ctx context.Context) ([]CheckpointInfo, error)
}

// Sharer publishes documents on excalidraw.com and reads them back.
type Sharer interface {
	Share(ctx context.Context, document []byte) (url string, err error)
	// Fetch returns ErrNotFound when the link does not resolve.
	Fetch(ctx context.Context, url string) ([]byte, error)
}

// Renderer draws elements as an image document. With embedFonts the image
// carries its fonts and looks the same everywhere, but is much larger.
type Renderer interface {
	Render(els []diagram.Element, embedFonts bool) ([]byte, error)
}

// ExportSink stores an exported file and returns where it went.
type ExportSink interface {
	Write(ctx context.Context, name string, data []byte) (location string, err error)
}
