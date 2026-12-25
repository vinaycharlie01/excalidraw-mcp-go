// Package svg is the adapter of port.Renderer. It draws a diagram the way
// Excalidraw's own SVG export does: the same strokes for the same seed.
package svg

import (
	"bytes"
	"embed"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/domain/diagram"
	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/port"
)

const (
	padding = 10
	// maxCoordinate and maxOutput keep hostile input from producing endless
	// strokes.
	maxCoordinate = 1e6
	maxOutput     = 4 * diagram.MaxInputBytes
)

// Renderer draws SVG documents.
type Renderer struct{}

var _ port.Renderer = Renderer{}

// Render implements port.Renderer.
func (Renderer) Render(els []diagram.Element, embedFonts bool) ([]byte, error) {
	d := drawing{labels: map[string]diagram.Element{}, bounds: emptyBox()}
	full := diagram.Expand(els)
	known := make(map[string]bool, len(full))
	for _, e := range full {
		if err := check(e); err != nil {
			return nil, err
		}
		known[e.ID()] = true
	}
	var texts strings.Builder
	order := make([]diagram.Element, 0, len(full))
	for _, e := range full {
		if e.Type() == diagram.TypeText {
			texts.WriteString(e.Str("text"))
			if c := e.Str("containerId"); known[c] {
				d.labels[c] = e // drawn with its container

				continue
			}
		}
		order = append(order, e)
	}
	for i, e := range order {
		d.element(i, e)
		if d.Len() > maxOutput {
			return nil, fmt.Errorf("the SVG is %w: simplify the diagram or export it as excalidraw", port.ErrTooLarge)
		}
	}
	if d.bounds.empty() {
		return nil, diagram.Invalidf("There is nothing to draw yet: the diagram is empty.")
	}

	return d.document(texts.String(), embedFonts), nil
}

func check(e diagram.Element) error {
	far := func(v float64) bool { return math.Abs(v) > maxCoordinate }
	bad := slices.ContainsFunc(points(e), func(p pt) bool { return far(p[0]) || far(p[1]) })
	for _, key := range []string{"x", "y", "width", "height", "fontSize", "strokeWidth"} {
		if bad || far(e.Num(key, 0)) {
			return diagram.Invalidf("Element %q is too large or too far away to draw; keep positions and sizes below %d.", e.ID(), int(maxCoordinate))
		}
	}

	return nil
}

// box is an area by its corners.
type box struct{ x1, y1, x2, y2 float64 }

func emptyBox() box { return box{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)} }

func (b box) empty() bool { return b.x1 > b.x2 }

func (b box) with(p pt) box {
	return box{min(b.x1, p[0]), min(b.y1, p[1]), max(b.x2, p[0]), max(b.y2, p[1])}
}

type drawing struct {
	bytes.Buffer

	labels map[string]diagram.Element
	bounds box
}

func (d *drawing) printf(format string, args ...any) { fmt.Fprintf(&d.Buffer, format, args...) }

// document wraps the drawn elements. They are in scene coordinates; one group
// moves them into view.
func (d *drawing) document(text string, embedFonts bool) []byte {
	b := d.bounds
	w, h := str(b.x2-b.x1+2*padding), str(b.y2-b.y1+2*padding)
	var out drawing
	out.printf(`<svg version="1.1" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %s %s" width="%s" height="%s">`, w, h, w, h)
	if embedFonts {
		out.printf("%s", fontFaces(text))
	}
	out.printf(`<rect x="0" y="0" width="%s" height="%s" fill="%s"/>`, w, h, background)
	out.printf(`<g transform="translate(%s %s)">`, str(padding-b.x1), str(padding-b.y1))
	out.printf("%s", d.Bytes())
	out.printf(`</g></svg>`)

	return out.Bytes()
}

// esc makes client text safe in SVG content and attributes.
func esc(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s)) // a strings.Builder never fails

	return b.String()
}

