// Package service implements the use cases of port.Diagrams by combining the
// domain rules with the secondary ports. It knows nothing about MCP or HTTP.
package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/domain/diagram"
	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/domain/mermaid"
	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/port"
)

// Errors for features the deployment did not enable.
var (
	ErrListingDisabled = errors.New("this server does not list saved diagrams, because several people may use it. Use the id you got when the diagram was drawn")
	ErrExportDisabled  = errors.New("this server may not write files. Leave out fileName to get the content here, or ask whoever runs the server to set EXCALIDRAW_EXPORT_DIR")
)

// Deps are the secondary ports the service drives.
type Deps struct {
	Store    port.CheckpointStore
	Sharer   port.Sharer
	Renderer port.Renderer
	// Lister is nil when checkpoints must not be enumerated, e.g. on a server
	// shared by several users, where the id is what protects a diagram.
	Lister port.CheckpointLister
	// Exports is nil when files must not be written.
	Exports port.ExportSink
}

// Service implements port.Diagrams.
type Service struct{ deps Deps }

var _ port.Diagrams = (*Service)(nil)

// New returns the application service.
func New(d Deps) *Service { return &Service{deps: d} }

// checkpointIDBytes gives 72 bits: ids work as unguessable capabilities.
const checkpointIDBytes = 9

func newCheckpointID() string {
	b := make([]byte, checkpointIDBytes)
	_, _ = rand.Read(b) // never fails: it aborts the program instead

	return hex.EncodeToString(b)
}

var reCheckpointID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

func checkID(id string) error {
	if !reCheckpointID.MatchString(id) {
		return diagram.Invalidf("%.80q is not a diagram id. Ids have up to 64 letters, digits, hyphens or underscores.", id)
	}

	return nil
}

