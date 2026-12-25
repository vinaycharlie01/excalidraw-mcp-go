package service

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/domain/diagram"
	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/port"
)

// fakes implements every secondary port in memory.
type fakes struct {
	scenes map[string]diagram.Scene
	shared []byte
	files  map[string]string
}

func (f *fakes) Save(_ context.Context, id string, s diagram.Scene) error {
	f.scenes[id] = s

	return nil
}

func (f *fakes) Load(_ context.Context, id string) (diagram.Scene, error) {
	s, ok := f.scenes[id]
	if !ok {
		return diagram.Scene{}, port.ErrNotFound
	}

	return s, nil
}

func (f *fakes) Delete(_ context.Context, id string) error {
	if _, ok := f.scenes[id]; !ok {
		return port.ErrNotFound
	}
	delete(f.scenes, id)

	return nil
}

func (f *fakes) List(context.Context) ([]port.CheckpointInfo, error) {
	var out []port.CheckpointInfo
	for id := range f.scenes {
		out = append(out, port.CheckpointInfo{ID: id, SavedAt: time.Unix(0, 0)})
	}
	out = append(out, port.CheckpointInfo{ID: "vanished"}) // pruned between list and load

	return out, nil
}

func (f *fakes) Share(_ context.Context, doc []byte) (string, error) {
	f.shared = doc

	return "https://excalidraw.com/#json=x,y", nil
}

func (f *fakes) Fetch(context.Context, string) ([]byte, error) { return f.shared, nil }

func (f *fakes) Render([]diagram.Element, bool) ([]byte, error) { return []byte("<svg/>"), nil }

func (f *fakes) Write(_ context.Context, name string, data []byte) (string, error) {
	f.files[name] = string(data)

	return "/out/" + name, nil
}

func newTestService() (*Service, *fakes) {
	f := &fakes{scenes: map[string]diagram.Scene{}, files: map[string]string{}}

	return New(Deps{Store: f, Sharer: f, Renderer: f, Lister: f, Exports: f}), f
}

const box = `{"type":"rectangle","id":"a","x":0,"y":0,"width":100,"height":50,"label":{"text":"Hello"}}`

func create(t *testing.T, s *Service, elements string) string {
	t.Helper()
	v, err := s.CreateView(t.Context(), elements)
	if err != nil {
		t.Fatal(err)
	}

	return v.CheckpointID
}

func invalid(err error) bool {
	_, ok := errors.AsType[*diagram.InvalidError](err)

	return ok
}

func TestCreateView(t *testing.T) {
	t.Parallel()
	s, f := newTestService()
	first := create(t, s, "["+box+"]")
	v, err := s.CreateView(t.Context(), `[{"type":"restoreCheckpoint","id":"`+first+`"},{"type":"cameraUpdate","width":800,"height":200,"x":0,"y":0},{"type":"delete","ids":"a"},{"type":"ellipse","id":"b"}]`)
	if err != nil {
		t.Fatal(err)
	}
	if v.CheckpointID == first || !strings.Contains(v.Hint, "4:3") {
		t.Errorf("view = %+v, want a new id and a hint on the camera", v)
	}
	if got := diagram.Drawn(f.scenes[v.CheckpointID].Elements); len(got) != 1 || got[0].ID() != "b" {
		t.Errorf("saved %v", got)
	}
	if len(f.scenes[first].Elements) != 1 {
		t.Error("the restored checkpoint was changed")
	}
	if _, err := s.CreateView(t.Context(), `[{"type":"restoreCheckpoint","id":"nope"}]`); !errors.Is(err, port.ErrNotFound) {
		t.Errorf("restoring a missing checkpoint = %v", err)
	}
	if _, err := s.CreateView(t.Context(), `[{"type":"restoreCheckpoint","id":"../../etc/passwd"}]`); !invalid(err) {
		t.Errorf("restoring a path = %v, want *InvalidError", err)
	}
}

func TestUpdateAndCompare(t *testing.T) {
	t.Parallel()
	s, _ := newTestService()
	before := create(t, s, "["+box+`,{"type":"ellipse","id":"b","x":200,"y":0,"width":50,"height":50}]`)
	v, err := s.UpdateElements(t.Context(), before, []diagram.Element{{"id": "a", "text": "Bye"}}, []string{"b"})
	if err != nil {
		t.Fatal(err)
	}
	d, err := s.Compare(t.Context(), before, v.CheckpointID)
	if err != nil || len(d.Removed) != 1 || len(d.Changed) != 1 || len(d.Added) != 0 {
		t.Errorf("Compare = %+v, %v", d, err)
	}
	if _, err := s.UpdateElements(t.Context(), before, nil, nil); !invalid(err) {
		t.Errorf("empty update = %v", err)
	}
	if _, err := s.UpdateElements(t.Context(), before, nil, []string{"zz"}); !invalid(err) {
		t.Errorf("deleting an unknown element = %v", err)
	}
}

