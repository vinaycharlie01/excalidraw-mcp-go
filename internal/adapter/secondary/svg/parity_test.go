package svg

import (
	_ "embed"
	"math"
	"regexp"
	"strconv"
	"testing"

	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/domain/diagram"
)

// testdata/excalidraw.svg is what exportToSvg of @excalidraw/excalidraw 0.18.0
// draws for testdata/scene.json. The scene has every shape, fill, stroke,
// corner and arrowhead.
var (
	//go:embed testdata/scene.json
	scene string
	//go:embed testdata/excalidraw.svg
	reference string
)

var (
	rePath   = regexp.MustCompile(`<path [^>]*>`)
	reNumber = regexp.MustCompile(`-?\d+(\.\d+)?`)
	reView   = regexp.MustCompile(`viewBox="[^"]*"`)
)

func attr(tag, name string) string {
	m := regexp.MustCompile(` ` + name + `="([^"]*)"`).FindStringSubmatch(tag)
	if m == nil {
		return ""
	}

	return m[1]
}

// sameNumbers compares two strings that may differ in the last decimal, where
// the math libraries of Go and JavaScript round differently.
func sameNumbers(a, b string) bool {
	if a == b {
		return true
	}
	if reNumber.ReplaceAllString(a, "#") != reNumber.ReplaceAllString(b, "#") {
		return false
	}
	x, y := reNumber.FindAllString(a, -1), reNumber.FindAllString(b, -1)
	for i := range x {
		p, _ := strconv.ParseFloat(x[i], 64)
		q, _ := strconv.ParseFloat(y[i], 64)
		if math.Abs(p-q) > 0.011 {
			return false
		}
	}

	return true
}

func TestRender_MatchesExcalidraw(t *testing.T) {
	t.Parallel()
	els, err := diagram.Parse(scene)
	if err != nil {
		t.Fatal(err)
	}
	out, err := Renderer{}.Render(els, false)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := reView.FindString(string(out)), reView.FindString(reference); !sameNumbers(got, want) {
		t.Errorf("%s, want %s", got, want)
	}
	got, want := rePath.FindAllString(string(out), -1), rePath.FindAllString(reference, -1)
	if len(got) != len(want) {
		t.Errorf("%d paths, want %d", len(got), len(want))
	}
	bad := 0
	for i := range min(len(got), len(want)) {
		for _, name := range []string{"d", "stroke", "stroke-width", "fill", "fill-rule", "stroke-dasharray"} {
			if g, w := attr(got[i], name), attr(want[i], name); !sameNumbers(g, w) {
				if bad++; bad <= 8 {
					t.Errorf("path %d %s:\n got %.300s\nwant %.300s", i, name, g, w)
				}
			}
		}
	}
	t.Logf("%d paths compared, %d differences", len(want), bad)
}
