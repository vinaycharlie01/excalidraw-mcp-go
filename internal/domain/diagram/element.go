// Package diagram is the domain core: Excalidraw elements and the pure rules
// that resolve, inspect, edit, lay out and complete them. It performs no I/O
// and depends on nothing outside the standard library.
package diagram

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strconv"
	"strings"
)

// MaxInputBytes bounds any serialized diagram accepted from a client (5 MB).
const MaxInputBytes = 5 * 1024 * 1024

// Element types. The pseudo types steer the viewer and are never drawn.
const (
	TypeRectangle = "rectangle"
	TypeEllipse   = "ellipse"
	TypeDiamond   = "diamond"
	TypeText      = "text"
	TypeArrow     = "arrow"
	TypeLine      = "line"
	TypeFreedraw  = "freedraw"
	TypeImage     = "image"
	TypeFrame     = "frame"

	TypeCamera  = "cameraUpdate"
	TypeDelete  = "delete"
	TypeRestore = "restoreCheckpoint"
)

// InvalidError reports input that breaks a diagram rule. Its message is safe
// to show to the client.
type InvalidError struct{ Msg string }

func (e *InvalidError) Error() string { return e.Msg }

// Invalidf returns an *InvalidError.
func Invalidf(format string, args ...any) error {
	return &InvalidError{Msg: fmt.Sprintf(format, args...)}
}

// Element is one Excalidraw element, or a pseudo-element. It stays a JSON
// object so fields this package does not know survive a round trip.
// Elements are treated as immutable: edits work on a Clone.
type Element map[string]any

// Scene is the persisted state of a diagram.
type Scene struct {
	Elements []Element `json:"elements"`
}

// Point is an x,y pair in scene coordinates.
type Point struct{ X, Y float64 }

// ID returns the element id.
func (e Element) ID() string { return scalar(e["id"]) }

// Type returns the element type.
func (e Element) Type() string { return e.Str("type") }

// Str returns a string field, or "" when it is absent or not a string.
func (e Element) Str(key string) string {
	s, _ := e[key].(string)

	return s
}

// Num returns a numeric field, or def when it is absent or not a number.
func (e Element) Num(key string, def float64) float64 {
	if n, ok := e[key].(float64); ok {
		return n
	}

	return def
}

// Has reports whether key is present, even when its value is null.
func (e Element) Has(key string) bool {
	_, ok := e[key]

	return ok
}

// Clone returns a copy whose top-level fields can be set independently.
func (e Element) Clone() Element { return maps.Clone(e) }

// IsPseudo reports whether the element only steers the viewer.
func (e Element) IsPseudo() bool {
	switch e.Type() {
	case TypeCamera, TypeDelete, TypeRestore:
		return true
	}

	return false
}

// IsShape reports whether the element is a container that can hold a label.
func (e Element) IsShape() bool {
	switch e.Type() {
	case TypeRectangle, TypeEllipse, TypeDiamond:
		return true
	}

	return false
}

// IsLinear reports whether the element is drawn from a list of points.
func (e Element) IsLinear() bool {
	switch e.Type() {
	case TypeArrow, TypeLine, TypeFreedraw:
		return true
	}

	return false
}

// Points returns the point offsets of a linear element, skipping malformed ones.
func (e Element) Points() []Point {
	raw, _ := e["points"].([]any)
	out := make([]Point, 0, len(raw))
	for _, r := range raw {
		pair, ok := r.([]any)
		if !ok || len(pair) < 2 {
			continue
		}
		x, okX := pair[0].(float64)
		y, okY := pair[1].(float64)
		if okX && okY {
			out = append(out, Point{X: x, Y: y})
		}
	}

	return out
}

// LabelText returns the text of the shorthand label field.
func (e Element) LabelText() string {
	label, _ := e["label"].(map[string]any)
	s, _ := label["text"].(string)

	return s
}

// Binding returns the element id and fixed point of startBinding or endBinding.
// The point is nil when the binding does not carry one.
func (e Element) Binding(key string) (id string, fixed *Point) {
	b, _ := e[key].(map[string]any)
	id = scalar(b["elementId"])
	if fp, ok := b["fixedPoint"].([]any); ok && len(fp) == 2 {
		x, okX := fp[0].(float64)
		y, okY := fp[1].(float64)
		if okX && okY {
			fixed = &Point{X: x, Y: y}
		}
	}

	return id, fixed
}

// scalar renders a JSON string or number; clients sometimes send numeric ids.
func scalar(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	}

	return ""
}

func pointList(points ...Point) []any {
	out := make([]any, 0, len(points))
	for _, p := range points {
		out = append(out, []any{p.X, p.Y})
	}

	return out
}

