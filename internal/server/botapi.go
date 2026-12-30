package server

import (
	"cmp"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dmikalova/login/client"

	"github.com/dmikalova/keyforge-codex/internal/rulings"
	"github.com/dmikalova/keyforge-codex/internal/web"
)

// AssessmentsPath is the bot API of the assessments. The Discord bot posts
// the servers that it is in, and gets the servers with the assessments on
// and the rulings that wait for a review.
const AssessmentsPath = "/api/bot/assessments"

// siteURL is the address that the bot links to.
const siteURL = web.CodexOrigin

// The steps of an item, and the outcomes of an ended one.
const (
	stepChanges = "changes"

	outcomePublished = "published"
	outcomeMerged    = "merged"
	outcomeDeleted   = "deleted"
	outcomeWithdrawn = "withdrawn"
	outcomeCancelled = "cancelled"
)

// maxLegacy is the most legacy rulings that one request reads.
const maxLegacy = 25

// Assessment is one ruling as the bot reads it: a ruling that waits for a
// review, that waits for changes, or that ended.
type Assessment struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Status string `json:"status"`
	// Step is "judge" for a ruling that waits for a judge, or "changes"
	// for a ruling with an open ask for changes. It is "" in Ended.
	Step      string   `json:"step"`
	Approvals int      `json:"approvals"`
	Needed    int      `json:"needed"`
	Question  string   `json:"question,omitempty"`
	Answer    string   `json:"answer"`
	Cards     []string `json:"cards"`
	URL       string   `json:"url"`
	// Why says how the newest revision came to be.
	Why string `json:"why,omitempty"`
	// OriginTitle and OriginURL name the source text that a proposal
	// rewrites.
	OriginTitle string `json:"origin_title,omitempty"`
	OriginURL   string `json:"origin_url,omitempty"`
	// Label names the ruling in the review, such as "New Commentary".
	Label string `json:"label"`
	// Proposal is "new" or "edit".
	Proposal string `json:"proposal"`
	// Revision is the number of the newest revision.
	Revision int `json:"revision"`
	// QuestionDiff and AnswerDiff are the word changes of the newest
	// revision, for a revision that changes the wording.
	QuestionDiff []rulings.DiffPart `json:"question_diff,omitempty"`
	AnswerDiff   []rulings.DiffPart `json:"answer_diff,omitempty"`
	// Images are the image URLs of the cards, in the order of Cards.
	Images []string `json:"images"`

	// Change is "new", "edit", "delete", "withdraw" or "merge": what the
	// open proposal does, or what the ended one did.
	Change string `json:"change"`
	// Title is the entry title of the review page, else its heading.
	Title string `json:"title"`
	// StatusLabel is the text of the status chip of the review page.
	StatusLabel string `json:"status_label"`
	// Approvers are the judges who approved the newest revision.
	Approvers []string `json:"approvers"`
	// Revisions is the number of revisions.
	Revisions int `json:"revisions"`
	// Author is the author of the newest revision, or "".
	Author string `json:"author"`
	// Note is the open note of the newest revision, and NoteAuthor its
	// author.
	Note       string `json:"note"`
	NoteAuthor string `json:"note_author"`
	// Asks are the open asks for changes on the newest revision.
	Asks []BotAsk `json:"asks"`
	// Source and SourceURL are the source of the newest revision as the
	// record facts show it.
	Source    string `json:"source"`
	SourceURL string `json:"source_url"`
	// Sources are the sources one by one, in the order of the record facts.
	Sources []BotSource `json:"sources"`
	// Similar is the highest percent of the same words with another record,
	// and SimilarURL that record. Ended items have none.
	Similar    int    `json:"similar"`
	SimilarURL string `json:"similar_url"`
	// OriginalURL is the original record of a merge.
	OriginalURL string `json:"original_url"`
	// Outcome is how an ended ruling ended. Only Ended has it.
	Outcome string `json:"outcome,omitempty"`
}

// BotSource is one source of the newest revision: its text and its link,
// or "" for a source without a link.
type BotSource struct {
	Text string `json:"text"`
	URL  string `json:"url"`
}

// BotAsk is an open ask for changes: who asked and their note.
type BotAsk struct {
	Name string `json:"name"`
	Note string `json:"note"`
}

