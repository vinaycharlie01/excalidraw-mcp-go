package diagram

import "math"

// Bounds is an axis-aligned rectangle in scene coordinates.
type Bounds struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// Right returns the x of the right edge.
func (b Bounds) Right() float64 { return b.X + b.Width }

// Bottom returns the y of the bottom edge.
func (b Bounds) Bottom() float64 { return b.Y + b.Height }

// Center returns the middle point.
func (b Bounds) Center() Point { return Point{X: b.X + b.Width/2, Y: b.Y + b.Height/2} }

// Union returns the smallest rectangle covering both.
func (b Bounds) Union(o Bounds) Bounds {
	x, y := min(b.X, o.X), min(b.Y, o.Y)

	return Bounds{X: x, Y: y, Width: max(b.Right(), o.Right()) - x, Height: max(b.Bottom(), o.Bottom()) - y}
}

// Contains reports whether o lies entirely inside b.
func (b Bounds) Contains(o Bounds) bool {
	return o.X >= b.X && o.Y >= b.Y && o.Right() <= b.Right() && o.Bottom() <= b.Bottom()
}

// Overlap returns the area shared by both rectangles.
func (b Bounds) Overlap(o Bounds) float64 {
	w := min(b.Right(), o.Right()) - max(b.X, o.X)
	h := min(b.Bottom(), o.Bottom()) - max(b.Y, o.Y)

	return max(w, 0) * max(h, 0)
}

// at returns the absolute position of a point given as ratios of the size.
func (b Bounds) at(ratio Point) Point {
	return Point{X: b.X + b.Width*ratio.X, Y: b.Y + b.Height*ratio.Y}
}

func boundsOf(points []Point) Bounds {
	if len(points) == 0 {
		return Bounds{}
	}
	lo, hi := points[0], points[0]
	for _, p := range points[1:] {
		lo = Point{X: min(lo.X, p.X), Y: min(lo.Y, p.Y)}
		hi = Point{X: max(hi.X, p.X), Y: max(hi.Y, p.Y)}
	}

	return Bounds{X: lo.X, Y: lo.Y, Width: hi.X - lo.X, Height: hi.Y - lo.Y}
}

// Bounds returns the area the element covers. Text without a stored size is
// measured, and rotation is taken into account.
func (e Element) Bounds() Bounds {
	x, y := e.Num("x", 0), e.Num("y", 0)
	b := Bounds{X: x, Y: y, Width: e.Num("width", 0), Height: e.Num("height", 0)}
	if e.Type() == TypeText && (b.Width == 0 || b.Height == 0) {
		b.Width, b.Height = MeasureText(e.Str("text"), e.Num("fontSize", defaultFontSize))
	}
	if e.IsLinear() {
		if pts := e.Points(); len(pts) > 0 {
			b = boundsOf(pts)
			b.X += x
			b.Y += y
		}
	}
	angle := e.Num("angle", 0)
	if angle == 0 {
		return b
	}
	c := b.Center()
	sin, cos := math.Sincos(angle)
	corners := []Point{{b.X, b.Y}, {b.Right(), b.Y}, {b.X, b.Bottom()}, {b.Right(), b.Bottom()}}
	for i, p := range corners {
		dx, dy := p.X-c.X, p.Y-c.Y
		corners[i] = Point{X: c.X + dx*cos - dy*sin, Y: c.Y + dx*sin + dy*cos}
	}

	return boundsOf(corners)
}

// SceneBounds returns the area covered by every drawn element; ok is false
// when there is none.
func SceneBounds(els []Element) (b Bounds, ok bool) {
	for _, e := range Drawn(els) {
		if !ok {
			b, ok = e.Bounds(), true

			continue
		}
		b = b.Union(e.Bounds())
	}

	return b, ok
}
