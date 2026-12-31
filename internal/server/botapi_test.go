package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/login/client"

	"github.com/dmikalova/keyforge-codex/internal/cards"
	"github.com/dmikalova/keyforge-codex/internal/content"
	"github.com/dmikalova/keyforge-codex/internal/rulings"
)

// botAnswer is the answer of the assessments bot API.
type botAnswer struct {
	Servers   []string
	Items     []Assessment
	Closed    map[string]string
	Ended     map[string]Assessment
	Followers []string
}

// botCall posts a body to the assessments API of a server with the bot
// secret.
func botCall(t *testing.T, o Options, body string) (botAnswer, *httptest.ResponseRecorder) {
	t.Helper()

	r := httptest.NewRequest(http.MethodPost, "/api/bot/assessments", strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer s3cret")

	rec := httptest.NewRecorder()
	New(o).Handler().ServeHTTP(rec, r)

	var out botAnswer
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
	}

	return out, rec
}

const (
	botWaiting   = rulingID
	botAsked     = "00000000-0000-4000-8000-000000000002"
	botPublished = "00000000-0000-4000-8000-000000000009"
	botCancelled = "00000000-0000-4000-8000-00000000000a"
	botMerged    = "00000000-0000-4000-8000-00000000000b"
	botDeleted   = "00000000-0000-4000-8000-00000000000c"
	botWithdrawn = "00000000-0000-4000-8000-00000000000d"
	botGone      = "00000000-0000-4000-8000-00000000000e"
	botOriginal  = "00000000-0000-4000-8000-00000000000f"
	botReimport  = "00000000-0000-4000-8000-000000000010"
)

func botSetup(t *testing.T) (Options, fakeRulings) {
	t.Helper()

	c, err := content.Load()
	if err != nil {
		t.Fatal(err)
	}

	same := rulings.Content{
		Question: "Does [[Anger]] ready?", Answer: "Yes.", Cards: []string{"anger"},
	}
	ended := func(id, status, change string) rulings.Ruling {
		first := rulings.ChangeNew
		if status == rulings.StatusPublished {
			first = rulings.ChangeImport
		}

		return rulings.Ruling{
			ID: id, Kind: "commentary", Status: status, Revisions: 2, First: first,
			Latest: rulings.Revision{
				Number: 2, Change: change, AuthorName: "Ann", AuthorID: "u-ann",
				Content: rulings.Content{Question: "Other " + id, Answer: "Ended."},
			},
		}
	}

	published := ended(botPublished, rulings.StatusPublished, rulings.ChangeWording)
	published.Approvers = []string{"Judge One", "Judge Two"}

	// A discarded edit of a published ruling: the newest revision restored
	// the text, and nobody approved it.
	cancelled := ended(botCancelled, rulings.StatusPublished, rulings.ChangeWording)
	cancelled.Revisions, cancelled.Latest.Number = 3, 3

	merged := ended(botMerged, rulings.StatusDuplicate, rulings.ChangeDuplicate)
	merged.Latest.DuplicateOf = botOriginal

	store := fakeRulings{
		reported: &[]rulings.Server{},
		posts:    &[]rulings.Post{},
		follows:  &[]string{"user-1"},
		asked:    []string{botAsked},
		byID: map[string][]rulings.Review{
			botAsked: {{
				Revision: 2, ReviewerName: "Judge Two", Role: rulings.RoleJudge,
				Verdict: rulings.VerdictChanges, Note: "Name the card.",
			}, {
				Revision: 2, ReviewerName: "Judge Three", Role: rulings.RoleJudge,
				Verdict: rulings.VerdictChanges, Note: "Old ask.", DismissedAt: &t0,
			}, {
				Revision: 1, ReviewerName: "Judge Old", Role: rulings.RoleJudge,
				Verdict: rulings.VerdictChanges, Note: "An old revision.",
			}},
		},
		list: []rulings.Ruling{
			{
				ID:        botWaiting,
				Kind:      "commentary",
				Status:    "draft",
				Revisions: 3,
				First:     rulings.ChangeNew,
				Approvers: []string{"Judge One"},
				Latest: rulings.Revision{
					Number: 3, Change: rulings.ChangeWording, AuthorName: "Ann",
					Note: "Fixed the card.",
					Content: rulings.Content{
						Question: same.Question, Answer: same.Answer, Cards: same.Cards,
						AASource: "[https://example.com/p Penny Post]",
					},
				},
				Origin: rulings.Origin{
					Title: "Bad Penny Press: Issue #9",
					URL:   "https://example.com/9",
				},
			},
			{
				ID:           botAsked,
				Kind:         "faq",
				Status:       "draft",
				Revisions:    2,
				First:        rulings.ChangeImport,
				Base:         1,
				BaseQuestion: "Does Anger ready?",
				BaseAnswer:   "No.",
				Latest: rulings.Revision{
					Number:     2,
					Change:     rulings.ChangeWording,
					AuthorName: "Bob",
					Content: rulings.Content{
						Question: "Does [[Anger]] ready?",
						Answer:   "Yes, it does.",
					},
				},
			},
			published,
			cancelled,
			merged,
			ended(botDeleted, rulings.StatusDeleted, rulings.ChangeDelete),
			ended(botWithdrawn, rulings.StatusWithdrawn, rulings.ChangeWithdraw),
			{
				// The record that has the same words as the waiting ruling.
				ID: botOriginal, Kind: "commentary", Status: rulings.StatusPublished,
				Revisions: 1, First: rulings.ChangeImport,
				Latest: rulings.Revision{Number: 1, Content: same},
			},
		},
	}

	// Published by the review, then Archon Arcana changed the text: the newest
	// revision is an import, with no author and no approvals.
	reimported := ended(botReimport, rulings.StatusPublished, rulings.ChangeImport)
	reimported.Revisions, reimported.Latest.Number = 3, 3
	reimported.Latest.AuthorID, reimported.Latest.AuthorName = "", ""
	store.list = append(store.list, reimported)

	snap := cards.NewSnapshot(&card.Dataset{Cards: []card.Card{{
		ID: "anger", Title: "Anger",
		Printings: []card.Printing{{Set: "cota", Image: "cota/anger.webp"}},
	}}})

	return Options{
		Content: c, Rulings: store, BotSecret: "s3cret",
		Cards: staticCards{snap}, LoginSecret: "login-key", DiscordUsers: fakeDiscordUsers{
			"d-2": {ID: "user-2", Roles: []string{client.RoleCodexJudge}},
			"d-1": {
				ID:    "user-1",
				Roles: []string{client.RoleCodexJudge, client.RoleCodexEditor},
			},
			"d-3": {ID: "user-3"},
		},
	}, store
}

