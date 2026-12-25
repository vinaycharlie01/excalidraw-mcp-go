package diagram

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

// Directions a graph can flow in.
const (
	DirectionDown  = "TB"
	DirectionUp    = "BT"
	DirectionRight = "LR"
	DirectionLeft  = "RL"
)

// Limits keep layout time bounded for untrusted input.
const (
	MaxNodes = 200
	MaxEdges = 400
)

// Colors a node can be given by name.
var Colors = []string{"blue", "green", "orange", "purple", "red", "yellow", "teal", "pink", "gray"}

type paint struct{ fill, stroke string }

var palette = map[string]paint{
	"blue":   {"#a5d8ff", "#4a9eed"},
	"green":  {"#b2f2bb", "#22c55e"},
	"orange": {"#ffd8a8", "#f59e0b"},
	"purple": {"#d0bfff", "#8b5cf6"},
	"red":    {"#ffc9c9", "#ef4444"},
	"yellow": {"#fff3bf", "#f59e0b"},
	"teal":   {"#c3fae8", "#06b6d4"},
	"pink":   {"#eebefa", "#ec4899"},
	"gray":   {"#e9ecef", "#868e96"},
}

var zonePaints = []paint{
	{"#dbe4ff", "#4a9eed"},
	{"#e5dbff", "#8b5cf6"},
	{"#d3f9d8", "#22c55e"},
	{"#fff3bf", "#f59e0b"},
}

// Node is a box of a graph.
type Node struct {
	ID    string
	Label string // defaults to ID
	Shape string // rectangle (default), ellipse or diamond
	Color string // a name from Colors; defaults by shape
	Group string // id of the enclosing group, if any
	// Fill and Stroke override Color with explicit hex colors.
	Fill, Stroke string
}

// Edge connects two nodes or groups.
type Edge struct {
	From, To string
	Label    string
	Style    string // solid (default), dashed or dotted
	Bold     bool
	Hidden   bool // takes part in the layout but is not drawn
	// Arrowheads: "arrow", "dot", "bar", "triangle" or "" for none.
	StartHead, EndHead string
}

// Group is a zone drawn around nodes and other groups.
type Group struct {
	ID, Label, Parent string
}

// Graph is a diagram described by its structure; Layout places it.
type Graph struct {
	Title     string
	Direction string
	Nodes     []Node
	Edges     []Edge
	Groups    []Group
}

func (g *Graph) validate() error {
	if len(g.Nodes) == 0 {
		return Invalidf("There is nothing to draw yet. Give at least one node, or an edge such as {\"from\":\"User\",\"to\":\"Website\"}.")
	}
	if len(g.Nodes) > MaxNodes || len(g.Edges) > MaxEdges || len(g.Groups) > MaxNodes {
		return Invalidf("This is too much for one readable picture: the limit is %d nodes, %d groups and %d edges. Split it into several diagrams.", MaxNodes, MaxNodes, MaxEdges)
	}
	switch g.Direction {
	case "", DirectionDown, DirectionUp, DirectionRight, DirectionLeft:
	default:
		return Invalidf("I don't know the direction %q. Use down, up, right or left.", g.Direction)
	}
	parent := map[string]string{}
	ids := map[string]bool{}
	for _, gr := range g.Groups {
		if gr.ID == "" || ids[gr.ID] {
			return Invalidf("Every group needs its own id, but %q is empty or used twice.", gr.ID)
		}
		ids[gr.ID] = true
		parent[gr.ID] = gr.Parent
	}
	for _, gr := range g.Groups {
		if gr.Parent != "" && !ids[gr.Parent] {
			return Invalidf("group %q has unknown parent %q", gr.ID, gr.Parent)
		}
		for at, steps := gr.Parent, 0; at != ""; at, steps = parent[at], steps+1 {
			if at == gr.ID || steps > len(g.Groups) {
				return Invalidf("group %q contains itself", gr.ID)
			}
		}
	}
	for _, n := range g.Nodes {
		if n.ID == "" || ids[n.ID] {
			return Invalidf("Every node needs its own id, but %q is empty or used twice.", n.ID)
		}
		if _, ok := parent[n.Group]; n.Group != "" && !ok {
			return Invalidf("node %q is in unknown group %q", n.ID, n.Group)
		}
		if _, ok := palette[n.Color]; n.Color != "" && !ok {
			return Invalidf("node %q has unknown color %q; use one of %s", n.ID, n.Color, strings.Join(Colors, ", "))
		}
		switch n.Shape {
		case "", TypeRectangle, TypeEllipse, TypeDiamond:
		default:
			return Invalidf("I don't know the shape %[2]q of %[1]q. Use rectangle (box), ellipse (circle) or diamond (decision).", n.ID, n.Shape)
		}
		ids[n.ID] = true
	}
	for i, e := range g.Edges {
		if !ids[e.From] || !ids[e.To] {
			return Invalidf("edge %d (%s to %s) refers to an unknown node", i, e.From, e.To)
		}
		switch e.Style {
		case "", "solid", "dashed", "dotted":
		default:
			return Invalidf("I don't know the line style %[2]q of connection %[1]d. Use solid, dashed or dotted.", i+1, e.Style)
		}
	}

	return nil
}

