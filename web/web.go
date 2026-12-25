// Package web embeds the interactive viewer. dist/mcp-app.html is generated
// from ui/ by the pure Go bundler in uibuild; no Node.js is involved.
package web

import _ "embed"

//go:generate go -C uibuild run .

// ViewerHTML is the self-contained viewer page.
//
//go:embed dist/mcp-app.html
var ViewerHTML string
