// Package server holds the HTTP routes of keyforge-codex.
package server

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/a-h/templ"
	kfui "github.com/dmikalova/keyforge-ui"
	"github.com/dmikalova/login/client"
	"github.com/dmikalova/login/idtoken"
	"github.com/dmikalova/mklv-ui/feedback"
	"github.com/dmikalova/mklv-ui/httpx"
	"github.com/dmikalova/mklv-ui/layout"
	"github.com/dmikalova/mklv-ui/ratelimit"
	"github.com/dmikalova/mklv-ui/robots"
	"github.com/dmikalova/mklv-ui/sitemap"
	"github.com/dmikalova/project-standards/web/compress"

	"github.com/dmikalova/keyforge-codex/internal/cards"
	"github.com/dmikalova/keyforge-codex/internal/content"
	"github.com/dmikalova/keyforge-codex/internal/rulings"
	"github.com/dmikalova/keyforge-codex/internal/web"
)

// Options configure a Server.
type Options struct {
	Content *content.Content
	// Cards is the card dataset for the card images. Nil shows no cards.
	Cards Cards
	// Feedback is the handler of the feedback form. A nil or disabled
	// handler turns the form off.
	Feedback *feedback.Handler
	Logger   *slog.Logger
	// Rulings is the rulings store of the review. Nil turns the review off.
	Rulings Rulings
	// Auth checks the login token and the roles of the review. Nil is the
	// production login service.
	Auth *client.Client
	// BotSecret is the bearer secret of the Discord bot for the bot API.
	// Empty turns the API off.
	BotSecret string
	// LoginSecret is the bearer secret of the login service API. The
	// roles check and the Discord followers need it.
	LoginSecret string
	// DiscordUsers finds the user of a Discord account. Nil is Auth.
	DiscordUsers DiscordUsers
	// AccountData checks the calls of the login service to the account data
	// endpoints (AccountDataVerifier). Nil turns the endpoints off.
	AccountData *idtoken.Verifier
	// Documents is the store of the documents, such as the Comprehensive
	// Timing Chart. Nil turns their review and their page off.
	Documents Documents
	// AASource reads the live Archon Arcana pages for the export diff. Nil
	// reads them from Archon Arcana.
	AASource AASource
	// AAWiki saves the exports to Archon Arcana. Nil turns the save off.
	AAWiki AAWiki
	// Agentics is the store of the agentic proposals. Nil turns their page
	// off.
	Agentics Agentics
	// DevSignIn signs a test person in at /dev/sign-in, for local work and
	// the browser checks. Nil turns the route off.
	DevSignIn http.Handler
}

// Server serves the guide and the glossary.
type Server struct {
	content  *content.Content
	feedback *feedback.Handler
	log      *slog.Logger
	cards    Cards
	pages    atomic.Pointer[pages]
	// built is the glossary from the published rulings, or nil for the
	// embedded rulebook.
	built atomic.Pointer[builtGlossary]
	// recordCards keeps the HTML of the cards of the records list.
	recordCards cardCache
	rulings     Rulings
	auth        *client.Client
	botSecret   string
	loginKey    string
	discord     DiscordUsers
	aa          AASource
	aaWiki      AAWiki
	agentics    Agentics
	// aaForget drops the kept live source of a page after a save.
	aaForget func(key string)
	users    liveUsers
	// similar keeps the closest other record of the bot items.
	similar similarCache
	docs    Documents
	// timing is the published Comprehensive Timing Chart, or nil.
	timing atomic.Pointer[docState]
	// accountData checks the calls of the login service to the account
	// data endpoints. Nil turns them off.
	accountData *idtoken.Verifier
	// counts are the changes that wait for each export.
	counts exportCounts
	// devSignIn is the handler of /dev/sign-in, or nil.
	devSignIn http.Handler
}

// DiscordUsers finds a user by login ID and the users of a role:
// client.Client does.
type DiscordUsers interface {
	UserByID(ctx context.Context, secret, userID string) (client.ServiceUser, error)
	RoleUsers(ctx context.Context, secret, role string) ([]client.ServiceUser, error)
}

// New returns a Server.
func New(o Options) *Server {
	s := &Server{
		content:     o.Content,
		feedback:    o.Feedback,
		log:         o.Logger,
		cards:       o.Cards,
		rulings:     o.Rulings,
		botSecret:   o.BotSecret,
		auth:        o.Auth,
		loginKey:    o.LoginSecret,
		accountData: o.AccountData,
		discord:     o.DiscordUsers,
		aa:          o.AASource,
		aaWiki:      o.AAWiki,
		agentics:    o.Agentics,
		aaForget:    func(string) {},
		docs:        o.Documents,
		devSignIn:   o.DevSignIn,
	}

	if s.aa == nil {
		s.aa, s.aaForget = liveAA()
	}

	if s.auth == nil {
		s.auth = client.New(client.Config{})
	}

	if s.discord == nil {
		s.discord = s.auth
	}

	if s.log == nil {
		s.log = slog.Default()
	}

	return s
}

