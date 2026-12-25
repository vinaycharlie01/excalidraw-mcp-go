package diagram

import (
	"math"
	"slices"
	"strings"
)

// lockedFields cannot be changed by an update: other elements rely on them.
var lockedFields = []string{"type", "containerId"}

// numericFields must stay numbers, or the element would silently draw at 0.
var numericFields = []string{"x", "y", "width", "height", "angle", "opacity", "fontSize", "strokeWidth", "roughness"}

// ApplyUpdates merges each patch into the element its id, or the text on it,
// names. A null
// value removes the field. "text" on a shape or arrow edits its label. Labels
// and arrows attached to a changed element follow it.
func ApplyUpdates(els []Element, patches []Element) ([]Element, error) {
	out := slices.Clone(els)
	index := indexByID(out)
	changed := map[string]bool{}
	finder := NewFinder(els)
	for _, p := range patches {
		name := p.ID()
		id, err := finder.ID(name)
		if err != nil {
			return nil, err
		}
		at := index[id]
		if p, err = friendlyPatch(out[at], p); err != nil {
			return nil, err
		}
		for _, f := range lockedFields {
			if p.Has(f) {
				return nil, Invalidf("The %s of %q cannot be changed. Delete it and add a new element instead.", f, name)
			}
		}
		for _, f := range numericFields {
			if _, isNumber := p[f].(float64); p[f] != nil && !isNumber {
				return nil, Invalidf("The %s of %q must be a number.", f, name)
			}
		}
		e := out[at].Clone()
		for k, v := range p {
			switch {
			case k == "id":
			case k == "text" && e.Type() != TypeText:
				text, isString := v.(string)
				if !isString {
					return nil, Invalidf("The text of %q must be plain text.", name)
				}
				setLabel(out, e, text)
			case v == nil:
				delete(e, k)
			default:
				e[k] = v
			}
		}
		if e.Type() == TypeText && (p.Has("text") || p.Has("fontSize")) {
			refit(e, p)
		}
		out[at] = e
		changed[id] = true
	}
	followChanges(out, changed)

	return out, nil
}

func indexByID(els []Element) map[string]int {
	index := make(map[string]int, len(els))
	for i, e := range els {
		if id := e.ID(); id != "" && !e.IsPseudo() {
			index[id] = i
		}
	}

	return index
}

// setLabel changes the bound text element when there is one, and the shorthand
// label otherwise.
func setLabel(els []Element, owner Element, text string) {
	for i, e := range els {
		if e.Type() == TypeText && e.Str("containerId") == owner.ID() {
			t := e.Clone()
			t["text"] = text
			refit(t, Element{})
			els[i] = t

			return
		}
	}
	label := map[string]any{}
	if old, ok := owner["label"].(map[string]any); ok {
		for k, v := range old {
			label[k] = v
		}
	}
	label["text"] = text
	owner["label"] = label
}

// refit re-measures text unless the patch sets the size itself.
func refit(e, patch Element) {
	text := e.Str("text")
	e["originalText"] = text
	w, h := MeasureText(text, e.Num("fontSize", defaultFontSize))
	if !patch.Has("width") {
		e["width"] = math.Ceil(w)
	}
	if !patch.Has("height") {
		e["height"] = math.Ceil(h)
	}
}

// followChanges re-centers bound text and re-routes arrows for the elements in
// changed. It replaces the affected entries of els.
func followChanges(els []Element, changed map[string]bool) {
	index := indexByID(els)
	moved := map[string]bool{}
	for i, e := range els {
		if e.Type() != TypeArrow {
			continue
		}
		start, startFP := e.Binding("startBinding")
		end, endFP := e.Binding("endBinding")
		if !changed[start] && !changed[end] {
			continue
		}
		pts := absolutePoints(e)
		if len(pts) < 2 {
			continue
		}
		last := len(pts) - 1
		if at, ok := index[start]; ok {
			pts[0] = anchor(els[at].Bounds(), startFP, pts[1])
		}
		if at, ok := index[end]; ok {
			pts[last] = anchor(els[at].Bounds(), endFP, pts[last-1])
		}
		els[i] = withAbsolutePoints(e, pts)
		moved[e.ID()] = true
	}
	for i, e := range els {
		c := e.Str("containerId")
		if e.Type() != TypeText || (!changed[c] && !moved[c]) {
			continue
		}
		if at, ok := index[c]; ok {
			t := e.Clone()
			centerText(t, els[at])
			els[i] = t
		}
	}
}

func absolutePoints(e Element) []Point {
	pts := e.Points()
	if len(pts) == 0 {
		pts = []Point{{}, {X: e.Num("width", 0), Y: e.Num("height", 0)}}
	}
	for i := range pts {
		pts[i].X += e.Num("x", 0)
		pts[i].Y += e.Num("y", 0)
	}

	return pts
}

func withAbsolutePoints(e Element, pts []Point) Element {
	out := e.Clone()
	origin := pts[0]
	rel := make([]Point, len(pts))
	for i, p := range pts {
		rel[i] = Point{X: p.X - origin.X, Y: p.Y - origin.Y}
	}
	b := boundsOf(rel)
	out["x"], out["y"] = origin.X, origin.Y
	out["width"], out["height"] = b.Width, b.Height
	out["points"] = pointList(rel...)

	return out
}