// botRoutes adds the bot API. It needs the bot secret and a store.
func (s *Server) botRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST "+AssessmentsPath, s.botAuth(s.assessments))
}

// botAuth checks the bearer secret of the bot. Without a secret or a store
// the API is off.
func (s *Server) botAuth(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")

		if s.botSecret == "" || s.rulings == nil {
			http.Error(w, "the bot API is off", http.StatusServiceUnavailable)

			return
		}

		got := r.Header.Get("Authorization")
		if subtle.ConstantTimeCompare([]byte(got), []byte("Bearer "+s.botSecret)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)

			return
		}

		h(w, r)
	}
}

// BotServer is a Discord server that the bot is in.
type BotServer struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// BotPost is a forum post that the bot has: the newest thread of a ruling
// in a server.
type BotPost struct {
	RulingID string `json:"ruling_id"`
	GuildID  string `json:"guild_id"`
	ThreadID string `json:"thread_id"`
	Open     bool   `json:"open"`
}

// maxBotBody bounds the report of the bot: about 100 bytes a server, and
// 150 bytes a post.
const maxBotBody = 4 << 20

// assessments saves the servers and the posts that the bot reports, then
// answers the servers with the assessments on and the rulings.
func (s *Server) assessments(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Servers []BotServer `json:"servers"`
		// Open are the rulings of the open posts of the bot. The answer
		// gives the status of each one that no longer waits.
		Open []string `json:"open"`
		// Legacy are the rulings of closed posts that the bot rewrites.
		Legacy []string  `json:"legacy"`
		Posts  []BotPost `json:"posts"`
	}

	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBotBody)).Decode(&in); err != nil {
		http.Error(w, "the body is not valid JSON", http.StatusBadRequest)

		return
	}

	report := make([]rulings.Server, 0, len(in.Servers))
	for _, sv := range in.Servers {
		if sv.ID != "" {
			report = append(report, rulings.Server{ID: sv.ID, Name: sv.Name})
		}
	}

	on, err := s.rulings.ReportServers(r.Context(), report)
	if err != nil {
		s.log.Error("save the bot servers", "error", err)
		http.Error(w, "the servers could not be saved", http.StatusInternalServerError)

		return
	}

	posts := make([]rulings.Post, 0, len(in.Posts))
	for _, p := range in.Posts {
		posts = append(posts, rulings.Post{
			GuildID: p.GuildID, RulingID: p.RulingID, ThreadID: p.ThreadID, Open: p.Open,
		})
	}

	// The links are a help: a failed save does not stop the posts.
	if err := s.rulings.SavePosts(r.Context(), posts); err != nil {
		s.log.Warn("save the Discord posts", "error", err)
	}

	out, err := s.assessmentList(r, in.Open, in.Legacy[:min(len(in.Legacy), maxLegacy)])
	if err != nil {
		s.log.Error("read the assessments", "error", err)
		http.Error(w, "the rulings could not be read", http.StatusInternalServerError)

		return
	}

	out.Servers = on
	out.Followers = s.followers(r.Context())

	if out.Servers == nil {
		out.Servers = []string{}
	}

	body, err := json.Marshal(out)
	if err != nil {
		s.log.Error("encode the assessments", "error", err)
		http.Error(w, "the rulings could not be read", http.StatusInternalServerError)

		return
	}

	// The bot polls each minute and the answer seldom changes, so an
	// unchanged answer is a 304 with no body. The tag covers the whole body,
	// which depends on the request too.
	sum := sha256.Sum256(body)
	tag := `"` + hex.EncodeToString(sum[:8]) + `"`

	w.Header().Set("ETag", tag)

	if etagMatch(r.Header.Get("If-None-Match"), tag) {
		w.WriteHeader(http.StatusNotModified)

		return
	}

	w.Header().Set("Content-Type", "application/json")

	if _, err := w.Write(append(body, '\n')); err != nil {
		s.log.Warn("write the assessments", "error", err)
	}
}

// etagMatch reports whether an If-None-Match header names tag. It uses the
// weak comparison of RFC 9110: the compression middleware sends the tag as
// W/"...", and the client sends that form back.
func etagMatch(header, tag string) bool {
	for t := range strings.SplitSeq(header, ",") {
		if strings.TrimPrefix(strings.TrimSpace(t), "W/") == tag {
			return true
		}
	}

	return false
}