// Feedback returns the handler of the feedback form. On Cloud Run it sends
// each message to the admin inbox, with the Discord webhook as the fallback
// (feedback.NewSender). Elsewhere it posts to the Discord webhook, and an
// empty webhook turns the form off.
func Feedback(webhook string, log *slog.Logger) *feedback.Handler {
	return feedback.New(feedback.Config{
		Site:     "codex.keyforge.cards",
		Identify: signedIn(),
		Sender:   feedback.NewSender(webhook),
		Logger:   log,
	})
}

// Handler returns the routes.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	site := web.CodexSite

	mux.HandleFunc("GET /{$}", s.glossary)
	mux.Handle("GET /favicon.svg", site.Files.File(site.Theme.DefaultFavicon()))
	mux.Handle(
		"GET /robots.txt",
		robots.Handler(
			robots.Extra("Disallow: "+web.ManagePath),
			robots.Sitemap(web.Origin+sitemap.Path),
		),
	)

	sm := sitemap.Handler(sitemap.Static(s.sitemapURLs()...))
	mux.Handle("GET "+sitemap.Path, sm)
	mux.Handle("GET "+sitemap.PartPattern, sm)
	mux.Handle("GET /static/", site.Files.Handler())
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, "ok")
	})

	if s.feedback.Enabled() {
		mux.Handle("POST /api/feedback", s.feedback)
	} else {
		mux.HandleFunc("POST /api/feedback", func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "feedback is off", http.StatusServiceUnavailable)
		})
	}

	// The landing page serves the one manifest. This opts the site into its scope.
	if err := kfui.MountPWA(mux, kfui.Codex); err != nil {
		panic(err) // Like web.CodexSite: a build error, not a request error.
	}

	if s.devSignIn != nil {
		mux.Handle("GET /dev/sign-in", s.devSignIn)
	}

	s.reviewRoutes(mux)
	s.documentRoutes(mux)
	s.agenticRoutes(mux)
	s.accountDataRoutes(mux)
	mux.HandleFunc("GET "+web.CardNamesPath, s.cardNames)
	s.botRoutes(mux)

	// Every other path gets the 404 page: the home page with a notice.
	mux.Handle("GET /", s.notFound())

	// Headers is the outer wrap, so the redirects get the headers too.
	h := httpx.Headers(httpx.TrimSlash(codexHosts(mux)), httpx.WithFunc("X-Robots-Tag", robotsTag))

	return ratelimit.Wrap(compress.Wrap(h, compress.Default))
}

// robotsTag is the X-Robots-Tag of a request: the shared policy. A glossary
// search (?q=) is not indexed. Its canonical URL is the glossary.
func robotsTag(r *http.Request) string { return robots.Tag(r) }

// pageCache lets browsers and the CDN keep a page for 5 minutes. The pages
// change only with a deploy.
const pageCache = "public, max-age=300"

// view is the frame of a page. Every page of the site is a Codex page,
// with the Codex header.
func (s *Server) view(r *http.Request, title, description, section string) web.PageView {
	return web.PageView{
		Title:       title,
		Description: description,
		Path:        r.URL.Path,
		Section:     section,
		Feedback:    s.feedback.Enabled(),
	}
}

// sitemapURLs lists the pages for search engines: the glossary at the root
// and the document pages. A share path is the same page, so only the
// document page is listed. The content has no dates, so no URL has a
// lastmod.
func (s *Server) sitemapURLs() []sitemap.URL {
	urls := []sitemap.URL{{Loc: web.Canonical("/")}}

	// The document pages need the database.
	if s.docs != nil {
		for _, d := range rulings.Documents {
			urls = append(urls, sitemap.URL{Loc: web.Canonical(web.DocPagePath(d.ID))})
		}
	}

	return urls
}

// notFound serves the 404 page: the glossary with the "Page not found"
// notice, at the path that the reader asked for.
func (s *Server) notFound() http.Handler { return layout.NotFoundView(http.HandlerFunc(s.glossary)) }

func (s *Server) glossary(w http.ResponseWriter, r *http.Request) {
	v := s.view(r, web.RulesSearch, web.GlossaryDescription, "glossary")
	v.Query = strings.TrimSpace(r.URL.Query().Get("q"))

	// The glossary is the root of Codex.
	v.Path = "/"
	v.Head = web.CodexJSONLD()

	p := s.current()
	s.render(w, r, web.GlossaryPage(v, p.entries, web.KindCounts(p.entries)))
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, c templ.Component) {
	w.Header().Set("Cache-Control", pageCache)
	s.renderPrivate(w, r, c)
}

// renderPrivate renders a page without the cache header of the public
// pages. A role page keeps the no-store of RequireRole.
func (s *Server) renderPrivate(w http.ResponseWriter, r *http.Request, c templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")

	if err := c.Render(r.Context(), w); err != nil {
		s.log.Error("render a page", "error", err, "path", r.URL.Path)
	}
}

// Cards is the part of cards.Loader the server uses.
type Cards interface {
	Current() *cards.Snapshot
}

