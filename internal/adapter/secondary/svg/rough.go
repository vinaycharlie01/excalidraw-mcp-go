package svg

import (
	"math"
	"slices"
	"strconv"
	"strings"
)

// This file ports the parts of rough.js 4.6.4 that Excalidraw uses to give
// shapes their hand-drawn look. The order in which random numbers are drawn is
// part of the algorithm: with the same seed both implementations produce the
// same strokes, so statements must not be reordered.

const (
	maxRandomnessOffset = 2.0
	curveStepCount      = 9.0
	fillRoughnessGain   = 0.8
	hachureAngle        = -41.0
	// maxHachureLines bounds the strokes of one pattern fill. A shape that
	// would need more is filled solid.
	maxHachureLines = 20_000
)

type pt = [2]float64

// random is the Lehmer generator of rough.js.
type random struct{ seed int32 }

func (r *random) next() float64 {
	r.seed *= 48271 // wraps like Math.imul

	return float64(r.seed&math.MaxInt32) / (1 << 31)
}

// options are the drawing options of one shape.
type options struct {
	seed               int32
	roughness          float64
	curveFitting       float64
	disableMultiStroke bool
	preserveVertices   bool

	stroke      string // "" draws no outline
	strokeWidth float64
	dash        []float64

	fill       string // "" fills nothing
	fillStyle  string
	fillWeight float64
	hachureGap float64
	angle      float64 // of the hachure, in degrees

	rng *random
}

// begin returns the options for one generator call, which starts a new random
// sequence. Copies made later share that sequence.
func (o options) begin() *options {
	o.rng = &random{seed: o.seed}
	o.angle = hachureAngle

	return &o
}

func (o *options) offset(lo, hi, gain float64) float64 {
	return o.roughness * gain * (o.rng.next()*(hi-lo) + lo)
}

func (o *options) jitter(x float64) float64 { return o.offset(-x, x, 1) }

// solidFill returns the options for filling along a stroked path.
func (o *options) solidFill() *options {
	f := *o
	f.disableMultiStroke = true
	if f.roughness != 0 {
		f.roughness += fillRoughnessGain
	}

	return &f
}

type opKind byte

const (
	opMove  opKind = 'M'
	opLine  opKind = 'L'
	opCurve opKind = 'C'
)

type op struct {
	kind opKind
	data []float64
}

type setKind int

const (
	setPath   setKind = iota // the outline
	setFill                  // a filled area
	setSketch                // a fill made of strokes
)

type opSet struct {
	kind setKind
	ops  []op
}

// drawable is what one generator call produces.
type drawable struct {
	sets    []opSet
	o       *options
	evenOdd bool
}

// outline returns the ops of the outline.
func (d drawable) outline() []op {
	for _, s := range d.sets {
		if s.kind == setPath {
			return s.ops
		}
	}
	if len(d.sets) == 0 {
		return nil
	}

	return d.sets[0].ops
}

// --- generators ---

func (o *options) result(fill func() opSet, outline []op, evenOdd bool) drawable {
	d := drawable{o: o, evenOdd: evenOdd}
	if o.fill != "" && fill != nil {
		d.sets = append(d.sets, fill())
	}
	if o.stroke != "" {
		d.sets = append(d.sets, opSet{setPath, outline})
	}

	return d
}

func roughLine(a, b pt, opts options) drawable {
	o := opts.begin()

	return o.result(nil, o.doubleLine(a, b, o.disableMultiStroke), false)
}

func roughLinearPath(points []pt, opts options) drawable {
	o := opts.begin()

	return o.result(nil, o.linearPath(points, false), false)
}

func roughPolygon(points []pt, opts options, evenOdd bool) drawable {
	o := opts.begin()
	outline := o.linearPath(points, true)

	return o.result(func() opSet { return o.fillPolygon(points) }, outline, evenOdd)
}

func roughRectangle(w, h float64, opts options) drawable {
	return roughPolygon([]pt{{0, 0}, {w, 0}, {w, h}, {0, h}}, opts, false)
}