func TestBotAssessments(t *testing.T) {
	on, store := botSetup(t)

	call := func(o Options, auth string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/api/bot/assessments",
			strings.NewReader(`{"servers":[{"id":"g1","name":"MKLV"},{"id":""}],"open":["`+
				botWaiting+`","`+botPublished+`"]}`))
		if auth != "" {
			r.Header.Set("Authorization", auth)
		}

		rec := httptest.NewRecorder()
		New(o).Handler().ServeHTTP(rec, r)

		return rec
	}

	if rec := call(Options{Content: on.Content, Rulings: store}, "Bearer "); rec.Code !=
		http.StatusServiceUnavailable {
		t.Errorf("no secret: %d", rec.Code)
	}

	for _, bad := range []string{"", "Bearer nope", "s3cret"} {
		if rec := call(on, bad); rec.Code != http.StatusUnauthorized {
			t.Errorf("auth %q: %d", bad, rec.Code)
		}
	}

	rec := call(on, "Bearer s3cret")
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("assessments: %d %v", rec.Code, rec.Header())
	}

	var out botAnswer
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}

	if len(out.Servers) != 1 || out.Servers[0] != "on-1" || len(*store.reported) != 1 ||
		(*store.reported)[0].Name != "MKLV" {
		t.Errorf("servers %v, reported %v", out.Servers, *store.reported)
	}

	if len(out.Items) != 2 || out.Items[0].ID != botWaiting || out.Items[1].ID != botAsked {
		t.Fatalf("items %+v", out.Items)
	}

	w := out.Items[0]
	if w.Question != "Does Anger ready?" || w.Step != "judge" || w.Needed != 2 ||
		w.URL != "https://codex.keyforge.cards/manage/review/"+rulingID ||
		!strings.HasPrefix(w.Why, "New ruling proposal") ||
		w.OriginTitle != "Bad Penny Press: Issue #9" ||
		w.OriginURL != "https://example.com/9" ||
		w.Label != "New Community Commentary" || w.Proposal != "new" ||
		w.Revision != 3 || w.AnswerDiff != nil {
		t.Errorf("the waiting item %+v", w)
	}

	if len(w.Images) != 1 || !strings.HasSuffix(w.Images[0], "cota/anger.webp") {
		t.Errorf("images %v", w.Images)
	}

	// The new fields match the review page.
	if w.Change != "new" || w.Title != "Anger" ||
		w.StatusLabel != "Draft" || !slices.Equal(w.Approvers, []string{"Judge One"}) ||
		w.Approvals != 1 || w.Revisions != 3 || w.Author != "Ann" ||
		w.Note != "Fixed the card." || w.NoteAuthor != "Ann" || len(w.Asks) != 0 ||
		w.Source != "https://example.com/p" || w.SourceURL != "https://example.com/p" ||
		w.Similar != 100 || w.SimilarURL != siteURL+"/manage/review/"+botOriginal ||
		w.OriginalURL != "" || w.Outcome != "" {
		t.Errorf("the new fields %+v", w)
	}

	// A ruling with an open ask for changes stays an item, with its step.
	a := out.Items[1]
	if a.Step != "changes" || a.Status != "draft" || a.StatusLabel != "Draft" ||
		a.Change != "edit" || a.Proposal != "edit" || len(a.Asks) != 1 ||
		a.Asks[0] != (BotAsk{Name: "Judge Two", Note: "Name the card."}) ||
		a.Author != "Bob" || a.Note != "" || a.NoteAuthor != "" || a.Similar != 80 ||
		a.SimilarURL != siteURL+"/manage/review/"+botWaiting || a.Title != "Does Anger ready?" || len(a.QuestionDiff)+len(a.AnswerDiff) == 0 {
		t.Errorf("the changes item %+v", a)
	}

	// The old bot reads closed: a ruling that is an item is not closed.
	if len(out.Closed) != 1 || out.Closed[botPublished] != rulings.StatusPublished {
		t.Errorf("closed %v", out.Closed)
	}

	if e, ok := out.Ended[botPublished]; !ok || e.Outcome != "published" ||
		len(out.Ended) != 1 {
		t.Errorf("ended %+v", out.Ended)
	}

	// An unchanged answer is a 304 with no body for the ETag of the last one.
	tag := rec.Header().Get("ETag")
	if tag == "" {
		t.Fatal("the answer has no ETag")
	}

	again := httptest.NewRequest(http.MethodPost, "/api/bot/assessments",
		strings.NewReader(`{"servers":[{"id":"g1","name":"MKLV"}],"open":["`+
			botWaiting+`","`+botPublished+`"]}`))
	again.Header.Set("Authorization", "Bearer s3cret")
	// The compression middleware sends the tag as weak, and the bot sends
	// back what it got.
	again.Header.Set("If-None-Match", "W/"+tag)

	same := httptest.NewRecorder()
	New(on).Handler().ServeHTTP(same, again)

	if same.Code != http.StatusNotModified || same.Body.Len() != 0 ||
		same.Header().Get("ETag") != tag {
		t.Errorf("unchanged: %d, %d bytes, ETag %q", same.Code, same.Body.Len(),
			same.Header().Get("ETag"))
	}

	// Only the reviewer who turned the adds on follows.
	if !slices.Equal(out.Followers, []string{"d-1"}) {
		t.Errorf("followers %v", out.Followers)
	}
}