// pages is the content with its <kf-*> tags expanded for one dataset
// version.
type pages struct {
	version string
	// glossary is the glossary that the entries come from.
	glossary *builtGlossary
	// timing is the timing chart that the entries come from.
	timing  *docState
	entries []content.Entry
}

// current returns the expanded content of the current dataset. It expands
// again when the dataset changes. Two requests can expand at the same time;
// both results are the same.
func (s *Server) current() *pages {
	var snap *cards.Snapshot
	if s.cards != nil {
		snap = s.cards.Current()
	}

	version := ""
	if snap != nil {
		version = snap.Version
	}

	g := s.built.Load()
	t := s.timing.Load()

	if p := s.pages.Load(); p != nil && p.version == version && p.glossary == g && p.timing == t {
		return p
	}

	entries := s.content.Entries
	if g != nil {
		entries = withRulebookTiming(g.entries, s.content)
	}

	entries = withDocEntries(entries, t)

	p := &pages{
		version:  version,
		glossary: g,
		timing:   t,
		entries:  slices.Clone(entries),
	}

	for i := range p.entries {
		p.entries[i].HTML = web.Expand(p.entries[i].HTML, snap)
	}

	s.pages.Store(p)

	return p
}

// builtGlossary is one build of the glossary from the published rulings.
type builtGlossary struct {
	entries []content.Entry
	// records are the records of the glossary titles (content.Records).
	records map[string]content.Record
	// anchors are the entries of the rulings.
	anchors map[string]web.EntryRef
	// sum is the hash of the rulings that it is built from.
	sum [sha256.Size]byte
}

// SetRulings builds the glossary from the published rulings. Until the
// rulings have the glossary rules, the glossary is the embedded rulebook.
func (s *Server) SetRulings(list []rulings.Ruling) {
	b, err := json.Marshal(list)
	if err != nil {
		s.log.Error("hash the rulings", "error", err)

		return
	}

	sum := sha256.Sum256(b)
	if g := s.built.Load(); g != nil && g.sum == sum {
		return
	}

	var cards content.Cards

	if s.cards != nil {
		if snap := s.cards.Current(); snap != nil {
			cards.Card = func(id string) (string, string, bool) {
				c, ok := snap.Card(id)
				if !ok {
					return "", "", false
				}

				return c.Title, c.Image(""), true
			}
			// One map, so that the links of each entry do not scan
			// every card.
			byTitle := map[string]string{}

			for id, t := range snap.Titles() {
				k := strings.ToLower(t)
				if old, ok := byTitle[k]; !ok || id < old {
					byTitle[k] = id
				}
			}

			cards.ID = func(title string) string {
				return byTitle[strings.ToLower(strings.TrimSpace(title))]
			}
			cards.House = func(id string) string {
				if c, ok := snap.Card(id); ok {
					return c.House
				}

				return ""
			}
		}
	}

	entries, err := content.FromRulings(list, cards)
	if err != nil {
		s.log.Error("build the glossary", "error", err)

		return
	}

	if entries == nil {
		return
	}

	anchors := map[string]web.EntryRef{}

	for i := range entries {
		for _, id := range entries[i].Rulings {
			anchors[id] = web.EntryRef{ID: entries[i].ID, Title: entries[i].Title}
		}
	}

	s.built.Store(&builtGlossary{
		entries: entries, records: content.Records(list), anchors: anchors, sum: sum,
	})
	s.log.Info("built the glossary from the rulings", "entries", len(entries))
}

// EntryIDs gives the ID of the glossary entry of each ruling, by ruling ID: the
// anchor of its record on the page. It is empty before the first build.
func (s *Server) EntryIDs() map[string]string {
	g := s.built.Load()
	if g == nil {
		return nil
	}

	out := make(map[string]string, len(g.anchors))
	for id, ref := range g.anchors {
		out[id] = ref.ID
	}

	return out
}

// names finds the cards of a ruling in snap, and the published records of
// the glossary titles that its sources link.
func (s *Server) names(snap *cards.Snapshot) web.Names {
	n := web.Names{Cards: snap}

	if g := s.built.Load(); g != nil && len(g.records) > 0 {
		n.Record = func(title string) (content.Record, bool) {
			rec, ok := g.records[rulings.NormTitle(title)]

			return rec, ok
		}
		n.Entry = func(id string) web.EntryRef { return g.anchors[id] }
	}

	return n
}

// withRulebookTiming puts the timing chart of the rulebook in the place of
// the one from Archon Arcana: the rulebook is its source.
func withRulebookTiming(entries []content.Entry, c *content.Content) []content.Entry {
	rb, ok := c.Entry("timing-chart")
	if !ok {
		return entries
	}

	out := make([]content.Entry, 0, len(entries))
	placed := false

	for _, e := range entries {
		if e.Kind != content.KindTiming {
			out = append(out, e)
		} else if !placed {
			out = append(out, rb)
			placed = true
		}
	}

	if !placed {
		out = append(out, rb)
	}

	return out
}