func roughEllipse(center pt, w, h float64, opts options) drawable {
	o := opts.begin()
	psq := math.Sqrt(math.Pi * 2 * math.Sqrt((w/2*(w/2)+h/2*(h/2))/2))
	increment := math.Pi * 2 / math.Ceil(max(curveStepCount, curveStepCount/math.Sqrt(200)*psq))
	rx, ry := math.Abs(w/2), math.Abs(h/2)
	rx += o.jitter(rx * (1 - o.curveFitting))
	ry += o.jitter(ry * (1 - o.curveFitting))
	outline, core := o.ellipse(center, rx, ry, increment)

	return o.result(func() opSet {
		if o.isPattern() {
			return o.patternFill([][]pt{core})
		}
		ops, _ := o.ellipse(center, rx, ry, increment)

		return opSet{setFill, ops}
	}, outline, false)
}

func roughCurve(points []pt, opts options) drawable {
	o := opts.begin()
	outline := o.curve(points)
	if len(points) < 3 {
		return o.result(nil, outline, true)
	}

	return o.result(func() opSet {
		if o.isPattern() {
			poly := pointsOnBezier(curveToBezier(points), 10)

			return o.patternFill([][]pt{simplify(poly, (1+o.roughness)/2)})
		}

		return opSet{setFill, merged(o.solidFill().curve(points))}
	}, outline, true)
}

// pathSegment is an absolute SVG path command: M and L with one point, C with
// three.
type pathSegment struct {
	kind opKind
	p    [3]pt
}

func moveTo(x, y float64) pathSegment { return pathSegment{opMove, [3]pt{{x, y}}} }
func lineTo(x, y float64) pathSegment { return pathSegment{opLine, [3]pt{{x, y}}} }

func curveTo(x1, y1, x2, y2, x, y float64) pathSegment {
	return pathSegment{opCurve, [3]pt{{x1, y1}, {x2, y2}, {x, y}}}
}

// quadTo is the cubic form of the quadratic curve from -> (x, y).
func quadTo(from pt, x1, y1, x, y float64) pathSegment {
	return curveTo(from[0]+2*(x1-from[0])/3, from[1]+2*(y1-from[1])/3, x+2*(x1-x)/3, y+2*(y1-y)/3, x, y)
}

func roughPath(path []pathSegment, opts options) drawable {
	o := opts.begin()
	outline := o.path(path)

	return o.result(func() opSet {
		if o.isPattern() {
			return o.patternFill([][]pt{simplify(pointsOnPath(path), (1+o.roughness)/2)})
		}

		return opSet{setFill, merged(o.solidFill().path(path))}
	}, outline, false)
}

// merged drops all but the first move, so the strokes enclose one area.
func merged(ops []op) []op {
	out := ops[:0:0]
	for i, p := range ops {
		if i == 0 || p.kind != opMove {
			out = append(out, p)
		}
	}

	return out
}

// --- strokes ---

func (o *options) doubleLine(a, b pt, single bool) []op {
	ops := o.line(a, b, false)
	if single {
		return ops
	}

	return append(ops, o.line(a, b, true)...)
}

func (o *options) line(a, b pt, overlay bool) []op {
	dx, dy := b[0]-a[0], b[1]-a[1]
	lengthSq := dx*dx + dy*dy
	length := math.Sqrt(lengthSq)
	gain := 1.0
	switch {
	case length < 200:
	case length > 500:
		gain = 0.4
	default:
		gain = -0.0016668*length + 1.233334
	}
	offset := maxRandomnessOffset
	if offset*offset*100 > lengthSq {
		offset = length / 10
	}
	diverge := 0.2 + o.rng.next()*0.2
	bowX, bowY := maxRandomnessOffset*dy/200, maxRandomnessOffset*(a[0]-b[0])/200
	bowX = o.offset(-bowX, bowX, gain)
	bowY = o.offset(-bowY, bowY, gain)
	if overlay {
		offset /= 2
	}
	rnd := func() float64 { return o.offset(-offset, offset, gain) }
	vertex := func(v float64) float64 {
		if o.preserveVertices {
			return v
		}

		return v + rnd()
	}
	ops := make([]op, 0, 4)
	x, y := vertex(a[0]), 0.0
	y = vertex(a[1])
	ops = append(ops, op{opMove, []float64{x, y}})
	d := make([]float64, 6)
	d[0] = bowX + a[0] + dx*diverge + rnd()
	d[1] = bowY + a[1] + dy*diverge + rnd()
	d[2] = bowX + a[0] + 2*dx*diverge + rnd()
	d[3] = bowY + a[1] + 2*dy*diverge + rnd()
	d[4] = vertex(b[0])
	d[5] = vertex(b[1])

	return append(ops, op{opCurve, d})
}

