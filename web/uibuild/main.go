// Command uibuild bundles web/ui into the single page web/dist/mcp-app.html.
// It uses esbuild as a Go library, so building the viewer needs only Go. It is
// a module of its own to keep the bundler out of the server's dependencies.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/evanw/esbuild/pkg/api"
)

const (
	cssMarker = "<!-- uibuild:css -->"
	jsMarker  = "<!-- uibuild:js -->"
	extApps   = "@modelcontextprotocol/ext-apps"
)

func main() {
	// go:generate runs this in web/uibuild.
	if err := build(".."); err != nil {
		fmt.Fprintln(os.Stderr, "uibuild:", err)
		os.Exit(1)
	}
}

func build(web string) error {
	web, err := filepath.Abs(web)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(web)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	page, err := root.ReadFile("ui/mcp-app.html")
	if err != nil {
		return err
	}
	cdn, err := importMap(string(page))
	if err != nil {
		return err
	}
	res := api.Build(api.BuildOptions{
		EntryPoints:       []string{filepath.Join(web, "ui", "mcp-entry.tsx")},
		Outdir:            filepath.Join(web, "dist"),
		AbsWorkingDir:     web,
		Bundle:            true,
		Format:            api.FormatESModule,
		Target:            api.ES2022,
		Charset:           api.CharsetUTF8,
		JSX:               api.JSXAutomatic,
		MinifyWhitespace:  true,
		MinifyIdentifiers: true,
		MinifySyntax:      true,
		External:          []string{"https://*"},
		Alias:             map[string]string{extApps: filepath.Join(web, "third_party", "ext-apps.js")},
		Plugins:           []api.Plugin{cdnPlugin(cdn)},
		LogLevel:          api.LogLevelWarning,
	})
	if len(res.Errors) > 0 {
		return fmt.Errorf("bundling failed with %d errors", len(res.Errors))
	}
	out := string(page)
	for _, f := range res.OutputFiles {
		code := strings.TrimSpace(string(f.Contents))
		switch filepath.Ext(f.Path) {
		case ".js":
			out = strings.Replace(out, jsMarker, `<script type="module">`+code+`</script>`, 1)
		case ".css":
			out = strings.Replace(out, cssMarker, `<style>`+code+`</style>`, 1)
		}
	}
	if strings.Contains(out, cssMarker) || strings.Contains(out, jsMarker) {
		return errors.New("the bundle misses its script or its stylesheet")
	}

	return root.WriteFile("dist/mcp-app.html", []byte(out), 0o644)
}

var reImportMap = regexp.MustCompile(`(?s)<script type="importmap">(.*?)</script>`)

// importMap reads the pinned CDN address of each library from the page.
func importMap(page string) (map[string]string, error) {
	m := reImportMap.FindStringSubmatch(page)
	if m == nil {
		return nil, errors.New("mcp-app.html has no import map")
	}
	var parsed struct {
		Imports map[string]string `json:"imports"`
	}
	if err := json.Unmarshal([]byte(m[1]), &parsed); err != nil {
		return nil, fmt.Errorf("import map: %w", err)
	}

	return parsed.Imports, nil
}

// cdnPlugin points library imports at the CDN instead of bundling them.
func cdnPlugin(cdn map[string]string) api.Plugin {
	return api.Plugin{Name: "cdn", Setup: func(b api.PluginBuild) {
		b.OnResolve(api.OnResolveOptions{Filter: `^[@a-z]`}, func(a api.OnResolveArgs) (api.OnResolveResult, error) {
			if url, ok := cdn[a.Path]; ok {
				return api.OnResolveResult{Path: url, External: true}, nil
			}

			return api.OnResolveResult{}, nil
		})
	}}
}
