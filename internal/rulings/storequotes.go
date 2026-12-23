package rulings

import (
	"regexp"
	"slices"
	"strings"
)

// quoteRun is a run of bold or italic marks on a wikitext line.
var quoteRun = regexp.MustCompile(`'{5}|'{3}|'{2}`)

const (
	italicMark = "''"
	boldMark   = "'''"
)

// quotePart is a piece of a wikitext line: text, or one bold or italic
// mark.
type quotePart struct {
	text    string
	mark    string
	closing bool
	drop    bool
}

// balanceQuotes writes the bold and italic marks of one line as the page
// shows them. MediaWiki closes an open mark at the line end, and a mark at
// the end of a line opens nothing. A space just inside a mark moves out of
// it, because Markdown needs the mark next to the text.
func balanceQuotes(line string) string {
	parts := quoteParts(line)

	for i := range parts {
		p := &parts[i]
		if p.mark == "" || p.drop {
			continue
		}

		if p.closing && i > 0 && parts[i-1].mark == "" {
			prev := &parts[i-1]
			trimmed := strings.TrimRight(prev.text, " ")
			p.text = prev.text[len(trimmed):]
			prev.text = trimmed
		}

		if !p.closing && i+1 < len(parts) && parts[i+1].mark == "" {
			next := &parts[i+1]
			trimmed := strings.TrimLeft(next.text, " ")
			p.text = next.text[:len(next.text)-len(trimmed)]
			next.text = trimmed
		}
	}

	var b strings.Builder

	for i, p := range parts {
		// A space that moved out of a mark joins a space beside it.
		if p.mark != "" && !p.closing && (b.Len() == 0 || strings.HasSuffix(b.String(), " ")) {
			p.text = ""
		}

		if p.closing && (i+1 == len(parts) || strings.HasPrefix(parts[i+1].text, " ")) {
			p.text = ""
		}

		switch {
		case p.drop:
		case p.mark == "":
			b.WriteString(p.text)
		case p.closing:
			b.WriteString(p.mark + p.text)
		default:
			b.WriteString(p.text + p.mark)
		}
	}

	return b.String()
}

// quoteParts splits a line into text and marks. It marks each mark as an
// opening or a closing one, adds the closing marks that the line lacks and
// drops an opening mark with no text after it.
func quoteParts(line string) []quotePart {
	var (
		parts []quotePart
		open  []int
		last  int
	)

	toggle := func(mark string) {
		for k, o := range slices.Backward(open) {
			if parts[o].mark == mark {
				open = slices.Delete(open, k, k+1)

				parts = append(parts, quotePart{mark: mark, closing: true})

				return
			}
		}

		open = append(open, len(parts))
		parts = append(parts, quotePart{mark: mark})
	}

	for _, m := range quoteRun.FindAllStringIndex(line, -1) {
		if m[0] > last {
			parts = append(parts, quotePart{text: line[last:m[0]]})
		}

		last = m[1]

		switch q := line[m[0]:m[1]]; {
		case q == italicMark || q == boldMark:
			toggle(q)
		case len(open) > 0 && parts[open[len(open)-1]].mark == italicMark:
			toggle(italicMark)
			toggle(boldMark)
		default:
			toggle(boldMark)
			toggle(italicMark)
		}
	}

	if last < len(line) {
		parts = append(parts, quotePart{text: line[last:]})
	}

	for _, i := range slices.Backward(open) {

		if strings.TrimSpace(joinText(parts[i+1:])) == "" {
			parts[i].drop = true

			continue
		}

		parts = append(parts, quotePart{mark: parts[i].mark, closing: true})
	}

	return parts
}

// joinText is the text of parts without their marks.
func joinText(parts []quotePart) string {
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(p.text)
	}

	return b.String()
}