func (o *options) linearPath(points []pt, closed bool) []op {
	var ops []op
	for i := 1; i < len(points); i++ {
		ops = append(ops, o.doubleLine(points[i-1], points[i], o.disableMultiStroke)...)
	}
	if closed && len(points) > 2 {
		ops = append(ops, o.doubleLine(points[len(points)-1], points[0], o.disableMultiStroke)...)
	}

	return ops
}

func (o *options) curve(points []pt) []op {
	ops := smooth(o.shifted(points, 1+o.roughness*0.2))
	if !o.disableMultiStroke {
		second := *o
		second.rng = &random{seed: o.seed + 1}
		ops = append(ops, smooth(second.shifted(points, 1.5*(1+o.roughness*0.22)))...)
	}

	return ops
}

// shifted jitters the points and doubles both ends, as smooth needs.
func (o *options) shifted(points []pt, offset float64) []pt {
	ps := make([]pt, 0, len(points)+2)
	add := func(p pt) {
		x := p[0] + o.jitter(offset)
		ps = append(ps, pt{x, p[1] + o.jitter(offset)})
	}
	add(points[0])
	for _, p := range points {
		add(p)
	}
	add(points[len(points)-1])

	return ps
}

// smooth draws a Catmull-Rom curve through all but the outer two points.
func smooth(p []pt) []op {
	if len(p) < 4 {
		return nil
	}
	ops := []op{{opMove, []float64{p[1][0], p[1][1]}}}
	for i := 1; i+2 < len(p); i++ {
		ops = append(ops, op{opCurve, []float64{
			p[i][0] + (p[i+1][0]-p[i-1][0])/6, p[i][1] + (p[i+1][1]-p[i-1][1])/6,
			p[i+1][0] + (p[i][0]-p[i+2][0])/6, p[i+1][1] + (p[i][1]-p[i+2][1])/6,
			p[i+1][0], p[i+1][1],
		}})
	}

	return ops
}

func (o *options) ellipse(c pt, rx, ry, increment float64) (ops []op, core []pt) {
	inner := o.offset(0.4, 1, 1)
	all, core := o.ellipsePoints(c, rx, ry, 1, increment, increment*o.offset(0.1, inner, 1))
	ops = smooth(all)
	if !o.disableMultiStroke && o.roughness != 0 {
		all, _ = o.ellipsePoints(c, rx, ry, 1.5, increment, 0)
		ops = append(ops, smooth(all)...)
	}

	return ops, core
}

func (o *options) ellipsePoints(c pt, rx, ry, offset, increment, overlap float64) (all, core []pt) {
	at := func(scale, angle float64) pt {
		return pt{c[0] + scale*rx*math.Cos(angle), c[1] + scale*ry*math.Sin(angle)}
	}
	if o.roughness == 0 {
		increment /= 4
		all = append(all, at(1, -increment))
		for angle := 0.0; angle <= math.Pi*2; angle += increment {
			core = append(core, at(1, angle))
		}
		all = append(all, core...)

		return append(all, at(1, 0), at(1, increment)), core
	}
	rough := func(scale, angle float64) pt {
		p := at(scale, angle)
		x := o.jitter(offset)

		return pt{p[0] + x, p[1] + o.jitter(offset)}
	}
	start := o.jitter(0.5) - math.Pi/2
	all = append(all, rough(0.9, start-increment))
	for angle := start; angle < math.Pi*2+start-0.01; angle += increment {
		core = append(core, rough(1, angle))
	}
	all = append(all, core...)
	all = append(all, rough(1, start+math.Pi*2+overlap*0.5))
	all = append(all, rough(0.98, start+overlap))

	return append(all, rough(0.9, start+overlap*0.5)), core
}

