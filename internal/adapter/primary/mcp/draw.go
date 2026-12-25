package mcp

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/domain/diagram"
	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/port"
)

// registerDraw adds the tools that produce a new diagram.
func (t *Tools) registerDraw(s *mcp.Server) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "read_me",
		Title:       "Element format reference",
		Description: "Returns the Excalidraw element format reference with color palettes, examples, and tips. Call this BEFORE using create_view for the first time.",
		Annotations: readOnly,
	}, t.readMe)

	mcp.AddTool(s, &mcp.Tool{
		Name:  "create_view",
		Title: "Draw Diagram",
		Description: "Renders a hand-drawn diagram using Excalidraw elements.\n" +
			"Elements stream in one by one with draw-on animations.\n" +
			"Call read_me first to learn the element format.",
		Annotations: readOnly,
		Meta:        withViewer(),
	}, t.createView)

	mcp.AddTool(s, &mcp.Tool{
		Name:  "create_from_mermaid",
		Title: "Draw Mermaid Diagram",
		Description: "Converts Mermaid source into a hand-drawn diagram with automatic layout. " +
			"Supports flowchart/graph (node shapes, edge styles and labels, subgraphs, classDef and style colors) and " +
			"sequenceDiagram (participants, messages, notes, loop/alt/opt/par blocks).",
		Annotations: readOnly,
		Meta:        withViewer(),
	}, t.createFromMermaid)

	mcp.AddTool(s, &mcp.Tool{
		Name:  "create_graph",
		Title: "Draw Graph",
		Description: "Draws nodes and edges with automatic layout, so no coordinates are needed. " +
			"Everyday words work, and edges alone are enough. Use it for architecture diagrams, flowcharts, dependency graphs and org charts. Groups draw a zone around their nodes.",
		Annotations: readOnly,
		Meta:        withViewer(),
	}, t.createGraph)

	mcp.AddTool(s, &mcp.Tool{
		Name:  "update_elements",
		Title: "Edit Diagram",
		Description: "Changes or deletes elements of an existing diagram, named by id or by the text on them, and saves the result as a new checkpoint. " +
			"Only the given fields change. Labels and bound arrows follow moved or resized elements. " +
			"Use describe_diagram to find ids; use create_view with restoreCheckpoint to add elements.",
		Annotations: readOnly,
		Meta:        withViewer(),
	}, t.updateElements)

	mcp.AddTool(s, &mcp.Tool{
		Name:  "arrange_elements",
		Title: "Arrange Elements",
		Description: "Aligns, evenly distributes, or puts in a grid the given elements of a diagram, and saves the result as a new checkpoint. " +
			"Labels and bound arrows follow.",
		Annotations: readOnly,
		Meta:        withViewer(),
	}, t.arrangeElements)

	mcp.AddTool(s, &mcp.Tool{
		Name:  "import_diagram",
		Title: "Import Diagram",
		Description: "Opens an existing diagram from .excalidraw file content or from an excalidraw.com share link (https://excalidraw.com/#json=...). " +
			"Images are left out.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: ptr(true)},
		Meta:        withViewer(),
	}, t.importDiagram)
}

func (t *Tools) readMe(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, any, error) {
	return text(guide), nil, nil
}

type viewOutput struct {
	CheckpointID string   `json:"checkpointId" jsonschema:"Id of the saved diagram; pass it to the other tools."`
	Warnings     []string `json:"warnings,omitempty"`
}

