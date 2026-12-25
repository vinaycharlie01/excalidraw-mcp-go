package svg

import (
	"math"

	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/domain/diagram"
)

// This file ports Excalidraw 0.18's shape generator: which strokes an element
// is made of.

const (
	background  = "#ffffff"
	loopGap     = 8 // ends this close make a line a closed shape
	elbowRadius = 16
	cartoonist  = 2 // the roughest style; below it corners stay in place
)

func isTransparent(color string) bool {
	return color == "" || color == "transparent" ||
		(len(color) == 5 && color[4] == '0') || (len(color) == 9 && color[7:] == "00")
}

func isLoop(p []pt) bool {
	return len(p) >= 3 && math.Sqrt(distSq(p[0], p[len(p)-1])) <= loopGap
}

func points(e diagram.Element) []pt {
	in := e.Points()
	out := make([]pt, 0, len(in))
	for _, p := range in {
		out = append(out, pt{p.X, p.Y})
	}

	return out
}

func roundness(e diagram.Element) (typ float64, ok bool) {
	r, ok := e["roundness"].(map[string]any)
	typ, _ = r["type"].(float64)

	return typ, ok
}

// roughness makes small shapes less rough, so they stay recognizable.
func roughness(e diagram.Element) float64 {
	r, w, h := e.Num("roughness", 1), e.Num("width", 0), e.Num("height", 0)
	large, small := max(w, h), min(w, h)
	_, round := roundness(e)
	switch {
	case small >= 20 && large >= 50,
		small >= 15 && round && e.Type() != diagram.TypeEllipse && e.Type() != diagram.TypeArrow,
		e.IsLinear() && large >= 50:
		return r
	case large < 10:
		return min(r/3, 2.5)
	}

	return min(r/2, 2.5)
}

func dotted(width float64) []float64 { return []float64{1.5, 6 + width} }

func shapeOptions(e diagram.Element, continuous bool) options {
	width := e.Num("strokeWidth", 2)
	o := options{
		seed: int32(int64(e.Num("seed", 1))), roughness: roughness(e), curveFitting: 0.95, //nolint:gosec // wraps like ToInt32
		stroke: e.Str("strokeColor"), strokeWidth: width, fillWeight: width / 2, hachureGap: width * 4,
		preserveVertices: continuous || e.Num("roughness", 1) < cartoonist,
	}
	if o.seed == 0 {
		o.seed = 1
	}
	if style := e.Str("strokeStyle"); style != "solid" {
		// A second stroke would fill the gaps of the first.
		o.disableMultiStroke = true
		o.strokeWidth += 0.5
		if style == "dashed" {
			o.dash = []float64{8, 8 + width}
		} else {
			o.dash = dotted(width)
		}
	}
	if e.IsShape() || (e.Type() == diagram.TypeLine && isLoop(points(e))) {
		o.fillStyle = e.Str("fillStyle")
		if bg := e.Str("backgroundColor"); !isTransparent(bg) {
			o.fill = bg
		}
	}
	if e.Type() == diagram.TypeEllipse {
		o.curveFitting = 1
	}

	return o
}

// cornerRadius returns the radius for a side of length x.
func cornerRadius(e diagram.Element, x float64) float64 {
	const proportional, adaptive = 0.25, 3
	typ, ok := roundness(e)
	if !ok {
		return 0
	}
	if typ != adaptive {
		return x * proportional
	}
	r, _ := e["roundness"].(map[string]any)
	limit, ok := r["value"].(float64)
	if !ok {
		limit = 32
	}

	return min(x*proportional, limit)
}

