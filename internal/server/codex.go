package server

import (
	"net/http"
	"strings"

	"github.com/dmikalova/keyforge-codex/internal/rulings"
	"github.com/dmikalova/keyforge-codex/internal/web"
)

// legacyPrefix starts each Codex path from the time it was a part of learn.
const legacyPrefix = "/rulings"

// oldPrefixes start the paths of Codex from the time before /manage.
var oldPrefixes = []string{
	"/review", "/export", "/queue", "/new", "/servers", "/documents",
	"/agentic", "/overview", "/settings", "/all",
}

// underPrefix reports whether a path is a prefix or under it.
func underPrefix(p, prefix string) bool {
	return p == prefix || strings.HasPrefix(p, prefix+"/")
}

// oldCodexPath is the /manage path of a Codex path from the time before
// /manage, or "".
func oldCodexPath(p string) string {
	if p == "/overview" {
		return web.OverviewPath
	}

	for _, prefix := range oldPrefixes {
		if underPrefix(p, prefix) {
			return web.ManagePath + p
		}
	}

	return ""
}

// legacyPath reports whether a path is an old learn address of Codex.
func legacyPath(p string) bool { return underPrefix(p, legacyPrefix) }

// fromLegacy is the Codex path of an old address: /rulings/review/x is
// /manage/review/x, and /rulings/comprehensive-timing-chart is under the
// documents.
func fromLegacy(p string) string {
	rest := strings.TrimPrefix(p, legacyPrefix)

	for _, d := range rulings.Documents {
		if underPrefix(rest, "/"+d.ID) {
			return web.DocumentsPath + rest
		}
	}

	if rest == "" || rest == "/" || rest == "/review" {
		return web.ListPath
	}

	return web.ManagePath + rest
}

// guidePaths are the pages of the learn-to-play guide. They moved to
// keyforge-learn.
var guidePaths = []string{"/learn", "/local", "/reference"}

// guidePath reports whether a path is a page of the guide.
func guidePath(p string) bool {
	for _, g := range guidePaths {
		if underPrefix(p, g) {
			return true
		}
	}

	return false
}

// codexHosts sends each old address to its new place: an old Codex path to
// its /manage path, /glossary to the root, and a guide page to learn. A
// form post keeps its method (308).
func codexHosts(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path

		switch {
		case legacyPath(p):
			moveTo(w, r, "", fromLegacy(p))

			return
		case p == "/glossary":
			moveTo(w, r, "", "/")

			return
		case oldCodexPath(p) != "":
			moveTo(w, r, "", oldCodexPath(p))

			return
		case guidePath(p):
			moveTo(w, r, web.LearnOrigin, p)

			return
		}

		next.ServeHTTP(w, r)
	})
}

// moveTo sends a request to a path, with its query, on an origin ("" for
// the same one).
func moveTo(w http.ResponseWriter, r *http.Request, origin, path string) {
	code := http.StatusMovedPermanently
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		code = http.StatusPermanentRedirect
	}

	u := origin + path
	if r.URL.RawQuery != "" {
		u += "?" + r.URL.RawQuery
	}

	http.Redirect(w, r, u, code)
}
