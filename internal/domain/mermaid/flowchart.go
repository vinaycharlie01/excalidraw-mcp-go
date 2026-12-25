package mermaid

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/domain/diagram"
)

// shapes lists the node delimiters, longest opening first so "((" is tried
// before "(". The closing of a trapezoid can be either slash.
var shapes = []struct {
	open   string
	closes []string
	shape  string
	color  string
}{
	{"(((", []string{")))"}, diagram.TypeEllipse, ""},
	{"((", []string{"))"}, diagram.TypeEllipse, ""},
	{"([", []string{"])"}, diagram.TypeEllipse, ""},
	{"[(", []string{")]"}, diagram.TypeRectangle, "teal"}, // database
	{"[[", []string{"]]"}, diagram.TypeRectangle, "purple"},
	{"{{", []string{"}}"}, diagram.TypeRectangle, "orange"},
	{"[/", []string{"/]", `\]`}, diagram.TypeRectangle, "orange"},
	{`[\`, []string{`\]`, "/]"}, diagram.TypeRectangle, "orange"},
	{"[", []string{"]"}, diagram.TypeRectangle, ""},
	{"(", []string{")"}, diagram.TypeRectangle, ""},
	{"{", []string{"}"}, diagram.TypeDiamond, ""},
	{">", []string{"]"}, diagram.TypeRectangle, "pink"},
}

var (
	// A dash or dot inside an id must sit between word characters, so "A-->B"
	// and "A-.->B" end the id at "A".
	reNodeID = regexp.MustCompile(`^[\p{L}\p{N}_]+(?:[-.][\p{L}\p{N}_]+)*`)
	reLink   = regexp.MustCompile(`^\s*([<xo]?)(-{2,}|={2,}|-\.+-|~{3,})([>xo]?)\s*(?:\|([^|]*)\|)?\s*`)
	// "-- text -->", "== text ==>" and "-. text .->".
	reTextLink = regexp.MustCompile(`^\s*([<xo]?)(--|==|-\.)\s*(.+?)\s*(-{2,}|={2,}|\.+-)([>xo]?)\s*`)
	reClass    = regexp.MustCompile(`^:::([\w-]+)`)
	reHex      = regexp.MustCompile(`^#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)
	reSubgraph = regexp.MustCompile(`^([^\s\[]+)\s*\[(.+)\]$`)
)

type style struct{ fill, stroke string }

type flowParser struct {
	warner
	g       *diagram.Graph
	node    map[string]int // id -> index in g.Nodes
	groups  []string       // stack of open subgraphs
	isGroup map[string]bool
	classes map[string]style
	classOf map[string]string
	styles  map[string]style
}

func parseFlowchart(title string, lines []line) (Diagram, []string, error) {
	p := &flowParser{
		g:    &diagram.Graph{Title: title, Direction: diagram.DirectionDown},
		node: map[string]int{}, isGroup: map[string]bool{}, classes: map[string]style{},
		classOf: map[string]string{}, styles: map[string]style{},
	}
	// "graph TD; A-->B" puts the first statement on the header line.
	head, rest, _ := strings.Cut(lines[0].text, ";")
	if f := strings.Fields(head); len(f) > 1 {
		dir := strings.ToUpper(f[1])
		if dir == "TD" {
			dir = diagram.DirectionDown
		}
		if len(f) > 2 || !oneOf(dir, diagram.DirectionDown, diagram.DirectionUp, diagram.DirectionLeft, diagram.DirectionRight) {
			return nil, nil, diagram.Invalidf("line %d: unknown direction in %q; use TB, TD, BT, LR or RL", lines[0].number, truncate(head))
		}
		p.g.Direction = dir
	}
	lines[0].text = rest
	// Subgraph ids must be known before any edge that refers to them.
	for _, l := range lines {
		for _, st := range statements(l.text) {
			if word, name := firstWord(st); word == "subgraph" {
				id, _ := subgraphName(name)
				p.isGroup[id] = true
			}
		}
	}
	for _, l := range lines {
		for _, st := range statements(l.text) {
			if err := p.statement(line{number: l.number, text: st}); err != nil {
				return nil, nil, err
			}
		}
	}
	if len(p.groups) > 0 {
		return nil, nil, diagram.Invalidf("subgraph %q is not closed with end", p.groups[len(p.groups)-1])
	}
	p.applyStyles()

	return p.g, p.list, nil
}

