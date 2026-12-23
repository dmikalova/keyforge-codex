package cards

import (
	"slices"
	"testing"

	"github.com/dmikalova/keyforge-data/card"
)

func TestIDsByTitle(t *testing.T) {
	t.Parallel()

	s := NewSnapshot(&card.Dataset{Cards: []card.Card{
		{
			ID:    "b-anger",
			Title: "Anger",
		},
		{ID: "a-anger", Title: "Anger"},
		{ID: "x", Title: "Bumpsy"},
	}})

	if got := s.IDsByTitle(" anger "); !slices.Equal(got, []string{"a-anger", "b-anger"}) {
		t.Errorf("IDsByTitle = %v", got)
	}

	if got := s.IDsByTitle("Nope"); len(got) != 0 {
		t.Errorf("IDsByTitle of no card = %v", got)
	}
}

// TestIDsByTitleEvilTwin checks the Archon Arcana page form of an evil
// twin, and that the plain title names the other card.
func TestIDsByTitleEvilTwin(t *testing.T) {
	t.Parallel()

	s := NewSnapshot(&card.Dataset{Cards: []card.Card{
		{ID: "undagnathus-saurian", Title: "Undagnathus"},
		{ID: "undagnathus-saurian-eviltwin", Title: "Undagnathus"},
		{ID: "lonely-eviltwin", Title: "Lonely"},
	}})

	for title, want := range map[string][]string{
		"Undagnathus":             {"undagnathus-saurian"},
		"Undagnathus (Evil Twin)": {"undagnathus-saurian-eviltwin"},
		"Lonely":                  {"lonely-eviltwin"},
	} {
		if got := s.IDsByTitle(title); !slices.Equal(got, want) {
			t.Errorf("IDsByTitle(%q) = %v, want %v", title, got, want)
		}
	}
}
