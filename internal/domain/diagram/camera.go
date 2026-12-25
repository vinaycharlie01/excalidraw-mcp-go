package diagram

import "math"

const (
	cameraRatio     = 4.0 / 3.0
	ratioTolerance  = 0.15
	cameraPadding   = 40
	cameraSnapWidth = 100 // custom cameras grow in steps, keeping whole numbers
)

// cameraWidths are the recommended 4:3 viewport widths (S to XXL).
var cameraWidths = []float64{400, 600, 800, 1200, 1600}

// OffRatioCamera returns the first camera that is clearly not 4:3, or nil.
func OffRatioCamera(els []Element) Element {
	for _, e := range els {
		if e.Type() == TypeCamera && offRatio(e) {
			return e
		}
	}

	return nil
}

func offRatio(e Element) bool {
	w, h := e.Num("width", 0), e.Num("height", 0)

	return w != 0 && h != 0 && math.Abs(w/h-cameraRatio) > ratioTolerance
}

// WithCamera frames elements that have no camera; the editor drops cameras
// when it saves, and the view would otherwise fall back to the origin.
func WithCamera(els []Element) []Element {
	for _, e := range els {
		if e.Type() == TypeCamera {
			return els
		}
	}

	return Frame(els)
}

// Frame returns the drawn elements preceded by one camera that shows them all.
func Frame(els []Element) []Element {
	drawn := Drawn(els)
	b, ok := SceneBounds(drawn)
	if !ok {
		return drawn
	}
	need := max(b.Width+2*cameraPadding, (b.Height+2*cameraPadding)*cameraRatio)
	width := math.Ceil(need/cameraSnapWidth) * cameraSnapWidth
	for _, w := range cameraWidths {
		if w >= need {
			width = w

			break
		}
	}
	height := math.Round(width / cameraRatio)
	c := b.Center()
	camera := Element{
		"type": TypeCamera, "width": width, "height": height,
		"x": math.Round(c.X - width/2), "y": math.Round(c.Y - height/2),
	}

	return append([]Element{camera}, drawn...)
}