func (o *options) path(path []pathSegment) []op {
	var ops []op
	var cur pt
	for _, s := range path {
		switch s.kind {
		case opMove:
			cur = s.p[0]
		case opLine:
			ops = append(ops, o.doubleLine(cur, s.p[0], o.disableMultiStroke)...)
			cur = s.p[0]
		case opCurve:
			ops = append(ops, o.bezier(cur, s.p)...)
			cur = s.p[2]
		}
	}

	return ops
}

func (o *options) bezier(cur pt, p [3]pt) []op {
	var ops []op
	for i, offset := range []float64{maxRandomnessOffset, maxRandomnessOffset + 0.3} {
		start, end := cur, p[2]
		if i > 0 {
			if o.disableMultiStroke {
				break
			}
			if !o.preserveVertices {
				start[0] += o.jitter(maxRandomnessOffset)
				start[1] += o.jitter(maxRandomnessOffset)
			}
		}
		if !o.preserveVertices {
			end[0] += o.jitter(offset)
			end[1] += o.jitter(offset)
		}
		d := make([]float64, 0, 6)
		for _, v := range []float64{p[0][0], p[0][1], p[1][0], p[1][1]} {
			d = append(d, v+o.jitter(offset))
		}
		ops = append(ops, op{opMove, []float64{start[0], start[1]}}, op{opCurve, append(d, end[0], end[1])})
	}

	return ops
}

// --- fills ---

func (o *options) isPattern() bool { return o.fillStyle != "solid" }

func (o *options) fillPolygon(points []pt) opSet {
	if o.isPattern() {
		return o.patternFill([][]pt{slices.Clone(points)})
	}

	return o.solidPolygon(points)
}

func (o *options) solidPolygon(points []pt) opSet {
	if len(points) < 3 {
		return opSet{kind: setFill}
	}
	ops := make([]op, 0, len(points))
	kind := opMove
	for _, p := range points {
		x := p[0] + o.jitter(maxRandomnessOffset)
		ops = append(ops, op{kind, []float64{x, p[1] + o.jitter(maxRandomnessOffset)}})
		kind = opLine
	}

	return opSet{setFill, ops}
}

// patternFill draws hachure, cross-hatch or zigzag strokes. It may rotate the
// polygons in place.
func (o *options) patternFill(polygons [][]pt) opSet {
	angles := []float64{o.angle}
	if o.fillStyle == "cross-hatch" {
		angles = append(angles, o.angle+90)
	}
	set := opSet{kind: setSketch}
	for _, angle := range angles {
		lines, ok := o.hachure(polygons, angle)
		if !ok {
			return o.solidPolygon(polygons[0])
		}
		if o.fillStyle == "zigzag" {
			lines = zigzag(lines, max(o.hachureGap, 0.1), angle)
		}
		for _, l := range lines {
			set.ops = append(set.ops, o.doubleLine(l[0], l[1], false)...)
		}
	}

	return set
}

func zigzag(lines [][2]pt, gap, degrees float64) [][2]pt {
	out := make([][2]pt, 0, 2*len(lines))
	sin, cos := math.Sincos(math.Pi / 180 * degrees)
	dx, dy := gap*0.5*cos, gap*0.5*sin
	for _, l := range lines {
		a, b := l[0], l[1]
		if a != b {
			out = append(out, [2]pt{{a[0] - dx, a[1] + dy}, b}, [2]pt{{a[0] + dx, a[1] - dy}, b})
		}
	}

	return out
}

