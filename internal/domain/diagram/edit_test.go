package diagram

import (
	"encoding/json"
	"testing"
)

const pair = `[{"type":"rectangle","id":"a","x":0,"y":0,"width":100,"height":100},
	{"type":"text","id":"t","containerId":"a","text":"hi","x":40,"y":40,"width":20,"height":20},
	{"type":"rectangle","id":"b","x":300,"y":0,"width":100,"height":50,"label":{"text":"old","fontSize":16}},
	{"type":"arrow","id":"e","x":100,"y":50,"points":[[0,0],[200,-25]],"startBinding":{"elementId":"a","fixedPoint":[1,0.5]},"endBinding":{"elementId":"b"}}]`

func TestApplyUpdates(t *testing.T) {
	t.Parallel()
	in := mustParse(t, pair)
	before, _ := json.Marshal(in)
	out, err := ApplyUpdates(in, mustParse(t, `[{"id":"a","y":200,"text":"changed"},{"id":"b","text":"new","backgroundColor":"#fff"}]`))
	if err != nil {
		t.Fatal(err)
	}
	if after, _ := json.Marshal(in); string(before) != string(after) {
		t.Error("ApplyUpdates changed its input")
	}
	text := find(t, out, "t")
	if text.Str("text") != "changed" || text.Bounds().Center() != (Point{50, 250}) {
		t.Errorf("bound text = %v, want it changed and centered in the moved box", text)
	}
	if b := find(t, out, "b"); b.LabelText() != "new" || Element(b["label"].(map[string]any)).Num("fontSize", 0) != 16 {
		t.Errorf("b = %v, want the new label at the old size", b)
	}
	pts := absolutePoints(find(t, out, "e"))
	if pts[0] != (Point{100, 250}) || pts[1].X < 300 || pts[1].Y > 50 {
		t.Errorf("arrow points = %v, want them on the edges of a and b", pts)
	}
}

func TestApplyUpdates_Invalid(t *testing.T) {
	t.Parallel()
	for _, patch := range []string{`[{"id":"zz","x":1}]`, `[{"x":1}]`, `[{"id":"a","type":"ellipse"}]`, `[{"id":"a","x":"10"}]`, `[{"id":"a","text":5}]`} {
		if _, err := ApplyUpdates(mustParse(t, pair), mustParse(t, patch)); err == nil {
			t.Errorf("ApplyUpdates(%s) succeeded", patch)
		}
	}
}

func TestArrange(t *testing.T) {
	t.Parallel()
	boxes := `[{"type":"rectangle","id":"a","x":0,"y":0,"width":100,"height":40},{"type":"rectangle","id":"b","x":130,"y":70,"width":50,"height":40},{"type":"rectangle","id":"c","x":300,"y":20,"width":100,"height":80}]`
	tests := []struct {
		action string
		want   [3]Point
	}{
		{AlignLeft, [3]Point{{0, 0}, {0, 70}, {0, 20}}},
		{AlignRight, [3]Point{{300, 0}, {350, 70}, {300, 20}}},
		{AlignMiddle, [3]Point{{0, 35}, {130, 35}, {300, 15}}},
		{DistributeHorizontal, [3]Point{{0, 0}, {175, 70}, {300, 20}}},
		{ArrangeGrid, [3]Point{{0, 20}, {135, 20}, {0, 90}}},
	}
	for _, tt := range tests {
		t.Run(tt.action, func(t *testing.T) {
			t.Parallel()
			out, err := Arrange(mustParse(t, boxes), []string{"a", "b", "c"}, tt.action, ArrangeOptions{Columns: 2, Gap: 10})
			if err != nil {
				t.Fatal(err)
			}
			for i, want := range tt.want {
				if got := (Point{out[i].Num("x", -1), out[i].Num("y", -1)}); got != want {
					t.Errorf("%s at %v, want %v", out[i].ID(), got, want)
				}
			}
		})
	}
	for _, bad := range []struct {
		ids    []string
		action string
	}{{[]string{"a"}, AlignLeft}, {[]string{"a", "a"}, AlignLeft}, {[]string{"a", "z"}, AlignLeft}, {[]string{"a", "b"}, "spin"}} {
		if _, err := Arrange(mustParse(t, boxes), bad.ids, bad.action, ArrangeOptions{}); err == nil {
			t.Errorf("Arrange(%v, %s) succeeded", bad.ids, bad.action)
		}
	}
}
