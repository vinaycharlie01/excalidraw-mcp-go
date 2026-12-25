package diagram

import (
	"strings"
	"testing"
)

func TestGraph_Friendly(t *testing.T) {
	t.Parallel()
	in := &Graph{
		Direction: "Left-to-Right",
		Nodes: []Node{
			{ID: "n1", Label: "Sign in", Shape: "Circle", Color: "Light Blue"},
			{ID: "n2", Label: "Valid?", Shape: "decision", Color: "grey", Group: "Backend"},
			{ID: "n3", Color: "#123abc"},
		},
		Edges: []Edge{{From: "sign in", To: "valid?", Style: "dash"}, {From: "n2", To: "Home page"}},
	}
	g, err := in.friendly()
	if err != nil {
		t.Fatal(err)
	}
	if g.Direction != DirectionRight || g.Nodes[0].Shape != TypeEllipse || g.Nodes[0].Color != "blue" ||
		g.Nodes[1].Shape != TypeDiamond || g.Nodes[1].Color != "gray" || g.Nodes[2].Fill != "#123abc" {
		t.Errorf("words were not understood: %+v", g)
	}
	if g.Edges[0].From != "n1" || g.Edges[0].To != "n2" || g.Edges[0].Style != "dashed" {
		t.Errorf("edge = %+v", g.Edges[0])
	}
	if len(g.Nodes) != 4 || g.Nodes[3].ID != "Home page" || len(g.Groups) != 1 {
		t.Errorf("new names were not added: %+v", g)
	}
	if len(in.Nodes) != 3 || in.Edges[0].From != "sign in" {
		t.Error("the caller's graph was changed")
	}
	if _, err := in.Layout(); err != nil {
		t.Error(err)
	}
}

func TestFinder_ID(t *testing.T) {
	t.Parallel()
	f := NewFinder([]Element{
		{"type": "rectangle", "id": "a", "label": map[string]any{"text": "Web Server"}},
		{"type": "rectangle", "id": "b"}, {"type": "text", "id": "bt", "containerId": "b", "text": "Database"},
		{"type": "rectangle", "id": "c", "label": map[string]any{"text": "Cache"}},
		{"type": "rectangle", "id": "d", "label": map[string]any{"text": "cache"}},
	})
	for ref, want := range map[string]string{"a": "a", "web-server": "a", "database": "b", "bt": "bt"} {
		if got, err := f.ID(ref); err != nil || got != want {
			t.Errorf("ID(%q) = %q, %v; want %q", ref, got, err, want)
		}
	}
	for ref, want := range map[string]string{"Databse": `Did you mean "Database"?`, "cache": "2 elements", "": "nothing called", "zebra": "describe_diagram"} {
		if _, err := f.ID(ref); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("ID(%q) error = %v, want %q", ref, err, want)
		}
	}
}

func TestApplyUpdates_Colors(t *testing.T) {
	t.Parallel()
	els := []Element{{"type": "rectangle", "id": "a"}, {"type": "arrow", "id": "l"}}
	out, err := ApplyUpdates(els, []Element{{"id": "a", "color": "green"}, {"id": "l", "strokeColor": "red"}})
	if err != nil || out[0].Str("backgroundColor") != "#b2f2bb" || out[0].Has("color") || out[1].Str("strokeColor") != "#ef4444" {
		t.Errorf("ApplyUpdates = %v, %v", out, err)
	}
	if _, err := ApplyUpdates(els, []Element{{"id": "a", "color": "gren"}}); err == nil || !strings.Contains(err.Error(), `Did you mean "green"?`) {
		t.Errorf("error = %v", err)
	}
}

func TestDiff_String(t *testing.T) {
	t.Parallel()
	before := []Element{{"type": "rectangle", "id": "a", "x": 0.0, "y": 0.0, "width": 200.0, "height": 90.0, "label": map[string]any{"text": "One"}}, {"type": "ellipse", "id": "e"}}
	after := []Element{{"type": "rectangle", "id": "a", "x": 5.0, "y": 0.0, "width": 200.0, "height": 120.0, "label": map[string]any{"text": "One"}}}
	got := Compare(before, after).String()
	for _, want := range []string{"1 removed and 1 changed", `"One" was moved and resized`} {
		if !strings.Contains(got, want) {
			t.Errorf("%q does not contain %q", got, want)
		}
	}
	if got := Compare(before, before).String(); !strings.Contains(got, "Nothing changed") {
		t.Errorf("equal diagrams: %q", got)
	}
}

func TestParse_PointsAtMistake(t *testing.T) {
	t.Parallel()
	if _, err := Parse(`[{"type":"text","x":1,}]`); err == nil || !strings.Contains(err.Error(), "comma") {
		t.Errorf("error = %v", err)
	}
}