// hachure returns parallel lines across the polygons, or false when there
// would be too many.
func (o *options) hachure(polygons [][]pt, degrees float64) ([][2]pt, bool) {
	gap, step := max(o.hachureGap, 0.1), 1.0
	if o.roughness >= 1 && o.rng.next() > 0.7 {
		step = gap
	}
	degrees += 90
	for _, p := range polygons {
		rotate(p, degrees)
	}
	lines, ok := scanLines(polygons, gap, step)
	for _, p := range polygons {
		rotate(p, -degrees)
	}
	for i := range lines {
		rotate(lines[i][:], -degrees)
	}

	return lines, ok
}

func rotate(points []pt, degrees float64) {
	sin, cos := math.Sincos(math.Pi / 180 * degrees)
	for i, p := range points {
		points[i] = pt{p[0]*cos - p[1]*sin, p[0]*sin + p[1]*cos}
	}
}

type edge struct{ ymin, ymax, x, slope float64 }

func polygonEdges(polygons [][]pt) []edge {
	var edges []edge
	for _, p := range polygons {
		for i, a := range p {
			b := p[(i+1)%len(p)]
			if a[1] == b[1] {
				continue
			}
			e := edge{ymin: a[1], ymax: b[1], x: a[0], slope: (b[0] - a[0]) / (b[1] - a[1])}
			if b[1] < a[1] {
				e.ymin, e.ymax, e.x = b[1], a[1], b[0]
			}
			edges = append(edges, e)
		}
	}
	slices.SortStableFunc(edges, func(a, b edge) int {
		for _, d := range []float64{a.ymin - b.ymin, a.x - b.x, a.ymax - b.ymax} {
			if d != 0 {
				return int(math.Copysign(1, d))
			}
		}

		return 0
	})

	return edges
}

func scanLines(polygons [][]pt, gap, step float64) (lines [][2]pt, ok bool) {
	edges := polygonEdges(polygons)
	if len(edges) == 0 {
		return nil, true
	}
	y, bottom := edges[0].ymin, 0.0
	for _, e := range edges {
		bottom = max(bottom, e.ymax-y)
	}
	if bottom/min(step, gap) > maxHachureLines {
		return nil, false
	}
	var active []edge
	for iteration := 0; len(active) > 0 || len(edges) > 0; iteration++ {
		for len(edges) > 0 && edges[0].ymin <= y {
			active = append(active, edges[0])
			edges = edges[1:]
		}
		active = slices.DeleteFunc(active, func(e edge) bool { return e.ymax <= y })
		slices.SortStableFunc(active, func(a, b edge) int {
			switch {
			case a.x < b.x:
				return -1
			case a.x > b.x:
				return 1
			}

			return 0
		})
		if step != 1 || math.Mod(float64(iteration), gap) == 0 {
			for i := 0; i+1 < len(active); i += 2 {
				lines = append(lines, [2]pt{{jsRound(active[i].x), y}, {jsRound(active[i+1].x), y}})
			}
		}
		y += step
		for i := range active {
			active[i].x += step * active[i].slope
		}
	}

	return lines, true
}

func jsRound(v float64) float64 { return math.Floor(v + 0.5) }

// --- points on curves ---

func pointsOnPath(path []pathSegment) []pt {
	var out, pending []pt
	flush := func() {
		if len(pending) >= 4 {
			out = append(out, pointsOnBezier(pending, 1)...)
		}
		pending = nil
	}
	for _, s := range path {
		if s.kind != opCurve {
			flush()
			out = append(out, s.p[0])

			continue
		}
		if len(pending) == 0 {
			pending = append(pending, out[len(out)-1])
		}
		pending = append(pending, s.p[:]...)
	}
	flush()

	return out
}

// curveToBezier returns the control points of the curve smooth draws.
func curveToBezier(in []pt) []pt {
	if len(in) == 3 {
		return []pt{in[0], in[1], in[2], in[2]}
	}
	p := append([]pt{in[0]}, in...)
	p = append(p, in[len(in)-1])
	out := []pt{p[0]}
	for _, o := range smooth(p)[1:] {
		out = append(out, pt{o.data[0], o.data[1]}, pt{o.data[2], o.data[3]}, pt{o.data[4], o.data[5]})
	}

	return out
}