// shown tells the model what was drawn, how to talk about it and how to
// continue from it.
func shown(v port.View, did string, warnings []string) (*mcp.CallToolResult, *viewOutput, error) {
	id := v.CheckpointID
	msg := fmt.Sprintf(`%[1]s The diagram has %[2]s, and its checkpoint id is %[3]q.

Tell the user in a sentence or two what the picture shows. Do not list coordinates, ids or JSON. If this client shows no picture, offer an SVG with export_diagram.

If the user asks for a new diagram, simply create one from scratch. To change this one:
1. Read the widget context (read_widget_context tool, if the client has it) or call describe_diagram, because the user may have edited the drawing by hand.
2. To change, move, recolor or delete things: update_elements with checkpointId %[3]q. The text on an element works in place of its id.
3. To add things: create_view starting with [{"type":"restoreCheckpoint","id":%[3]q}, ...new elements...]. Remove some there with {"type":"delete","ids":"<id1>,<id2>"}.
These tools save each change under a new id, so going back means using the earlier id again.`, did, v.Contents, id)
	if v.Hint != "" {
		msg += "\n\n" + v.Hint
	}
	if len(warnings) > 0 {
		msg += "\n\nWorth telling the user:\n- " + strings.Join(warnings, "\n- ")
	}

	return text(msg), &viewOutput{CheckpointID: id, Warnings: warnings}, nil
}

type createViewInput struct {
	Elements string `json:"elements" jsonschema:"JSON array string of Excalidraw elements. Must be valid JSON: no comments, no trailing commas. Keep compact. Call read_me first for format reference."`
}

func (t *Tools) createView(ctx context.Context, _ *mcp.CallToolRequest, in createViewInput) (*mcp.CallToolResult, *viewOutput, error) {
	v, err := t.diagrams.CreateView(ctx, in.Elements)
	if err != nil {
		return nil, nil, wrap(err)
	}

	return shown(v, "Done.", nil)
}

type mermaidInput struct {
	Source string `json:"source" jsonschema:"Mermaid source, starting with flowchart, graph or sequenceDiagram."`
}

func (t *Tools) createFromMermaid(ctx context.Context, _ *mcp.CallToolRequest, in mermaidInput) (*mcp.CallToolResult, *viewOutput, error) {
	v, warnings, err := t.diagrams.CreateFromMermaid(ctx, in.Source)
	if err != nil {
		return nil, nil, wrap(err)
	}

	return shown(v, "Your Mermaid diagram is drawn.", warnings)
}

type graphInput struct {
	Title     string       `json:"title,omitempty" jsonschema:"Title drawn above the diagram."`
	Direction string       `json:"direction,omitempty" jsonschema:"Flow direction: down (default), up, right or left."`
	Nodes     []nodeInput  `json:"nodes,omitempty" jsonschema:"Boxes of the diagram, at most 200. Boxes that only appear in edges may be left out."`
	Edges     []edgeInput  `json:"edges,omitempty" jsonschema:"Arrows between nodes or groups, at most 400."`
	Groups    []groupInput `json:"groups,omitempty" jsonschema:"Zones drawn around nodes."`
}

type nodeInput struct {
	ID    string `json:"id" jsonschema:"Unique id."`
	Label string `json:"label,omitempty" jsonschema:"Text in the box, as a person would say it; defaults to the id."`
	Shape string `json:"shape,omitempty" jsonschema:"rectangle (default), ellipse or diamond; box, circle and decision also work."`
	Color string `json:"color,omitempty" jsonschema:"blue, green, orange, purple, red, yellow, teal, pink or gray, or a hex code."`
	Group string `json:"group,omitempty" jsonschema:"Id of the group the node belongs to."`
}

type edgeInput struct {
	From          string `json:"from" jsonschema:"Id or label of the source node or group; a new name adds a box."`
	To            string `json:"to" jsonschema:"Id or label of the target node or group; a new name adds a box."`
	Label         string `json:"label,omitempty"`
	Style         string `json:"style,omitempty" jsonschema:"solid (default), dashed or dotted."`
	Bidirectional bool   `json:"bidirectional,omitempty" jsonschema:"Draw an arrowhead on both ends."`
}

type groupInput struct {
	ID     string `json:"id" jsonschema:"Unique id."`
	Label  string `json:"label,omitempty" jsonschema:"Zone title; defaults to the id."`
	Parent string `json:"parent,omitempty" jsonschema:"Id of the enclosing group."`
}

