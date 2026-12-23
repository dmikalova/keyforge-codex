package rulings

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// wikiScheme starts the destination of a link to an Archon Arcana page in
// the stored Markdown, such as "wiki:Play_(step)#Upgrades". It keeps the
// page as the wikitext writes it, so the export gives the same link back.
const wikiScheme = "wiki:"

var (
	// storeHeading is a canonical wikitext heading line, such as
	// "==Rules==". canonHeading is any heading line with the same run of =
	// on both ends.
	storeHeading = regexp.MustCompile(`^(={1,6})([^=\s].*[^=\s]|[^=\s])(={1,6})$`)
	canonHeading = regexp.MustCompile(`(?m)^(={1,6})[ \t]*([^=\n]*?)[ \t]*(={1,6})$`)
	storeList    = regexp.MustCompile(`^([*#]+)\s*(.*)$`)
	// mdLineStart are the marks that start a Markdown block at the start of
	// a line: a plain wiki line that starts with one gets a backslash.
	mdLineStart = regexp.MustCompile(`^(\s*)([-+>#|<=]|\d+[.)])`)
	// mdInline are the characters that Markdown reads inside a line. A
	// brace is not one, so a {{template}} stays as it is.
	// paraTag is a <p> or </p> of the wikitext. It ends a paragraph, as a
	// blank line does.
	paraTag = regexp.MustCompile(`(?i)[ \t]*\n?[ \t]*</?p\s*/?>[ \t]*\n?[ \t]*`)
	// wikiLineEnd are the spaces at the end of a line and the start of the
	// next one, which the page does not show.
	wikiLineEnd = regexp.MustCompile(`[ \t]*\n[ \t]*`)
	wikiListGap = regexp.MustCompile(`(?m)^([*#]+)[ \t]*`)
	// emptyItem is a list line with no text, which shows an empty bullet.
	emptyItem = regexp.MustCompile(`(?m)^[*#]+[ \t]*$\n?`)
	// rawWikiLink is a link that the Markdown keeps as wikitext: a file or
	// a category has options and no text.
	rawWikiLink = regexp.MustCompile(`^\[\[:?(?i:File|Image|Category):`)
	mdInline    = strings.NewReplacer(
		`\`,
		`\\`,
		"`",
		"\\`",
		"*",
		`\*`,
		"_",
		`\_`,
		"[",
		`\[`,
		"]",
		`\]`,
	)
)

