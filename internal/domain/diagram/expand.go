package diagram

import (
	"hash/fnv"
	"math"
)

const (
	boundTextPadding = 5
	excalifontID     = 5
	// An arrow label wraps at this share of the arrow's width, but not below
	// this many font sizes, as in the editor.
	arrowLabelShare = 0.7
	arrowLabelMinEm = 11
	// Fixed so that expanding the same diagram twice gives the same bytes.
	elementVersion = 1
)

// Expand turns shorthand elements into complete Excalidraw elements, the form
// the editor and .excalidraw files need: defaults are filled in, labels become
// bound text, and both ends of every binding refer to each other.
func Expand(els []Element) []Element {
	drawn := Drawn(els)
	out := make([]Element, 0, len(drawn))
	used := make(map[string]bool, len(drawn))
	for _, e := range drawn {
		used[e.ID()] = true
	}
	for _, e := range drawn {
		full := withDefaults(e)
		label, hasLabel := e["label"].(map[string]any)
		delete(full, "label")
		if !hasLabel || e.LabelText() == "" {
			out = append(out, full)

			continue
		}
		id := e.ID() + "-label"
		for used[id] {
			id += "-"
		}
		used[id] = true
		text := boundText(full, label, id)
		out = append(out, full, text)
	}
	linkBindings(out)

	return out
}

func withDefaults(e Element) Element {
	full := e.Clone()
	set := func(key string, v any) {
		if !full.Has(key) {
			full[key] = v
		}
	}
	seed := float64(seedOf(e.ID()))
	set("x", 0.0)
	set("y", 0.0)
	set("angle", 0.0)
	set("strokeColor", "#1e1e1e")
	set("backgroundColor", "transparent")
	set("fillStyle", "solid")
	set("strokeWidth", 2.0)
	set("strokeStyle", "solid")
	set("roughness", 1.0)
	set("opacity", 100.0)
	set("groupIds", []any{})
	set("frameId", nil)
	set("roundness", nil)
	set("seed", seed)
	set("version", float64(elementVersion))
	set("versionNonce", seed)
	set("isDeleted", false)
	set("boundElements", []any{})
	set("updated", 1.0)
	set("link", nil)
	set("locked", false)

	switch e.Type() {
	case TypeText:
		size := e.Num("fontSize", defaultFontSize)
		w, h := MeasureText(e.Str("text"), size)
		set("fontSize", size)
		set("fontFamily", float64(excalifontID))
		set("textAlign", "left")
		set("verticalAlign", "top")
		set("containerId", nil)
		set("originalText", e.Str("text"))
		set("autoResize", true)
		set("lineHeight", lineHeight)
		if e.Num("width", 0) == 0 {
			full["width"] = math.Ceil(w)
		}
		if e.Num("height", 0) == 0 {
			full["height"] = math.Ceil(h)
		}
	case TypeArrow, TypeLine:
		if len(e.Points()) == 0 {
			full["points"] = pointList(Point{}, Point{X: e.Num("width", 0), Y: e.Num("height", 0)})
		}
		b := boundsOf(full.Points())
		full["width"], full["height"] = b.Width, b.Height
		set("lastCommittedPoint", nil)
		set("startArrowhead", nil)
		var head any
		if e.Type() == TypeArrow {
			head = "arrow"
			set("elbowed", false)
		}
		set("endArrowhead", head)
		for key, short := range map[string]string{"startBinding": "start", "endBinding": "end"} {
			full[key] = completeBinding(full, key, short)
			delete(full, short)
		}
	default:
		set("width", 100.0)
		set("height", 100.0)
	}

	return full
}

// completeBinding accepts both {"elementId": ...} and the {"id": ...} form of
// Excalidraw's skeleton API (the start/end fields).
func completeBinding(e Element, key, short string) any {
	b, ok := e[key].(map[string]any)
	if !ok {
		s, _ := e[short].(map[string]any)
		id := scalar(s["id"])
		if id == "" {
			return nil
		}
		b = map[string]any{"elementId": id}
	}
	full := map[string]any{"focus": 0.0, "gap": 1.0}
	for k, v := range b {
		full[k] = v
	}

	return full
}