// shapes returns the strokes of e relative to its position.
func shapes(e diagram.Element) []drawable {
	w, h := e.Num("width", 0), e.Num("height", 0)
	_, round := roundness(e)
	switch e.Type() {
	case diagram.TypeRectangle:
		if !round {
			return []drawable{roughRectangle(w, h, shapeOptions(e, false))}
		}
		r := cornerRadius(e, min(w, h))

		return []drawable{roughPath([]pathSegment{
			moveTo(r, 0),
			lineTo(w-r, 0), quadTo(pt{w - r, 0}, w, 0, w, r),
			lineTo(w, h-r), quadTo(pt{w, h - r}, w, h, w-r, h),
			lineTo(r, h), quadTo(pt{r, h}, 0, h, 0, h-r),
			lineTo(0, r), quadTo(pt{0, r}, 0, 0, r, 0),
		}, shapeOptions(e, true))}
	case diagram.TypeDiamond:
		return []drawable{diamond(e, w, h, round)}
	case diagram.TypeEllipse:
		return []drawable{roughEllipse(pt{w / 2, h / 2}, w, h, shapeOptions(e, false))}
	case diagram.TypeLine, diagram.TypeArrow:
		return linear(e, points(e), round)
	}

	return nil
}

func diamond(e diagram.Element, w, h float64, round bool) drawable {
	midX, midY := math.Floor(w/2)+1, math.Floor(h/2)+1
	if !round {
		return roughPolygon([]pt{{midX, 0}, {w, midY}, {midX, h}, {0, midY}}, shapeOptions(e, false), true)
	}
	v, u := cornerRadius(e, midX), cornerRadius(e, midY)

	return roughPath([]pathSegment{
		moveTo(midX+v, u), lineTo(w-v, midY-u),
		curveTo(w, midY, w, midY, w-v, midY+u), lineTo(midX+v, h-u),
		curveTo(midX, h, midX, h, midX-v, h-u), lineTo(v, midY+u),
		curveTo(0, midY, 0, midY, v, midY-u), lineTo(midX-v, u),
		curveTo(midX, 0, midX, 0, midX+v, u),
	}, shapeOptions(e, true))
}

func linear(e diagram.Element, p []pt, round bool) []drawable {
	if len(p) < 2 {
		return nil
	}
	o := shapeOptions(e, false)
	var out []drawable
	switch elbowed, _ := e["elbowed"].(bool); {
	case elbowed:
		out = append(out, roughPath(elbowPath(p), shapeOptions(e, true)))
	case round:
		out = append(out, roughCurve(p, o))
	case o.fill != "":
		out = append(out, roughPolygon(p, o, true))
	default:
		out = append(out, roughLinearPath(p, o))
	}
	if e.Type() != diagram.TypeArrow {
		return out
	}
	body := out[0].outline()
	// Both heads share o: what the first one changes carries over, as in
	// the original.
	for _, end := range []bool{false, true} {
		key := "startArrowhead"
		if end {
			key = "endArrowhead"
		}
		if kind := e.Str(key); kind != "" {
			out = append(out, arrowhead(e, kind, body, p, end, &o)...)
		}
	}

	return out
}

// elbowPath rounds the corners of an elbow arrow.
func elbowPath(p []pt) []pathSegment {
	toward := func(from, to pt, d float64) pt {
		if math.Abs(to[0]-from[0]) > math.Abs(to[1]-from[1]) {
			return pt{from[0] + math.Copysign(d, to[0]-from[0]), from[1]}
		}

		return pt{from[0], from[1] + math.Copysign(d, to[1]-from[1])}
	}
	path := []pathSegment{moveTo(p[0][0], p[0][1])}
	for i := 1; i < len(p)-1; i++ {
		prev, cur, next := p[i-1], p[i], p[i+1]
		r := min(elbowRadius, math.Sqrt(distSq(cur, next))/2, math.Sqrt(distSq(cur, prev))/2)
		a, b := toward(cur, prev, r), toward(cur, next, r)
		path = append(path, lineTo(a[0], a[1]), quadTo(a, cur[0], cur[1], b[0], b[1]))
	}
	last := p[len(p)-1]

	return append(path, lineTo(last[0], last[1]))
}

func headSize(kind string) (size, angle, share float64) {
	size, angle, share = 15, 25, 0.5
	switch kind {
	case "arrow":
		size, angle = 25, 20
	case "bar":
		angle = 90
	case "diamond", "diamond_outline":
		size, share = 12, 0.25
	case "crowfoot_many", "crowfoot_one", "crowfoot_one_or_many":
		size = 20
	}

	return size, angle, share
}

