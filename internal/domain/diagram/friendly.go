package diagram

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// This file lets people, and models quoting them, use everyday words: names
// instead of ids, "light blue" instead of a hex code, "box" or "decision"
// instead of a shape type.

var colorWords = map[string]string{
	"grey": "gray", "cyan": "teal", "turquoise": "teal", "mint": "teal", "aqua": "teal",
	"violet": "purple", "lavender": "purple", "magenta": "pink", "rose": "pink",
	"lime": "green", "gold": "yellow", "amber": "orange", "crimson": "red", "navy": "blue", "sky": "blue",
}

var shapeWords = map[string]string{
	"box": TypeRectangle, "square": TypeRectangle, "rect": TypeRectangle, "card": TypeRectangle, "process": TypeRectangle,
	"circle": TypeEllipse, "oval": TypeEllipse, "round": TypeEllipse, "start": TypeEllipse, "end": TypeEllipse,
	"rhombus": TypeDiamond, "decision": TypeDiamond, "condition": TypeDiamond, "question": TypeDiamond,
}

var directionWords = map[string]string{
	"td": DirectionDown, "tb": DirectionDown, "down": DirectionDown, "top to bottom": DirectionDown, "vertical": DirectionDown,
	"bt": DirectionUp, "up": DirectionUp, "bottom to top": DirectionUp,
	"lr": DirectionRight, "right": DirectionRight, "left to right": DirectionRight, "horizontal": DirectionRight,
	"rl": DirectionLeft, "left": DirectionLeft, "right to left": DirectionLeft,
}

var styleWords = map[string]string{
	"solid": "solid", "normal": "solid", "dashed": "dashed", "dash": "dashed", "dotted": "dotted", "dots": "dotted", "dot": "dotted",
}

var actionWords = map[string]string{
	"left": "align_left", "center": "align_center", "right": "align_right",
	"top": "align_top", "middle": "align_middle", "bottom": "align_bottom",
	"horizontal": "distribute_horizontal", "distribute_horizontally": "distribute_horizontal", "spread_horizontal": "distribute_horizontal",
	"vertical": "distribute_vertical", "distribute_vertically": "distribute_vertical", "spread_vertical": "distribute_vertical",
}

// plain lowercases s and treats hyphens, underscores and runs of spaces alike.
func plain(s string) string {
	return strings.Join(strings.Fields(strings.NewReplacer("-", " ", "_", " ").Replace(strings.ToLower(s))), " ")
}

func word(words map[string]string, s string) string {
	if w, ok := words[plain(s)]; ok {
		return w
	}

	return s
}

// colorName returns the palette name for a description such as "Light Blue",
// or "".
func colorName(s string) string {
	name := plain(s)
	for _, shade := range []string{"light ", "dark ", "pale ", "bright ", "pastel "} {
		name = strings.TrimPrefix(name, shade)
	}
	name = word(colorWords, name)
	if _, ok := palette[name]; ok {
		return name
	}

	return ""
}

var reHexColor = regexp.MustCompile(`^#[0-9a-fA-F]{3}([0-9a-fA-F]{3})?$`)

// didYouMean returns a hint naming the closest option, or "".
func didYouMean(s string, options []string) string {
	if best := closest(s, options); best != "" {
		return fmt.Sprintf(" Did you mean %q?", best)
	}

	return ""
}

func closest(s string, options []string) string {
	want := plain(s)
	best, bestDistance := "", 3
	for _, o := range options {
		have := plain(o)
		// Short words are all close to each other, so allow fewer typos there.
		limit := min(2, max(len(want), len(have))/4)
		if d := editDistance(want, have); d <= limit && d < bestDistance {
			best, bestDistance = o, d
		}
	}

	return best
}

// maxCompared bounds the length of words that are checked for typos.
const maxCompared = 64

// editDistance counts the typos between a and b.
func editDistance(a, b string) int {
	x, y := []rune(a), []rune(b)
	if len(x) > maxCompared || len(y) > maxCompared {
		return maxCompared
	}
	row := make([]int, len(y)+1)
	for j := range row {
		row[j] = j
	}
	for i, r := range x {
		diagonal := row[0]
		row[0] = i + 1
		for j, q := range y {
			cost := diagonal
			if r != q {
				cost = min(diagonal, row[j], row[j+1]) + 1
			}
			diagonal, row[j+1] = row[j+1], cost
		}
	}

	return row[len(y)]
}

// Finder looks elements up by id or by the text people see on them.
type Finder struct {
	ids    map[string]int
	labels map[string]string
}

// NewFinder returns a Finder for els.
func NewFinder(els []Element) *Finder {
	drawn := Drawn(els)
	f := &Finder{ids: indexByID(drawn), labels: Labels(drawn)}
	for _, e := range drawn { // the label of a shape names the shape
		if e.Str("containerId") != "" {
			delete(f.labels, e.ID())
		}
	}

	return f
}