// anchor returns where an arrow meets a box: at its fixed point, or where the
// line from the center toward the next point crosses the edge.
func anchor(b Bounds, fixed *Point, toward Point) Point {
	if fixed != nil {
		return b.at(*fixed)
	}
	c := b.Center()
	dx, dy := toward.X-c.X, toward.Y-c.Y
	if (dx == 0 && dy == 0) || b.Width == 0 || b.Height == 0 {
		return c
	}
	t := 1 / max(math.Abs(dx)/(b.Width/2), math.Abs(dy)/(b.Height/2))

	return Point{X: c.X + dx*t, Y: c.Y + dy*t}
}

// Arrange actions.
const (
	AlignLeft            = "align_left"
	AlignCenter          = "align_center"
	AlignRight           = "align_right"
	AlignTop             = "align_top"
	AlignMiddle          = "align_middle"
	AlignBottom          = "align_bottom"
	DistributeHorizontal = "distribute_horizontal"
	DistributeVertical   = "distribute_vertical"
	ArrangeGrid          = "grid"
)

// ArrangeActions lists every action Arrange accepts.
var ArrangeActions = []string{
	AlignLeft, AlignCenter, AlignRight, AlignTop, AlignMiddle, AlignBottom,
	DistributeHorizontal, DistributeVertical, ArrangeGrid,
}

// ArrangeOptions tunes the grid action.
type ArrangeOptions struct {
	Columns int
	Gap     float64
}

// Arrange moves the elements in ids, which may also be the texts on them, into
// line. Attached labels and arrows
// follow.
func Arrange(els []Element, ids []string, action string, o ArrangeOptions) ([]Element, error) {
	action = strings.ReplaceAll(plain(action), " ", "_")
	if w, ok := actionWords[action]; ok {
		action = w
	}
	if !slices.Contains(ArrangeActions, action) {
		return nil, Invalidf("I don't know how to %q.%s Use one of: %s.", action, didYouMean(action, ArrangeActions), strings.Join(ArrangeActions, ", "))
	}
	finder := NewFinder(els)
	ids = slices.Clone(ids)
	index := indexByID(els)
	boxes := make([]Bounds, 0, len(ids))
	seen := map[string]bool{}
	for i, name := range ids {
		id, err := finder.ID(name)
		if err != nil {
			return nil, err
		}
		ids[i] = id
		at := index[id]
		if seen[id] {
			return nil, Invalidf("%q is listed twice; name each element once.", name)
		}
		if els[at].Str("containerId") != "" {
			return nil, Invalidf("%q is the label of another element. Arrange the element it belongs to instead.", name)
		}
		seen[id] = true
		boxes = append(boxes, els[at].Bounds())
	}
	if len(ids) < 2 {
		return nil, Invalidf("Arranging needs at least two elements.")
	}

	target := arranged(boxes, action, o)
	out := slices.Clone(els)
	for i, id := range ids {
		e := out[index[id]].Clone()
		e["x"] = e.Num("x", 0) + target[i].X - boxes[i].X
		e["y"] = e.Num("y", 0) + target[i].Y - boxes[i].Y
		out[index[id]] = e
	}
	followChanges(out, seen)

	return out, nil
}

func arranged(boxes []Bounds, action string, o ArrangeOptions) []Bounds {
	all := boxes[0]
	for _, b := range boxes[1:] {
		all = all.Union(b)
	}
	out := slices.Clone(boxes)
	switch action {
	case DistributeHorizontal:
		distribute(out, all.X, all.Width, func(b *Bounds) (*float64, float64) { return &b.X, b.Width })
	case DistributeVertical:
		distribute(out, all.Y, all.Height, func(b *Bounds) (*float64, float64) { return &b.Y, b.Height })
	case ArrangeGrid:
		grid(out, all, o)
	}
	for i := range out {
		b := &out[i]
		switch action {
		case AlignLeft:
			b.X = all.X
		case AlignCenter:
			b.X = all.Center().X - b.Width/2
		case AlignRight:
			b.X = all.Right() - b.Width
		case AlignTop:
			b.Y = all.Y
		case AlignMiddle:
			b.Y = all.Center().Y - b.Height/2
		case AlignBottom:
			b.Y = all.Bottom() - b.Height
		}
	}

	return out
}

// distribute spaces boxes evenly along one axis; the outermost ones stay.
func distribute(boxes []Bounds, start, span float64, axis func(*Bounds) (*float64, float64)) {
	order := make([]*Bounds, len(boxes))
	used := 0.0
	for i := range boxes {
		order[i] = &boxes[i]
		_, size := axis(&boxes[i])
		used += size
	}
	slices.SortStableFunc(order, func(a, b *Bounds) int {
		pa, sa := axis(a)
		pb, sb := axis(b)

		return cmpFloat(*pa+sa/2, *pb+sb/2)
	})
	gap := (span - used) / float64(len(boxes)-1)
	at := start
	for _, b := range order {
		pos, size := axis(b)
		*pos = at
		at += size + gap
	}
}

func cmpFloat(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}

	return 0
}

const defaultGridGap = 40

// grid places boxes row by row in the given order, centered in equal cells.
func grid(boxes []Bounds, all Bounds, o ArrangeOptions) {
	cols := o.Columns
	if cols <= 0 {
		cols = int(math.Ceil(math.Sqrt(float64(len(boxes)))))
	}
	gap := o.Gap
	if gap <= 0 {
		gap = defaultGridGap
	}
	cellW, cellH := 0.0, 0.0
	for _, b := range boxes {
		cellW, cellH = max(cellW, b.Width), max(cellH, b.Height)
	}
	for i := range boxes {
		b := &boxes[i]
		b.X = all.X + float64(i%cols)*(cellW+gap) + (cellW-b.Width)/2
		b.Y = all.Y + float64(i/cols)*(cellH+gap) + (cellH-b.Height)/2
	}
}
