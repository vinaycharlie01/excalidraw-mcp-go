// Package mermaid parses the flowchart and sequence diagram subset of Mermaid
// into the domain's own graph and sequence models. It is pure: no I/O.
package mermaid

import (
	"fmt"
	"html"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/domain/diagram"
)

// Diagram is a parsed source, ready to be laid out.
type Diagram interface {
	Layout() ([]diagram.Element, error)
}

// maxWarnings keeps the result short when a source uses many unsupported lines.
const maxWarnings = 20

type line struct {
	number int
	text   string
}

// Parse reads Mermaid source. Warnings name the lines that were skipped
// because they only carry features this parser does not draw.
func Parse(source string) (d Diagram, warnings []string, err error) {
	if len(source) > diagram.MaxInputBytes {
		return nil, nil, diagram.Invalidf("mermaid source exceeds the %d byte limit", diagram.MaxInputBytes)
	}
	title, lines := clean(source)
	if len(lines) == 0 {
		return nil, nil, diagram.Invalidf("the mermaid source is empty")
	}
	header := strings.FieldsFunc(lines[0].text, isSeparator)
	switch header[0] {
	case "graph", "flowchart", "flowchart-elk":
		return parseFlowchart(title, lines)
	case "sequenceDiagram":
		return parseSequence(title, lines[1:])
	}

	return nil, nil, diagram.Invalidf("line %d: %q diagrams are not supported; use flowchart (or graph) or sequenceDiagram", lines[0].number, header[0])
}

// clean strips code fences, front matter, comments and blank lines.
func clean(source string) (title string, lines []line) {
	inFrontMatter := false
	for i, text := range strings.Split(strings.ReplaceAll(source, "\r\n", "\n"), "\n") {
		text = strings.TrimSpace(text)
		switch {
		case text == "---" && len(lines) == 0:
			inFrontMatter = !inFrontMatter
		case inFrontMatter:
			if v, ok := strings.CutPrefix(text, "title:"); ok {
				title = strings.Trim(strings.TrimSpace(v), `"'`)
			}
		case strings.TrimFunc(text, isSeparator) == "", strings.HasPrefix(text, "%%"), strings.HasPrefix(text, "```"):
		default:
			lines = append(lines, line{number: i + 1, text: text})
		}
	}

	return title, lines
}

// isSeparator reports what may stand between statements on one line.
func isSeparator(r rune) bool { return r == ';' || unicode.IsSpace(r) }

var (
	reBreak = regexp.MustCompile(`(?i)<br\s*/?>|\\n`)
	reTag   = regexp.MustCompile(`</?[a-zA-Z][^>]*>`)
	reIcon  = regexp.MustCompile(`\bfa[a-z]?:fa-[\w-]+\s*`)
	// Mermaid writes entities as #quot; and #35;.
	reEntity = regexp.MustCompile(`#(\w+);`)
)

// plain turns Mermaid label markup into plain text.
func plain(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		s = s[1 : len(s)-1]
	}
	s = strings.Trim(s, "`")
	s = reBreak.ReplaceAllString(s, "\n")
	s = reTag.ReplaceAllString(s, "")
	s = reIcon.ReplaceAllString(s, "")
	s = reEntity.ReplaceAllStringFunc(s, func(m string) string {
		if m[1] >= '0' && m[1] <= '9' {
			return "&" + m
		}

		return "&" + m[1:]
	})

	return strings.TrimSpace(html.UnescapeString(s))
}

type warner struct{ list []string }

func (w *warner) skip(l line) {
	if len(w.list) < maxWarnings {
		w.list = append(w.list, fmt.Sprintf("line %d skipped: %s", l.number, truncate(l.text)))
	}
}

func truncate(s string) string {
	const limit = 80
	if r := []rune(s); len(r) > limit {
		return string(r[:limit]) + "..."
	}

	return s
}

// firstWord returns the leading keyword of a statement and the rest.
func firstWord(s string) (word, rest string) {
	word, rest, _ = strings.Cut(s, " ")

	return word, strings.TrimSpace(rest)
}

func oneOf(s string, words ...string) bool { return slices.Contains(words, s) }