const (
	nodeFont      = 20
	edgeFont      = 16
	groupFont     = 16
	titleFont     = 28
	maxLabelWidth = 220
	minNodeWidth  = 120
	minNodeHeight = 60
	nodePadX      = 30
	nodePadY      = 24
	zonePad       = 24
	zoneHeader    = 40
	titleGap      = 30
)

// Layout validates the graph, places it in layers and returns the elements,
// ordered so each arrow follows the boxes it connects. Everyday words are fine:
// see friendly.
func (g *Graph) Layout() ([]Element, error) {
	g, err := g.friendly()
	if err != nil {
		return nil, err
	}
	if err := g.validate(); err != nil {
		return nil, err
	}
	p := newPlacer(g)
	p.place("")
	p.resolve("", 0, 0)

	els := p.zones()
	els = append(els, p.nodesAndEdges()...)
	if g.Title != "" {
		b, _ := SceneBounds(els)
		w, h := MeasureText(g.Title, titleFont)
		title := Element{
			"type": TypeText, "id": p.uniqueID("title"), "text": g.Title, "fontSize": float64(titleFont),
			"x": math.Round(b.Center().X - w/2), "y": math.Round(b.Y - h - titleGap),
		}
		els = append([]Element{title}, els...)
	}

	return Frame(els), nil
}

func (g *Graph) horizontal() bool {
	return g.Direction == DirectionRight || g.Direction == DirectionLeft
}

func (g *Graph) flipped() bool {
	return g.Direction == DirectionUp || g.Direction == DirectionLeft
}

// placer holds the working state of one layout run. Positions in box are
// relative to the enclosing group until resolve makes them absolute.
type placer struct {
	g      *Graph
	label  map[string]string // wrapped node labels
	box    map[string]Bounds
	parent map[string]string
	kids   map[string][]string // group id -> direct nodes and groups, in input order
	isZone map[string]bool
	ids    map[string]bool
	// bends holds, per edge index, the points a long edge passes through,
	// relative to the group in bendIn.
	bends  map[int][]Point
	bendIn map[int]string
}

func newPlacer(g *Graph) *placer {
	p := &placer{
		g: g, label: map[string]string{}, box: map[string]Bounds{}, parent: map[string]string{},
		kids: map[string][]string{}, isZone: map[string]bool{}, ids: map[string]bool{},
		bends: map[int][]Point{}, bendIn: map[int]string{},
	}
	for _, n := range g.Nodes {
		label := n.Label
		if label == "" {
			label = n.ID
		}
		p.label[n.ID] = WrapText(label, nodeFont, maxLabelWidth)
		p.box[n.ID] = nodeSize(n.Shape, p.label[n.ID])
		p.parent[n.ID] = n.Group
		p.kids[n.Group] = append(p.kids[n.Group], n.ID)
		p.ids[n.ID] = true
	}
	for _, gr := range g.Groups {
		p.parent[gr.ID] = gr.Parent
		p.kids[gr.Parent] = append(p.kids[gr.Parent], gr.ID)
		p.isZone[gr.ID] = true
		p.ids[gr.ID] = true
	}
	p.sortKids()

	return p
}

// sortKids orders every group's children by the first node they contain, so a
// graph without a clear start begins where its author began.
func (p *placer) sortKids() {
	first := map[string]int{}
	for i, n := range slices.Backward(p.g.Nodes) {
		for id := n.ID; id != ""; id = p.parent[id] {
			first[id] = i
		}
	}
	rank := func(id string) int {
		if i, ok := first[id]; ok {
			return i
		}

		return len(p.g.Nodes) // an empty group
	}
	for _, kids := range p.kids {
		slices.SortStableFunc(kids, func(a, b string) int { return rank(a) - rank(b) })
	}
}