// ID returns the id of the element ref names.
func (f *Finder) ID(ref string) (string, error) {
	if _, ok := f.ids[ref]; ok && ref != "" {
		return ref, nil
	}
	var found []string
	names := make([]string, 0, len(f.ids))
	for id := range f.ids {
		names = append(names, id)
		label := f.labels[id]
		if label != "" {
			names = append(names, label)
		}
		if ref != "" && (plain(label) == plain(ref) || plain(id) == plain(ref)) {
			found = append(found, id)
		}
	}
	slices.Sort(found)
	slices.Sort(names)
	switch len(found) {
	case 0:
		return "", Invalidf("There is nothing called %q in this diagram.%s Use describe_diagram to see what it contains.", ref, didYouMean(ref, names))
	case 1:
		return found[0], nil
	}

	return "", Invalidf("%d elements are called %q. Say which one by its id: %s.", len(found), ref, strings.Join(found, ", "))
}

// friendlyPatch translates everyday words in an update of e.
func friendlyPatch(e, patch Element) (Element, error) {
	out := patch.Clone()
	if c, ok := out["color"]; ok {
		delete(out, "color")
		s, _ := c.(string)
		name := colorName(s)
		switch {
		case e.IsShape() && name != "":
			out["backgroundColor"], out["strokeColor"] = palette[name].fill, palette[name].stroke
		case e.IsShape() && reHexColor.MatchString(s):
			out["backgroundColor"] = s
		case name != "":
			out["strokeColor"] = palette[name].stroke
		case reHexColor.MatchString(s):
			out["strokeColor"] = s
		default:
			return nil, unknownColor(s)
		}
	}
	for key, pick := range map[string]func(paint) string{
		"backgroundColor": func(p paint) string { return p.fill },
		"strokeColor":     func(p paint) string { return p.stroke },
	} {
		if name := colorName(out.Str(key)); name != "" {
			out[key] = pick(palette[name])
		}
	}

	return out, nil
}

func unknownColor(s string) error {
	return Invalidf("I don't know the color %q.%s Use %s, or a hex code such as #a5d8ff.", s, didYouMean(s, Colors), strings.Join(Colors, ", "))
}

// friendly returns a copy of g in the exact terms Layout needs. Edges and
// groups may use labels instead of ids, and may name nodes that were not
// listed: those are added.
func (g *Graph) friendly() (*Graph, error) {
	out := *g
	out.Direction = word(directionWords, g.Direction)
	out.Nodes, out.Edges, out.Groups = slices.Clone(g.Nodes), slices.Clone(g.Edges), slices.Clone(g.Groups)
	groups, all := map[string]string{}, map[string]string{}
	for _, gr := range out.Groups {
		groups[gr.ID] = gr.Label
	}
	maps.Copy(all, groups)
	for i, n := range out.Nodes {
		if n.Group != "" {
			id, err := named(groups, "group", n.Group)
			if err != nil {
				return nil, err
			}
			if _, ok := groups[id]; !ok {
				groups[id], all[id] = "", ""
				out.Groups = append(out.Groups, Group{ID: id})
			}
			out.Nodes[i].Group = id
		}
		all[n.ID] = n.Label
		out.Nodes[i].Shape = word(shapeWords, n.Shape)
		if n.Color == "" {
			continue
		}
		switch name := colorName(n.Color); {
		case name != "":
			out.Nodes[i].Color = name
		case reHexColor.MatchString(n.Color):
			out.Nodes[i].Color, out.Nodes[i].Fill, out.Nodes[i].Stroke = "", n.Color, "#1e1e1e"
		default:
			return nil, unknownColor(n.Color)
		}
	}
	for i := range out.Edges {
		e := &out.Edges[i]
		e.Style = word(styleWords, e.Style)
		for _, end := range []*string{&e.From, &e.To} {
			if *end == "" {
				return nil, Invalidf("Connection %d is missing where it starts or ends. Give both from and to.", i+1)
			}
			id, err := named(all, "box", *end)
			if err != nil {
				return nil, err
			}
			if _, ok := all[id]; !ok {
				all[id] = ""
				out.Nodes = append(out.Nodes, Node{ID: id})
			}
			*end = id
		}
	}

	return &out, nil
}

// named returns the id ref stands for among ids and their labels, or ref
// itself when it is a new name. A likely typo is an error.
func named(known map[string]string, what, ref string) (string, error) {
	if _, ok := known[ref]; ok {
		return ref, nil
	}
	var found []string
	names := make([]string, 0, 2*len(known))
	for id, label := range known {
		names = append(names, id, label)
		if plain(id) == plain(ref) || plain(label) == plain(ref) {
			found = append(found, id)
		}
	}
	slices.Sort(found)
	slices.Sort(names)
	switch len(found) {
	case 0:
		if hint := didYouMean(ref, names); hint != "" {
			return "", Invalidf("There is no %s called %q.%s If it is a new one, add it to the list.", what, ref, hint)
		}

		return ref, nil
	case 1:
		return found[0], nil
	}

	return "", Invalidf("%d of the listed items are called %q. Use the id: %s.", len(found), ref, strings.Join(found, ", "))
}