func (s *Service) load(ctx context.Context, id string) ([]diagram.Element, error) {
	if err := checkID(id); err != nil {
		return nil, err
	}
	scene, err := s.deps.Store.Load(ctx, id)
	if errors.Is(err, port.ErrNotFound) {
		return nil, fmt.Errorf("the saved diagram %q was %w. It may have expired or been deleted; please draw it again", id, port.ErrNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("loading checkpoint: %w", err)
	}

	return scene.Elements, nil
}

// save stores the elements under a new id.
func (s *Service) save(ctx context.Context, els []diagram.Element) (port.View, error) {
	id := newCheckpointID()
	if err := s.deps.Store.Save(ctx, id, diagram.Scene{Elements: els}); err != nil {
		return port.View{}, fmt.Errorf("saving checkpoint: %w", err)
	}

	return port.View{CheckpointID: id, Contents: diagram.Describe(els).Count()}, nil
}

// CreateView resolves a batch of elements against the checkpoint it restores,
// if any, and saves the result.
func (s *Service) CreateView(ctx context.Context, elements string) (port.View, error) {
	batch, err := diagram.Parse(elements)
	if err != nil {
		return port.View{}, err
	}
	var base []diagram.Element
	if id := diagram.RestoreID(batch); id != "" {
		if base, err = s.load(ctx, id); err != nil {
			return port.View{}, err
		}
	}
	v, err := s.save(ctx, diagram.Resolve(base, batch))
	if err != nil {
		return port.View{}, err
	}
	if c := diagram.OffRatioCamera(batch); c != nil {
		v.Hint = fmt.Sprintf("Tip: your cameraUpdate used %gx%g; stick to the 4:3 aspect ratio (e.g. 400x300, 800x600) in future.",
			c.Num("width", 0), c.Num("height", 0))
	}

	return v, nil
}

// CreateGraph lays out nodes and edges and saves the diagram.
func (s *Service) CreateGraph(ctx context.Context, g *diagram.Graph) (port.View, error) {
	els, err := g.Layout()
	if err != nil {
		return port.View{}, err
	}

	return s.save(ctx, els)
}

// CreateFromMermaid converts Mermaid source and saves the diagram.
func (s *Service) CreateFromMermaid(ctx context.Context, source string) (port.View, []string, error) {
	d, warnings, err := mermaid.Parse(source)
	if err != nil {
		return port.View{}, nil, err
	}
	els, err := d.Layout()
	if err != nil {
		return port.View{}, nil, err
	}
	v, err := s.save(ctx, els)

	return v, warnings, err
}

// UpdateElements patches and removes elements of a checkpoint and saves the
// result as a new one.
func (s *Service) UpdateElements(ctx context.Context, checkpointID string, updates []diagram.Element, remove []string) (port.View, error) {
	if len(updates) == 0 && len(remove) == 0 {
		return port.View{}, diagram.Invalidf("There is nothing to change yet. Say what to update, what to delete, or both.")
	}
	els, err := s.load(ctx, checkpointID)
	if err != nil {
		return port.View{}, err
	}
	if els, err = diagram.ApplyUpdates(els, updates); err != nil {
		return port.View{}, err
	}
	if len(remove) > 0 {
		finder := diagram.NewFinder(els)
		ids := make(map[string]bool, len(remove))
		for _, name := range remove {
			id, err := finder.ID(name)
			if err != nil {
				return port.View{}, err
			}
			ids[id] = true
		}
		els = diagram.Remove(els, ids)
	}

	return s.save(ctx, diagram.Frame(els))
}

// ArrangeElements aligns or distributes elements of a checkpoint and saves the
// result as a new one.
func (s *Service) ArrangeElements(ctx context.Context, checkpointID string, ids []string, action string, o diagram.ArrangeOptions) (port.View, error) {
	els, err := s.load(ctx, checkpointID)
	if err != nil {
		return port.View{}, err
	}
	if els, err = diagram.Arrange(els, ids, action, o); err != nil {
		return port.View{}, err
	}

	return s.save(ctx, diagram.Frame(els))
}

// ImportDiagram reads .excalidraw content, a bare elements array or an
// excalidraw.com share link.
func (s *Service) ImportDiagram(ctx context.Context, content, url string) (port.Imported, error) {
	if (content == "") == (url == "") {
		return port.Imported{}, diagram.Invalidf("Give either the content of a file or a share link, not both.")
	}
	if url != "" {
		doc, err := s.deps.Sharer.Fetch(ctx, url)
		if err != nil {
			return port.Imported{}, fmt.Errorf("fetching shared diagram: %w", err)
		}
		content = string(doc)
	}
	els, err := parseDocument(content)
	if err != nil {
		return port.Imported{}, err
	}
	var out port.Imported
	kept := make([]diagram.Element, 0, len(els))
	images := 0
	for _, e := range diagram.Drawn(els) {
		if e.Type() == diagram.TypeImage {
			images++

			continue
		}
		kept = append(kept, e)
	}
	if images > 0 {
		out.Warnings = append(out.Warnings, fmt.Sprintf("Images are not supported, so %d of them had to be left out.", images))
	}
	if len(kept) == 0 {
		return port.Imported{}, diagram.Invalidf("There is nothing to import: the file has no drawable elements.")
	}
	out.Elements = len(kept)
	out.View, err = s.save(ctx, diagram.Frame(kept))

	return out, err
}

func parseDocument(content string) ([]diagram.Element, error) {
	if strings.HasPrefix(strings.TrimSpace(content), "[") {
		return diagram.Parse(content)
	}
	scene, err := diagram.ParseScene(content)

	return scene.Elements, err
}

// Describe summarizes a checkpoint.
func (s *Service) Describe(ctx context.Context, checkpointID string) (diagram.Summary, error) {
	els, err := s.load(ctx, checkpointID)
	if err != nil {
		return diagram.Summary{}, err
	}

	return diagram.Describe(els), nil
}

// Validate checks a checkpoint, or elements that were not drawn yet.
func (s *Service) Validate(ctx context.Context, checkpointID, elements string) ([]diagram.Issue, error) {
	if (checkpointID == "") == (elements == "") {
		return nil, diagram.Invalidf("Give either a saved diagram or the elements to check, not both.")
	}
	var els []diagram.Element
	var err error
	if elements != "" {
		els, err = diagram.Parse(elements)
	} else {
		els, err = s.load(ctx, checkpointID)
	}
	if err != nil {
		return nil, err
	}

	return diagram.Lint(els), nil
}

// Compare reports what changed between two checkpoints.
func (s *Service) Compare(ctx context.Context, before, after string) (diagram.Diff, error) {
	a, err := s.load(ctx, before)
	if err != nil {
		return diagram.Diff{}, err
	}
	b, err := s.load(ctx, after)
	if err != nil {
		return diagram.Diff{}, err
	}

	return diagram.Compare(a, b), nil
}

// document is the .excalidraw file format.
type document struct {
	Type     string            `json:"type"`
	Version  int               `json:"version"`
	Source   string            `json:"source"`
	Elements []diagram.Element `json:"elements"`
	AppState map[string]any    `json:"appState"`
	Files    map[string]any    `json:"files"`
}

func marshalDocument(els []diagram.Element) ([]byte, error) {
	b, err := json.Marshal(document{
		Type: "excalidraw", Version: 2, Source: "https://github.com/vinaycharlie01/excalidraw-mcp-go",
		Elements: diagram.Expand(els),
		AppState: map[string]any{"viewBackgroundColor": "#ffffff", "gridSize": nil},
		Files:    map[string]any{},
	})
	if err != nil {
		return nil, fmt.Errorf("encoding diagram: %w", err)
	}

	return b, nil
}

var reFileName = regexp.MustCompile(`^[a-zA-Z0-9_-][a-zA-Z0-9 ._-]{0,99}$`)

// Export renders a checkpoint as a file.
func (s *Service) Export(ctx context.Context, r port.ExportRequest) (port.Export, error) {
	r.Format = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(r.Format)), ".")
	if r.Format == "" {
		r.Format = port.FormatExcalidraw
	}
	if r.Format != port.FormatExcalidraw && r.Format != port.FormatSVG {
		return port.Export{}, diagram.Invalidf("I can't export as %q. Use svg for a picture, or excalidraw for a file you can edit.", r.Format)
	}
	if r.FileName != "" {
		if s.deps.Exports == nil {
			return port.Export{}, ErrExportDisabled
		}
		if !reFileName.MatchString(r.FileName) {
			return port.Export{}, diagram.Invalidf("%.120q does not work as a file name. Use letters, digits, spaces, dots, hyphens and underscores, without a folder.", r.FileName)
		}
		if ext := "." + r.Format; !strings.HasSuffix(r.FileName, ext) {
			r.FileName += ext
		}
	}
	els, err := s.load(ctx, r.CheckpointID)
	if err != nil {
		return port.Export{}, err
	}
	var data []byte
	if r.Format == port.FormatSVG {
		data, err = s.deps.Renderer.Render(els, r.FileName != "")
	} else {
		data, err = marshalDocument(els)
	}
	if err != nil {
		return port.Export{}, err
	}
	out := port.Export{Format: r.Format}
	if r.FileName == "" {
		out.Content = string(data)

		return out, nil
	}
	if out.Location, err = s.deps.Exports.Write(ctx, r.FileName, data); err != nil {
		return port.Export{}, fmt.Errorf("writing export: %w", err)
	}

	return out, nil
}