func (d *drawing) element(index int, e diagram.Element) {
	area := elementBox(e)
	var sets []drawable
	switch e.Type() {
	case diagram.TypeRectangle, diagram.TypeDiamond, diagram.TypeEllipse:
		sets = shapes(e)
	case diagram.TypeLine, diagram.TypeArrow:
		if sets = shapes(e); len(sets) > 0 {
			area = opsBox(sets[0].outline())
		}
	}
	d.grow(e, area)
	label, hasLabel := d.labels[e.ID()]
	masked := hasLabel && e.IsLinear()
	if masked {
		d.mask(index, e, area, label)
	}
	d.printf(`<g stroke-linecap="round"%s%s`, opacity(e), transform(e, area))
	if masked {
		d.printf(` mask="url(#mask-%d)"`, index)
	}
	d.printf(`>`)
	switch e.Type() {
	case diagram.TypeText:
		d.text(e)
	case diagram.TypeFreedraw:
		d.freedraw(e)
	case diagram.TypeFrame, diagram.TypeImage:
		d.printf(`<rect width="%s" height="%s" rx="8" ry="8" fill="none" stroke="#bbb" stroke-width="2"/>`, str(e.Num("width", 0)), str(e.Num("height", 0)))
	default:
		for _, s := range sets {
			d.strokes(s)
		}
	}
	d.printf(`</g>`)
	if hasLabel {
		a := elementBox(label)
		d.grow(label, a)
		d.printf(`<g%s%s>`, opacity(label), transform(label, a))
		d.text(label)
		d.printf(`</g>`)
	}
}

func opacity(e diagram.Element) string {
	o := e.Num("opacity", 100) / 100
	if o == 1 {
		return ""
	}

	return fmt.Sprintf(` stroke-opacity="%s" fill-opacity="%s"`, str(o), str(o))
}

func transform(e diagram.Element, area box) string {
	s := fmt.Sprintf(` transform="translate(%s %s)`, str(e.Num("x", 0)), str(e.Num("y", 0)))
	if angle := e.Num("angle", 0); angle != 0 {
		s += fmt.Sprintf(` rotate(%s %s %s)`, str(angle*180/math.Pi), str((area.x1+area.x2)/2), str((area.y1+area.y2)/2))
	}

	return s + `"`
}

// elementBox returns the area of e relative to its position.
func elementBox(e diagram.Element) box {
	p := points(e)
	if len(p) == 0 {
		return box{0, 0, e.Num("width", 0), e.Num("height", 0)}
	}
	b := emptyBox()
	for _, q := range p {
		b = b.with(q)
	}

	return b
}

// opsBox returns the exact area of the curves in ops.
func opsBox(ops []op) box {
	b := emptyBox()
	var cur pt
	for _, o := range ops {
		if o.kind != opCurve {
			cur = pt{o.data[0], o.data[1]}

			continue
		}
		p := [4]pt{cur, {o.data[0], o.data[1]}, {o.data[2], o.data[3]}, {o.data[4], o.data[5]}}
		b = b.with(p[0]).with(p[3])
		for axis := range 2 {
			for _, t := range extremes(p[0][axis], p[1][axis], p[2][axis], p[3][axis]) {
				b = b.with(bezierAt(p, t))
			}
		}
		cur = p[3]
	}

	return b
}

func bezierAt(p [4]pt, t float64) (out pt) {
	u := 1 - t
	for i := range out {
		out[i] = u*u*u*p[0][i] + 3*u*u*t*p[1][i] + 3*u*t*t*p[2][i] + t*t*t*p[3][i]
	}

	return out
}

// extremes returns where a cubic bezier turns around on one axis.
func extremes(p0, p1, p2, p3 float64) []float64 {
	a := 3*(p1-p0) - 6*(p2-p1) + 3*(p3-p2)
	b := 6 * ((p2 - p1) - (p1 - p0))
	c := 3 * (p1 - p0)
	var out []float64
	add := func(t float64) {
		if t >= 0 && t <= 1 { // also false for NaN
			out = append(out, t)
		}
	}
	if a == 0 {
		add(-c / b)

		return out
	}
	if root := b*b - 4*a*c; root >= 0 {
		add((-b + math.Sqrt(root)) / (2 * a))
		add((-b - math.Sqrt(root)) / (2 * a))
	}

	return out
}