func (t *Tools) createGraph(ctx context.Context, _ *mcp.CallToolRequest, in graphInput) (*mcp.CallToolResult, *viewOutput, error) {
	g := &diagram.Graph{Title: in.Title, Direction: strings.ToUpper(in.Direction)}
	if g.Direction == "TD" {
		g.Direction = diagram.DirectionDown
	}
	for _, n := range in.Nodes {
		g.Nodes = append(g.Nodes, diagram.Node{ID: n.ID, Label: n.Label, Shape: n.Shape, Color: n.Color, Group: n.Group})
	}
	for _, e := range in.Edges {
		edge := diagram.Edge{From: e.From, To: e.To, Label: e.Label, Style: e.Style, EndHead: "arrow"}
		if e.Bidirectional {
			edge.StartHead = "arrow"
		}
		g.Edges = append(g.Edges, edge)
	}
	for _, gr := range in.Groups {
		g.Groups = append(g.Groups, diagram.Group{ID: gr.ID, Label: gr.Label, Parent: gr.Parent})
	}
	v, err := t.diagrams.CreateGraph(ctx, g)
	if err != nil {
		return nil, nil, wrap(err)
	}

	return shown(v, "Done.", nil)
}

type updateInput struct {
	CheckpointID string           `json:"checkpointId" jsonschema:"Diagram to edit."`
	Updates      []map[string]any `json:"updates,omitempty" jsonschema:"Objects with the id of an element, or the text on it, and the fields to change, e.g. {\"id\":\"Login\",\"color\":\"green\"} or {\"id\":\"b1\",\"x\":200}. text on a shape or arrow changes its label; null removes a field."`
	Delete       []string         `json:"delete,omitempty" jsonschema:"Ids or texts of elements to remove, with their labels."`
}

func (t *Tools) updateElements(ctx context.Context, _ *mcp.CallToolRequest, in updateInput) (*mcp.CallToolResult, *viewOutput, error) {
	updates := make([]diagram.Element, 0, len(in.Updates))
	for _, u := range in.Updates {
		updates = append(updates, u)
	}
	v, err := t.diagrams.UpdateElements(ctx, in.CheckpointID, updates, in.Delete)
	if err != nil {
		return nil, nil, wrap(err)
	}

	return shown(v, "The changes are in.", nil)
}

type arrangeInput struct {
	CheckpointID string   `json:"checkpointId" jsonschema:"Diagram to edit."`
	IDs          []string `json:"ids" jsonschema:"Ids or texts of the elements to arrange, at least two. The grid fills in this order."`
	Action       string   `json:"action" jsonschema:"align_left, align_center, align_right, align_top, align_middle, align_bottom, distribute_horizontal, distribute_vertical or grid."`
	Columns      int      `json:"columns,omitempty" jsonschema:"Grid columns; chosen automatically by default."`
	Gap          float64  `json:"gap,omitempty" jsonschema:"Grid gap in pixels (default 40)."`
}

func (t *Tools) arrangeElements(ctx context.Context, _ *mcp.CallToolRequest, in arrangeInput) (*mcp.CallToolResult, *viewOutput, error) {
	v, err := t.diagrams.ArrangeElements(ctx, in.CheckpointID, in.IDs, in.Action, diagram.ArrangeOptions{Columns: in.Columns, Gap: in.Gap})
	if err != nil {
		return nil, nil, wrap(err)
	}

	return shown(v, "Everything is lined up.", nil)
}

type importInput struct {
	Content string `json:"content,omitempty" jsonschema:"Content of a .excalidraw file, or a JSON array of elements."`
	URL     string `json:"url,omitempty" jsonschema:"excalidraw.com share link."`
}

func (t *Tools) importDiagram(ctx context.Context, _ *mcp.CallToolRequest, in importInput) (*mcp.CallToolResult, *viewOutput, error) {
	v, err := t.diagrams.ImportDiagram(ctx, in.Content, in.URL)
	if err != nil {
		return nil, nil, wrap(err)
	}

	return shown(v.View, "The diagram is open.", v.Warnings)
}