func rotateAround(p, c pt, degrees float64) pt {
	sin, cos := math.Sincos(degrees * math.Pi / 180)
	x, y := p[0]-c[0], p[1]-c[1]

	return pt{x*cos - y*sin + c[0], x*sin + y*cos + c[1]}
}

// headFrame returns the tip of the arrow and the point back along the drawn
// stroke where its head starts.
func headFrame(body []op, p []pt, end bool, size, share float64) (tip, back pt, ok bool) {
	i := 1
	near, far := p[0], p[1]
	if end {
		i, near, far = len(body)-1, p[len(p)-1], p[len(p)-2]
	}
	if len(body) < 2 || body[i].kind != opCurve {
		return tip, back, false
	}
	d, prev := body[i].data, body[i-1].data
	p0 := pt{prev[len(prev)-2], prev[len(prev)-1]}
	p1, p2, p3 := pt{d[0], d[1]}, pt{d[2], d[3]}, pt{d[4], d[5]}
	inner := bezierAt([4]pt{p0, p1, p2, p3}, 0.7)
	tip = p0
	if end {
		tip = p3
	}
	length := math.Sqrt(distSq(tip, inner))
	if length == 0 {
		return tip, back, false
	}
	size = min(size, math.Sqrt(distSq(near, far))*share)

	return tip, pt{tip[0] - (tip[0]-inner[0])/length*size, tip[1] - (tip[1]-inner[1])/length*size}, true
}

func arrowhead(e diagram.Element, kind string, body []op, p []pt, end bool, o *options) []drawable {
	size, angle, share := headSize(kind)
	tip, back, ok := headFrame(body, p, end, size, share)
	if !ok {
		return nil
	}
	size = math.Sqrt(distSq(tip, back))
	a, b := rotateAround(back, tip, -angle), rotateAround(back, tip, angle)
	filled := func(limit float64) options {
		o.dash = nil
		f := *o
		f.fill, f.fillStyle, f.roughness = e.Str("strokeColor"), "solid", min(limit, o.roughness)
		if len(kind) > 8 && kind[len(kind)-8:] == "_outline" {
			f.fill = background
		}

		return f
	}
	crow := func() (pt, pt) { return rotateAround(tip, back, -angle), rotateAround(tip, back, angle) }
	switch kind {
	case "dot", "circle", "circle_outline":
		d := size + e.Num("strokeWidth", 2) - 2

		return []drawable{roughEllipse(tip, d, d, filled(0.5))}
	case "triangle", "triangle_outline":
		return []drawable{roughPolygon([]pt{tip, a, b, tip}, filled(1), true)}
	case "diamond", "diamond_outline":
		neighbor := p[1]
		if end {
			neighbor = p[len(p)-2]
		}
		dir := math.Atan2(neighbor[1]-tip[1], neighbor[0]-tip[0])
		opposite := pt{tip[0] + 2*size*math.Cos(dir), tip[1] + 2*size*math.Sin(dir)}

		return []drawable{roughPolygon([]pt{tip, a, opposite, b, tip}, filled(1), true)}
	case "crowfoot_one":
		return []drawable{roughLine(a, b, *o)}
	}
	o.dash = nil
	if e.Str("strokeStyle") == "dotted" {
		d := dotted(e.Num("strokeWidth", 2) - 1)
		o.dash = []float64{d[0], d[1] - 1}
	}
	o.roughness = min(1, o.roughness)
	if kind != "crowfoot_many" && kind != "crowfoot_one_or_many" {
		return []drawable{roughLine(a, tip, *o), roughLine(b, tip, *o)}
	}
	c, d := crow()
	heads := []drawable{roughLine(c, back, *o), roughLine(d, back, *o)}
	if kind == "crowfoot_one_or_many" {
		heads = append(heads, roughLine(a, b, *o))
	}

	return heads
}