// grow extends the picture by the rotated corners of an element.
func (d *drawing) grow(e diagram.Element, a box) {
	if a.empty() {
		return
	}
	x, y, angle := e.Num("x", 0), e.Num("y", 0), e.Num("angle", 0)*180/math.Pi
	center := pt{(a.x1 + a.x2) / 2, (a.y1 + a.y2) / 2}
	corners := []pt{{a.x1, a.y1}, {a.x2, a.y1}, {a.x2, a.y2}, {a.x1, a.y2}}
	if t := e.Type(); angle != 0 && (t == diagram.TypeDiamond || t == diagram.TypeEllipse) {
		corners = []pt{{center[0], a.y1}, {a.x2, center[1]}, {center[0], a.y2}, {a.x1, center[1]}}
		if t == diagram.TypeEllipse {
			sin, cos := math.Sincos(angle * math.Pi / 180)
			w, h := (a.x2-a.x1)/2, (a.y2-a.y1)/2
			rx, ry := math.Hypot(w*cos, h*sin), math.Hypot(h*cos, w*sin)
			corners, angle = []pt{{center[0] - rx, center[1] - ry}, {center[0] + rx, center[1] + ry}}, 0
		}
	}
	for _, c := range corners {
		if angle != 0 {
			c = rotateAround(c, center, angle)
		}
		d.bounds = d.bounds.with(pt{c[0] + x, c[1] + y})
	}
}

// mask leaves the line out behind its label.
func (d *drawing) mask(index int, e diagram.Element, a box, label diagram.Element) {
	const margin = 100
	d.printf(`<mask id="mask-%d" maskUnits="userSpaceOnUse" x="%[2]s" y="%[3]s" width="%[4]s" height="%[5]s"><rect x="%[2]s" y="%[3]s" width="%[4]s" height="%[5]s" fill="#fff"/>`,
		index, str(a.x1-margin), str(a.y1-margin), str(a.x2-a.x1+2*margin), str(a.y2-a.y1+2*margin))
	d.printf(`<rect x="%s" y="%s" width="%s" height="%s" fill="#000"/></mask>`,
		str(label.Num("x", 0)-e.Num("x", 0)), str(label.Num("y", 0)-e.Num("y", 0)), str(label.Num("width", 0)), str(label.Num("height", 0)))
}

func (d *drawing) strokes(s drawable) {
	for _, set := range s.sets {
		if len(set.ops) == 0 {
			continue
		}
		d.printf(`<path d="%s"`, pathData(set.ops))
		switch set.kind {
		case setPath:
			d.printf(` stroke="%s" stroke-width="%s" fill="none"`, esc(s.o.stroke), str(s.o.strokeWidth))
			if len(s.o.dash) == 2 {
				d.printf(` stroke-dasharray="%s %s"`, str(s.o.dash[0]), str(s.o.dash[1]))
			}
		case setFill:
			d.printf(` stroke="none" stroke-width="0" fill="%s"`, esc(s.o.fill))
			if s.evenOdd {
				d.printf(` fill-rule="evenodd"`)
			}
		case setSketch:
			d.printf(` stroke="%s" stroke-width="%s" fill="none"`, esc(s.o.fill), str(s.o.fillWeight))
		}
		d.printf(`/>`)
	}
}

// freedraw draws a pen stroke with an even width; Excalidraw varies it with
// the speed of the pen.
func (d *drawing) freedraw(e diagram.Element) {
	p := points(e)
	if len(p) == 0 {
		return
	}
	ops := make([]op, 0, len(p)+1)
	ops = append(ops, op{opMove, p[0][:]})
	for i := range p {
		ops = append(ops, op{opLine, p[i][:]})
	}
	d.printf(`<path d="%s" fill="none" stroke="%s" stroke-width="%s" stroke-linejoin="round"/>`,
		pathData(ops), esc(e.Str("strokeColor")), str(e.Num("strokeWidth", 2)*2))
}

// metrics is what Excalidraw knows about a font family.
type metrics struct {
	family                      string
	unitsPerEm, ascent, descent float64
}

const excalifont = 5