func pointsOnBezier(p []pt, tolerance float64) []pt {
	var out []pt
	for i := 0; i+3 < len(p); i += 3 {
		out = splitBezier([4]pt(p[i:i+4]), tolerance, 0, out)
	}

	return out
}

// maxSplits stops the subdivision when rounding keeps a curve from becoming
// flat.
const maxSplits = 16

func splitBezier(p [4]pt, tolerance float64, depth int, out []pt) []pt {
	flat := 0.0
	for i := range 2 {
		u := 3*p[1][i] - 2*p[0][i] - p[3][i]
		v := 3*p[2][i] - 2*p[3][i] - p[0][i]
		flat += max(u*u, v*v)
	}
	if flat < tolerance || depth == maxSplits {
		if len(out) == 0 || math.Sqrt(distSq(out[len(out)-1], p[0])) > 1 {
			out = append(out, p[0])
		}

		return append(out, p[3])
	}
	q1, q2, q3 := lerp(p[0], p[1], 0.5), lerp(p[1], p[2], 0.5), lerp(p[2], p[3], 0.5)
	r1, r2 := lerp(q1, q2, 0.5), lerp(q2, q3, 0.5)
	mid := lerp(r1, r2, 0.5)
	out = splitBezier([4]pt{p[0], q1, r1, mid}, tolerance, depth+1, out)

	return splitBezier([4]pt{mid, r2, q3, p[3]}, tolerance, depth+1, out)
}

func lerp(a, b pt, t float64) pt { return pt{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t} }

func distSq(a, b pt) float64 {
	dx, dy := a[0]-b[0], a[1]-b[1]

	return dx*dx + dy*dy
}

// simplify is the Ramer-Douglas-Peucker algorithm.
func simplify(points []pt, epsilon float64) []pt {
	if len(points) < 2 {
		return points
	}

	return append([]pt{points[0]}, simplifyTail(points, epsilon)...)
}

// simplifyTail returns the simplified points without the first one.
func simplifyTail(points []pt, epsilon float64) []pt {
	first, last := points[0], points[len(points)-1]
	far, index := 0.0, 0
	for i := 1; i < len(points)-1; i++ {
		if d := segmentDistSq(points[i], first, last); d > far {
			far, index = d, i
		}
	}
	if math.Sqrt(far) <= epsilon {
		return []pt{last}
	}

	return append(simplifyTail(points[:index+1], epsilon), simplifyTail(points[index:], epsilon)...)
}

func segmentDistSq(p, v, w pt) float64 {
	l := distSq(v, w)
	if l == 0 {
		return distSq(p, v)
	}
	t := ((p[0]-v[0])*(w[0]-v[0]) + (p[1]-v[1])*(w[1]-v[1])) / l

	return distSq(p, lerp(v, w, max(0, min(1, t))))
}

// --- output ---

// pathData formats ops like rough.js does, with two decimals.
func pathData(ops []op) string {
	var b strings.Builder
	for i, p := range ops {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteByte(byte(p.kind))
		for j, v := range p.data {
			switch {
			case j > 0 && j%2 == 0:
				b.WriteString(", ")
			case j > 0:
				b.WriteByte(' ')
			}
			b.WriteString(num(v))
		}
	}

	return b.String()
}

// str formats a number like JavaScript does.
func str(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// num rounds to two decimals, ties away from zero as in JavaScript's toFixed.
func num(v float64) string {
	if eighths := v * 8; eighths == math.Trunc(eighths) && math.Mod(eighths, 2) != 0 {
		v = math.Copysign((math.Floor(math.Abs(v)*100)+1)/100, v)
	}
	s := strconv.FormatFloat(v, 'f', 2, 64)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "-0" {
		return "0"
	}

	return s
}