// assessmentAnswer is the answer of the assessments bot API.
type assessmentAnswer struct {
	// Servers are the IDs of the servers with the assessments on.
	Servers []string `json:"servers"`
	// Items are the rulings that wait for a review, in the order of the
	// queue, and then the rulings that wait for changes.
	Items []Assessment `json:"items"`
	// Closed is the status of each open ruling of the bot that no longer
	// waits, such as "published". The bot before the new posts reads it.
	Closed map[string]string `json:"closed"`
	// Ended is the item of each open ruling of the bot that is not in
	// Items, and of each legacy ruling, by ruling ID.
	Ended map[string]Assessment `json:"ended"`
	// Followers are the Discord accounts of the judges. The
	// bot adds them to each post, so that the posts show in their lists.
	Followers []string `json:"followers"`
}

// assessmentList makes the items of the rulings that wait or wait for
// changes, and the ended rulings of the open and the legacy posts.
func (s *Server) assessmentList(
	r *http.Request, open, legacy []string,
) (assessmentAnswer, error) {
	ctx := r.Context()
	snap := s.snapshot()
	names := s.names(snap)
	out := assessmentAnswer{
		Items:  []Assessment{},
		Closed: map[string]string{},
		Ended:  map[string]Assessment{},
	}

	list, err := s.rulings.Waiting(ctx)
	if err != nil {
		return out, err
	}

	asked, err := s.rulings.Asked(ctx)
	if err != nil {
		return out, err
	}

	askedIDs := make([]string, 0, len(asked))
	for i := range asked {
		askedIDs = append(askedIDs, asked[i].Ruling.ID)
	}

	askReviews, err := s.rulings.ReviewsOf(ctx, askedIDs)
	if err != nil {
		return out, err
	}

	sim := s.similarity(ctx)
	inItems := make(map[string]bool, len(list)+len(asked))

	for i := range list {
		q := &list[i]
		inItems[q.Ruling.ID] = true
		out.Items = append(out.Items, s.assessment(q.Ruling, names, q.Approvals, q.Role, nil, sim))
	}

	for i := range asked {
		q := &asked[i]
		inItems[q.Ruling.ID] = true
		prog := rulings.ProgressOf(q.Ruling, askReviews[q.Ruling.ID])
		out.Items = append(out.Items,
			s.assessment(q.Ruling, names, q.Approvals, stepChanges, prog.Asks, sim))
	}

	var gone []string

	for _, id := range open {
		if !inItems[id] {
			gone = append(gone, id)
		}
	}

	if len(gone) > 0 {
		closed, err := s.rulings.Statuses(ctx, gone)
		if err != nil {
			return out, err
		}

		out.Closed = closed
	}

	// A legacy post of a ruling that waits again keeps the open post that
	// the bot has for the ruling, so it is not ended.
	ended := slices.Clone(gone)
	for _, id := range legacy {
		if !inItems[id] && !slices.Contains(ended, id) {
			ended = append(ended, id)
		}
	}

	return s.endedItems(ctx, out, ended, names)
}

// endedItems adds the item of each ended ruling to out.
func (s *Server) endedItems(
	ctx context.Context, out assessmentAnswer, ids []string, names web.Names,
) (assessmentAnswer, error) {
	if len(ids) == 0 {
		return out, nil
	}

	found, err := s.rulings.Many(ctx, ids)
	if err != nil {
		return out, err
	}

	reviews, err := s.rulings.ReviewsOf(ctx, ids)
	if err != nil {
		return out, err
	}

	byID := make(map[string]rulings.Ruling, len(found))
	for i := range found {
		byID[found[i].ID] = found[i]
	}

	for _, id := range ids {
		ru, ok := byID[id]
		if !ok {
			// The ruling is deleted for good: it has no item. The bot sees no
			// answer for it and closes the post with a generic note.

			continue
		}

		prog := rulings.ProgressOf(ru, reviews[id])
		a := s.assessment(ru, names, len(ru.Approvers), "", nil, nil)
		a.Outcome = outcomeOf(ru, prog)

		// A cancelled proposal left a revision that restores the text. The
		// proposal is the revision before it.
		if a.Outcome == outcomeCancelled && ru.Revisions > 1 {
			if _, revs, err := s.rulings.Get(ctx, id); err == nil {
				for _, v := range revs {
					if v.Number == ru.Latest.Number-1 {
						a.Change = proposalChange(ru, v.Change)
					}
				}
			}
		}

		out.Ended[id] = a
	}

	return out, nil
}

