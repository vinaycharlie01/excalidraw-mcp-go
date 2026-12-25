package mcp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/adapter/secondary/checkpoint"
	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/adapter/secondary/excalidrawcom"
	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/adapter/secondary/svg"
	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/service"
	"github.com/vinaycharlie01/excalidraw-mcp-go/web"
)

func connect(t *testing.T, list bool) *mcp.ClientSession {
	t.Helper()
	store := checkpoint.NewMemory(50)
	d := service.Deps{Store: store, Sharer: excalidrawcom.New("http://127.0.0.1:1", http.DefaultClient), Renderer: svg.Renderer{}}
	if list {
		d.Lister = store
	}
	server := NewServer(service.New(d), Options{ViewerHTML: web.ViewerHTML, ListCheckpoints: list})
	a, b := mcp.NewInMemoryTransports()
	if _, err := server.Connect(t.Context(), a, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(t.Context(), b, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })

	return cs
}

// call returns the text of the first content block and the structured output.
func call(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) (text string, out map[string]any, isError bool) {
	t.Helper()
	res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if len(res.Content) > 0 {
		text = res.Content[0].(*mcp.TextContent).Text
	}
	out, _ = res.StructuredContent.(map[string]any)

	return text, out, res.IsError
}

func TestTools_Listing(t *testing.T) {
	t.Parallel()
	res, err := connect(t, true).ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names, viewer, hidden []string
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
		if tool.Description == "" || tool.Annotations == nil {
			t.Errorf("%s has no description or annotations", tool.Name)
		}
		ui, _ := tool.Meta["ui"].(map[string]any)
		if ui["resourceUri"] == viewerURI {
			viewer = append(viewer, tool.Name)
		}
		if ui["visibility"] != nil {
			hidden = append(hidden, tool.Name)
		}
	}
	for what, l := range map[string][2][]string{
		"tools": {names, {
			"arrange_elements", "compare_diagrams", "create_from_mermaid", "create_graph", "create_view", "delete_checkpoint", "describe_diagram",
			"export_diagram", "export_to_excalidraw", "import_diagram", "list_checkpoints", "read_checkpoint", "read_me", "save_checkpoint",
			"share_diagram", "update_elements", "validate_diagram",
		}},
		"tools with the viewer":       {viewer, {"arrange_elements", "create_from_mermaid", "create_graph", "create_view", "import_diagram", "update_elements"}},
		"tools hidden from the model": {hidden, {"export_to_excalidraw", "read_checkpoint", "save_checkpoint"}},
	} {
		slices.Sort(l[0])
		if !slices.Equal(l[0], l[1]) {
			t.Errorf("%s = %v, want %v", what, l[0], l[1])
		}
	}

	res, err = connect(t, false).ListTools(t.Context(), nil)
	if err != nil || slices.ContainsFunc(res.Tools, func(tool *mcp.Tool) bool { return tool.Name == "list_checkpoints" }) {
		t.Errorf("list_checkpoints is offered although listing is off (%v)", err)
	}
}

func TestViewerResource(t *testing.T) {
	t.Parallel()
	res, err := connect(t, false).ReadResource(t.Context(), &mcp.ReadResourceParams{URI: viewerURI})
	if err != nil {
		t.Fatal(err)
	}
	c := res.Contents[0]
	if c.MIMEType != viewerMIME || !strings.Contains(c.Text, "<!") || c.Meta["ui"] == nil {
		t.Errorf("resource = %s, %d bytes, meta %v", c.MIMEType, len(c.Text), c.Meta)
	}
}

