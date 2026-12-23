package rulings

import (
	"encoding/json"
	"io/fs"
	"testing"

	aapages "github.com/dmikalova/keyforge-data/sources/rulings"
)

// corpus returns every text of the Archon Arcana page sources: the
// question, answer and source of each {{RuleData}}, and each glossary page
// with and without its templates.
func corpus(t *testing.T) []string {
	t.Helper()

	var texts []string

	for _, p := range AAPages {
		b, err := fs.ReadFile(aapages.Pages, p.File)
		if err != nil {
			t.Fatal(err)
		}

		for _, rd := range ParseRuleData(string(b)) {
			q, a := rd.QuestionAnswer()
			texts = append(texts, q, a, rd.Source)
		}
	}

	b, err := fs.ReadFile(aapages.Pages, "archon-arcana-glossary.json")
	if err != nil {
		t.Fatal(err)
	}

	var pages []struct{ Text string }
	if err := json.Unmarshal(b, &pages); err != nil {
		t.Fatal(err)
	}

	for _, p := range pages {
		texts = append(texts, p.Text, PageBody(p.Text))
	}

	return texts
}

// TestStoreRoundTrip checks that every imported text survives the
// Markdown store: the Markdown gives back the canonical wikitext, and that
// wikitext gives back the same Markdown.
func TestStoreRoundTrip(t *testing.T) {
	texts := corpus(t)
	if len(texts) < 1500 {
		t.Fatalf("corpus has %d texts, want at least 1500", len(texts))
	}

	for _, w := range texts {
		md := StoreMarkdown(w)
		back := StoreWikitext(md)

		if want := CanonicalWikitext(w); back != want {
			t.Errorf("round trip of %.60q\n got: %.300q\nwant: %.300q", w, back, want)
		}

		if again := StoreMarkdown(back); again != md {
			t.Errorf("Markdown of %.60q changed\n got: %q\nwant: %q", w, again, md)
		}
	}
}
