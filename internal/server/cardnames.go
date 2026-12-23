package server

import (
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/dmikalova/keyforge-codex/internal/web"
)

// cardNames writes the page names of the cards, A to Z, one on each line,
// for the cards field of the ruling forms (complete.ModeChips).
func (s *Server) cardNames(w http.ResponseWriter, _ *http.Request) {
	var names []string

	if s.cards != nil {
		for id, title := range s.cards.Current().Titles() {
			names = append(names, web.CardPageName(id, title))
		}
	}

	slices.Sort(names)
	names = slices.Compact(names)

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = io.WriteString(w, strings.Join(names, "\n")+"\n")
}
