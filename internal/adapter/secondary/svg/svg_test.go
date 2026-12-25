package svg

import (
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/domain/diagram"
)

func TestRender(t *testing.T) {
	t.Parallel()
	els, err := diagram.Parse(`[
		{"type":"cameraUpdate","x":0,"y":0,"width":400,"height":300},
		{"type":"rectangle","id":"a","x":0,"y":0,"width":100,"height":60,"backgroundColor":"\"/><script>alert(1)</script>","label":{"text":"<b>&\"x\""}},
		{"type":"diamond","id":"d","x":0,"y":100,"width":100,"height":60,"strokeStyle":"dashed"},
		{"type":"ellipse","id":"e","x":200,"y":100,"width":100,"height":60,"opacity":40},
		{"type":"arrow","id":"r","x":100,"y":30,"points":[[0,0],[50,20],[100,0]],"startArrowhead":"dot","endArrowhead":"triangle","label":{"text":"go"}},
		{"type":"text","id":"t","x":10,"y":200,"text":"two\nlines"}]`)
	if err != nil {
		t.Fatal(err)
	}
	out, err := Renderer{}.Render(els, true)
	if err != nil {
		t.Fatal(err)
	}
	if s := string(out); strings.Contains(s, "<script") || strings.Contains(s, "<b>") {
		t.Errorf("markup in the input reached the image:\n%s", s)
	}
	dec, text := xml.NewDecoder(strings.NewReader(string(out))), ""
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("not well-formed XML: %v", err)
		}
		if c, ok := tok.(xml.CharData); ok {
			text += string(c) + "|"
		}
	}
	for _, want := range []string{`<b>&"x"`, "go", "two", "lines"} {
		if !strings.Contains(text, want) {
			t.Errorf("text %q is missing in %q", want, text)
		}
	}
	if _, err := (Renderer{}).Render(nil, false); err == nil {
		t.Error("an empty diagram was rendered")
	}
}
