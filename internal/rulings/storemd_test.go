package rulings

import "testing"

func TestStoreMarkdown(t *testing.T) {
	tests := []struct {
		name, wiki, md string
	}{
		{"link", "Like [[Stun]], both", "Like [Stun](<wiki:Stun>), both"},
		{
			"link with text",
			"[[Play_(step)#Upgrades|Upgrades]] enter play",
			"[Upgrades](<wiki:Play_(step)#Upgrades>) enter play",
		},
		{"bold and italic", "'''Play:''' and ''Example''", "**Play:** and *Example*"},
		{"bold italic", "'''''both'''''", "***both***"},
		{"external link", "[https://a.example/x Issue 34]", "[Issue 34](https://a.example/x)"},
		{"bare external link", "[https://a.example/x]", "[](https://a.example/x)"},
		{"template", "gain 1{{Aember}}", "gain 1{{Aember}}"},
		{"ref", "text<ref>note</ref>", "text<ref>note</ref>"},
		{"file", "[[File:A.png|thumb|x]]", "[[File:A.png|thumb|x]]"},
		{"category", "[[Category:Glossary]]", "[[Category:Glossary]]"},
		{"markdown marks", "a *b* _c_ [d]", `a \*b\* \_c\_ \[d\]`},
		{"line start", "- not a list\n# not a heading", "\\- not a list\n1. not a heading"},
		{"list", "Ability:\n*one\n*two\n**deep", "Ability:\n- one\n- two\n  - deep"},
		{"ordered list", "#one\n#two", "1. one\n1. two"},
		{"heading", "== Known Accolades ==", "## Known Accolades"},
		{"paragraph tag", "one<p>two</p>", "one\n\ntwo"},
		{"html line start", "<references />", `\<references />`},
		{"quote open at line end", "text.''", "text."},
		{"quote not closed", "''Example: one", "*Example: one*"},
		{"space inside quote", "on Drecker. ''", "on Drecker."},
		{"uneven heading", "== Rules ===", `\== Rules ===`},
		{"setext mark", "text\n===", "text\n\\==="},
		{"empty list item", "|}\n*\n\nnext", "\\|}\n\nnext"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := StoreMarkdown(tt.wiki); got != tt.md {
				t.Errorf("StoreMarkdown(%q) = %q, want %q", tt.wiki, got, tt.md)
			}
		})
	}
}

func TestStoreWikitext(t *testing.T) {
	tests := []struct {
		name, md, wiki string
	}{
		{"link", "[Stun](<wiki:Stun>)'s", "[[Stun]]'s"},
		{
			"link with text",
			"[Upgrades](<wiki:Play_(step)#Upgrades>)",
			"[[Play_(step)#Upgrades|Upgrades]]",
		},
		{"bold", "**Play:** text", "'''Play:''' text"},
		{"italic", "*Example*", "''Example''"},
		{"external link", "[Issue 34](https://a.example/x)", "[https://a.example/x Issue 34]"},
		{"autolink", "<https://a.example/x>", "https://a.example/x"},
		{
			"list after a line",
			"Ability:\n- one\n  - deep\n- two",
			"Ability:\n* one\n** deep\n* two",
		},
		{"paragraphs", "one\n\ntwo", "one\n\ntwo"},
		{"soft break", "one\ntwo", "one\ntwo"},
		{"escapes", `a \*b\* \[c\]`, "a *b* [c]"},
		{"heading", "## Known", "==Known=="},
		{"raw html", "a<ref>note</ref>", "a<ref>note</ref>"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := StoreWikitext(tt.md); got != tt.wiki {
				t.Errorf("StoreWikitext(%q) = %q, want %q", tt.md, got, tt.wiki)
			}
		})
	}
}

func TestCanonicalWikitext(t *testing.T) {
	tests := []struct{ wiki, want string }{
		{"a  \n  b", "a\nb"},
		{"*one\n*  two", "* one\n* two"},
		{"one<p>\ntwo</p>", "one\n\ntwo"},
		{"''open\nnext''", "''open''\nnext"},
		{"'''a''' ''b''", "'''a''' ''b''"},
		{"x '' y''", "x ''y''"},
	}

	for _, tt := range tests {
		if got := CanonicalWikitext(tt.wiki); got != tt.want {
			t.Errorf("CanonicalWikitext(%q) = %q, want %q", tt.wiki, got, tt.want)
		}
	}
}
