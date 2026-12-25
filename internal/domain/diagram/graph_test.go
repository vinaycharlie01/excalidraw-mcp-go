package diagram

import (
	"fmt"
	"math"
	"testing"
	"time"
)

// checkLayout asserts what every generated diagram must hold: no lint issue,
// and arrows that start and end on the boxes they are bound to.
func checkLayout(t *testing.T, els []Element) {
	t.Helper()
	for _, i := range Lint(els) {
		t.Errorf("lint: %+v", i)
	}
	index := indexByID(els)
	for _, e := range els {
		pts := absolutePoints(e)
		for key, p := range map[string]Point{"startBinding": pts[0], "endBinding": pts[len(pts)-1]} {
			id, fixed := e.Binding(key)
			if id == "" {
				continue
			}
			want := els[index[id]].Bounds().at(*fixed)
			if math.Abs(p.X-want.X) > 1 || math.Abs(p.Y-want.Y) > 1 {
				t.Errorf("%s %s at %v, want %v on %s", e.ID(), key, p, want, id)
			}
		}
	}
}

func TestGraph_Layout(t *testing.T) {
	t.Parallel()
	for _, dir := range []string{DirectionDown, DirectionUp, DirectionRight, DirectionLeft} {
		t.Run(dir, func(t *testing.T) {
			t.Parallel()
			g := &Graph{
				Title: "Title", Direction: dir,
				Nodes: []Node{
					{ID: "a", Label: "a label that is long enough to wrap over lines"}, {ID: "b", Shape: TypeDiamond, Group: "g"},
					{ID: "c", Shape: TypeEllipse, Group: "in"}, {ID: "d", Group: "in"}, {ID: "e", Fill: "#000000"}, {ID: "lonely"},
				},
				Edges: []Edge{
					{From: "a", To: "b", Label: "go", EndHead: "arrow"}, {From: "a", To: "b", Style: "dashed"}, {From: "b", To: "c"},
					{From: "c", To: "d"}, {From: "d", To: "a", Label: "back"}, {From: "a", To: "a"}, {From: "a", To: "e"}, {From: "e", To: "in"},
				},
				Groups: []Group{{ID: "g", Label: "Outer"}, {ID: "in", Label: "Inner", Parent: "g"}},
			}
			els, err := g.Layout()
			if err != nil {
				t.Fatal(err)
			}
			checkLayout(t, els)
			box := func(id string) Bounds { return find(t, els, id).Bounds() }
			if !box("g").Contains(box("in")) || !box("in").Contains(box("c")) || !box("g").Contains(box("b")) {
				t.Error("a group does not contain its members")
			}
			a, b := box("a"), box("g")
			ok := map[string]bool{
				DirectionDown: a.Bottom() < b.Y, DirectionUp: a.Y > b.Bottom(), DirectionRight: a.Right() < b.X, DirectionLeft: a.X > b.Right(),
			}
			if !ok[dir] {
				t.Errorf("a at %v and its successor at %v do not flow %s", a, b, dir)
			}
		})
	}
}

func TestGraph_Layout_Invalid(t *testing.T) {
	t.Parallel()
	a := []Node{{ID: "a"}}
	tests := []struct {
		name string
		g    Graph
	}{
		{"empty", Graph{}},
		{"duplicate node", Graph{Nodes: []Node{{ID: "a"}, {ID: "a"}}}},
		{"typo in edge end", Graph{Nodes: []Node{{ID: "database"}}, Edges: []Edge{{From: "database", To: "databse"}}}},
		{"no edge end", Graph{Nodes: a, Edges: []Edge{{From: "a"}}}},
		{"group cycle", Graph{Nodes: a, Groups: []Group{{ID: "g", Parent: "h"}, {ID: "h", Parent: "g"}}}},
		{"unknown shape", Graph{Nodes: []Node{{ID: "a", Shape: "star"}}}},
		{"unknown color", Graph{Nodes: []Node{{ID: "a", Color: "mauve"}}}},
		{"unknown direction", Graph{Nodes: a, Direction: "XX"}},
		{"too many nodes", Graph{Nodes: make([]Node, MaxNodes+1)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if _, err := tt.g.Layout(); err == nil {
				t.Error("Layout succeeded")
			}
		})
	}
}

// TestGraph_Layout_Bounded lays out the worst graph the limits allow: a long
// chain that many edges skip over.
func TestGraph_Layout_Bounded(t *testing.T) {
	t.Parallel()
	g := &Graph{}
	for i := range MaxNodes {
		g.Nodes = append(g.Nodes, Node{ID: fmt.Sprint(i)})
		if i > 0 {
			g.Edges = append(g.Edges, Edge{From: fmt.Sprint(i - 1), To: fmt.Sprint(i)})
		}
	}
	for i := 0; len(g.Edges) < MaxEdges; i++ {
		g.Edges = append(g.Edges, Edge{From: fmt.Sprint(i % 20), To: fmt.Sprint(MaxNodes - 1 - i%17)})
	}
	start := time.Now()
	if _, err := g.Layout(); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("layout took %v", d)
	}
}

func TestSequence_Layout(t *testing.T) {
	t.Parallel()
	s := &Sequence{
		Title:        "T",
		Participants: []Participant{{ID: "a", Actor: true}, {ID: "b"}, {ID: "c", Label: "Service"}},
		Steps: []Step{
			{Kind: StepBlockStart, Text: "loop"},
			{Kind: StepMessage, From: "a", To: "c", Text: "a rather long message label", Head: "arrow"},
			{Kind: StepBlockStart, Text: "alt"}, {Kind: StepMessage, From: "c", To: "c", Text: "think"},
			{Kind: StepBlockElse, Text: "else"}, {Kind: StepNote, From: "c", To: "c", Text: "note", Side: "right"},
			{Kind: StepBlockEnd}, {Kind: StepBlockEnd},
			{Kind: StepNote, From: "a", To: "b", Text: "over both", Side: "over"},
		},
	}
	els, err := s.Layout()
	if err != nil {
		t.Fatal(err)
	}
	checkLayout(t, els) // also proves the inner block lies inside the outer one
	s.Steps = append(s.Steps, Step{Kind: StepMessage, From: "a", To: "zz"})
	if _, err := s.Layout(); err == nil {
		t.Error("a message to an unknown participant was accepted")
	}
}
