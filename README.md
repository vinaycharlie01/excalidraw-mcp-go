# excalidraw-mcp-go

An MCP server, written in Go, that lets AI assistants draw, edit, check and export hand-drawn [Excalidraw](https://excalidraw.com) diagrams. Clients that support [MCP Apps](https://modelcontextprotocol.io/docs/extensions/apps) show the diagram live in an interactive viewer with a fullscreen editor.

It is a port of [excalidraw/excalidraw-mcp](https://github.com/excalidraw/excalidraw-mcp) (TypeScript) with a hexagonal architecture and 12 more tools. It ships as one static binary: Node.js is needed neither to run nor to build it.

The viewer is a web page, so the code that runs *inside the browser* is still JavaScript (Excalidraw is a React component). It is bundled by a Go program and embedded in the binary. As in the original, the page loads React and Excalidraw from `esm.sh`.

## Tools

| Tool | What it does |
| --- | --- |
| `read_me` | Element format reference; call once before `create_view` |
| `create_view` | Draw a JSON array of Excalidraw elements, streamed as they arrive |
| `create_from_mermaid` ★ | Convert a Mermaid flowchart or sequence diagram |
| `create_graph` ★ | Lay out nodes, edges and nested groups automatically; no coordinates needed |
| `update_elements` ★ | Change or delete elements, named by id or by the text on them. Labels and connected arrows follow |
| `arrange_elements` ★ | Align, distribute or lay out elements in a grid |
| `import_diagram` ★ | Open a `.excalidraw` document or an excalidraw.com share link |
| `describe_diagram` ★ | List elements and connections, including the user's own edits |
| `validate_diagram` ★ | Find overlaps, overflowing labels, low contrast, dangling arrows and more |
| `compare_diagrams` ★ | What was added, removed and changed between two diagrams |
| `list_checkpoints` ★ | Saved diagrams, newest first |
| `export_diagram` ★ | Export as `.excalidraw` or SVG, returned or written to a file |
| `share_diagram` ★ | Upload, end-to-end encrypted, to excalidraw.com and return the link |
| `delete_checkpoint` ★ | Delete a saved diagram |
| `export_to_excalidraw`, `save_checkpoint`, `read_checkpoint` | Used by the viewer; hidden from the model |

★ not in the original server.

## Made for people

- **Say it in your own words.** "Make *Login* light green" works: elements are found by their text, colors and shapes by everyday names ("grey", "circle", "decision", "left to right").
- **Connections are enough.** `create_graph` adds boxes that are only mentioned in a connection, and asks "Did you mean …?" on a likely typo.
- **Answers you can read.** Describing, comparing and checking a diagram give sentences ("*Login* was moved and recolored") next to the structured data.
- **Nothing is lost.** Each change by the assistant is saved as a new version, and the earlier one stays available.
- **Ready-made requests.** Clients that support MCP prompts offer *Draw something*, *Explain a project* and *Tidy up my diagram*.
- **The real look.** SVG exports use the same strokes as Excalidraw 0.18. A test compares them with the output of the original library.

Every drawing tool returns a `checkpointId` that the other tools accept. Editing tools save under a new id, so earlier versions stay available.

**Mermaid support:** `flowchart`/`graph` (shapes, link styles, labels, chains, subgraphs, `classDef`/`class`/`style`) and `sequenceDiagram` (participants, messages, notes, `loop`/`alt`/`opt`/`par` blocks). Other diagram types are refused, and lines that are skipped come back as warnings.

## Installation

### Build from source

```sh
git clone https://github.com/vinaycharlie01/excalidraw-mcp-go.git
cd excalidraw-mcp-go
go build -o dist/excalidraw-mcp-go ./cmd/server   # or: task build
```

### Docker

```sh
docker build -t excalidraw-mcp-go .
```

Pushing a `v*` tag makes CI publish binaries, a Homebrew formula and a container image.

## Connecting a client

### Claude Code

```sh
claude mcp add excalidraw -- /path/to/excalidraw-mcp-go
```

### Claude Desktop

```json
{
  "mcpServers": {
    "excalidraw": { "command": "/path/to/excalidraw-mcp-go" }
  }
}
```

### VS Code

Open this folder and start `excalidraw` from **MCP: List Servers** (`.vscode/mcp.json`).

### Docker (stdio)

```json
{
  "mcpServers": {
    "excalidraw": { "command": "docker", "args": ["run", "-i", "--rm", "excalidraw-mcp-go"] }
  }
}
```

### Streamable HTTP

```sh
excalidraw-mcp-go --http    # http://127.0.0.1:3001/mcp, health check at /healthz
```

The HTTP server has **no authentication**. It listens on localhost and refuses calls from web pages unless `EXCALIDRAW_ALLOWED_ORIGINS` lists their origin. Put an authenticating proxy in front before setting `HOST=0.0.0.0`.

## Configuration

| Variable | Default | Meaning |
| --- | --- | --- |
| `MCP_TRANSPORT` | `stdio` | `stdio` or `http`; the `--stdio` and `--http` flags win |
| `HOST`, `PORT` | `127.0.0.1`, `3001` | HTTP listen address |
| `EXCALIDRAW_ALLOWED_ORIGINS` | none | Browser origins that may call the HTTP server, comma separated, or `*` |
| `EXCALIDRAW_STORE` | `file` | Where diagrams are kept: `file`, `memory` or `redis` |
| `EXCALIDRAW_CHECKPOINT_DIR` | user cache directory | Directory of the `file` store |
| `EXCALIDRAW_MAX_CHECKPOINTS` | `100` | The `file` and `memory` stores drop the oldest diagrams above this |
| `UPSTASH_REDIS_REST_URL`, `UPSTASH_REDIS_REST_TOKEN` | | Upstash REST endpoint of the `redis` store; `KV_REST_API_URL`/`KV_REST_API_TOKEN` also work. Diagrams expire after 30 days |
| `EXCALIDRAW_LIST_CHECKPOINTS` | `true` on stdio, `false` on HTTP | Offer `list_checkpoints`. On a shared server the id is what protects a diagram |
| `EXCALIDRAW_EXPORT_DIR` | none | Directory `export_diagram` may write to; unset disables writing files |
| `EXCALIDRAW_REQUEST_TIMEOUT` | `30s` | Timeout of calls to excalidraw.com and Redis |
| `LOG_LEVEL`, `LOG_FORMAT` | `info`, `json` | Logs go to stderr; format `json` or `text` |

## Errors

Errors are plain sentences that say what went wrong and what to do about it, for example: `There is nothing called "Databse" in this diagram. Did you mean "Database"? Use describe_diagram to see what it contains.`

## Architecture

Ports and adapters; dependencies point inwards only.

```
cmd/server/main.go              composition root: wires adapters to ports
internal/
  domain/diagram                elements, automatic layout, editing, linting, comparing (pure)
  domain/mermaid                Mermaid parser (pure)
  port/incoming.go              Diagrams: the use cases
  port/outgoing.go              CheckpointStore, CheckpointLister, Sharer, Renderer, ExportSink
  service                       implements Diagrams on top of the outgoing ports
  adapter/primary/mcp           MCP tools and the viewer resource
  adapter/secondary/checkpoint      file, memory and Redis stores
  adapter/secondary/excalidrawcom   encrypted share links
  adapter/secondary/exportdir       files in one directory
  adapter/secondary/svg             SVG renderer, a port of rough.js and Excalidraw's export
  config, logging, toolkit, transport
web/ui                          viewer source; web/dist is generated and embedded
web/uibuild                     the viewer's bundler, in Go
```

## Differences from the original server

- Freehand pen strokes have an even width in SVG exports, and images are drawn as an empty frame.
- stdio is the default transport; the original starts HTTP unless given `--stdio`.
- HTTP listens on localhost and refuses unknown browser origins; the original listens on all interfaces and allows any origin.
- Diagrams are saved in the user's cache directory instead of the shared temporary one.
- A `delete` element also removes the element from the saved diagram, so it does not reappear on the next restore.
- Replies, errors and tool descriptions are reworded in plain language.
- `export_diagram` renders SVG on the server. The original exports only through the viewer.

The checkpoint format, Redis keys and share links are compatible with the original.

## Development

```sh
task test              # unit tests
task race              # with the race detector
task lint              # golangci-lint
task generate          # rebuild the viewer after changing web/ui
task check-generated   # is web/dist up to date?
task smoke             # list the tools over stdio
```

## License

Apache-2.0; see [LICENSE](LICENSE). [NOTICE](NOTICE) names the parts that come from the original project and from third parties.