func TestBotEnded(t *testing.T) {
	on, store := botSetup(t)

	// The open posts of four endings, one that is deleted for good, and the
	// legacy posts: one ended ruling and one that still waits.
	got, rec := botCall(t, on, `{"servers":[],"open":["`+strings.Join([]string{
		botCancelled, botMerged, botDeleted, botWithdrawn, botGone, botAsked, botReimport,
	}, `","`)+`"],"legacy":["`+botPublished+`","`+botWaiting+`"]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}

	want := map[string]struct{ outcome, change string }{
		botPublished: {"published", "edit"},
		botCancelled: {"cancelled", "edit"},
		botMerged:    {"merged", "merge"},
		botDeleted:   {"deleted", "delete"},
		botWithdrawn: {"withdrawn", "withdraw"},
		botReimport:  {"published", "edit"},
	}

	if len(got.Ended) != len(want) {
		t.Errorf("ended %d rulings: %+v", len(got.Ended), got.Ended)
	}

	for id, w := range want {
		e, ok := got.Ended[id]
		if !ok || e.Outcome != w.outcome || e.Change != w.change || e.ID != id ||
			e.Step != "" {
			t.Errorf("ended %s: %+v, want %+v", id, e, w)
		}
	}

	if e := got.Ended[botMerged]; e.OriginalURL != siteURL+"/manage/review/"+botOriginal ||
		e.StatusLabel != "Duplicate" || e.Author != "Ann" {
		t.Errorf("the merged item %+v", e)
	}

	if e := got.Ended[botPublished]; e.StatusLabel != "Published" ||
		!slices.Equal(e.Approvers, []string{"Judge One", "Judge Two"}) {
		t.Errorf("the published item %+v", e)
	}

	// A ruling that is deleted for good has no item. The old closed map has
	// no status for it either.
	if _, ok := got.Ended[botGone]; ok {
		t.Error("a ruling that does not exist is ended")
	}

	if _, ok := got.Closed[botGone]; ok {
		t.Error("a ruling that does not exist has a status")
	}

	// An item that waits is not ended, also as a legacy ruling.
	if _, ok := got.Ended[botWaiting]; ok {
		t.Error("a waiting ruling is ended")
	}

	if _, ok := got.Ended[botAsked]; ok {
		t.Error("a ruling with an ask for changes is ended")
	}

	// The tag follows the request: the same rulings with another open list
	// give another answer.
	_, a := botCall(t, on, `{"open":["`+botMerged+`"]}`)
	_, b := botCall(t, on, `{"open":["`+botDeleted+`"]}`)

	if a.Header().Get("ETag") == b.Header().Get("ETag") {
		t.Error("the ETag does not depend on the request")
	}

	// A ruling that changes changes the tag.
	before := b.Header().Get("ETag")
	store.list[4].Status = rulings.StatusPublished

	if _, c := botCall(t, on, `{"open":["`+botDeleted+`"]}`); c.Header().Get("ETag") != before {
		t.Error("an unrelated ruling changed the tag")
	}

	store.list[5].Status = rulings.StatusWithdrawn

	if _, c := botCall(t, on, `{"open":["`+botDeleted+`"]}`); c.Header().Get("ETag") == before {
		t.Error("a changed ended ruling kept the tag")
	}
}

func TestBotLegacyLimit(t *testing.T) {
	on, store := botSetup(t)

	ids := make([]string, 0, 30)
	for i := range 30 {
		id := "00000000-0000-4000-8000-0000000001" + string(
			rune(0x30+i/10),
		) + string(
			rune(0x30+i%10),
		)
		store.list = append(store.list, rulings.Ruling{
			ID:        id,
			Kind:      "commentary",
			Status:    rulings.StatusWithdrawn,
			Revisions: 1,
			First:     rulings.ChangeNew,
			Latest:    rulings.Revision{Number: 1, Change: rulings.ChangeWithdraw},
		})
		ids = append(ids, `"`+id+`"`)
	}

	on.Rulings = store

	got, rec := botCall(t, on, `{"legacy":[`+strings.Join(ids, ",")+`]}`)
	if rec.Code != http.StatusOK || len(got.Ended) != maxLegacy {
		t.Errorf("legacy: %d, %d ended", rec.Code, len(got.Ended))
	}
}

func TestBotPosts(t *testing.T) {
	on, store := botSetup(t)

	_, rec := botCall(t, on, `{"servers":[],"posts":[
		{"ruling_id":"`+botWaiting+`","guild_id":"g1","thread_id":"t1","open":true},
		{"ruling_id":"`+botPublished+`","guild_id":"g1","thread_id":"t2","open":false}]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}

	want := []rulings.Post{
		{GuildID: "g1", RulingID: botWaiting, ThreadID: "t1", Open: true},
		{GuildID: "g1", RulingID: botPublished, ThreadID: "t2"},
	}
	if !slices.Equal(*store.posts, want) {
		t.Errorf("saved posts %+v", *store.posts)
	}
}

func TestBotNoVerdictPath(t *testing.T) {
	on, _ := botSetup(t)

	r := httptest.NewRequest(http.MethodPost, "/api/bot/verdict", strings.NewReader("{}"))
	r.Header.Set("Authorization", "Bearer s3cret")

	rec := httptest.NewRecorder()
	New(on).Handler().ServeHTTP(rec, r)

	if rec.Code == http.StatusOK || rec.Code == http.StatusBadRequest {
		t.Errorf("the verdict path answers %d", rec.Code)
	}
}

func TestDiscordLink(t *testing.T) {
	_, fake := botSetup(t)
	link := "https://discord.com/channels/g1/t1"

	fake.post = &rulings.Post{GuildID: "g1", RulingID: botWaiting, ThreadID: "t1", Open: true}

	h, priv := reviewHandler(t, fake)
	judge := token(t, priv, client.RoleCodexJudge)

	// The record page and the queue link to the post of their ruling.
	for _, page := range []string{"/manage/review/" + botWaiting, "/manage/queue"} {
		if body := getAs(
			h,
			page,
			judge,
		).Body.String(); !strings.Contains(
			body,
			`href="`+link+`"`,
		) ||
			!strings.Contains(body, "Discuss on Discord") {
			t.Errorf("%s has no link to the Discord post", page)
		}
	}

	// A ruling without a post has no link.
	if body := getAs(h, "/manage/review/"+botAsked, judge).Body.String(); strings.Contains(body,
		"Discuss on Discord") {
		t.Error("a ruling without a post has the link")
	}
}

func TestBotSources(t *testing.T) {
	on, store := botSetup(t)

	// A record citation (a path), a plain text and a link, in this order.
	store.list[0].Latest.AASource = "[[record:" + botOriginal + "|The original]] • " +
		"Rulebook page 3 • https://example.com/p"
	on.Rulings = store

	got, _ := botCall(t, on, `{}`)

	var w Assessment

	for i := range got.Items {
		it := &got.Items[i]
		if it.ID == botWaiting {
			w = *it
		}
	}

	// The order of the record facts: the plain name first, then the record.
	// A bare address is text, as the page shows it.
	want := []BotSource{
		{Text: "Rulebook page 3", URL: ""},
		{Text: "The original", URL: siteURL + "/manage/review/" + botOriginal},
		{Text: "https://example.com/p", URL: ""},
	}
	if !slices.Equal(w.Sources, want) {
		t.Errorf("sources %+v, want %+v", w.Sources, want)
	}

	// The old fields stay: the texts joined, and the first link.
	if w.Source != "Rulebook page 3 • The original • https://example.com/p" ||
		w.SourceURL != siteURL+"/manage/review/"+botOriginal {
		t.Errorf("source %q, %q", w.Source, w.SourceURL)
	}

	// A ruling without a source has an empty list, not null.
	for i := range got.Items {
		it := &got.Items[i]
		if it.ID == botAsked && it.Sources == nil {
			t.Error("a ruling without a source has null sources")
		}
	}
}

func TestBotSourceTitle(t *testing.T) {
	on, store := botSetup(t)

	// The source is only the address of the origin of the ruling, written
	// another way: the item and the page give it the title of the origin.
	store.list[0].Latest.AASource = "http://www.example.com/9/"
	on.Rulings = store

	got, _ := botCall(t, on, `{}`)

	want := []BotSource{{
		Text: "Bad Penny Press: Issue #9", URL: "http://www.example.com/9/",
	}}
	if len(got.Items) == 0 || !slices.Equal(got.Items[0].Sources, want) ||
		got.Items[0].Source != "Bad Penny Press: Issue #9" {
		t.Errorf("sources %+v", got.Items[0])
	}
}

func TestBotSourceBPPIssue(t *testing.T) {
	on, store := botSetup(t)

	// The origin is not the issue of the source.
	store.list[0].Latest.AASource = "Movement Between Zones • https://badpennypress.substack.com/p/issue-7"
	on.Rulings = store

	got, _ := botCall(t, on, `{}`)

	want := []BotSource{
		{Text: "Movement Between Zones"},
		{
			Text: "Bad Penny Press: Issue #7 (2023-03-06)",
			URL:  "https://badpennypress.substack.com/p/issue-7",
		},
	}
	if len(got.Items) == 0 || !slices.Equal(got.Items[0].Sources, want) {
		t.Errorf("sources %+v", got.Items[0].Sources)
	}
}
