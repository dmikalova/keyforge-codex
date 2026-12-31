package web

import (
	"slices"
	"testing"

	kfui "github.com/dmikalova/keyforge-ui"

	"github.com/dmikalova/keyforge-codex/internal/content"
	"github.com/dmikalova/keyforge-codex/internal/rulings"
)

func TestSourceItems(t *testing.T) {
	t.Parallel()

	names := Names{Record: func(title string) (content.Record, bool) {
		if title == "Upgrades" {
			return content.Record{ID: "u1", Key: "mrb-glossary:Upgrades"}, true
		}

		return content.Record{}, false
	}}

	const id = "8b7ec25c-cce8-4fa7-a2f3-42411dfa09dc"

	got := sourceItems("[[Upgrades]]•[[Elusive]]•[https://x.example/34 Issue #34]•Rulebook•"+
		rulings.RecordSource(
			id,
			"Reverse Time FAQ",
		)+"•[[Crucible_Cast#Episode_4|Crucible Cast 4]]", names)
	want := []SourceItem{
		{Text: "Elusive", URL: rulings.WikiURL("Elusive"), Ext: true},
		{Text: "Reverse Time FAQ", URL: RulingURL(id)},
		{Text: "Rulebook"},
		{Text: "mrb-glossary:Upgrades", URL: RulingURL("u1")},
		{Text: "Crucible Cast 4", URL: rulings.WikiURL("Crucible_Cast") + "#Episode_4", Ext: true},
		{Text: "https://x.example/34", URL: "https://x.example/34"},
	}

	if !slices.Equal(got, want) {
		t.Errorf("sourceItems = %+v", got)
	}
}

func TestSourceItemsCard(t *testing.T) {
	t.Parallel()

	got := sourceItems("[[Punch]]•[[Crucible_Cast#Punch|Cast]]", Names{Cards: testSnapshot()})
	want := []SourceItem{
		{Text: "Punch", URL: "/?q=Punch", Peek: kfui.PeekURL("punch")},
		{Text: "Cast", URL: rulings.WikiURL("Crucible_Cast") + "#Punch", Ext: true},
	}

	if !slices.Equal(got, want) {
		t.Errorf("sourceItems = %+v", got)
	}
}

func TestTitleSources(t *testing.T) {
	o := rulings.Origin{
		Title: "Bad Penny Press: Issue #43 (2023-11-13)",
		URL:   "https://badpennypress.substack.com/p/issue-43",
	}
	title := o.Title
	title44, _ := rulings.BPPTitle("https://badpennypress.substack.com/p/issue-44")
	addr := o.URL

	items := []SourceItem{
		{Text: "http://www.badpennypress.substack.com/p/issue-43/"}, // a bare address
		{Text: addr, URL: addr},                                 // the address as its text
		{URL: addr + "/"},                                       // no text
		{Text: "Issue 43", URL: addr},                           // has a text
		{Text: "https://badpennypress.substack.com/p/issue-44"}, // another issue: its own title
		{Text: "Rulebook"},                                      // no address
		{Text: "https://example.com/p/issue-43?x=1"},            // not the address of the origin
	}
	titleSources(items, o)

	want := []SourceItem{
		{Text: title, URL: "http://www.badpennypress.substack.com/p/issue-43/"},
		{Text: title, URL: addr},
		{Text: title, URL: addr + "/"},
		{Text: "Issue 43", URL: addr},
		{Text: title44, URL: "https://badpennypress.substack.com/p/issue-44"},
		{Text: "Rulebook"},
		{Text: "https://example.com/p/issue-43?x=1"},
	}
	if !slices.Equal(items, want) {
		t.Errorf("titleSources\n got %+v\nwant %+v", items, want)
	}

	// An origin without a title or an address changes nothing.
	same := []SourceItem{{Text: "https://example.com/x"}}
	titleSources(same, rulings.Origin{URL: "https://example.com/x"})
	titleSources(same, rulings.Origin{Title: title})

	if same[0].Text != "https://example.com/x" || same[0].URL != "" {
		t.Errorf("an origin without a title or an address changed %+v", same)
	}
}

// A source that is only the address of a Bad Penny Press issue gets the title
// of the issue, also when the origin of the record is another issue.
func TestTitleSourcesBPP(t *testing.T) {
	items := []SourceItem{
		{Text: "Movement Between Zones"},
		{Text: "https://badpennypress.substack.com/p/issue-7"},
	}
	titleSources(items, rulings.Origin{
		Title: "Bad Penny Press: Issue #3 (2023-02-06)",
		URL:   "https://badpennypress.substack.com/p/issue-3",
	})

	want := []SourceItem{
		{Text: "Movement Between Zones"},
		{
			Text: "Bad Penny Press: Issue #7 (2023-03-06)",
			URL:  "https://badpennypress.substack.com/p/issue-7",
		},
	}
	if !slices.Equal(items, want) {
		t.Errorf("titleSources = %+v, want %+v", items, want)
	}
}
