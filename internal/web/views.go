package web

import (
	"fmt"
	"strings"

	"github.com/a-h/templ"
	kfui "github.com/dmikalova/keyforge-ui"
	"github.com/dmikalova/login/client"
	"github.com/dmikalova/mklv-ui/icons"
	"github.com/dmikalova/mklv-ui/layout"

	"github.com/dmikalova/keyforge-codex/internal/content"
)

// PageView is what every page adds to the frame.
type PageView struct {
	// Title is the page title, before " · Learn KeyForge". Empty is the
	// title of the site.
	Title       string
	Description string
	// Path is the routed path of the page. The canonical URL is Origin and
	// Path.
	Path string
	// Section marks the current part of the site, such as "glossary".
	Section string
	// Query is the glossary search from the URL.
	Query string
	// Feedback shows the feedback form.
	Feedback bool
	// Head is more content for the head, such as JSON-LD.
	Head templ.Component
	// NoOGImage leaves the image out of the link preview, so that a chat
	// shows the text of the page as a compact card.
	NoOGImage bool
}

// Origin is the scheme and host of the production site. A canonical URL
// always uses it, never the request host: a Cloud Run host must not leak.
const Origin = "https://codex.keyforge.cards"

// CodexOrigin is the origin of Codex: Origin.
const CodexOrigin = Origin

// LearnOrigin is the origin of the learn-to-play guide (keyforge-learn).
const LearnOrigin = "https://learn.keyforge.cards"

// Canonical returns the canonical URL of a routed path. No query parameter
// picks the content of a page, so the URL has no query.
func Canonical(path string) string {
	return Origin + path
}

// The texts of the head. Each description has 120 to 160 characters, so a
// search engine shows all of it.
const (
	// GlossaryDescription is the description of the glossary.
	GlossaryDescription = "Search every KeyForge rule, keyword, timing step and " +
		"FAQ of the Master Rulebook. The search finds the answer as you type, " +
		"also with a typo."
	// ReferenceDescription is the description of the quick reference.
	ReferenceDescription = "A one-page KeyForge quick reference to print: set " +
		"up, the turn steps, card types, fighting, keywords, bonus icons, " +
		"tokens and the houses."
)

// frame returns the part of the page shell that the page gives: the title,
// the canonical path, the link preview, the structured data and the header
// actions.
func frame(v PageView) layout.Page {
	p := layout.Page{
		Title: v.Title, Description: v.Description, Path: v.Path, Head: v.Head, Wide: true,
		OG: ogImage,
	}
	if v.NoOGImage {
		p.OG.Image = ""
	}
	if v.Section == "glossary" {
		p.Actions = []layout.Action{manageAction}
	}

	if strings.HasPrefix(v.Path, ManagePath) {
		p.Crumb = "Manage"
	}

	return p
}

// RulesSearch is the title of the glossary, the public page of Codex.
const RulesSearch = "KeyForge rules search"

// RulingsManager is the name of the rulings manager in the menu of learn.
const RulingsManager = "Codex"

// managerRoles are the roles that see the links to the rulings manager, for
// data-mk-role. The pages are public and cached, so the browser shows a
// link only to a user with a role. The manager pages check the role again.
var managerRoles = strings.Join([]string{
	client.RoleCodexJudge, client.RoleCodexEditor,
	client.RoleCodexProposer, client.RoleCodexViewer,
}, " ")

// manageAction is the Manage button of the Codex glossary, at the top right.
var manageAction = layout.Action{
	ID:    "mk-manage",
	Label: "Manage",
	Title: "Open the Codex manager",
	Icon:  icons.Gear(icons.Size(18)),
	Href:  OverviewPath,
	Text:  true,
	Attrs: templ.Attributes{"hidden": true, "data-mk-role": managerRoles},
}

// CodexJSONLD is the structured data of the Codex root: a WebSite with the
// glossary search as its SearchAction.
func CodexJSONLD() templ.Component {
	return layout.JSONLD(layout.WebSite(
		CodexSite.Title,
		Canonical("/"),
		GlossaryDescription,
		Canonical("/")+"?q={search_term_string}",
	))
}

// KindCount is one filter chip of the glossary.
type KindCount struct {
	Kind  string
	Count int
}

// KindCounts counts the entries of each kind, in a fixed order.
func KindCounts(entries []content.Entry) []KindCount {
	order := []string{
		content.KindQuick,
		content.KindRule,
		content.KindErrata,
		content.KindFAQ,
		content.KindCardFAQ,
		content.KindFFG,
		content.KindCommentary,
		content.KindOpen,
		content.KindTiming,
	}
	n := map[string]int{}

	for _, e := range entries {
		n[e.Kind]++
	}

	out := make([]KindCount, 0, len(order))

	for _, k := range order {
		if n[k] > 0 {
			out = append(out, KindCount{Kind: k, Count: n[k]})
		}
	}

	return out
}

// BrowseCount is the number of entries that the glossary shows before a
// search: every kind but the Card FAQ, which shows on a search or its chip.
func BrowseCount(kinds []KindCount) int {
	n := 0

	for _, k := range kinds {
		if k.Kind != content.KindCardFAQ {
			n += k.Count
		}
	}

	return n
}

// kindClass is the CSS class of a kind tag.
func kindClass(kind string) string {
	return "tag-" + strings.ReplaceAll(strings.ToLower(kind), " ", "-")
}

// ogImage is the link preview of every page: the Codex preview of
// keyforge-ui, at its versioned URL.
var ogImage = func() layout.OG {
	a, _ := kfui.AppByID(kfui.Codex)

	return a.OG()
}()

// sectionTag returns the labeled section tag of a MediaWiki page.
func sectionTag(side, name string) string {
	return fmt.Sprintf("<section %s=%q />", side, name)
}

// rulingKindClass is the CSS class of the tag of a ruling kind: the color
// of its glossary kind.
func rulingKindClass(kind string) string {
	return kindClass(content.EntryKind(kind, false))
}
