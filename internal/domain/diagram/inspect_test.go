package diagram

import (
	"slices"
	"testing"
)

func TestDescribe(t *testing.T) {
	t.Parallel()
	s := Describe(mustParse(t, pair))
	if len(s.Elements) != 2 || s.Elements[0].Text != "hi" || s.Elements[1].Text != "old" {
		t.Errorf("elements = %+v, want two boxes with their labels", s.Elements)
	}
	if len(s.Connections) != 1 || s.Connections[0].From != "a" || s.Connections[0].To != "b" {
		t.Errorf("connections = %+v", s.Connections)
	}
}

func TestLint(t *testing.T) {
	t.Parallel()
	const cam = `{"type":"cameraUpdate","width":800,"height":600,"x":0,"y":0},`
	tests := []struct{ name, in, rule, severity string }{
		{"duplicate id", cam + `{"type":"rectangle","id":"a","x":0,"y":0,"width":9,"height":9},{"type":"ellipse","id":"a","x":90,"y":0,"width":9,"height":9}`, "duplicate-id", SeverityError},
		{"missing size", cam + `{"type":"rectangle","id":"a","x":0,"y":0}`, "missing-size", SeverityError},
		{"unknown type", cam + `{"type":"star","id":"a","x":0,"y":0}`, "unknown-type", SeverityError},
		{"dangling binding", cam + `{"type":"arrow","id":"a","x":0,"y":0,"points":[[0,0],[9,9]],"endBinding":{"elementId":"b"}}`, "dangling-binding", SeverityError},
		{"camera ratio", `{"type":"cameraUpdate","width":800,"height":300,"x":0,"y":0}`, "camera-ratio", SeverityWarning},
		{"no camera", `{"type":"text","id":"a","x":0,"y":0,"text":"hello"}`, "no-camera", SeverityWarning},
		{"small text", cam + `{"type":"text","id":"a","x":0,"y":0,"text":"hello","fontSize":10}`, "small-text", SeverityWarning},
		{"emoji", cam + `{"type":"text","id":"a","x":0,"y":0,"text":"go 🚀"}`, "emoji", SeverityWarning},
		{"light gray on white", cam + `{"type":"text","id":"a","x":0,"y":0,"text":"hello","strokeColor":"#b0b0b0"}`, "low-contrast", SeverityWarning},
		{"label takes the stroke color", cam + `{"type":"rectangle","id":"a","x":0,"y":0,"width":200,"height":80,"backgroundColor":"#fff3bf","strokeColor":"#f59e0b","label":{"text":"x"}}`, "low-contrast", SeverityWarning},
		{"label overflow", cam + `{"type":"diamond","id":"a","x":0,"y":0,"width":80,"height":80,"label":{"text":"Authorization"}}`, "label-overflow", SeverityWarning},
		{"overlap", cam + `{"type":"rectangle","id":"a","x":0,"y":0,"width":100,"height":100},{"type":"rectangle","id":"b","x":50,"y":50,"width":100,"height":100}`, "overlap", SeverityWarning},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			issues := Lint(mustParse(t, "["+tt.in+"]"))
			if len(issues) != 1 || issues[0].Rule != tt.rule || issues[0].Severity != tt.severity {
				t.Errorf("Lint = %+v, want one %s %s", issues, tt.severity, tt.rule)
			}
		})
	}
}

func TestCompare(t *testing.T) {
	t.Parallel()
	before := mustParse(t, pair)
	if d := Compare(before, Expand(before)); len(d.Added)+len(d.Removed)+len(d.Changed) != 0 {
		t.Errorf("Compare(shorthand, expanded) = %+v, want no difference", d)
	}
	after, err := ApplyUpdates(before, mustParse(t, `[{"id":"b","backgroundColor":"#fff","text":"new"}]`))
	if err != nil {
		t.Fatal(err)
	}
	after = append(after[1:], Element{"type": TypeEllipse, "id": "n"})
	d := Compare(before, after)
	if len(d.Added) != 1 || d.Added[0].ID != "n" || len(d.Removed) != 1 || d.Removed[0].ID != "a" {
		t.Errorf("added %+v, removed %+v", d.Added, d.Removed)
	}
	if i := slices.IndexFunc(d.Changed, func(c Change) bool { return c.ID == "b" }); i < 0 || !slices.Equal(d.Changed[i].Fields, []string{"backgroundColor", "text"}) {
		t.Errorf("changed = %+v", d.Changed)
	}
}
