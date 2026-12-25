package diagram

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
)

func mustParse(t *testing.T, s string) []Element {
	t.Helper()
	els, err := Parse(s)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	return els
}

func ids(els []Element) string {
	out := make([]string, 0, len(els))
	for _, e := range els {
		out = append(out, e.ID())
	}

	return strings.Join(out, ",")
}

func find(t *testing.T, els []Element, id string) Element {
	t.Helper()
	i := slices.IndexFunc(els, func(e Element) bool { return e.ID() == id })
	if i < 0 {
		t.Fatalf("no element %q in %s", id, ids(els))
	}

	return els[i]
}

func TestParse_Invalid(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, in string }{
		{"trailing comma", `[{"type":"text"},]`},
		{"object", `{"type":"text"}`},
		{"null", `null`},
		{"null entry", `[null]`},
		{"number entry", `[1]`},
		{"too large", `"` + strings.Repeat("a", MaxInputBytes) + `"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := Parse(tt.in)
			if _, ok := errors.AsType[*InvalidError](err); !ok {
				t.Errorf("Parse error = %v, want *InvalidError", err)
			}
		})
	}
}

func TestResolve(t *testing.T) {
	t.Parallel()
	base := `[{"type":"rectangle","id":"a"},{"type":"text","id":"at","containerId":"a"},{"type":"rectangle","id":"b"}]`
	tests := []struct{ name, base, batch, want string }{
		{"append to checkpoint", base, `[{"type":"restoreCheckpoint","id":"x"},{"type":"ellipse","id":"c"}]`, "a,at,b,c"},
		{"delete removes bound text", base, `[{"type":"delete","ids":"a"}]`, "b"},
		{"delete list with spaces", base, `[{"type":"delete","ids":"a, b"}]`, ""},
		{"delete by array", base, `[{"type":"delete","ids":["b"]}]`, "a,at"},
		{"delete by id", base, `[{"type":"delete","id":"b"}]`, "a,at"},
		{"inline delete is not resurrected later", `[]`, `[{"type":"rectangle","id":"s0"},{"type":"rectangle","id":"s1"},{"type":"delete","ids":"s0"}]`, "s1"},
		{"delete only affects what came before", `[]`, `[{"type":"delete","ids":"a"},{"type":"rectangle","id":"a"}]`, "a"},
		{"numeric ids", `[{"type":"rectangle","id":7}]`, `[{"type":"delete","ids":7}]`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := ids(Resolve(mustParse(t, tt.base), mustParse(t, tt.batch))); got != tt.want {
				t.Errorf("Resolve = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestExpand(t *testing.T) {
	t.Parallel()
	in := mustParse(t, `[
		{"type":"cameraUpdate","x":0,"y":0,"width":800,"height":600},
		{"type":"rectangle","id":"a","x":0,"y":0,"width":200,"height":80,"strokeColor":"#22c55e","custom":1,"label":{"text":"hello"}},
		{"type":"rectangle","id":"b","x":300,"y":0,"width":20,"height":20,"label":{"text":"far too long for the box"}},
		{"type":"arrow","id":"e","x":200,"y":40,"points":[[0,0],[100,0]],"startBinding":{"elementId":"a","fixedPoint":[1,0.5]},"endBinding":{"elementId":"gone"}}]`)
	before, _ := json.Marshal(in)
	out := Expand(in)
	if after, _ := json.Marshal(in); string(before) != string(after) {
		t.Error("Expand changed its input")
	}
	if got := ids(out); got != "a,a-label,b,b-label,e" {
		t.Fatalf("ids = %s", got)
	}
	a, label := find(t, out, "a"), find(t, out, "a-label")
	if a.Has("label") || a.Num("custom", 0) != 1 {
		t.Errorf("container = %v", a)
	}
	if bound, _ := a["boundElements"].([]any); len(bound) != 2 {
		t.Errorf("a.boundElements = %v, want its label and the arrow", bound)
	}
	if label.Str("containerId") != "a" || label.Str("strokeColor") != "#22c55e" {
		t.Errorf("label = %v, want it bound and colored like the container", label)
	}
	if got, want := label.Bounds().Center(), a.Bounds().Center(); got.Y < want.Y-1 || got.Y > want.Y+1 {
		t.Errorf("label center = %v, want %v", got, want)
	}
	if b, text := find(t, out, "b").Bounds(), find(t, out, "b-label").Bounds(); !b.Contains(text) {
		t.Errorf("container %v did not grow around its label %v", b, text)
	}
	if e := find(t, out, "e"); e["endBinding"] != nil || e["startBinding"] == nil {
		t.Errorf("bindings = %v, %v; want only the dangling one cleared", e["startBinding"], e["endBinding"])
	}
}

func TestExpand_KeepsNullArrowhead(t *testing.T) {
	t.Parallel()
	out := Expand(mustParse(t, `[{"type":"arrow","id":"a","x":0,"y":0,"width":9,"height":0,"endArrowhead":null},{"type":"arrow","id":"b","x":0,"y":0,"width":9,"height":0}]`))
	if out[0]["endArrowhead"] != nil || out[1]["endArrowhead"] != "arrow" {
		t.Errorf("arrowheads = %v, %v", out[0]["endArrowhead"], out[1]["endArrowhead"])
	}
}

func TestFrame(t *testing.T) {
	t.Parallel()
	for _, in := range []string{
		`[{"type":"rectangle","id":"a","x":-50,"y":10,"width":300,"height":100}]`,
		`[{"type":"rectangle","id":"a","x":0,"y":0,"width":100,"height":5000},{"type":"cameraUpdate","width":10,"height":10,"x":0,"y":0}]`,
	} {
		els := mustParse(t, in)
		out := Frame(els)
		if len(out) != 2 || out[0].Type() != TypeCamera || OffRatioCamera(out) != nil {
			t.Fatalf("Frame = %v, want one 4:3 camera first", out)
		}
		if b, _ := SceneBounds(els); !out[0].Bounds().Contains(b) {
			t.Errorf("camera %v does not show %v", out[0].Bounds(), b)
		}
	}
	if got := Frame(nil); len(got) != 0 {
		t.Errorf("Frame(nil) = %v", got)
	}
}
