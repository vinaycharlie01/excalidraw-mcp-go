// Package mcp is the primary adapter: it exposes port.Diagrams as MCP tools
// and serves the interactive viewer as an MCP Apps resource.
package mcp

import (
	"context"
	_ "embed"
	"errors"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/domain/diagram"
	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/port"
	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/service"
	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/toolkit"
	"github.com/vinaycharlie01/excalidraw-mcp-go/pkg/version"
)

// guide is the element format reference read_me returns.
//
//go:embed guide.md
var guide string

const (
	viewerURI  = "ui://excalidraw/mcp-app.html"
	viewerMIME = "text/html;profile=mcp-app"
	// The viewer loads React, Excalidraw and its fonts from here.
	viewerCDN = "https://esm.sh"
)

const instructions = "Draws hand-drawn style Excalidraw diagrams. " +
	"For flowcharts, architectures and processes start with create_graph or create_from_mermaid: they place everything themselves. " +
	"For free-form pictures call read_me once, then create_view. " +
	"Every drawing tool returns a checkpointId; pass it to the other tools to inspect, edit, export or share that diagram. " +
	"Label things in plain words the user would use, keep one idea per diagram, and talk to the user about what the picture shows, not about ids, coordinates or JSON. " +
	"When a tool reports a problem, fix what it says and try again before asking the user."

// Options configures the server.
type Options struct {
	// ViewerHTML is the page of the interactive viewer.
	ViewerHTML string
	// ListCheckpoints registers list_checkpoints.
	ListCheckpoints bool
}

// Tools holds the dependencies of the MCP tools.
type Tools struct {
	diagrams port.Diagrams
	opts     Options
}

// NewServer returns an MCP server offering every tool on top of d.
func NewServer(d port.Diagrams, o Options) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{
		Name:    "excalidraw-mcp-go",
		Title:   "Excalidraw",
		Version: version.Version,
	}, &mcp.ServerOptions{Instructions: instructions})
	t := &Tools{diagrams: d, opts: o}
	t.registerDraw(s)
	t.registerInspect(s)
	t.registerFiles(s)
	t.registerViewer(s)
	registerPrompts(s)

	return s
}

func ptr[T any](v T) *T { return &v }

var (
	// readOnly is also used by the drawing tools, as in the original server:
	// they only add a checkpoint and never change existing data.
	readOnly = &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: ptr(false)}
	external = &mcp.ToolAnnotations{ReadOnlyHint: false, DestructiveHint: ptr(false), OpenWorldHint: ptr(true)}
)

// withViewer links a tool to the viewer. The flat key is the older spelling
// some hosts still read.
func withViewer() mcp.Meta {
	return mcp.Meta{"ui": map[string]any{"resourceUri": viewerURI}, "ui/resourceUri": viewerURI}
}

// viewerOnly marks tools the viewer calls and the model does not see.
func viewerOnly() mcp.Meta {
	return mcp.Meta{"ui": map[string]any{"visibility": []string{"app"}}}
}

func (t *Tools) registerViewer(s *mcp.Server) {
	s.AddResource(&mcp.Resource{
		URI: viewerURI, Name: viewerURI, Title: "Excalidraw viewer", MIMEType: viewerMIME,
	}, func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{
			URI: viewerURI, MIMEType: viewerMIME, Text: t.opts.ViewerHTML,
			Meta: mcp.Meta{"ui": map[string]any{
				"csp":           map[string]any{"resourceDomains": []string{viewerCDN}, "connectDomains": []string{viewerCDN}},
				"prefersBorder": true,
				"permissions":   map[string]any{"clipboardWrite": map[string]any{}},
			}},
		}}}, nil
	})
}

func text(s string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: s}}}
}

// classify maps application errors to kinds of tool errors.
func classify(err error) string {
	if _, ok := errors.AsType[*diagram.InvalidError](err); ok {
		return toolkit.CodeInvalidInput
	}
	switch {
	case errors.Is(err, port.ErrNotFound):
		return toolkit.CodeNotFound
	case errors.Is(err, port.ErrTooLarge):
		return toolkit.CodeTooLarge
	case errors.Is(err, port.ErrExists):
		return toolkit.CodeInvalidInput
	case errors.Is(err, service.ErrExportDisabled), errors.Is(err, service.ErrListingDisabled):
		return toolkit.CodeNotConfigured
	}

	return ""
}

func wrap(err error) error { return toolkit.Wrap(err, classify) }