// ShareCheckpoint uploads a checkpoint to excalidraw.com.
func (s *Service) ShareCheckpoint(ctx context.Context, checkpointID string) (string, error) {
	els, err := s.load(ctx, checkpointID)
	if err != nil {
		return "", err
	}
	doc, err := marshalDocument(els)
	if err != nil {
		return "", err
	}

	return s.share(ctx, doc)
}

// ShareDocument uploads a document the widget serialized itself.
func (s *Service) ShareDocument(ctx context.Context, doc string) (string, error) {
	if len(doc) > diagram.MaxInputBytes {
		return "", diagram.Invalidf("The diagram is too big to share (the limit is %d MB).", diagram.MaxInputBytes>>20)
	}
	if !json.Valid([]byte(doc)) {
		return "", diagram.Invalidf("The diagram data is not valid JSON.")
	}

	return s.share(ctx, []byte(doc))
}

func (s *Service) share(ctx context.Context, doc []byte) (string, error) {
	url, err := s.deps.Sharer.Share(ctx, doc)
	if err != nil {
		return "", fmt.Errorf("sharing diagram: %w", err)
	}

	return url, nil
}

// SaveCheckpoint overwrites a checkpoint with the user's edits.
func (s *Service) SaveCheckpoint(ctx context.Context, id, data string) error {
	if err := checkID(id); err != nil {
		return err
	}
	scene, err := diagram.ParseScene(data)
	if err != nil {
		return err
	}
	scene.Elements = diagram.WithCamera(scene.Elements)
	if err := s.deps.Store.Save(ctx, id, scene); err != nil {
		return fmt.Errorf("saving checkpoint: %w", err)
	}

	return nil
}

// ReadCheckpoint returns the stored state.
func (s *Service) ReadCheckpoint(ctx context.Context, id string) (diagram.Scene, error) {
	els, err := s.load(ctx, id)

	return diagram.Scene{Elements: els}, err
}

// DeleteCheckpoint removes a checkpoint for good.
func (s *Service) DeleteCheckpoint(ctx context.Context, id string) error {
	if err := checkID(id); err != nil {
		return err
	}
	if err := s.deps.Store.Delete(ctx, id); err != nil {
		return fmt.Errorf("deleting checkpoint %q: %w", id, err)
	}

	return nil
}

// ListCheckpoints returns the newest checkpoints with a title for each.
func (s *Service) ListCheckpoints(ctx context.Context, limit int) (list []port.CheckpointSummary, total int, err error) {
	if s.deps.Lister == nil {
		return nil, 0, ErrListingDisabled
	}
	infos, err := s.deps.Lister.List(ctx)
	if err != nil {
		return nil, 0, fmt.Errorf("listing checkpoints: %w", err)
	}
	total = len(infos)
	list = make([]port.CheckpointSummary, 0, min(limit, total))
	for _, info := range infos[:min(limit, total)] {
		scene, err := s.deps.Store.Load(ctx, info.ID)
		if errors.Is(err, port.ErrNotFound) {
			continue // pruned since the listing
		}
		if err != nil {
			return nil, 0, fmt.Errorf("loading checkpoint: %w", err)
		}
		list = append(list, port.CheckpointSummary{
			CheckpointInfo: info, Title: diagram.Title(scene.Elements), Elements: len(diagram.Drawn(scene.Elements)),
		})
	}

	return list, total, nil
}
