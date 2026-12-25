package mermaid

import (
	"reflect"
	"strings"
	"testing"

	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/domain/diagram"
)

func flow(t *testing.T, src string) (*diagram.Graph, []string) {
	t.Helper()
	d, warnings, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if _, err := d.Layout(); err != nil {
		t.Fatalf("Layout: %v", err)
	}

	return d.(*diagram.Graph), warnings
}

func TestParse_Links(t *testing.T) {
	t.Parallel()
	edge := func(e diagram.Edge) diagram.Edge {
		e.From, e.To = "A", "B"

		return e
	}
	tests := []struct {
		link string
		want diagram.Edge
	}{
		{"-->", diagram.Edge{EndHead: "arrow"}},
		{"---->", diagram.Edge{EndHead: "arrow"}},
		{"---", diagram.Edge{}},
		{"-.->", diagram.Edge{Style: "dashed", EndHead: "arrow"}},
		{"==>", diagram.Edge{Bold: true, EndHead: "arrow"}},
		{"<-->", diagram.Edge{StartHead: "arrow", EndHead: "arrow"}},
		{" --x ", diagram.Edge{EndHead: "bar"}},
		{" --o ", diagram.Edge{EndHead: "dot"}},
		{"~~~", diagram.Edge{Hidden: true}},
		{"-->|yes, sir|", diagram.Edge{Label: "yes, sir", EndHead: "arrow"}},
		{" -- no way --> ", diagram.Edge{Label: "no way", EndHead: "arrow"}},
		{" -. maybe .-> ", diagram.Edge{Label: "maybe", Style: "dashed", EndHead: "arrow"}},
		{" == sure ==> ", diagram.Edge{Label: "sure", Bold: true, EndHead: "arrow"}},
		{" -- plain --- ", diagram.Edge{Label: "plain"}},
	}
	for _, tt := range tests {
		t.Run(tt.link, func(t *testing.T) {
			t.Parallel()
			g, _ := flow(t, "graph TD\nA"+tt.link+"B")
			if want := []diagram.Edge{edge(tt.want)}; !reflect.DeepEqual(g.Edges, want) {
				t.Errorf("edges = %+v, want %+v", g.Edges, want)
			}
		})
	}
}

func TestParse_Flowchart(t *testing.T) {
	t.Parallel()
	g, warnings := flow(t, `---
title: My flow
---
flowchart LR
  %% a comment
  a-1["Say #quot;hi#quot; (now); <b>ok</b>"]:::hot --> B{Q?} & C((round))
  subgraph g1 [Group one]
    D[(DB)]
    subgraph inner
      B
    end
  end
  C --> g1; D --> E[/io/]
  classDef hot fill:#f00,stroke:#333
  style E fill:#abc
  click E "https://example.com"
`)
	if g.Title != "My flow" || g.Direction != diagram.DirectionRight {
		t.Errorf("title %q, direction %q", g.Title, g.Direction)
	}
	nodes := map[string]diagram.Node{}
	for _, n := range g.Nodes {
		nodes[n.ID] = n
	}
	if n := nodes["a-1"]; n.Label != `Say "hi" (now); ok` || n.Fill != "#f00" || n.Stroke != "#333" {
		t.Errorf("a-1 = %+v", n)
	}
	if nodes["B"].Shape != diagram.TypeDiamond || nodes["B"].Group != "inner" || nodes["C"].Shape != diagram.TypeEllipse || nodes["E"].Fill != "#abc" {
		t.Errorf("nodes = %+v", nodes)
	}
	if _, isNode := nodes["g1"]; isNode || len(g.Edges) != 4 || len(g.Groups) != 2 || g.Groups[1].Parent != "g1" {
		t.Errorf("edges = %+v, groups = %+v", g.Edges, g.Groups)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "click") {
		t.Errorf("warnings = %q", warnings)
	}
}

func TestParse_Sequence(t *testing.T) {
	t.Parallel()
	d, _, err := Parse(`sequenceDiagram
  actor U as The user
  U->>+API: GET /items: all
  API-->>-U: 200
  loop daily
    API-xDB: ping
  end
  Note over U,API: hello
  API->API: self`)
	if err != nil {
		t.Fatal(err)
	}
	s := d.(*diagram.Sequence)
	if len(s.Participants) != 3 || !s.Participants[0].Actor || s.Participants[0].Label != "The user" {
		t.Errorf("participants = %+v", s.Participants)
	}
	want := []diagram.Step{
		{Kind: diagram.StepMessage, From: "U", To: "API", Text: "GET /items: all", Head: "arrow"},
		{Kind: diagram.StepMessage, From: "API", To: "U", Text: "200", Head: "arrow", Dashed: true},
		{Kind: diagram.StepBlockStart, Text: "loop [daily]"},
		{Kind: diagram.StepMessage, From: "API", To: "DB", Text: "ping", Head: "bar"},
		{Kind: diagram.StepBlockEnd},
		{Kind: diagram.StepNote, From: "U", To: "API", Text: "hello", Side: "over"},
		{Kind: diagram.StepMessage, From: "API", To: "API", Text: "self"},
	}
	if !reflect.DeepEqual(s.Steps, want) {
		t.Errorf("steps = %+v\nwant %+v", s.Steps, want)
	}
}

func TestParse_Errors(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, src, want string }{
		{"empty", " \n%% x", "empty"},
		{"unsupported type", "pie\n a: 1", "not supported"},
		{"unclosed node", "graph TD\nA[oops --> B", "line 2"},
		{"missing target", "graph TD\nA -->", "line 2"},
		{"no link", "graph TD\nA B", "expected a link"},
		{"unclosed subgraph", "graph TD\nsubgraph x\nA", "not closed"},
		{"stray end", "graph TD\nA\nend", "end without"},
		{"bad direction", "graph sideways", "direction"},
		{"bad message", "sequenceDiagram\nA says hi", "line 2"},
		{"edge explosion", "graph TD\n" + strings.Repeat("a & ", 30) + "a --> " + strings.Repeat("b & ", 30) + "b", "more than"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if _, _, err := Parse(tt.src); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Parse error = %v, want it to mention %q", err, tt.want)
			}
		})
	}
}

func FuzzParse(f *testing.F) {
	f.Add("graph TD\nA[x] -- t --> B & C\nsubgraph s\nD\nend")
	f.Add("sequenceDiagram\nA->>B: hi\nloop x\nNote left of A: n\nend")
	f.Fuzz(func(_ *testing.T, src string) {
		if d, _, err := Parse(src); err == nil {
			_, _ = d.Layout() // must not panic
		}
	})
}