// seedOf derives the roughness seed from the id, so a shape keeps its look.
func seedOf(id string) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(id)) // hash.Hash never returns an error

	return h.Sum32() >> 1 // Excalidraw seeds are positive int32
}

// boundText builds the text element for a label, growing the container when
// the wrapped text does not fit, as the editor does.
func boundText(container Element, label map[string]any, id string) Element {
	text := Element{"strokeColor": container["strokeColor"], "opacity": container["opacity"]}
	for k, v := range label {
		text[k] = v
	}
	size := text.Num("fontSize", defaultFontSize)
	original := text.Str("text")
	text["originalText"] = original
	if container.IsShape() {
		w := labelArea(container.Type(), container.Num("width", 0))
		text["text"] = WrapText(original, size, w)
	} else {
		text["text"] = WrapText(original, size, max(container.Num("width", 0)*arrowLabelShare, size*arrowLabelMinEm))
	}
	tw, th := MeasureText(text.Str("text"), size)
	if container.IsShape() {
		container["width"] = max(container.Num("width", 0), containerFor(container.Type(), tw))
		container["height"] = max(container.Num("height", 0), containerFor(container.Type(), th))
	}
	text["id"], text["type"] = id, TypeText
	text["width"], text["height"] = math.Ceil(tw), math.Ceil(th)
	text["textAlign"], text["verticalAlign"] = "center", "middle"
	text["containerId"] = container.ID()
	centerText(text, container)

	return withDefaults(text)
}

// labelArea returns the room for text along one side of a container.
func labelArea(shape string, size float64) float64 {
	switch shape {
	case TypeEllipse:
		size *= math.Sqrt2 / 2
	case TypeDiamond:
		size /= 2
	}

	return size - 2*boundTextPadding
}

// containerFor is the inverse of labelArea.
func containerFor(shape string, text float64) float64 {
	size := text + 2*boundTextPadding
	switch shape {
	case TypeEllipse:
		size *= math.Sqrt2
	case TypeDiamond:
		size *= 2
	}

	return math.Ceil(size)
}

func centerText(text, container Element) {
	c := container.Bounds().Center()
	if container.IsLinear() {
		c = midpoint(container)
	}
	text["x"] = c.X - text.Num("width", 0)/2
	text["y"] = c.Y - text.Num("height", 0)/2
}

// midpoint returns where the editor puts the label of a linear element: on the
// middle point, or in the middle of the middle segment.
func midpoint(e Element) Point {
	pts := absolutePoints(e)
	n := len(pts)
	if n == 0 {
		return e.Bounds().Center()
	}
	if n%2 == 1 {
		return pts[n/2]
	}
	a, b := pts[n/2-1], pts[n/2]
	mid := Point{X: (a.X + b.X) / 2, Y: (a.Y + b.Y) / 2}
	if _, round := e["roundness"].(map[string]any); round && n > 2 {
		// The middle of the Catmull-Rom segment between a and b.
		before, after := pts[n/2-2], pts[n/2+1]
		mid.X += (a.X + b.X - before.X - after.X) / 16
		mid.Y += (a.Y + b.Y - before.Y - after.Y) / 16
	}

	return mid
}

// linkBindings records arrows and bound text in the boundElements of their
// target, and clears bindings whose target does not exist.
func linkBindings(els []Element) {
	byID := make(map[string]Element, len(els))
	for _, e := range els {
		byID[e.ID()] = e
	}
	link := func(target Element, id, typ string) {
		list, _ := target["boundElements"].([]any)
		for _, item := range list {
			if m, ok := item.(map[string]any); ok && scalar(m["id"]) == id {
				return
			}
		}
		next := make([]any, 0, len(list)+1)
		next = append(next, list...)
		target["boundElements"] = append(next, map[string]any{"id": id, "type": typ})
	}
	for _, e := range els {
		if c := e.Str("containerId"); c != "" {
			if target, ok := byID[c]; ok {
				link(target, e.ID(), TypeText)
			}
		}
		for _, key := range []string{"startBinding", "endBinding"} {
			id, _ := e.Binding(key)
			if id == "" {
				continue
			}
			target, ok := byID[id]
			if !ok {
				e[key] = nil

				continue
			}
			link(target, e.ID(), TypeArrow)
		}
	}
}