// outcomeOf says how the ruling ended. A published ruling counts as
// published when its newest revision has no author (an import of Archon
// Arcana) or has the approvals of the review. An authored revision without
// approvals is the text that a discard or a reopen restored: cancelled.
func outcomeOf(ru rulings.Ruling, prog rulings.Progress) string {
	switch ru.Status {
	case rulings.StatusDuplicate:
		return outcomeMerged
	case rulings.StatusDeleted:
		return outcomeDeleted
	case rulings.StatusWithdrawn:
		return outcomeWithdrawn
	case rulings.StatusPublished:
		if ru.Latest.AuthorID == "" ||
			len(ru.Approvers) >= rulings.JudgeApprovals ||
			prog.Publisher != "" {
			return outcomePublished
		}
	}

	return outcomeCancelled
}

// proposalChange is the change of a proposal that a revision of the
// given change made.
func proposalChange(ru rulings.Ruling, change string) string {
	switch change {
	case rulings.ChangeWithdraw:
		return "withdraw"
	case rulings.ChangeDelete:
		return "delete"
	case rulings.ChangeDuplicate:
		return "merge"
	}

	return ru.Proposal()
}

// assessment makes the item of a ruling with the view models of the review
// page. sim, if not nil, gives the closest other record.
func (s *Server) assessment(
	ru rulings.Ruling,
	names web.Names,
	approvals int,
	step string,
	asks []rulings.Ask,
	sim *similarFinder,
) Assessment {
	item := web.NewRulingItem(ru, names)
	source, sourceURL := item.SourceText()
	a := Assessment{
		ID: ru.ID, Kind: ru.Kind, Status: ru.Status, Step: step,
		Approvals: approvals, Needed: rulings.JudgeApprovals,
		Question: item.Latest.Question, Answer: item.Latest.Answer,
		Cards:  make([]string, 0, len(item.Latest.Cards)),
		Images: []string{},
		URL:    siteURL + web.RulingURL(ru.ID),
		Why:    item.Why(), OriginTitle: item.Origin.Title, OriginURL: item.Origin.URL,
		Label: item.Label(), Proposal: item.Proposal, Revision: item.Latest.Number,

		Change:      item.ChangeKind(),
		Title:       cmp.Or(item.Latest.EntryTitle, item.Heading()),
		StatusLabel: item.StatusLabel(),
		Approvers:   append([]string{}, item.Approvers...),
		Revisions:   item.Revisions,
		Author:      item.Latest.Author,
		Note:        item.OpenNote(),
		NoteAuthor:  item.Latest.Author,
		Asks:        make([]BotAsk, 0, len(asks)),
		Source:      source,
		SourceURL:   absURL(sourceURL),
		Sources:     make([]BotSource, 0, len(item.Latest.Sources)),
	}

	for _, src := range item.Latest.Sources {
		a.Sources = append(a.Sources, BotSource{Text: src.Text, URL: absURL(src.URL)})
	}

	if a.Note == "" {
		a.NoteAuthor = ""
	}

	for _, k := range asks {
		a.Asks = append(a.Asks, BotAsk{Name: k.Name, Note: k.Note})
	}

	if item.Changes() {
		a.QuestionDiff, a.AnswerDiff = item.QuestionDiff, item.AnswerDiff
	}

	if item.Latest.DuplicateOf != "" && a.Change == "merge" {
		a.OriginalURL = siteURL + web.RulingURL(item.Latest.DuplicateOf)
	}

	for _, c := range item.Latest.Cards {
		a.Cards = append(a.Cards, c.Title)
		if c.Image != "" {
			a.Images = append(a.Images, c.Image)
		}
	}

	if sim != nil {
		if id, pct := sim.closest(ru); pct > 0 {
			a.Similar, a.SimilarURL = pct, siteURL+web.RulingURL(id)
		}
	}

	return a
}

