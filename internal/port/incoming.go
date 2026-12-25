// Package port defines the boundaries of the application: the use cases it
// offers (incoming.go) and what it needs from the outside (outgoing.go).
package port

import (
	"context"

	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/domain/diagram"
)

// View is a diagram that was just saved.
type View struct {
	CheckpointID string
	// Contents says what was drawn, e.g. "3 rectangles and 2 arrows".
	Contents string
	// Hint is advice for the next call, or "".
	Hint string
}

// Imported is a View plus what the import had to leave out.
type Imported struct {
	View
	Elements int
	Warnings []string
}

// CheckpointSummary describes a stored diagram in a listing.
type CheckpointSummary struct {
	CheckpointInfo
	Title    string
	Elements int
}

// Export is an exported diagram: either its content, or where it was written.
type Export struct {
	Format   string
	Content  string
	Location string
}

// Export formats.
const (
	FormatExcalidraw = "excalidraw"
	FormatSVG        = "svg"
)

// ExportRequest selects what ExportDiagram produces.
type ExportRequest struct {
	CheckpointID string
	Format       string
	FileName     string // written to the export directory when set
}

// Diagrams is the primary port: everything a client can do with diagrams.
type Diagrams interface {
	CreateView(ctx context.Context, elements string) (View, error)
	CreateGraph(ctx context.Context, g *diagram.Graph) (View, error)
	CreateFromMermaid(ctx context.Context, source string) (View, []string, error)
	UpdateElements(ctx context.Context, checkpointID string, updates []diagram.Element, remove []string) (View, error)
	ArrangeElements(ctx context.Context, checkpointID string, ids []string, action string, o diagram.ArrangeOptions) (View, error)
	ImportDiagram(ctx context.Context, content, url string) (Imported, error)

	Describe(ctx context.Context, checkpointID string) (diagram.Summary, error)
	Validate(ctx context.Context, checkpointID, elements string) ([]diagram.Issue, error)
	Compare(ctx context.Context, before, after string) (diagram.Diff, error)
	Export(ctx context.Context, r ExportRequest) (Export, error)
	ShareCheckpoint(ctx context.Context, checkpointID string) (url string, err error)
	ShareDocument(ctx context.Context, document string) (url string, err error)

	SaveCheckpoint(ctx context.Context, id, data string) error
	ReadCheckpoint(ctx context.Context, id string) (diagram.Scene, error)
	DeleteCheckpoint(ctx context.Context, id string) error
	ListCheckpoints(ctx context.Context, limit int) (list []CheckpointSummary, total int, err error)
}