// StoreMarkdown writes the wikitext of a ruling as the Markdown that Codex
// stores. StoreWikitext gives the wikitext back. The Markdown keeps what it
// cannot say as itself: a {{template}} as text, an HTML tag and a <ref> as
// raw HTML.
func StoreMarkdown(wikitext string) string {
	lines := strings.Split(CanonicalWikitext(wikitext), "\n")
	out := make([]string, 0, len(lines))

	var marks []string

	for _, l := range lines {
		if m := storeList.FindStringSubmatch(l); m != nil && l != "" {
			marks = listMarks(marks, m[1])
			out = append(out, listIndent(marks)+marks[len(marks)-1]+storeInline(m[2]))

			continue
		}

		marks = nil

		if m := storeHeading.FindStringSubmatch(l); m != nil && len(m[1]) == len(m[3]) {
			out = append(out, strings.Repeat("#", len(m[1]))+" "+storeInline(m[2]))

			continue
		}

		s := storeInline(l)
		if p := mdLineStart.FindStringSubmatchIndex(s); p != nil {
			s = s[:p[4]] + `\` + s[p[4]:]
		}

		out = append(out, s)
	}

	return strings.TrimSpace(strings.Join(out, "\n"))
}

// CanonicalWikitext is the wikitext that the stored Markdown gives back. It
// differs from the source only where the page shows the same text: a
// blank line for each <p>, no spaces at a line end or start or inside a
// heading, one space
// after a list mark, no empty list item, and bold and italic marks closed
// on their line.
func CanonicalWikitext(wikitext string) string {
	s := strings.ReplaceAll(wikitext, "\r\n", "\n")
	s = paraTag.ReplaceAllString(s, "\n\n")
	s = wikiLineEnd.ReplaceAllString(s, "\n")
	s = emptyItem.ReplaceAllString(s, "")
	s = canonHeading.ReplaceAllStringFunc(s, func(h string) string {
		m := canonHeading.FindStringSubmatch(h)
		if len(m[1]) != len(m[3]) || m[2] == "" {
			return h
		}

		return m[1] + m[2] + m[3]
	})
	s = wikiListGap.ReplaceAllString(s, "$1 ")
	s = manyLines.ReplaceAllString(s, "\n\n")

	lines := strings.Split(strings.TrimSpace(s), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(balanceQuotes(l))
	}

	return strings.Join(lines, "\n")
}

// listMarks returns the Markdown marks of each level of a wiki list line,
// such as ["- ", "1. "] for "*#". It keeps the marks of the levels that
// the line above shares.
func listMarks(prev []string, wiki string) []string {
	marks := make([]string, len(wiki))

	for i, c := range wiki {
		switch {
		case i < len(prev) && i < len(wiki)-1:
			marks[i] = prev[i]
		case c == '#':
			marks[i] = "1. "
		default:
			marks[i] = "- "
		}
	}

	return marks
}

// listIndent is the indent of a list item: the width of the marks of each
// level above it.
func listIndent(marks []string) string {
	n := 0
	for _, m := range marks[:len(marks)-1] {
		n += len(m)
	}

	return strings.Repeat(" ", n)
}

// storeInline writes one line of wikitext as Markdown inlines.
func storeInline(s string) string {
	var b strings.Builder

	for s != "" {
		n, md := storeToken(s)
		if n == 0 {
			_, n = utf8.DecodeRuneInString(s)
			md = mdInline.Replace(s[:n])
		}

		b.WriteString(md)
		s = s[n:]
	}

	return b.String()
}

// storeToken reads the wiki markup at the start of s. It returns the bytes
// it read and their Markdown, or 0 for plain text.
func storeToken(s string) (int, string) {
	switch {
	case strings.HasPrefix(s, "'''''"):
		return 5, "***"
	case strings.HasPrefix(s, "'''"):
		return 3, "**"
	case strings.HasPrefix(s, "''"):
		return 2, "*"
	case strings.HasPrefix(s, "[["):
		return storeWikiLink(s)
	case strings.HasPrefix(s, "["):
		if m := extLink.FindStringSubmatchIndex(s); m != nil && m[0] == 0 {
			url, label := s[m[2]:m[3]], ""
			if m[4] >= 0 {
				label = storeInline(s[m[4]:m[5]])
			}

			return m[1], "[" + label + "](" + url + ")"
		}
	case strings.HasPrefix(s, "{{"):
		if end := strings.Index(s, "}}"); end > 0 {
			return end + 2, s[:end+2]
		}
	case strings.HasPrefix(s, "<"):
		if m := htmlTag.FindStringIndex(s); m != nil && m[0] == 0 {
			return m[1], s[:m[1]]
		}
	}

	return 0, ""
}

// storeWikiLink writes a [[page|text]] link as [text](wiki:page). A file
// link stays wikitext: the Markdown has no place for its options.
func storeWikiLink(s string) (int, string) {
	m := wikiLink.FindStringSubmatchIndex(s)
	if m == nil || m[0] != 0 {
		return 0, ""
	}

	page := s[m[2]:m[3]]
	if rawWikiLink.MatchString(s) {
		return m[1], s[:m[1]]
	}

	label := page
	if m[4] >= 0 {
		label = s[m[4]:m[5]]
	}

	return m[1], "[" + storeInline(label) + "](<" + wikiScheme + page + ">)"
}

// StoreWikitext writes the stored Markdown of a ruling as wikitext, for the
// Archon Arcana export and its diff. It is the reverse of StoreMarkdown.
func StoreWikitext(md string) string {
	src := []byte(md)
	doc := DocMarkdown.Parser().Parse(text.NewReader(src))
	w := storeWriter{src: src}

	var b strings.Builder

	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		// A wiki list may follow its line with no blank line, and Markdown
		// keeps that apart: only a blank line in the source becomes one.
		if n.PreviousSibling() != nil {
			b.WriteByte('\n')

			if n.HasBlankPreviousLines() {
				b.WriteByte('\n')
			}
		}

		b.WriteString(w.block(n, ""))
	}

	return strings.TrimSpace(b.String())
}

type storeWriter struct{ src []byte }

func (w storeWriter) block(n ast.Node, marks string) string {
	switch t := n.(type) {
	case *ast.Heading:
		eq := strings.Repeat("=", t.Level)
		return eq + w.inlines(t) + eq
	case *ast.Paragraph, *ast.TextBlock:
		return w.inlines(t)
	case *ast.List:
		mark := "*"
		if t.IsOrdered() {
			mark = "#"
		}

		var items []string
		for c := t.FirstChild(); c != nil; c = c.NextSibling() {
			items = append(items, w.item(c, marks+mark))
		}

		return strings.Join(items, "\n")
	case *ast.HTMLBlock:
		var b strings.Builder

		lines := t.Lines()
		for i := range lines.Len() {
			seg := lines.At(i)
			b.Write(seg.Value(w.src))
		}

		if t.HasClosure() {
			b.Write(t.ClosureLine.Value(w.src))
		}

		return strings.TrimRight(b.String(), "\n")
	default:
		return ""
	}
}

func (w storeWriter) item(n ast.Node, marks string) string {
	var parts []string

	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		if _, ok := c.(*ast.List); ok {
			parts = append(parts, "\n"+w.block(c, marks))
		} else {
			parts = append(parts, w.inlines(c))
		}
	}

	return marks + " " + strings.Join(parts, "")
}

func (w storeWriter) inlines(n ast.Node) string {
	var b strings.Builder

	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		w.inline(&b, c)
	}

	return b.String()
}

func (w storeWriter) inline(b *strings.Builder, n ast.Node) {
	switch t := n.(type) {
	case *ast.Text:
		b.Write(util.UnescapePunctuations(t.Segment.Value(w.src)))

		if t.SoftLineBreak() || t.HardLineBreak() {
			b.WriteByte('\n')
		}
	case *ast.String:
		b.Write(t.Value)
	case *ast.RawHTML:
		for i := range t.Segments.Len() {
			seg := t.Segments.At(i)
			b.Write(seg.Value(w.src))
		}
	case *ast.Emphasis:
		q := "''"
		if t.Level == 2 {
			q = "'''"
		}

		b.WriteString(q + w.inlines(t) + q)
	case *ast.Link:
		label := w.inlines(t)
		dest := string(t.Destination)

		if page, ok := strings.CutPrefix(dest, wikiScheme); ok {
			if label == page {
				b.WriteString("[[" + page + "]]")
			} else {
				b.WriteString("[[" + page + "|" + label + "]]")
			}

			return
		}

		if label == "" {
			b.WriteString("[" + dest + "]")
		} else {
			b.WriteString("[" + dest + " " + label + "]")
		}
	case *ast.AutoLink:
		b.Write(t.URL(w.src))
	case *east.FootnoteLink:
	default:
		b.WriteString(w.inlines(n))
	}
}
