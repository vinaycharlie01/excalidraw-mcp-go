package mcp

import (
	"context"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/domain/diagram"
	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/toolkit"
)

const (
	defaultElementLimit = 200
	maxElementLimit     = 2000
	defaultListLimit    = 20
	maxListLimit        = 100
)

// registerInspect adds the tools that only read diagrams.
func (t *Tools) registerInspect(s *mcp.Server) {
	mcp.AddTool(s, &mcp.Tool{
		Name:  "describe_diagram",
		Title: "Describe Diagram",
		Description: "Summarizes a saved diagram, including edits the user made in the viewer: element ids, types, texts and positions, and which elements the arrows connect. " +
			"Call it before editing.",
		Annotations: readOnly,
	}, t.describe)

	mcp.AddTool(s, &mcp.Tool{
		Name:  "validate_diagram",
		Title: "Validate Diagram",
		Description: "Checks a saved diagram, or elements before drawing them, for problems: duplicate ids, dangling bindings, missing sizes, " +
			"overlapping shapes, labels that do not fit, small fonts, low contrast, emoji and cameras that are not 4:3.",
		Annotations: readOnly,
	}, t.validate)

	mcp.AddTool(s, &mcp.Tool{
		Name:        "compare_diagrams",
		Title:       "Compare Diagrams",
		Description: "Reports which elements were added, removed or changed between two saved diagrams.",
		Annotations: readOnly,
	}, t.compare)

	if !t.opts.ListCheckpoints {
		return
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_checkpoints",
		Title:       "List Saved Diagrams",
		Description: "Lists saved diagrams, newest first, with id, title, element count and save time. Use it to find a diagram from an earlier conversation.",
		Annotations: readOnly,
	}, t.listCheckpoints)
}

type describeInput struct {
	CheckpointID string `json:"checkpointId" jsonschema:"Diagram to describe."`
	Limit        int    `json:"limit,omitempty" jsonschema:"Maximum number of elements and of connections to return (default 200, max 2000)."`
}

type describeOutput struct {
	diagram.Summary
	Truncated bool `json:"truncated" jsonschema:"True when the limit cut elements or connections."`
}

func (t *Tools) describe(ctx context.Context, _ *mcp.CallToolRequest, in describeInput) (*mcp.CallToolResult, *describeOutput, error) {
	limit, err := toolkit.Limit("limit", in.Limit, defaultElementLimit, maxElementLimit)
	if err != nil {
		return nil, nil, err
	}
	sum, err := t.diagrams.Describe(ctx, in.CheckpointID)
	if err != nil {
		return nil, nil, wrap(err)
	}
	out := &describeOutput{Summary: sum, Truncated: len(sum.Elements) > limit || len(sum.Connections) > limit}
	out.Elements = sum.Elements[:min(limit, len(sum.Elements))]
	out.Connections = sum.Connections[:min(limit, len(sum.Connections))]

	return nil, out, nil
}

type validateInput struct {
	CheckpointID string `json:"checkpointId,omitempty" jsonschema:"Saved diagram to check."`
	Elements     string `json:"elements,omitempty" jsonschema:"JSON array string of elements to check instead, in the create_view format."`
}

type validateOutput struct {
	Valid  bool            `json:"valid" jsonschema:"True when there is no issue of severity error."`
	Issues []diagram.Issue `json:"issues"`
}

func (t *Tools) validate(ctx context.Context, _ *mcp.CallToolRequest, in validateInput) (*mcp.CallToolResult, *validateOutput, error) {
	issues, err := t.diagrams.Validate(ctx, in.CheckpointID, in.Elements)
	if err != nil {
		return nil, nil, wrap(err)
	}
	// Errors sort first, so the first issue decides.
	valid := len(issues) == 0 || issues[0].Severity != diagram.SeverityError

	return nil, &validateOutput{Valid: valid, Issues: issues}, nil
}

type compareInput struct {
	Before string `json:"before" jsonschema:"Checkpoint id of the older diagram."`
	After  string `json:"after" jsonschema:"Checkpoint id of the newer diagram."`
}

func (t *Tools) compare(ctx context.Context, _ *mcp.CallToolRequest, in compareInput) (*mcp.CallToolResult, *diagram.Diff, error) {
	d, err := t.diagrams.Compare(ctx, in.Before, in.After)
	if err != nil {
		return nil, nil, wrap(err)
	}

	return nil, &d, nil
}

type listInput struct {
	Limit int `json:"limit,omitempty" jsonschema:"Maximum number of diagrams to return (default 20, max 100)."`
}

type listItem struct {
	CheckpointID string `json:"checkpointId"`
	Title        string `json:"title,omitempty"`
	Elements     int    `json:"elements"`
	SavedAt      string `json:"savedAt"`
}

type listOutput struct {
	Total       int        `json:"total"`
	Checkpoints []listItem `json:"checkpoints"`
}

func (t *Tools) listCheckpoints(ctx context.Context, _ *mcp.CallToolRequest, in listInput) (*mcp.CallToolResult, *listOutput, error) {
	limit, err := toolkit.Limit("limit", in.Limit, defaultListLimit, maxListLimit)
	if err != nil {
		return nil, nil, err
	}
	list, total, err := t.diagrams.ListCheckpoints(ctx, limit)
	if err != nil {
		return nil, nil, wrap(err)
	}
	out := &listOutput{Total: total, Checkpoints: make([]listItem, 0, len(list))}
	for _, c := range list {
		out.Checkpoints = append(out.Checkpoints, listItem{
			CheckpointID: c.ID, Title: c.Title, Elements: c.Elements, SavedAt: c.SavedAt.UTC().Format(time.RFC3339),
		})
	}

	return nil, out, nil
}