func TestShareThenImport(t *testing.T) {
	t.Parallel()
	s, f := newTestService()
	id := create(t, s, "["+box+"]")
	if _, err := s.ShareCheckpoint(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Type     string
		Elements []diagram.Element
	}
	if err := json.Unmarshal(f.shared, &doc); err != nil || doc.Type != "excalidraw" || len(doc.Elements) != 2 {
		t.Fatalf("shared %s, %v; want the box and its label as elements", f.shared, err)
	}
	got, err := s.ImportDiagram(t.Context(), "", "https://excalidraw.com/#json=x,y")
	if err != nil || got.Elements != 2 {
		t.Fatalf("ImportDiagram = %+v, %v", got, err)
	}
	if d, err := s.Compare(t.Context(), id, got.CheckpointID); err != nil || len(d.Added)+len(d.Removed)+len(d.Changed) != 0 {
		t.Errorf("the round trip changed the diagram: %+v, %v", d, err)
	}

	got, err = s.ImportDiagram(t.Context(), `[{"type":"image","id":"i"},`+box+`]`, "")
	if err != nil || got.Elements != 1 || len(got.Warnings) != 1 {
		t.Errorf("import with an image = %+v, %v", got, err)
	}
	for _, in := range [][2]string{{"", ""}, {"[]", "https://x"}, {"[]", ""}, {`{"foo":1}`, ""}} {
		if _, err := s.ImportDiagram(t.Context(), in[0], in[1]); !invalid(err) {
			t.Errorf("ImportDiagram(%q) = %v, want *InvalidError", in, err)
		}
	}
}

func TestExport(t *testing.T) {
	t.Parallel()
	s, f := newTestService()
	id := create(t, s, "["+box+"]")
	e, err := s.Export(t.Context(), port.ExportRequest{CheckpointID: id})
	if err != nil || e.Format != port.FormatExcalidraw || !strings.Contains(e.Content, `"containerId":"a"`) {
		t.Errorf("Export = %+v, %v", e, err)
	}
	e, err = s.Export(t.Context(), port.ExportRequest{CheckpointID: id, Format: port.FormatSVG, FileName: "flow v1.2"})
	if err != nil || e.Location != "/out/flow v1.2.svg" || f.files["flow v1.2.svg"] != "<svg/>" {
		t.Errorf("Export to a file = %+v, %v", e, err)
	}
	for _, name := range []string{"../x", "/etc/x", ".hidden", `a\b`, "a\nb"} {
		if _, err := s.Export(t.Context(), port.ExportRequest{CheckpointID: id, FileName: name}); !invalid(err) {
			t.Errorf("Export to %q = %v, want *InvalidError", name, err)
		}
	}
	if _, err := s.Export(t.Context(), port.ExportRequest{CheckpointID: id, Format: "pdf"}); !invalid(err) {
		t.Errorf("Export as pdf = %v", err)
	}
	s.deps.Exports = nil
	if _, err := s.Export(t.Context(), port.ExportRequest{CheckpointID: id, FileName: "x"}); !errors.Is(err, ErrExportDisabled) {
		t.Errorf("Export without a directory = %v", err)
	}
}

func TestSaveCheckpoint_AddsCamera(t *testing.T) {
	t.Parallel()
	s, _ := newTestService()
	if err := s.SaveCheckpoint(t.Context(), "user1", `{"elements":[`+box+`]}`); err != nil {
		t.Fatal(err)
	}
	scene, err := s.ReadCheckpoint(t.Context(), "user1")
	if err != nil || len(scene.Elements) != 2 || scene.Elements[0].Type() != diagram.TypeCamera {
		t.Errorf("scene = %+v, %v; want a camera first", scene, err)
	}
	if err := s.SaveCheckpoint(t.Context(), "a/b", `{"elements":[]}`); !invalid(err) {
		t.Errorf("saving under a path = %v", err)
	}
}

func TestListAndDelete(t *testing.T) {
	t.Parallel()
	s, _ := newTestService()
	id := create(t, s, `[{"type":"text","id":"t","text":"My title","fontSize":28,"x":0,"y":0}]`)
	list, _, err := s.ListCheckpoints(t.Context(), 10)
	if err != nil {
		t.Fatal(err)
	}
	if i := slices.IndexFunc(list, func(c port.CheckpointSummary) bool { return c.ID == id }); len(list) != 1 || i < 0 || list[i].Title != "My title" {
		t.Errorf("list = %+v", list)
	}
	if err := s.DeleteCheckpoint(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteCheckpoint(t.Context(), id); !errors.Is(err, port.ErrNotFound) {
		t.Errorf("second delete = %v", err)
	}
	s.deps.Lister = nil
	if _, _, err := s.ListCheckpoints(t.Context(), 10); !errors.Is(err, ErrListingDisabled) {
		t.Errorf("listing without a lister = %v", err)
	}
}