// TestTools_Workflow walks one diagram through the tools as a client would.
func TestTools_Workflow(t *testing.T) {
	t.Parallel()
	cs := connect(t, true)
	if guide, _, _ := call(t, cs, "read_me", nil); !strings.Contains(guide, "cameraUpdate") {
		t.Error("read_me does not return the format reference")
	}
	must := func(name string, args map[string]any) map[string]any {
		t.Helper()
		text, out, isError := call(t, cs, name, args)
		if isError {
			t.Fatalf("%s failed: %s", name, text)
		}

		return out
	}
	id := must("create_graph", map[string]any{
		"nodes": []any{map[string]any{"id": "web", "label": "Web"}, map[string]any{"id": "api", "label": "API"}},
		"edges": []any{map[string]any{"from": "web", "to": "api", "label": "REST"}},
	})["checkpointId"]
	d := must("describe_diagram", map[string]any{"checkpointId": id})
	if conns, _ := d["connections"].([]any); len(conns) != 1 || d["truncated"] != false {
		t.Errorf("describe = %v", d)
	}
	next := must("update_elements", map[string]any{"checkpointId": id, "updates": []any{map[string]any{"id": "api", "text": "Go API"}}})["checkpointId"]
	if diff := must("compare_diagrams", map[string]any{"before": id, "after": next}); len(diff["changed"].([]any)) != 1 {
		t.Errorf("compare = %v", diff)
	}
	next = must("arrange_elements", map[string]any{"checkpointId": next, "ids": []any{"web", "api"}, "action": "align_middle"})["checkpointId"]
	if v := must("validate_diagram", map[string]any{"elements": `[{"type":"rectangle","id":"a"}]`}); v["valid"] != false {
		t.Errorf("validate = %v", v)
	}
	mermaidID := must("create_from_mermaid", map[string]any{"source": "graph LR\nA --> B"})["checkpointId"]
	if text, _, isError := call(t, cs, "export_diagram", map[string]any{"checkpointId": mermaidID, "format": "svg"}); isError || !strings.HasPrefix(text, "<svg") {
		t.Errorf("export = %.80s", text)
	}
	must("import_diagram", map[string]any{"content": `[{"type":"text","id":"t","x":0,"y":0,"text":"hi"}]`})
	if l := must("list_checkpoints", nil); fmt.Sprint(l["total"]) != "5" {
		t.Errorf("list = %v", l)
	}

	// What the viewer does when the user edits.
	must("save_checkpoint", map[string]any{"id": next, "data": `{"elements":[]}`})
	text, _, _ := call(t, cs, "read_checkpoint", map[string]any{"id": next})
	if !strings.Contains(text, `"elements"`) {
		t.Errorf("read_checkpoint = %s", text)
	}
	if text, _, isError := call(t, cs, "read_checkpoint", map[string]any{"id": "missing"}); isError || text != "" {
		t.Errorf("read_checkpoint of a missing id = %q, %v; the viewer expects empty text", text, isError)
	}
	must("delete_checkpoint", map[string]any{"checkpointId": next})
}

func TestTools_Errors(t *testing.T) {
	t.Parallel()
	cs := connect(t, true)
	_, view, _ := call(t, cs, "create_view", map[string]any{"elements": "[]"})
	tests := []struct {
		tool string
		args map[string]any
		code string
	}{
		{"create_view", map[string]any{"elements": "[oops"}, "invalid_input"},
		{"create_from_mermaid", map[string]any{"source": "pie"}, "invalid_input"},
		{"create_graph", map[string]any{"nodes": []any{}}, "invalid_input"},
		{"describe_diagram", map[string]any{"checkpointId": "nope"}, "not_found"},
		{"describe_diagram", map[string]any{"checkpointId": "nope", "limit": -1}, "invalid_input"},
		{"import_diagram", map[string]any{"url": "http://localhost/"}, "invalid_input"},
		{"export_diagram", map[string]any{"checkpointId": view["checkpointId"], "fileName": "x"}, "not_configured"},
		{"share_diagram", map[string]any{"checkpointId": view["checkpointId"]}, "upstream_error"},
	}
	for _, tt := range tests {
		text, _, isError := call(t, cs, tt.tool, tt.args)
		var env struct {
			Error struct{ Code, Message string }
		}
		if err := json.Unmarshal([]byte(text), &env); !isError || err != nil || env.Error.Code != tt.code || env.Error.Message == "" {
			t.Errorf("%s(%v) = %q, want code %s", tt.tool, tt.args, text, tt.code)
		}
	}
}
