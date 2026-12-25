// Package svg is the adapter of port.Renderer: a plain SVG drawing of a
// diagram. Shapes have clean outlines; the sketchy look needs Excalidraw.
package svg

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/domain/diagram"
	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/port"
)

const (
	padding    = 20
	fontFamily = "Excalifont, Virgil, 'Segoe Print', 'Comic Sans MS', cursive"
	// baseline is where text sits inside its line box, from Excalifont's
	// ascent and descent.
	baseline = 0.88
	headSize = 14
)

// Renderer draws SVG documents.
type Renderer struct{}

var _ port.Renderer = Renderer{}

// Render implements port.Renderer.
func (Renderer) Render(els []diagram.Element) ([]byte, error) {
	full := diagram.Expand(els)
	b, ok := diagram.SceneBounds(full)
	if !ok {
		return nil, diagram.Invalidf("the diagram has nothing to draw")
	}
	w := writer{}
	w.printf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="%s %s %s %s" width="%s" height="%s">`,
		num(b.X-padding), num(b.Y-padding), num(b.Width+2*padding), num(b.Height+2*padding),
		num(b.Width+2*padding), num(b.Height+2*padding))
	w.printf(`<rect x="%s" y="%s" width="%s" height="%s" fill="#ffffff"/>`,
		num(b.X-padding), num(b.Y-padding), num(b.Width+2*padding), num(b.Height+2*padding))
	labels := map[string]diagram.Bounds{}
	for _, e := range full {
		if c := e.Str("containerId"); c != "" {
			labels[c] = e.Bounds()
		}
	}
	for _, e := range full {
		w.element(e, labels)
	}
	w.printf(`</svg>`)

	return w.Bytes(), nil
}

type writer struct{ bytes.Buffer }

func (w *writer) printf(format string, args ...any) { fmt.Fprintf(&w.Buffer, format, args...) }

func num(v float64) string { return strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64) }

// esc makes client text safe in SVG content and attributes.
func esc(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s)) // a strings.Builder never fails

	return b.String()
}

func color(s string) string {
	if s == "" || s == "transparent" {
		return "none"
	}

	return s
}

func (w *writer) element(e diagram.Element, labels map[string]diagram.Bounds) {
	x, y, width, height := e.Num("x", 0), e.Num("y", 0), e.Num("width", 0), e.Num("height", 0)
	w.printf(`<g opacity="%s"`, num(e.Num("opacity", 100)/100))
	if angle := e.Num("angle", 0); angle != 0 {
		w.printf(` transform="rotate(%s %s %s)"`, num(angle*180/math.Pi), num(x+width/2), num(y+height/2))
	}
	w.printf(`>`)
	switch e.Type() {
	case diagram.TypeRectangle:
		radius := 0.0
		if _, round := e["roundness"].(map[string]any); round {
			radius = min(min(width, height)*0.25, 32)
		}
		w.printf(`<rect x="%s" y="%s" width="%s" height="%s" rx="%s"%s/>`, num(x), num(y), num(width), num(height), num(radius), paint(e))
	case diagram.TypeEllipse:
		w.printf(`<ellipse cx="%s" cy="%s" rx="%s" ry="%s"%s/>`, num(x+width/2), num(y+height/2), num(width/2), num(height/2), paint(e))
	case diagram.TypeDiamond:
		w.printf(`<path d="M%s %sL%s %sL%s %sL%s %sZ"%s/>`,
			num(x+width/2), num(y), num(x+width), num(y+height/2), num(x+width/2), num(y+height), num(x), num(y+height/2), paint(e))
	case diagram.TypeText:
		w.text(e)
	case diagram.TypeArrow, diagram.TypeLine, diagram.TypeFreedraw:
		w.linear(e, labels)
	case diagram.TypeFrame, diagram.TypeImage:
		w.printf(`<rect x="%s" y="%s" width="%s" height="%s" fill="none" stroke="#bbbbbb"/>`, num(x), num(y), num(width), num(height))
	}
	w.printf(`</g>`)
}

func paint(e diagram.Element) string {
	return fmt.Sprintf(` fill="%s"%s`, esc(color(e.Str("backgroundColor"))), stroke(e))
}

func stroke(e diagram.Element) string {
	width := e.Num("strokeWidth", 2)
	s := fmt.Sprintf(` stroke="%s" stroke-width="%s"`, esc(color(e.Str("strokeColor"))), num(width))
	switch e.Str("strokeStyle") {
	case "dashed":
		s += fmt.Sprintf(` stroke-dasharray="8 %s"`, num(8+width))
	case "dotted":
		s += fmt.Sprintf(` stroke-dasharray="1.5 %s"`, num(6+width))
	}

	return s
}

func (w *writer) text(e diagram.Element) {
	size := e.Num("fontSize", 20)
	line := size * e.Num("lineHeight", 1.25)
	x, anchor := e.Num("x", 0), "start"
	switch e.Str("textAlign") {
	case "center":
		x, anchor = x+e.Num("width", 0)/2, "middle"
	case "right":
		x, anchor = x+e.Num("width", 0), "end"
	}
	w.printf(`<text font-family="%s" font-size="%s" fill="%s" text-anchor="%s">`, esc(fontFamily), num(size), esc(color(e.Str("strokeColor"))), anchor)
	for i, s := range strings.Split(e.Str("text"), "\n") {
		y := e.Num("y", 0) + float64(i)*line + (line-size)/2 + size*baseline
		w.printf(`<tspan x="%s" y="%s" xml:space="preserve">%s</tspan>`, num(x), num(y), esc(s))
	}
	w.printf(`</text>`)
}

func (w *writer) linear(e diagram.Element, labels map[string]diagram.Bounds) {
	pts := e.Points()
	if len(pts) < 2 {
		return
	}
	for i := range pts {
		pts[i].X += e.Num("x", 0)
		pts[i].Y += e.Num("y", 0)
	}
	fill := "none"
	if closed := pts[0] == pts[len(pts)-1]; closed && e.Type() == diagram.TypeLine {
		fill = color(e.Str("backgroundColor"))
	}
	w.printf(`<path d="%s" fill="%s"%s stroke-linecap="round" stroke-linejoin="round"/>`, path(e, pts), esc(fill), stroke(e))
	w.arrowhead(e, e.Str("startArrowhead"), pts[1], pts[0])
	w.arrowhead(e, e.Str("endArrowhead"), pts[len(pts)-2], pts[len(pts)-1])
	// The label breaks the line, as in the editor.
	if b, ok := labels[e.ID()]; ok {
		w.printf(`<rect x="%s" y="%s" width="%s" height="%s" fill="#ffffff"/>`, num(b.X-4), num(b.Y), num(b.Width+8), num(b.Height))
	}
}

// path joins the points, through a smooth Catmull-Rom curve when the element
// has round corners.
func path(e diagram.Element, pts []diagram.Point) string {
	var b strings.Builder
	fmt.Fprintf(&b, "M%s %s", num(pts[0].X), num(pts[0].Y))
	_, round := e["roundness"].(map[string]any)
	for i := 1; i < len(pts); i++ {
		p1, p2 := pts[i-1], pts[i]
		if !round || len(pts) < 3 {
			fmt.Fprintf(&b, "L%s %s", num(p2.X), num(p2.Y))

			continue
		}
		p0, p3 := pts[max(i-2, 0)], pts[min(i+1, len(pts)-1)]
		fmt.Fprintf(&b, "C%s %s %s %s %s %s",
			num(p1.X+(p2.X-p0.X)/6), num(p1.Y+(p2.Y-p0.Y)/6),
			num(p2.X-(p3.X-p1.X)/6), num(p2.Y-(p3.Y-p1.Y)/6), num(p2.X), num(p2.Y))
	}

	return b.String()
}

func (w *writer) arrowhead(e diagram.Element, kind string, from, tip diagram.Point) {
	length := math.Hypot(tip.X-from.X, tip.Y-from.Y)
	if kind == "" || length == 0 {
		return
	}
	size := min(headSize, length/2)
	ux, uy := (tip.X-from.X)/length, (tip.Y-from.Y)/length
	// at returns a point back along the line and to its side.
	at := func(back, side float64) string {
		return num(tip.X-ux*back-uy*side) + " " + num(tip.Y-uy*back+ux*side)
	}
	c := esc(color(e.Str("strokeColor")))
	sw := num(e.Num("strokeWidth", 2))
	switch kind {
	case "bar":
		w.printf(`<path d="M%sL%s" fill="none" stroke="%s" stroke-width="%s"/>`, at(0, size/2), at(0, -size/2), c, sw)
	case "dot", "circle":
		w.printf(`<circle cx="%s" cy="%s" r="%s" fill="%s"/>`, num(tip.X), num(tip.Y), num(size/3), c)
	case "triangle":
		w.printf(`<path d="M%sL%sL%sZ" fill="%s"/>`, at(0, 0), at(size, size/2), at(size, -size/2), c)
	default:
		w.printf(`<path d="M%sL%sL%s" fill="none" stroke="%s" stroke-width="%s" stroke-linecap="round"/>`,
			at(size, size/2), at(0, 0), at(size, -size/2), c, sw)
	}
}
