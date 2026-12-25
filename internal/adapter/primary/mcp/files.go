package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/port"
)

// registerFiles adds the tools that move diagrams in and out of the server,
// including the ones only the viewer calls.
func (t *Tools) registerFiles(s *mcp.Server) {
	mcp.AddTool(s, &mcp.Tool{
		Name:  "export_diagram",
		Title: "Export Diagram",
		Description: "Exports a saved diagram as an .excalidraw file (opens in excalidraw.com, Obsidian and VS Code) or as a hand-drawn SVG picture that looks exactly like Excalidraw's own export. " +
			"Returns the content, or writes it to the server's export directory when fileName is given.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: false, DestructiveHint: ptr(false), OpenWorldHint: ptr(false)},
	}, t.export)

	mcp.AddTool(s, &mcp.Tool{
		Name:  "share_diagram",
		Title: "Share Diagram",
		Description: "Uploads a saved diagram, end-to-end encrypted, to excalidraw.com and returns a link that lets anyone who has it open the diagram. " +
			"The upload cannot be undone. Only call it when the user asked for a link.",
		Annotations: external,
	}, t.share)

	mcp.AddTool(s, &mcp.Tool{
		Name:        "delete_checkpoint",
		Title:       "Delete Saved Diagram",
		Description: "Permanently deletes a saved diagram. Only call it when the user asked for it.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: false, DestructiveHint: ptr(true), OpenWorldHint: ptr(false)},
	}, t.deleteCheckpoint)

	mcp.AddTool(s, &mcp.Tool{
		Name:        "export_to_excalidraw",
		Description: "Upload diagram to excalidraw.com and return shareable URL.",
		Annotations: external,
		Meta:        viewerOnly(),
	}, t.exportToExcalidraw)

	mcp.AddTool(s, &mcp.Tool{
		Name:        "save_checkpoint",
		Description: "Update checkpoint with user-edited state.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: ptr(true), IdempotentHint: true, OpenWorldHint: ptr(false)},
		Meta:        viewerOnly(),
	}, t.saveCheckpoint)

	mcp.AddTool(s, &mcp.Tool{
		Name:        "read_checkpoint",
		Description: "Read checkpoint state for restore.",
		Annotations: readOnly,
		Meta:        viewerOnly(),
	}, t.readCheckpoint)
}

type exportInput struct {
	CheckpointID string `json:"checkpointId" jsonschema:"Diagram to export."`
	Format       string `json:"format,omitempty" jsonschema:"excalidraw (default) or svg."`
	FileName     string `json:"fileName,omitempty" jsonschema:"Write to this file in the export directory instead of returning the content. A plain name without a path; existing files are not replaced."`
}

func (t *Tools) export(ctx context.Context, _ *mcp.CallToolRequest, in exportInput) (*mcp.CallToolResult, any, error) {
	e, err := t.diagrams.Export(ctx, port.ExportRequest{CheckpointID: in.CheckpointID, Format: in.Format, FileName: in.FileName})
	if err != nil {
		return nil, nil, wrap(err)
	}
	if e.Location != "" {
		return text(fmt.Sprintf("Saved to %s", e.Location)), nil, nil
	}

	return text(e.Content), nil, nil
}

type checkpointInput struct {
	CheckpointID string `json:"checkpointId" jsonschema:"Id of the saved diagram."`
}

type shareOutput struct {
	URL string `json:"url"`
}

func (t *Tools) share(ctx context.Context, _ *mcp.CallToolRequest, in checkpointInput) (*mcp.CallToolResult, *shareOutput, error) {
	url, err := t.diagrams.ShareCheckpoint(ctx, in.CheckpointID)
	if err != nil {
		return nil, nil, wrap(err)
	}

	return text(fmt.Sprintf("Here is the link: %s\nAnyone who has it can open the diagram, so tell the user to share it only with people who may see it.", url)), &shareOutput{URL: url}, nil
}

func (t *Tools) deleteCheckpoint(ctx context.Context, _ *mcp.CallToolRequest, in checkpointInput) (*mcp.CallToolResult, any, error) {
	if err := t.diagrams.DeleteCheckpoint(ctx, in.CheckpointID); err != nil {
		return nil, nil, wrap(err)
	}

	return text(fmt.Sprintf("The diagram %q is deleted for good.", in.CheckpointID)), nil, nil
}

type documentInput struct {
	JSON string `json:"json" jsonschema:"Serialized Excalidraw JSON"`
}

// exportToExcalidraw answers with the bare URL, which the viewer opens.
func (t *Tools) exportToExcalidraw(ctx context.Context, _ *mcp.CallToolRequest, in documentInput) (*mcp.CallToolResult, any, error) {
	url, err := t.diagrams.ShareDocument(ctx, in.JSON)
	if err != nil {
		return nil, nil, wrap(err)
	}

	return text(url), nil, nil
}

type saveInput struct {
	ID   string `json:"id"`
	Data string `json:"data"`
}

func (t *Tools) saveCheckpoint(ctx context.Context, _ *mcp.CallToolRequest, in saveInput) (*mcp.CallToolResult, any, error) {
	if err := t.diagrams.SaveCheckpoint(ctx, in.ID, in.Data); err != nil {
		return nil, nil, wrap(err)
	}

	return text("ok"), nil, nil
}

type readInput struct {
	ID string `json:"id"`
}

// readCheckpoint answers with an empty text when there is no such checkpoint;
// the viewer relies on it.
func (t *Tools) readCheckpoint(ctx context.Context, _ *mcp.CallToolRequest, in readInput) (*mcp.CallToolResult, any, error) {
	scene, err := t.diagrams.ReadCheckpoint(ctx, in.ID)
	if errors.Is(err, port.ErrNotFound) {
		return text(""), nil, nil
	}
	if err != nil {
		return nil, nil, wrap(err)
	}
	data, err := json.Marshal(scene)
	if err != nil {
		return nil, nil, wrap(fmt.Errorf("encoding checkpoint: %w", err))
	}

	return text(string(data)), nil, nil
}
