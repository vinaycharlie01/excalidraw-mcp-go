# syntax=docker/dockerfile:1
FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
ARG COMMIT=unknown
RUN CGO_ENABLED=0 go build -trimpath \
    -ldflags "-s -w -X github.com/vinaycharlie01/excalidraw-mcp-go/pkg/version.Version=${VERSION} -X github.com/vinaycharlie01/excalidraw-mcp-go/pkg/version.Commit=${COMMIT}" \
    -o /out/excalidraw-mcp-go ./cmd/server

# Runs over stdio by default: start with `docker run -i` from the MCP client.
# For HTTP: `docker run -p 127.0.0.1:3001:3001 -e HOST=0.0.0.0 <image> --http`.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/excalidraw-mcp-go /usr/local/bin/excalidraw-mcp-go
ENV LOG_FORMAT=json
EXPOSE 3001
USER nonroot:nonroot
ENTRYPOINT ["/usr/local/bin/excalidraw-mcp-go"]