// absURL makes a site path into an address.
func absURL(u string) string {
	if strings.HasPrefix(u, "/") {
		return siteURL + u
	}

	return u
}

// similarFinder finds the closest other record of a ruling. It keeps the
// answer for a data version, since the comparison of every ruling with
// every other one is slow.
type similarFinder struct {
	list []rulings.Ruling
	c    *similarCache
}

type similarCache struct {
	mu      sync.Mutex
	version string
	found   map[string]similarHit
}

type similarHit struct {
	id  string
	pct int
}

// similarity returns the finder of the current data version. A failed read
// gives a nil finder: the items then have no similar record.
func (s *Server) similarity(ctx context.Context) *similarFinder {
	list, err := s.rulings.Unremoved(ctx)
	if err != nil {
		s.log.Warn("read the rulings for the similar records", "error", err)

		return nil
	}

	version, _ := s.rulings.Version(ctx)

	c := &s.similar

	c.mu.Lock()
	defer c.mu.Unlock()

	if version == "" || c.version != version || c.found == nil {
		c.version, c.found = version, map[string]similarHit{}
	}

	return &similarFinder{list: list, c: c}
}

// closest returns the ID and the percent of the record that has the most
// words in common with ru, or 0 when none has SimilarAt of them.
func (f *similarFinder) closest(ru rulings.Ruling) (string, int) {
	key := ru.ID + ":" + strconv.Itoa(ru.Latest.Number)

	f.c.mu.Lock()
	hit, ok := f.c.found[key]
	f.c.mu.Unlock()

	if ok {
		return hit.id, hit.pct
	}

	text := rulings.TextOf(ru.Latest.Content)
	hit = similarHit{}

	best := 0.0

	for i := range f.list {
		x := &f.list[i]
		if x.ID == ru.ID {
			continue
		}

		if p := rulings.Similarity(
			text,
			rulings.TextOf(x.Latest.Content),
		); p >= rulings.SimilarAt &&
			p > best {
			best, hit = p, similarHit{id: x.ID, pct: int(p * 100)}
		}
	}

	f.c.mu.Lock()
	f.c.found[key] = hit
	f.c.mu.Unlock()

	return hit.id, hit.pct
}

// usersFor is how long the server keeps a user of the login service.
const usersFor = 5 * time.Minute

// liveUsers keeps the users of the login service with their roles and their
// Discord account, by user ID.
type liveUsers struct {
	mu   sync.Mutex
	byID map[string]liveUser
}

type liveUser struct {
	u  client.ServiceUser
	at time.Time
}

// get returns a user with the roles of the login service, from the cache
// when it is younger than usersFor. After a failed read it keeps the last
// user. Without the login secret it returns a user with no roles.
func (c *liveUsers) get(ctx context.Context, s *Server, id string) (client.ServiceUser, error) {
	if s.loginKey == "" {
		return client.ServiceUser{ID: id}, nil
	}

	c.mu.Lock()
	old, ok := c.byID[id]
	c.mu.Unlock()

	if ok && time.Since(old.at) < usersFor {
		return old.u, nil
	}

	u, err := s.discord.UserByID(ctx, s.loginKey, id)
	if err != nil {
		if ok {
			return old.u, nil
		}

		return client.ServiceUser{}, err
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.byID == nil {
		c.byID = map[string]liveUser{}
	}

	c.byID[id] = liveUser{u: u, at: time.Now()}

	return u, nil
}

// followers returns the Discord accounts of the reviewers who turned the
// adds to the assessments posts on.
func (s *Server) followers(ctx context.Context) []string {
	users, err := s.rulings.DiscordFollowers(ctx)
	if err != nil {
		s.log.Warn("list the Discord follows", "error", err)

		return []string{}
	}

	ids := []string{}

	for _, id := range users {
		u, err := s.users.get(ctx, s, id)
		if err != nil {
			s.log.Warn("read a Discord follower", "error", err)

			continue
		}

		if u.DiscordID != "" && slices.ContainsFunc(reviewRoles, u.HasRole) {
			ids = append(ids, u.DiscordID)
		}
	}

	slices.Sort(ids)

	return ids
}
