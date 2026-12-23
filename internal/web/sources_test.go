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
