package svg

import (
	"testing"
	"time"

	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/domain/diagram"
)

// TestRender_Hostile draws extreme sizes, which must neither hang nor panic.
func TestRender_Hostile(t *testing.T) {
	t.Parallel()
	start := time.Now()
	for _, size := range []float64{-5, 0, 0.001, 9e5} {
		for _, typ := range []string{"rectangle", "diamond", "ellipse", "line", "arrow", "freedraw", "text"} {
			for _, fill := range []string{"solid", "hachure", "cross-hatch", "zigzag", "nonsense"} {
				e := diagram.Element{
					"type": typ, "id": "a", "x": 0.0, "y": 0.0, "width": size, "height": size, "strokeWidth": -1.0, "seed": 1e300,
					"fillStyle": fill, "backgroundColor": "red", "roundness": map[string]any{"type": 3.0}, "text": "x",
				}
				if typ == "line" || typ == "arrow" || typ == "freedraw" {
					e["points"] = []any{[]any{0.0, 0.0}, []any{size, 0.0}, []any{size, size}, []any{0.0, 0.0}}
				}
				_, _ = Renderer{}.Render([]diagram.Element{e}, false)
			}
		}
	}
	if took := time.Since(start); took > 20*time.Second {
		t.Errorf("rendering took %s", took)
	}
	if _, err := (Renderer{}).Render([]diagram.Element{{"type": "rectangle", "id": "a", "width": 1e12, "height": 1.0}}, false); err == nil {
		t.Error("an endless element was drawn")
	}
}
