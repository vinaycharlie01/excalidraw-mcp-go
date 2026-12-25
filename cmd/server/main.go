// Command server is an MCP server that draws, edits and exports hand-drawn
// Excalidraw diagrams. This file is the composition root: it is the only place
// that knows which adapters stand behind the ports.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	mcpadapter "github.com/vinaycharlie01/excalidraw-mcp-go/internal/adapter/primary/mcp"
	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/adapter/secondary/checkpoint"
	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/adapter/secondary/excalidrawcom"
	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/adapter/secondary/exportdir"
	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/adapter/secondary/svg"
	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/config"
	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/logging"
	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/port"
	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/service"
	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/transport"
	"github.com/vinaycharlie01/excalidraw-mcp-go/pkg/version"
	"github.com/vinaycharlie01/excalidraw-mcp-go/web"
)

func main() {
	showVersion := flag.Bool("version", false, "print the version and exit")
	useHTTP := flag.Bool("http", false, "serve Streamable HTTP on HOST:PORT instead of stdio")
	useStdio := flag.Bool("stdio", false, "serve over stdin/stdout (the default)")
	flag.Usage = func() {
		_, _ = fmt.Fprint(flag.CommandLine.Output(), "excalidraw-mcp-go - Excalidraw MCP server for AI assistants\n\nUsage:\n  excalidraw-mcp-go [flags]\n\nFlags:\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if *showVersion {
		fmt.Printf("excalidraw-mcp-go %s (commit: %s, built: %s)\n", version.Version, version.Commit, version.BuildDate)

		return
	}
	mode := ""
	switch {
	case *useHTTP:
		mode = config.TransportHTTP
	case *useStdio:
		mode = config.TransportStdio
	}
	if err := run(mode); err != nil {
		fmt.Fprintln(os.Stderr, "excalidraw-mcp-go:", err)
		os.Exit(1)
	}
}

func run(mode string) error {
	cfg, err := config.Load(mode)
	if err != nil {
		return fmt.Errorf("configuration:\n%w", err)
	}
	// stderr only: stdout is the MCP JSON-RPC stream.
	log := logging.New(os.Stderr, cfg.Logging.Level, cfg.Logging.Format)
	slog.SetDefault(log)

	client := &http.Client{Timeout: cfg.RequestTimeout}
	deps := service.Deps{
		Sharer:   excalidrawcom.New(excalidrawcom.DefaultAPI, client),
		Renderer: svg.Renderer{},
	}
	store, err := openStore(cfg.Store, client)
	if err != nil {
		return err
	}
	if c, ok := store.(io.Closer); ok {
		defer func() { _ = c.Close() }() // the process is exiting
	}
	deps.Store = store
	if lister, ok := store.(port.CheckpointLister); ok && cfg.ListCheckpoints {
		deps.Lister = lister
	}
	if cfg.ExportDir != "" {
		dir, err := exportdir.Open(cfg.ExportDir)
		if err != nil {
			return err
		}
		defer func() { _ = dir.Close() }()
		deps.Exports = dir
	}

	server := mcpadapter.NewServer(service.New(deps), mcpadapter.Options{
		ViewerHTML: web.ViewerHTML, ListCheckpoints: deps.Lister != nil,
	})
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log.Info("starting MCP server", "version", version.Version, "transport", cfg.Transport, "store", cfg.Store.Kind)
	if cfg.Transport == config.TransportStdio {
		return transport.RunStdio(ctx, server)
	}

	return transport.RunHTTP(ctx, net.JoinHostPort(cfg.HTTP.Host, strconv.Itoa(cfg.HTTP.Port)),
		transport.NewHandler(server, cfg.HTTP.AllowedOrigins, log), log)
}

func openStore(c config.Store, client *http.Client) (port.CheckpointStore, error) {
	switch c.Kind {
	case config.StoreMemory:
		return checkpoint.NewMemory(c.MaxCheckpoints), nil
	case config.StoreRedis:
		return checkpoint.NewRedis(c.RedisURL, c.RedisToken, client), nil
	}

	return checkpoint.OpenFile(c.Dir, c.MaxCheckpoints)
}
