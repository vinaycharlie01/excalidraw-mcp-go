package diagram

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// ElementInfo is the compact view of one element.
type ElementInfo struct {
	ID     string `json:"id"`
	Type   string `json:"type"`
	Text   string `json:"text,omitempty"`
	Fill   string `json:"fill,omitempty"`
	Bounds Bounds `json:"bounds"`
}

// Connection is an arrow between two elements.
type Connection struct {
	ID    string `json:"id"`
	From  string `json:"from,omitempty" jsonschema:"Element id at the start, when bound."`
	To    string `json:"to,omitempty" jsonschema:"Element id at the end, when bound."`
	Label string `json:"label,omitempty"`
}

// Summary describes a diagram without its styling details.
type Summary struct {
	Counts      map[string]int `json:"counts"`
	Bounds      Bounds         `json:"bounds"`
	Elements    []ElementInfo  `json:"elements"`
	Connections []Connection   `json:"connections"`
}

// Describe summarizes the drawn elements. Bound labels are folded into the
// element they belong to.
func Describe(els []Element) Summary {
	drawn := Drawn(els)
	labels := Labels(drawn)
	s := Summary{Counts: map[string]int{}, Elements: []ElementInfo{}, Connections: []Connection{}}
	b, _ := SceneBounds(drawn)
	s.Bounds = roundBounds(b)
	for _, e := range drawn {
		if e.Str("containerId") != "" {
			continue
		}
		s.Counts[e.Type()]++
		start, _ := e.Binding("startBinding")
		end, _ := e.Binding("endBinding")
		if start != "" || end != "" {
			s.Connections = append(s.Connections, Connection{ID: e.ID(), From: start, To: end, Label: labels[e.ID()]})

			continue
		}
		info := ElementInfo{ID: e.ID(), Type: e.Type(), Text: labels[e.ID()], Bounds: roundBounds(e.Bounds())}
		if fill := e.Str("backgroundColor"); fill != "transparent" {
			info.Fill = fill
		}
		s.Elements = append(s.Elements, info)
	}

	return s
}

func roundBounds(b Bounds) Bounds {
	return Bounds{X: math.Round(b.X), Y: math.Round(b.Y), Width: math.Round(b.Width), Height: math.Round(b.Height)}
}

// Title guesses a name for the diagram: its largest standalone text, else the
// first label.
func Title(els []Element) string {
	best, bestSize := "", 0.0
	first := ""
	for _, e := range Drawn(els) {
		if e.Type() == TypeText && e.Str("containerId") == "" {
			if size := e.Num("fontSize", defaultFontSize); size > bestSize {
				best, bestSize = e.Str("text"), size
			}
		}
		if first == "" {
			first = e.LabelText()
		}
	}
	if best == "" {
		best = first
	}

	return strings.Join(strings.Fields(best), " ")
}

// Change lists the fields of one element that differ.
type Change struct {
	ID     string   `json:"id"`
	Type   string   `json:"type"`
	Text   string   `json:"text,omitempty"`
	Fields []string `json:"fields"`
}

// Diff is the difference between two diagrams.
type Diff struct {
	Added   []ElementInfo `json:"added"`
	Removed []ElementInfo `json:"removed"`
	Changed []Change      `json:"changed"`
}

// volatileFields change on every save and say nothing about the drawing.
var volatileFields = []string{"version", "versionNonce", "updated", "index", "seed"}

// Compare reports what changed from before to after. Both sides are completed
// first, so shorthand and editor-saved forms of one element compare equal
// where they draw the same.
func Compare(before, after []Element) Diff {
	a, b := Expand(before), Expand(after)
	d := Diff{Added: []ElementInfo{}, Removed: []ElementInfo{}, Changed: []Change{}}
	old, cur := indexByID(a), indexByID(b)
	labels := [2]map[string]string{Labels(a), Labels(b)}
	info := func(e Element, side int) ElementInfo {
		return ElementInfo{ID: e.ID(), Type: e.Type(), Text: labels[side][e.ID()], Bounds: roundBounds(e.Bounds())}
	}
	for _, e := range a {
		if _, ok := cur[e.ID()]; !ok && e.Str("containerId") == "" {
			d.Removed = append(d.Removed, info(e, 0))
		}
	}
	for _, e := range b {
		if e.Str("containerId") != "" {
			continue
		}
		at, ok := old[e.ID()]
		if !ok {
			d.Added = append(d.Added, info(e, 1))

			continue
		}
		fields := changedFields(a[at], e)
		if labels[0][e.ID()] != labels[1][e.ID()] && !slices.Contains(fields, "text") {
			fields = append(fields, "text")
		}
		if len(fields) > 0 {
			d.Changed = append(d.Changed, Change{ID: e.ID(), Type: e.Type(), Text: labels[1][e.ID()], Fields: fields})
		}
	}

	return d
}