// Parse decodes a JSON array of elements.
func Parse(raw string) ([]Element, error) {
	if len(raw) > MaxInputBytes {
		return nil, Invalidf("The diagram is too big (the limit is %d MB). Draw it in steps: start each call with a restoreCheckpoint element.", MaxInputBytes>>20)
	}
	var els []Element
	if err := json.Unmarshal([]byte(raw), &els); err != nil {
		return nil, badJSON(raw, err)
	}
	if els == nil {
		return nil, Invalidf("The elements must be a JSON array, like [{\"type\":\"rectangle\",\"id\":\"a\",\"x\":0,\"y\":0,\"width\":160,\"height\":70}].")
	}
	if err := checkObjects(els); err != nil {
		return nil, err
	}

	return els, nil
}

// badJSON points at the place where raw stops being valid JSON.
func badJSON(raw string, err error) error {
	syntax, ok := errors.AsType[*json.SyntaxError](err)
	if !ok {
		return Invalidf("The diagram data has the wrong form: %v.", err)
	}
	const around = 30
	at := int(min(syntax.Offset, int64(len(raw))))
	near := strings.ToValidUTF8(raw[max(0, at-around):at], "")

	return Invalidf("The diagram data is not valid JSON: %v, right after %q. Check for a missing or extra comma, a comment or an open quote there.", err, near)
}

// ParseScene decodes a {"elements": [...]} object.
func ParseScene(raw string) (Scene, error) {
	if len(raw) > MaxInputBytes {
		return Scene{}, Invalidf("The diagram is too big (the limit is %d MB).", MaxInputBytes>>20)
	}
	var s Scene
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		return Scene{}, badJSON(raw, err)
	}
	if s.Elements == nil {
		return Scene{}, Invalidf("This is not an Excalidraw diagram: it has no elements list.")
	}

	return s, checkObjects(s.Elements)
}

func checkObjects(els []Element) error {
	for i, e := range els {
		if e == nil {
			return Invalidf("element %d is null", i)
		}
	}

	return nil
}

// RestoreID returns the checkpoint a batch builds on, or "".
func RestoreID(batch []Element) string {
	for _, e := range batch {
		if e.Type() == TypeRestore {
			return e.ID()
		}
	}

	return ""
}

// Resolve applies a batch on top of base and returns the resulting elements.
// A delete entry removes what was drawn before it, including text bound to a
// removed container. Camera entries are kept; they are part of the replay.
func Resolve(base, batch []Element) []Element {
	out := make([]Element, 0, len(base)+len(batch))
	out = append(out, base...)
	for _, e := range batch {
		switch e.Type() {
		case TypeRestore:
		case TypeDelete:
			out = Remove(out, deleteIDs(e))
		default:
			out = append(out, e)
		}
	}

	return out
}

// Remove drops the elements with the given ids and the text bound to them.
func Remove(els []Element, ids map[string]bool) []Element {
	out := make([]Element, 0, len(els))
	for _, e := range els {
		if ids[e.ID()] || ids[e.Str("containerId")] {
			continue
		}
		out = append(out, e)
	}

	return out
}

// deleteIDs reads "ids" (comma-separated string or array), falling back to "id".
func deleteIDs(e Element) map[string]bool {
	ids := map[string]bool{}
	add := func(s string) {
		for id := range strings.SplitSeq(s, ",") {
			if id = strings.TrimSpace(id); id != "" {
				ids[id] = true
			}
		}
	}
	switch v := e["ids"].(type) {
	case []any:
		for _, id := range v {
			add(scalar(id))
		}
	case nil:
		add(e.ID())
	default:
		add(scalar(v))
	}

	return ids
}

// Drawn returns the elements that appear on the canvas: no pseudo-elements and
// nothing marked deleted.
func Drawn(els []Element) []Element {
	out := make([]Element, 0, len(els))
	for _, e := range els {
		if deleted, _ := e["isDeleted"].(bool); deleted || e.IsPseudo() {
			continue
		}
		out = append(out, e)
	}

	return out
}

// Labels maps an element id to its visible text, whether it comes from the
// element itself, the shorthand label or a bound text element.
func Labels(els []Element) map[string]string {
	out := make(map[string]string, len(els))
	for _, e := range els {
		switch {
		case e.Type() == TypeText:
			out[e.ID()] = e.Str("text")
			if c := e.Str("containerId"); c != "" {
				out[c] = e.Str("text")
			}
		case e.LabelText() != "":
			out[e.ID()] = e.LabelText()
		}
	}

	return out
}