func nodeSize(shape, label string) Bounds {
	w, h := MeasureText(label, nodeFont)
	if shape == "" {
		shape = TypeRectangle
	}

	return Bounds{
		Width:  snap(max(minNodeWidth, containerFor(shape, w+nodePadX))),
		Height: snap(max(minNodeHeight, containerFor(shape, h+nodePadY))),
	}
}

// snap rounds up to a multiple of 10, which keeps the JSON short and centers
// on whole pixels.
func snap(v float64) float64 { return math.Ceil(v/10) * 10 }

func (p *placer) uniqueID(id string) string {
	for p.ids[id] {
		id += "_"
	}
	p.ids[id] = true

	return id
}

// itemIn returns the direct child of group that holds id, or "".
func (p *placer) itemIn(group, id string) string {
	for id != "" {
		up := p.parent[id]
		if up == group {
			return id
		}
		id = up
	}

	return ""
}

// place lays out one group bottom-up: inner groups first, so each is a box of
// known size to its parent and boxes of different groups can never overlap.
func (p *placer) place(group string) {
	items := p.kids[group]
	index := make(map[string]int, len(items))
	sizes := make([]Bounds, len(items))
	for i, id := range items {
		if p.isZone[id] {
			p.place(id)
		}
		index[id] = i
		sizes[i] = p.box[id]
	}

	var links []link
	labelRoom := 0.0
	for i, e := range p.g.Edges {
		a, b := p.itemIn(group, e.From), p.itemIn(group, e.To)
		if a == "" || b == "" || a == b {
			continue
		}
		links = append(links, link{from: index[a], to: index[b], edge: i})
		w, h := MeasureText(e.Label, edgeFont)
		if p.g.horizontal() {
			labelRoom = max(labelRoom, w/arrowLabelShare)
		} else if e.Label != "" {
			labelRoom = max(labelRoom, h)
		}
	}
	placed := layered(sizes, links, layerOptions{
		horizontal: p.g.horizontal(), flipped: p.g.flipped(), labelRoom: labelRoom,
	})

	dx, dy := 0.0, 0.0
	size := Bounds{Width: placed.size.Width, Height: placed.size.Height}
	if group != "" {
		dx, dy = zonePad, zoneHeader
		w, _ := MeasureText(p.groupLabel(group), groupFont)
		inner := max(size.Width, w)
		dx += (inner - size.Width) / 2
		size.Width, size.Height = snap(inner+2*zonePad), snap(size.Height+zoneHeader+zonePad)
		if len(items) == 0 {
			size.Width, size.Height = max(size.Width, minNodeWidth), zoneHeader+minNodeHeight
		}
		p.box[group] = size
	}
	for i, id := range items {
		b := p.box[id]
		b.X, b.Y = placed.boxes[i].X+dx, placed.boxes[i].Y+dy
		p.box[id] = b
	}
	for edge, pts := range placed.bends {
		for i := range pts {
			pts[i].X += dx
			pts[i].Y += dy
		}
		p.bends[edge], p.bendIn[edge] = pts, group
	}
}

func (p *placer) groupLabel(id string) string {
	for _, gr := range p.g.Groups {
		if gr.ID == id && gr.Label != "" {
			return gr.Label
		}
	}

	return id
}

// resolve turns relative positions into absolute ones, top-down.
func (p *placer) resolve(group string, x, y float64) {
	for edge, in := range p.bendIn {
		if in != group {
			continue
		}
		for i := range p.bends[edge] {
			p.bends[edge][i].X += x
			p.bends[edge][i].Y += y
		}
	}
	for _, id := range p.kids[group] {
		b := p.box[id]
		b.X, b.Y = math.Round(b.X+x), math.Round(b.Y+y)
		p.box[id] = b
		if p.isZone[id] {
			p.resolve(id, b.X, b.Y)
		}
	}
}