func changedFields(a, b Element) []string {
	keys := map[string]bool{}
	for k := range a {
		keys[k] = true
	}
	for k := range b {
		keys[k] = true
	}
	fields := []string{}
	for k := range keys {
		if slices.Contains(volatileFields, k) || k == "boundElements" || reflect.DeepEqual(a[k], b[k]) {
			continue
		}
		fields = append(fields, k)
	}
	sort.Strings(fields)

	return fields
}

// Severities of an Issue.
const (
	SeverityError   = "error"
	SeverityWarning = "warning"
)

// Issue is one problem found by Lint.
type Issue struct {
	Severity  string `json:"severity" jsonschema:"error: the diagram is broken. warning: it renders but reads badly."`
	Rule      string `json:"rule"`
	ElementID string `json:"elementId,omitempty"`
	Message   string `json:"message"`
}

const (
	minFontSize    = 14
	minContrast    = 3.0 // WCAG AA for large text; diagram text is 16px and up
	overlapPercent = 0.05
)

var knownTypes = []string{
	TypeRectangle, TypeEllipse, TypeDiamond, TypeText, TypeArrow, TypeLine,
	TypeFreedraw, TypeImage, TypeFrame, "magicframe", "embeddable", "iframe",
}

// Lint checks a batch or a stored scene for mistakes that break the diagram or
// make it hard to read. Errors come first.
func Lint(els []Element) []Issue {
	l := linter{issues: []Issue{}, ids: map[string]bool{}}
	l.structure(els)
	drawn := Drawn(Resolve(nil, els))
	l.references(els, drawn)
	l.readability(drawn)
	l.overlaps(drawn)
	slices.SortStableFunc(l.issues, func(a, b Issue) int { return strings.Compare(a.Severity, b.Severity) })

	return l.issues
}

type linter struct {
	issues []Issue
	ids    map[string]bool
}

func (l *linter) add(severity, rule string, e Element, format string, args ...any) {
	l.issues = append(l.issues, Issue{
		Severity: severity, Rule: rule, ElementID: e.ID(), Message: fmt.Sprintf(format, args...),
	})
}

func (l *linter) structure(els []Element) {
	hasCamera := false
	for i, e := range els {
		if e.Type() == TypeCamera {
			hasCamera = true
			if offRatio(e) {
				l.add(SeverityWarning, "camera-ratio", e, "camera %gx%g is not 4:3 and will look distorted", e.Num("width", 0), e.Num("height", 0))
			}
			if e.Num("width", 0) <= 0 || e.Num("height", 0) <= 0 {
				l.add(SeverityError, "camera-size", e, "cameraUpdate at index %d needs a positive width and height", i)
			}
		}
		if e.IsPseudo() {
			continue
		}
		if !slices.Contains(knownTypes, e.Type()) {
			l.add(SeverityError, "unknown-type", e, "element %d has unknown type %q", i, e.Type())

			continue
		}
		switch id := e.ID(); {
		case id == "":
			l.add(SeverityError, "missing-id", e, "%s at index %d has no id", e.Type(), i)
		case l.ids[id]:
			l.add(SeverityError, "duplicate-id", e, "id %q is used more than once; never reuse an id, even after deleting it", id)
		default:
			l.ids[id] = true
		}
		l.geometry(e)
	}
	if !hasCamera && len(els) > 0 {
		l.add(SeverityWarning, "no-camera", Element{}, "no cameraUpdate: the view falls back to 1024x768 at 0,0 and may cut the diagram off")
	}
}

func (l *linter) geometry(e Element) {
	for _, key := range []string{"x", "y"} {
		if _, ok := e[key].(float64); !ok {
			l.add(SeverityError, "missing-position", e, "%s is missing or not a number", key)
		}
	}
	switch {
	case e.Type() == TypeText:
		if e.Str("text") == "" {
			l.add(SeverityError, "empty-text", e, "text element has no text")
		}
	case e.IsLinear():
		if len(e.Points()) < 2 {
			l.add(SeverityWarning, "missing-points", e, "%s has fewer than two points", e.Type())
		}
	case e.Num("width", 0) <= 0 || e.Num("height", 0) <= 0:
		l.add(SeverityError, "missing-size", e, "%s needs a positive width and height", e.Type())
	}
}

