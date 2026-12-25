package diagram

import "strings"

const (
	defaultFontSize = 20
	// lineHeight is Excalidraw's line height for Excalifont.
	lineHeight = 1.25
	// otherAdvance is used for runes outside ASCII: the mean of Excalifont's
	// remaining glyphs. wideAdvance is a full em, for CJK and similar scripts.
	otherAdvance = 602
	wideAdvance  = 1000
	firstWide    = 0x2E80
)

// asciiAdvance holds the advance widths of Excalifont Regular for U+0020 to
// U+007E in 1/1000 em, read from the hmtx table of the published font.
var asciiAdvance = [...]float64{
	400, 314, 371, 783, 721, 928, 718, 218, 441, 402, 525, 550, 257, 411, 274, 561,
	664, 427, 700, 608, 585, 618, 640, 558, 636, 629, 264, 298, 550, 550, 550, 466,
	829, 676, 761, 629, 780, 707, 661, 780, 573, 545, 569, 613, 543, 766, 632, 767,
	698, 768, 736, 622, 857, 730, 592, 786, 628, 564, 832, 472, 589, 497, 510, 670,
	600, 576, 555, 504, 605, 537, 497, 555, 567, 244, 328, 533, 225, 663, 526, 600,
	537, 539, 412, 543, 553, 548, 525, 693, 591, 530, 572, 504, 299, 544, 669,
}

func lineWidth(s string, size float64) float64 {
	total := 0.0
	for _, r := range s {
		switch {
		case r >= ' ' && int(r-' ') < len(asciiAdvance):
			total += asciiAdvance[r-' ']
		case r >= firstWide:
			total += wideAdvance
		default:
			total += otherAdvance
		}
	}

	return total * size / 1000
}

// MeasureText returns the size of text set in Excalifont.
func MeasureText(s string, size float64) (w, h float64) {
	lines := 0
	for line := range strings.SplitSeq(s, "\n") {
		w = max(w, lineWidth(line, size))
		lines++
	}

	return w, float64(lines) * size * lineHeight
}

// WrapText breaks lines at spaces so none is wider than maxW. A single word
// wider than maxW stays whole.
func WrapText(s string, size, maxW float64) string {
	var out []string
	for line := range strings.SplitSeq(s, "\n") {
		if lineWidth(line, size) <= maxW {
			out = append(out, line)

			continue
		}
		cur := ""
		for _, word := range strings.Fields(line) {
			switch {
			case cur == "":
				cur = word
			case lineWidth(cur+" "+word, size) <= maxW:
				cur += " " + word
			default:
				out = append(out, cur)
				cur = word
			}
		}
		out = append(out, cur)
	}

	return strings.Join(out, "\n")
}