// zones draws the groups, outer ones first so inner ones end up on top.
func (p *placer) zones() []Element {
	var els []Element
	var walk func(group string, depth int)
	count := 0
	walk = func(group string, depth int) {
		for _, id := range p.kids[group] {
			if !p.isZone[id] {
				continue
			}
			b, c := p.box[id], zonePaints[count%len(zonePaints)]
			count++
			els = append(els, Element{
				"type": TypeRectangle, "id": id, "x": b.X, "y": b.Y, "width": b.Width, "height": b.Height,
				"backgroundColor": c.fill, "fillStyle": "solid", "strokeColor": c.stroke, "strokeWidth": 1.0,
				"opacity": 40.0, "roundness": map[string]any{"type": 3.0},
			}, Element{
				"type": TypeText, "id": p.uniqueID(id + "_title"), "x": b.X + 12, "y": b.Y + 10,
				"text": p.groupLabel(id), "fontSize": float64(groupFont),
			})
			walk(id, depth+1)
		}
	}
	walk("", 0)

	return els
}

func (p *placer) nodesAndEdges() []Element {
	nodes := slices.Clone(p.g.Nodes)
	slices.SortStableFunc(nodes, func(a, b Node) int {
		ba, bb := p.box[a.ID].Center(), p.box[b.ID].Center()
		if p.g.horizontal() {
			ba, bb = Point{ba.Y, ba.X}, Point{bb.Y, bb.X}
		}
		if ba.Y != bb.Y {
			return cmpFloat(ba.Y, bb.Y)
		}

		return cmpFloat(ba.X, bb.X)
	})
	drawn := map[string]bool{}
	for id := range p.isZone {
		drawn[id] = true
	}
	arrows := p.arrows()
	els := make([]Element, 0, len(nodes)+len(arrows))
	flush := func() {
		for i, e := range p.g.Edges {
			if arrows[i] != nil && drawn[e.From] && drawn[e.To] {
				els = append(els, arrows[i])
				arrows[i] = nil
			}
		}
	}
	for _, n := range nodes {
		els = append(els, p.nodeElement(n))
		drawn[n.ID] = true
		flush()
	}

	return els
}

// labelOf sets the color because a label otherwise takes its container's
// stroke color, which is hard to read on the matching fill.
func labelOf(text string, size float64) map[string]any {
	return map[string]any{"text": text, "fontSize": size, "strokeColor": "#1e1e1e"}
}

func (p *placer) nodeElement(n Node) Element {
	shape, color := n.Shape, n.Color
	if shape == "" {
		shape = TypeRectangle
	}
	if color == "" {
		color = map[string]string{TypeRectangle: "blue", TypeEllipse: "green", TypeDiamond: "yellow"}[shape]
	}
	c := palette[color]
	if n.Fill != "" {
		c.fill = n.Fill
	}
	if n.Stroke != "" {
		c.stroke = n.Stroke
	}
	b := p.box[n.ID]
	label := labelOf(p.label[n.ID], nodeFont)
	if ratio, ok := contrast("#1e1e1e", c.fill); ok && ratio < minContrast {
		label["strokeColor"] = "#ffffff"
	}
	e := Element{
		"type": shape, "id": n.ID, "x": b.X, "y": b.Y, "width": b.Width, "height": b.Height,
		"backgroundColor": c.fill, "fillStyle": "solid", "strokeColor": c.stroke, "label": label,
	}
	if shape == TypeRectangle {
		e["roundness"] = map[string]any{"type": 3.0}
	}

	return e
}

// arrows builds one arrow per drawn edge, nil for hidden ones.
func (p *placer) arrows() []Element {
	total := map[[2]string]int{}
	for _, e := range p.g.Edges {
		total[[2]string{e.From, e.To}]++
	}
	seen := map[[2]string]int{}
	loops := 0
	out := make([]Element, len(p.g.Edges))
	for i, e := range p.g.Edges {
		key := [2]string{e.From, e.To}
		nth := seen[key]
		seen[key]++
		if e.Hidden {
			continue
		}
		// Parallel edges leave from different places along the side.
		slot := 0.5 + (float64(nth)-float64(total[key]-1)/2)*min(0.25, 0.8/float64(total[key]))
		pts, from, to, looped := p.route(i, e, slot, loops)
		if looped {
			loops++
		}
		out[i] = arrowElement(p.uniqueID(fmt.Sprintf("e%d", i+1)), e, pts, from, to)
		if len(pts) > 2 && !looped {
			out[i]["roundness"] = map[string]any{"type": 2.0}
		}
	}

	return out
}

