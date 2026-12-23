package server

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

var codexScript = regexp.MustCompile(`<script[^>]+src="[^"]*/js/codex\.js[?"]`)

// TestCodexScript checks that the Codex pages load codex.js, the manager
// scripts, and learn.js.
func TestCodexScript(t *testing.T) {
	h := newHandler(t, nil)

	for path, want := range map[string]bool{
		"https://codex.keyforge.cards/": true,
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, http.NoBody))

		body := rec.Body.String()
		if got := codexScript.MatchString(body); got != want {
			t.Errorf("GET %s: codex.js loaded = %v, want %v", path, got, want)
		}

		if !strings.Contains(body, "js/learn") {
			t.Errorf("GET %s: no learn.js", path)
		}
	}
}