var fonts = map[int]metrics{
	1:          {"Virgil, Segoe UI Emoji", 1000, 886, -374},
	2:          {"Helvetica, Segoe UI Emoji", 2048, 1577, -471},
	3:          {"Cascadia, Segoe UI Emoji", 2048, 1900, -480},
	excalifont: {"Excalifont, Xiaolai, Segoe UI Emoji", 1000, 886, -374},
	6:          {"Nunito, Segoe UI Emoji", 1000, 1011, -353},
	7:          {"Lilita One, Segoe UI Emoji", 1000, 923, -220},
	8:          {"Comic Shanns, Segoe UI Emoji", 1000, 750, -250},
	9:          {"Liberation Sans, Segoe UI Emoji", 2048, 1854, -434},
}

func (d *drawing) text(e diagram.Element) {
	size := e.Num("fontSize", 20)
	line := size * e.Num("lineHeight", 1.25)
	m, ok := fonts[int(e.Num("fontFamily", excalifont))]
	if !ok {
		m = fonts[excalifont]
	}
	em := size / m.unitsPerEm
	baseline := em*m.ascent + (line-em*m.ascent+em*m.descent)/2
	content := e.Str("text")
	x, anchor, direction := 0.0, "start", "ltr"
	if isRTL(content) {
		anchor, direction = "end", "rtl"
	}
	switch e.Str("textAlign") {
	case "center":
		x, anchor = e.Num("width", 0)/2, "middle"
	case "right":
		x, anchor = e.Num("width", 0), "end"
	}
	i := 0
	for s := range strings.SplitSeq(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		d.printf(`<text x="%s" y="%s" font-family="%s" font-size="%spx" fill="%s" text-anchor="%s" style="white-space: pre;" direction="%s" dominant-baseline="alphabetic">%s</text>`,
			str(x), str(float64(i)*line+baseline), m.family, str(size), esc(e.Str("strokeColor")), anchor, direction, esc(s))
		i++
	}
}

// isRTL reports whether the first letter belongs to a right-to-left script.
func isRTL(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) {
			return unicode.In(r, unicode.Hebrew, unicode.Arabic, unicode.Syriac, unicode.Thaana)
		}
	}

	return false
}

// fontFiles holds Excalifont, split by script like Excalidraw ships it.
//
//go:embed fonts/*.woff2
var fontFiles embed.FS

var fontRanges = []struct{ file, css string }{
	{"latin", "U+20-7e,U+a0-a3,U+a5-a6,U+a8-ab,U+ad-b1,U+b4,U+b6-b8,U+ba-ff,U+131,U+152-153,U+2bc,U+2c6,U+2da,U+2dc,U+304,U+308,U+2013-2014,U+2018-201a,U+201c-201e,U+2020,U+2022,U+2024-2026,U+2030,U+2039-203a,U+20ac,U+2122,U+2212"},
	{"latin-ext", "U+100-130,U+132-137,U+139-149,U+14c-151,U+154-17e,U+192,U+1fc-1ff,U+218-21b,U+237,U+1e80-1e85,U+1ef2-1ef3,U+2113"},
	{"cyrillic", "U+400-45f,U+490-491,U+2116"},
	{"greek", "U+37e,U+384-38a,U+38c,U+38e-393,U+395-3a1,U+3a3-3a8,U+3aa-3cf,U+3d7"},
}

// fontFaces embeds the parts of Excalifont that text needs, so the image looks
// the same where the font is not installed.
func fontFaces(text string) string {
	need := map[string]bool{}
	for _, r := range text {
		switch {
		case r >= 0x400 && r < 0x500:
			need["cyrillic"] = true
		case r >= 0x370 && r < 0x400:
			need["greek"] = true
		case r >= 0x100 && r < 0x250, r >= 0x1e80 && r < 0x1f00:
			need["latin-ext"] = true
		default:
			need["latin"] = true
		}
	}
	var b strings.Builder
	b.WriteString(`<defs><style>`)
	for _, f := range fontRanges {
		if !need[f.file] {
			continue
		}
		data, err := fontFiles.ReadFile("fonts/" + f.file + ".woff2")
		if err != nil {
			continue // the image still works with a fallback font
		}
		fmt.Fprintf(&b, `@font-face{font-family:Excalifont;src:url(data:font/woff2;base64,%s);unicode-range:%s}`, base64.StdEncoding.EncodeToString(data), f.css)
	}
	b.WriteString(`</style></defs>`)

	return b.String()
}
