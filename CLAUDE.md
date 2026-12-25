# excalidraw-mcp-go

Go port of [excalidraw/excalidraw-mcp](https://github.com/excalidraw/excalidraw-mcp) with extra tools. Module targets Go 1.27.

## Go development

Before any Go task, load the `samber/cc-skills-golang@golang-how-to` skill first; it routes to the other Go skills. Always apply: code-style, naming, error-handling, safety, security, testing, context, design-patterns, structs-interfaces, documentation, lint, modernize.

## Architecture (hexagonal)

Dependencies point inwards only:

| Package | Holds | May import |
| --- | --- | --- |
| `internal/domain/*` | Elements, layout, linting, Mermaid parsing. Pure: no I/O, no context | domain |
| `internal/port` | `Diagrams` (incoming) and the outgoing interfaces with their sentinel errors | domain |
| `internal/service` | Use cases; implements `port.Diagrams` | domain, port |
| `internal/adapter/primary/mcp` | MCP tools and the viewer resource | port, domain, service errors, toolkit |
| `internal/adapter/secondary/*` | One package per outgoing port | port, domain |
| `cmd/server/main.go` | Composition root: the only place that wires adapters | everything |

A new tool goes: domain rule → `port.Diagrams` method → `service` → `internal/adapter/primary/mcp`. A new backend is a new package under `adapter/secondary` plus a line in `cmd/server/main.go`.

## Conventions

- People read the errors: write a plain sentence that says what to do next. Tool errors go through `wrap` in the MCP adapter; bad input is `diagram.Invalidf`.
- Input is forgiving: everyday words, and labels in place of ids, are handled in `internal/domain/diagram/friendly.go`. Replies in words are in `words.go`.
- `internal/adapter/secondary/svg` ports rough.js. The order of random calls matters; `parity_test.go` compares it with the original.
- Tests use the standard `testing` package only. Secondary adapters of one port share one contract test.
- Checkpoints are immutable for the model: editing tools save under a new id. Only the viewer overwrites one.
- stdout is the MCP stream; log to stderr only.
- `web/ui` is the browser viewer. After changing it run `go generate ./web` and commit `web/dist`; CI fails when it is stale. The bundler is Go (`web/uibuild`, its own module), so Node.js is never needed.

## Checks

All of these must pass before finishing a change:

```sh
gofmt -l .                 # must print nothing
go vet ./...
go test -race ./...
golangci-lint run ./...
(cd web/uibuild && golangci-lint run -c ../../.golangci.yml ./...)
```