// statements splits a line at semicolons outside quotes and brackets.
func statements(s string) []string {
	var out []string
	depth, quoted, start := 0, false, 0
	for i, r := range s {
		switch r {
		case '"':
			quoted = !quoted
		case '[', '(', '{':
			depth++
		case ']', ')', '}':
			depth--
		case ';':
			if !quoted && depth <= 0 {
				out = append(out, strings.TrimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	out = append(out, strings.TrimSpace(s[start:]))
	kept := out[:0]
	for _, st := range out {
		if st != "" {
			kept = append(kept, st)
		}
	}

	return kept
}

func (p *flowParser) statement(l line) error {
	word, rest := firstWord(l.text)
	switch word {
	case "subgraph":
		return p.openSubgraph(l, rest)
	case "end":
		if len(p.groups) == 0 {
			return diagram.Invalidf("line %d: end without subgraph", l.number)
		}
		p.groups = p.groups[:len(p.groups)-1]

		return nil
	case "classDef":
		names, props := firstWord(rest)
		for name := range strings.SplitSeq(names, ",") {
			p.classes[name] = parseStyle(props)
		}

		return nil
	case "class":
		ids, name := firstWord(rest)
		for id := range strings.SplitSeq(ids, ",") {
			p.classOf[strings.TrimSpace(id)] = name
		}

		return nil
	case "style":
		id, props := firstWord(rest)
		p.styles[id] = parseStyle(props)

		return nil
	case "linkStyle", "click", "direction", "accTitle:", "accDescr:":
		p.skip(l)

		return nil
	}

	return p.chain(l)
}

func subgraphName(s string) (id, label string) {
	if m := reSubgraph.FindStringSubmatch(s); m != nil {
		return m[1], plain(m[2])
	}
	label = plain(s)

	return label, label
}

func (p *flowParser) openSubgraph(l line, name string) error {
	id, label := subgraphName(name)
	if id == "" {
		id = fmt.Sprintf("subgraph%d", len(p.g.Groups)+1)
		label = " "
		p.isGroup[id] = true
	}
	for _, gr := range p.g.Groups {
		if gr.ID == id {
			return diagram.Invalidf("line %d: subgraph %q is defined twice", l.number, id)
		}
	}
	p.g.Groups = append(p.g.Groups, diagram.Group{ID: id, Label: label, Parent: p.group()})
	p.groups = append(p.groups, id)

	return nil
}

func (p *flowParser) group() string {
	if len(p.groups) == 0 {
		return ""
	}

	return p.groups[len(p.groups)-1]
}

// chain parses "A & B --> C -- text --> D".
func (p *flowParser) chain(l line) error {
	from, rest, err := p.nodes(l, l.text)
	if err != nil {
		return err
	}
	for rest != "" {
		edge, after, ok := parseLink(rest)
		if !ok {
			return diagram.Invalidf("line %d: expected a link such as --> at %q", l.number, truncate(rest))
		}
		to, next, err := p.nodes(l, after)
		if err != nil {
			return err
		}
		for _, a := range from {
			for _, b := range to {
				e := edge
				e.From, e.To = a, b
				p.g.Edges = append(p.g.Edges, e)
			}
		}
		// "A & B --> C & D" can multiply quickly; stop before it hurts.
		if len(p.g.Edges) > diagram.MaxEdges {
			return diagram.Invalidf("line %d: the flowchart has more than %d edges", l.number, diagram.MaxEdges)
		}
		from, rest = to, next
	}

	return nil
}

func parseLink(s string) (e diagram.Edge, rest string, ok bool) {
	m := reLink.FindStringSubmatch(s)
	// A bare "--" or "==" opens a link that carries its text inline.
	if m == nil || (m[3] == "" && (m[2] == "--" || m[2] == "==")) {
		t := reTextLink.FindStringSubmatch(s)
		if t == nil {
			return e, "", false
		}
		m = []string{t[0], t[1], t[2], t[5], t[3]}
	}
	e = diagram.Edge{Label: plain(m[4]), StartHead: head(m[1]), EndHead: head(m[3])}
	switch m[2][:2] {
	case "==":
		e.Bold = true
	case "-.":
		e.Style = "dashed"
	case "~~":
		e.Hidden = true
	}

	return e, s[len(m[0]):], true
}

func head(s string) string {
	return map[string]string{"<": "arrow", ">": "arrow", "o": "dot", "x": "bar"}[s]
}

// nodes parses one or more nodes joined by "&".
func (p *flowParser) nodes(l line, s string) (ids []string, rest string, err error) {
	for {
		id, after, err := p.oneNode(l, strings.TrimSpace(s))
		if err != nil {
			return nil, "", err
		}
		ids = append(ids, id)
		after = strings.TrimSpace(after)
		next, more := strings.CutPrefix(after, "&")
		if !more {
			return ids, after, nil
		}
		s = next
	}
}

func (p *flowParser) oneNode(l line, s string) (id, rest string, err error) {
	id = reNodeID.FindString(s)
	if id == "" {
		return "", "", diagram.Invalidf("line %d: expected a node id at %q", l.number, truncate(s))
	}
	rest = s[len(id):]
	n := diagram.Node{ID: id}
	described := false
	for _, sh := range shapes {
		body, ok := strings.CutPrefix(rest, sh.open)
		if !ok {
			continue
		}
		label, after, ok := cutLabel(body, sh.closes)
		if !ok {
			return "", "", diagram.Invalidf("line %d: node %q is missing its closing %q", l.number, id, sh.closes[0])
		}
		n.Label, n.Shape, n.Color = plain(label), sh.shape, sh.color
		rest, described = after, true

		break
	}
	if m := reClass.FindStringSubmatch(rest); m != nil {
		p.classOf[id] = m[1]
		rest = rest[len(m[0]):]
	}
	if p.isGroup[id] {
		return id, rest, nil
	}
	at, known := p.node[id]
	switch {
	case !known:
		n.Group = p.group()
		p.node[id] = len(p.g.Nodes)
		p.g.Nodes = append(p.g.Nodes, n)
	default:
		old := &p.g.Nodes[at]
		if described {
			old.Label, old.Shape, old.Color = n.Label, n.Shape, n.Color
		}
		// A node first seen in an edge outside joins the subgraph listing it.
		if old.Group == "" {
			old.Group = p.group()
		}
	}

	return id, rest, nil
}

// cutLabel splits s at the first closing delimiter outside quotes.
func cutLabel(s string, closes []string) (label, rest string, ok bool) {
	quoted := false
	for i := range len(s) {
		if s[i] == '"' {
			quoted = !quoted
		}
		if quoted {
			continue
		}
		for _, c := range closes {
			if strings.HasPrefix(s[i:], c) {
				return s[:i], s[i+len(c):], true
			}
		}
	}

	return "", "", false
}

func parseStyle(props string) style {
	var s style
	for prop := range strings.SplitSeq(props, ",") {
		key, value, _ := strings.Cut(prop, ":")
		value = strings.TrimSpace(value)
		if !reHex.MatchString(value) {
			continue
		}
		switch strings.TrimSpace(key) {
		case "fill":
			s.fill = value
		case "stroke":
			s.stroke = value
		}
	}

	return s
}

func (p *flowParser) applyStyles() {
	for i := range p.g.Nodes {
		n := &p.g.Nodes[i]
		layers := []style{p.classes["default"], p.classes[p.classOf[n.ID]], p.styles[n.ID]}
		for _, s := range layers {
			if s.fill != "" {
				n.Fill = s.fill
			}
			if s.stroke != "" {
				n.Stroke = s.stroke
			}
		}
	}
}