func arrowElement(id string, e Edge, pts []Point, from, to Point) Element {
	for i := range pts {
		pts[i] = Point{X: math.Round(pts[i].X), Y: math.Round(pts[i].Y)}
	}
	head := func(s string) any {
		if s == "" {
			return nil
		}

		return s
	}
	bind := func(id string, fixed Point) map[string]any {
		return map[string]any{"elementId": id, "fixedPoint": []any{fixed.X, fixed.Y}}
	}
	el := withAbsolutePoints(Element{
		"type": TypeArrow, "id": id, "strokeColor": "#1e1e1e", "strokeWidth": 2.0,
		"startArrowhead": head(e.StartHead), "endArrowhead": head(e.EndHead),
		"startBinding": bind(e.From, from), "endBinding": bind(e.To, to),
	}, pts)
	if e.Style != "" && e.Style != "solid" {
		el["strokeStyle"] = e.Style
	}
	if e.Bold {
		el["strokeWidth"] = 4.0
	}
	if e.Label != "" {
		el["label"] = labelOf(e.Label, edgeFont)
	}

	return el
}

const loopGap = 40

// route returns the points of an edge and where it is fixed to its two boxes.
// It works in flow coordinates (u across the flow, v along it) so the four
// directions share one implementation.
func (p *placer) route(i int, e Edge, slot float64, loops int) (pts []Point, from, to Point, looped bool) {
	f := flow{horizontal: p.g.horizontal(), flipped: p.g.flipped()}
	a, b := f.in(p.box[e.From]), f.in(p.box[e.To])
	exit, entry := Point{X: slot, Y: 1}, Point{X: slot, Y: 0}

	switch {
	case e.From == e.To || a.Contains(b) || b.Contains(a):
		exit, entry = Point{X: 1, Y: 0.25}, Point{X: 1, Y: 0.75}
		out := max(a.Right(), b.Right()) + loopGap
		pts = []Point{a.at(exit), {X: out, Y: a.at(exit).Y}, {X: out, Y: b.at(entry).Y}, b.at(entry)}
		looped = true
	case b.Y >= a.Bottom():
		pts = []Point{a.at(exit)}
		for _, bend := range p.bends[i] {
			if q := f.point(bend); q.Y > a.Bottom() && q.Y < b.Y {
				pts = append(pts, q)
			}
		}
		pts = append(pts, b.at(entry))
	case a.Y < b.Bottom():
		// Side by side: connect the facing sides.
		exit, entry = Point{X: 1, Y: slot}, Point{X: 0, Y: slot}
		if b.Center().X < a.Center().X {
			exit, entry = entry, exit
		}
		pts = []Point{a.at(exit), b.at(entry)}
	default:
		// Against the flow: run around everything between the two boxes.
		exit, entry = Point{X: 1, Y: 0.5}, Point{X: 1, Y: 0.5}
		out := max(a.Right(), b.Right())
		for id, box := range p.box {
			if q := f.in(box); !p.isZone[id] && q.Y < a.Bottom() && q.Bottom() > b.Y {
				out = max(out, q.Right())
			}
		}
		out += loopGap * float64(1+loops%4)
		pts = []Point{a.at(exit), {X: out, Y: a.at(exit).Y}, {X: out, Y: b.at(entry).Y}, b.at(entry)}
		looped = true
	}
	for k := range pts {
		pts[k] = f.point(pts[k])
	}

	return pts, f.ratio(exit), f.ratio(entry), looped
}

// flow maps between scene coordinates and flow coordinates. The mapping is its
// own inverse for all four directions.
type flow struct{ horizontal, flipped bool }

func (f flow) point(p Point) Point {
	if f.horizontal {
		// v = ±x, u = y
		if f.flipped {
			return f.flipHorizontal(p)
		}

		return Point{X: p.Y, Y: p.X}
	}
	if f.flipped {
		return Point{X: p.X, Y: -p.Y}
	}

	return p
}

// flipHorizontal reflects across the line x = -y, which is an involution.
func (flow) flipHorizontal(p Point) Point { return Point{X: -p.Y, Y: -p.X} }

func (f flow) in(b Bounds) Bounds {
	return boundsOf([]Point{f.point(Point{b.X, b.Y}), f.point(Point{b.Right(), b.Bottom()})})
}

// ratio maps a fixed point (0 to 1 on both axes) back to scene orientation.
func (f flow) ratio(p Point) Point {
	switch {
	case f.horizontal && f.flipped:
		return Point{X: 1 - p.Y, Y: 1 - p.X}
	case f.horizontal:
		return Point{X: p.Y, Y: p.X}
	case f.flipped:
		return Point{X: p.X, Y: 1 - p.Y}
	}

	return p
}