func (l *linter) references(all, drawn []Element) {
	// A restored checkpoint can hold the targets, so they cannot be checked here.
	if RestoreID(all) != "" {
		return
	}
	present := indexByID(drawn)
	check := func(e Element, rule, id string) {
		if _, ok := present[id]; id != "" && !ok {
			l.add(SeverityError, rule, e, "refers to element %q, which does not exist", id)
		}
	}
	for _, e := range drawn {
		start, _ := e.Binding("startBinding")
		end, _ := e.Binding("endBinding")
		check(e, "dangling-binding", start)
		check(e, "dangling-binding", end)
		check(e, "dangling-container", e.Str("containerId"))
	}
	for _, e := range all {
		if e.Type() != TypeDelete {
			continue
		}
		for id := range deleteIDs(e) {
			if !l.ids[id] {
				l.add(SeverityWarning, "delete-unknown", e, "deletes %q, which was never drawn", id)
			}
		}
	}
}

func (l *linter) readability(drawn []Element) {
	for i, e := range drawn {
		text, size, color := e.Str("text"), e.Num("fontSize", defaultFontSize), e.Str("strokeColor")
		if e.Type() != TypeText {
			label, _ := e["label"].(map[string]any)
			text, size, color = e.LabelText(), Element(label).Num("fontSize", defaultFontSize), Element(label).Str("strokeColor")
			if color == "" { // Excalidraw colors a label like its container
				color = e.Str("strokeColor")
			}
		}
		if text == "" {
			continue
		}
		if size < minFontSize {
			l.add(SeverityWarning, "small-text", e, "font size %g is below %d and hard to read", size, minFontSize)
		}
		if strings.ContainsFunc(text, isEmoji) {
			l.add(SeverityWarning, "emoji", e, "emoji do not render in Excalidraw's font")
		}
		if color == "" {
			color = "#1e1e1e"
		}
		fill := backgroundAt(drawn[:i], e)
		if e.Type() != TypeText && solid(e) {
			fill = e.Str("backgroundColor")
		}
		if ratio, ok := contrast(color, fill); ok && ratio < minContrast {
			l.add(SeverityWarning, "low-contrast", e, "text %s on %s has a contrast of %.1f; use at least %g", color, fill, ratio, minContrast)
		}
		if e.IsShape() {
			longest := 0.0
			for word := range strings.FieldsSeq(text) {
				longest = max(longest, lineWidth(word, size))
			}
			if area := labelArea(e.Type(), e.Num("width", 0)); longest > area && area > 0 {
				l.add(SeverityWarning, "label-overflow", e, "the longest word of the label needs %.0f px but only %.0f fit; widen the shape", longest, area)
			}
		}
	}
}

// overlaps reports shapes that partly cover each other. Full containment is a
// zone or a card and is intended.
func (l *linter) overlaps(drawn []Element) {
	const maxShapes = 400 // pairwise check; beyond this it costs more than it tells
	shapes := slices.DeleteFunc(slices.Clone(drawn), func(e Element) bool { return !e.IsShape() })
	if len(shapes) > maxShapes {
		return
	}
	for i, a := range shapes {
		for _, b := range shapes[i+1:] {
			ba, bb := a.Bounds(), b.Bounds()
			smaller := min(ba.Width*ba.Height, bb.Width*bb.Height)
			if ba.Contains(bb) || bb.Contains(ba) || ba.Overlap(bb) <= smaller*overlapPercent {
				continue
			}
			l.add(SeverityWarning, "overlap", b, "partly covers %q", a.ID())
		}
	}
}

func solid(e Element) bool {
	fill := e.Str("backgroundColor")

	return fill != "" && fill != "transparent" && e.Num("opacity", 100) >= 60
}

// backgroundAt returns the fill of the topmost solid shape behind e, or white.
func backgroundAt(below []Element, e Element) string {
	for _, s := range slices.Backward(below) {
		if s.IsShape() && solid(s) && s.Bounds().Contains(e.Bounds()) {
			return s.Str("backgroundColor")
		}
	}

	return "#ffffff"
}

func isEmoji(r rune) bool {
	return (r >= 0x1F300 && r <= 0x1FAFF) || (r >= 0x2600 && r <= 0x27BF)
}

func contrast(a, b string) (float64, bool) {
	la, okA := luminance(a)
	lb, okB := luminance(b)
	if !okA || !okB {
		return 0, false
	}

	return (max(la, lb) + 0.05) / (min(la, lb) + 0.05), true
}

// luminance is the WCAG relative luminance of #rgb or #rrggbb.
func luminance(hex string) (float64, bool) {
	hex, ok := strings.CutPrefix(hex, "#")
	if ok && len(hex) == 3 {
		hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
	}
	if !ok || len(hex) != 6 {
		return 0, false
	}
	n, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return 0, false
	}
	channel := func(shift uint) float64 {
		c := float64(n>>shift&0xff) / 255
		if c <= 0.04045 {
			return c / 12.92
		}

		return math.Pow((c+0.055)/1.055, 2.4)
	}

	return 0.2126*channel(16) + 0.7152*channel(8) + 0.0722*channel(0), true
}
