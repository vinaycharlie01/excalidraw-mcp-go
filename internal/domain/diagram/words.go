package diagram

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// This file puts diagrams and differences into sentences.

func count(n int, singular string) string {
	if n == 1 {
		return "1 " + singular
	}

	return strconv.Itoa(n) + " " + singular + "s"
}

// list joins words like a person would: "a, b and c".
func list(words []string) string {
	if len(words) < 2 {
		return strings.Join(words, "")
	}

	return strings.Join(words[:len(words)-1], ", ") + " and " + words[len(words)-1]
}

func quoted(text, fallback string) string {
	if text == "" {
		return fallback
	}

	return `"` + strings.Join(strings.Fields(text), " ") + `"`
}

// Count says what a diagram is made of, e.g. "3 rectangles and 2 arrows".
func (s Summary) Count() string {
	types := make([]string, 0, len(s.Counts))
	for t := range s.Counts {
		types = append(types, t)
	}
	slices.SortFunc(types, func(a, b string) int {
		if d := s.Counts[b] - s.Counts[a]; d != 0 {
			return d
		}

		return strings.Compare(a, b)
	})
	for i, t := range types {
		if t == TypeText {
			t = "text"
		}
		types[i] = count(s.Counts[types[i]], t)
	}
	if len(types) == 0 {
		return "nothing yet"
	}

	return list(types)
}

// String describes the diagram in words, with the ids needed to edit it.
func (s Summary) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "The diagram has %s.", s.Count())
	names := make(map[string]string, len(s.Elements))
	if len(s.Elements) > 0 {
		b.WriteString("\n\nWhat is in it:")
	}
	for _, e := range s.Elements {
		names[e.ID] = quoted(e.Text, e.ID)
		fmt.Fprintf(&b, "\n- %s: %s, id %s, %gx%g at (%g, %g)", quoted(e.Text, "unnamed"), e.Type, e.ID,
			e.Bounds.Width, e.Bounds.Height, e.Bounds.X, e.Bounds.Y)
		if e.Fill != "" {
			b.WriteString(", filled " + e.Fill)
		}
	}
	if len(s.Connections) > 0 {
		b.WriteString("\n\nHow it connects:")
	}
	name := func(id string) string {
		switch {
		case id == "":
			return "(loose end)"
		case names[id] == "":
			return id
		}

		return names[id]
	}
	for _, c := range s.Connections {
		fmt.Fprintf(&b, "\n- %s → %s", name(c.From), name(c.To))
		if c.Label != "" {
			b.WriteString(", labeled " + quoted(c.Label, ""))
		}
		b.WriteString(" (id " + c.ID + ")")
	}

	return b.String()
}

// changeWords groups fields by what a person sees happen.
var changeWords = []struct {
	verb   string
	fields []string
}{
	{"moved", []string{"x", "y"}},
	{"resized", []string{"width", "height"}},
	{"recolored", []string{"backgroundColor", "strokeColor"}},
	{"reworded", []string{"text"}},
	{"rotated", []string{"angle"}},
	{"rerouted", []string{"points"}},
	{"reconnected", []string{"startBinding", "endBinding"}},
	{"restyled", []string{"fillStyle", "strokeStyle", "strokeWidth", "roughness", "roundness", "opacity", "fontSize", "fontFamily", "startArrowhead", "endArrowhead"}},
}

func (c Change) what() string {
	if slices.Contains(c.Fields, "points") {
		return "rerouted" // moving and resizing a line is one thing to the eye
	}
	var verbs []string
	for _, w := range changeWords {
		if slices.ContainsFunc(w.fields, func(f string) bool { return slices.Contains(c.Fields, f) }) {
			verbs = append(verbs, w.verb)
		}
	}
	if len(verbs) == 0 {
		return "changed (" + strings.Join(c.Fields, ", ") + ")"
	}

	return list(verbs)
}

// String describes the difference in words.
func (d Diff) String() string {
	if len(d.Added)+len(d.Removed)+len(d.Changed) == 0 {
		return "Nothing changed: both diagrams look the same."
	}
	var parts, lines []string
	for _, group := range []struct {
		verb  string
		items []ElementInfo
	}{{"added", d.Added}, {"removed", d.Removed}} {
		if len(group.items) > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", len(group.items), group.verb))
		}
		for _, e := range group.items {
			lines = append(lines, fmt.Sprintf("\n- %s %s: %s, id %s", strings.ToUpper(group.verb[:1])+group.verb[1:], quoted(e.Text, "unnamed"), e.Type, e.ID))
		}
	}
	if len(d.Changed) > 0 {
		parts = append(parts, fmt.Sprintf("%d changed", len(d.Changed)))
	}
	for _, c := range d.Changed {
		lines = append(lines, fmt.Sprintf("\n- %s was %s (id %s)", quoted(c.Text, "An unnamed "+c.Type), c.what(), c.ID))
	}

	return "What changed: " + list(parts) + "." + strings.Join(lines, "")
}
