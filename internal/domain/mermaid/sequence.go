package mermaid

import (
	"regexp"
	"strings"

	"github.com/vinaycharlie01/excalidraw-mcp-go/internal/domain/diagram"
)

var (
	// Longest arrows first: Go's regexp prefers the leftmost alternative.
	reMessage = regexp.MustCompile(`^(.+?)\s*(<<-->>|<<->>|-->>|->>|--x|-x|--\)|-\)|-->|->)\s*([+-]?)\s*([^:]+?)\s*(?::\s*(.*))?$`)
	reNote    = regexp.MustCompile(`(?i)^note\s+(left of|right of|over)\s+([^:]+?)\s*:\s*(.*)$`)
)

type sequenceParser struct {
	warner
	s     *diagram.Sequence
	known map[string]bool
	open  int
}

func parseSequence(title string, lines []line) (Diagram, []string, error) {
	p := &sequenceParser{s: &diagram.Sequence{Title: title}, known: map[string]bool{}}
	for _, l := range lines {
		l.text = strings.TrimSpace(strings.TrimRight(l.text, ";"))
		if l.text == "" {
			continue
		}
		if err := p.statement(l); err != nil {
			return nil, nil, err
		}
	}
	if p.open > 0 {
		return nil, nil, diagram.Invalidf("a loop, alt, opt or par block is not closed with end")
	}

	return p.s, p.list, nil
}

func (p *sequenceParser) add(st diagram.Step) { p.s.Steps = append(p.s.Steps, st) }

func (p *sequenceParser) statement(l line) error {
	word, rest := firstWord(l.text)
	switch word {
	case "participant", "actor":
		id, label, _ := strings.Cut(rest, " as ")
		p.participant(strings.TrimSpace(id), plain(label), word == "actor")

		return nil
	case "title", "title:":
		p.s.Title = plain(rest)

		return nil
	case "loop", "alt", "opt", "par", "critical", "break":
		p.open++
		p.add(diagram.Step{Kind: diagram.StepBlockStart, Text: strings.TrimSpace(word + " " + bracketed(rest))})

		return nil
	case "else", "and", "option":
		if p.open == 0 {
			return diagram.Invalidf("line %d: %s outside a block", l.number, word)
		}
		p.add(diagram.Step{Kind: diagram.StepBlockElse, Text: strings.TrimSpace(word + " " + bracketed(rest))})

		return nil
	case "end":
		if p.open == 0 {
			return diagram.Invalidf("line %d: end without a block", l.number)
		}
		p.open--
		p.add(diagram.Step{Kind: diagram.StepBlockEnd})

		return nil
	case "activate", "deactivate":
		return nil // activations change nothing that is drawn
	case "autonumber", "create", "destroy", "links", "link", "accTitle:", "accDescr:":
		p.skip(l)

		return nil
	case "box", "rect":
		return diagram.Invalidf("line %d: %s blocks are not supported; remove the block and its end", l.number, word)
	}

	if m := reNote.FindStringSubmatch(l.text); m != nil {
		from, to, spans := strings.Cut(m[2], ",")
		from, to = strings.TrimSpace(from), strings.TrimSpace(to)
		if !spans {
			to = from
		}
		p.participant(from, "", false)
		p.participant(to, "", false)
		side, _, _ := strings.Cut(strings.ToLower(m[1]), " ")
		p.add(diagram.Step{Kind: diagram.StepNote, From: from, To: to, Text: plain(m[3]), Side: side})

		return nil
	}
	m := reMessage.FindStringSubmatch(l.text)
	if m == nil {
		return diagram.Invalidf("line %d: cannot read %q", l.number, truncate(l.text))
	}
	from, arrow, to := strings.TrimSpace(m[1]), m[2], strings.TrimSpace(m[4])
	p.participant(from, "", false)
	p.participant(to, "", false)
	st := diagram.Step{
		Kind: diagram.StepMessage, From: from, To: to, Text: plain(m[5]),
		Dashed: strings.Contains(arrow, "--"), Head: "arrow",
	}
	switch {
	case strings.HasSuffix(arrow, "x"):
		st.Head = "bar"
	case arrow == "->" || arrow == "-->":
		st.Head = ""
	}
	p.add(st)

	return nil
}

func bracketed(s string) string {
	if s == "" {
		return ""
	}

	return "[" + plain(s) + "]"
}

func (p *sequenceParser) participant(id, label string, actor bool) {
	if p.known[id] {
		return
	}
	p.known[id] = true
	p.s.Participants = append(p.s.Participants, diagram.Participant{ID: id, Label: label, Actor: actor})
}
