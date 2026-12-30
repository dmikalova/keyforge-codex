package rulings

import (
	"context"
	"testing"
	"time"
)

func TestStatuses(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	if _, err := s.Import(ctx, []Imported{draft("sheet:31")}); err != nil {
		t.Fatal(err)
	}

	list, err := s.List(ctx, Filter{Text: "A note on sheet:31"})
	if err != nil || len(list) != 1 {
		t.Fatalf("list %+v, %v", list, err)
	}

	id := list[0].ID

	st, err := s.Statuses(ctx, []string{id, "not-an-id", "00000000-0000-4000-8000-000000000000"})
	if err != nil || len(st) != 1 || st[id] != StatusDraft {
		t.Errorf("statuses %v, %v", st, err)
	}

	if st, err := s.Statuses(ctx, nil); err != nil || len(st) != 0 {
		t.Errorf("no statuses %v, %v", st, err)
	}
}

func TestDiscordPosts(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	if _, err := s.Import(ctx, []Imported{draft("sheet:31")}); err != nil {
		t.Fatal(err)
	}

	list, err := s.List(ctx, Filter{Text: "A note on sheet:31"})
	if err != nil || len(list) != 1 {
		t.Fatalf("list %+v, %v", list, err)
	}

	id := list[0].ID

	if _, ok, err := s.DiscordPost(ctx, id); err != nil || ok {
		t.Fatalf("a post before any report: %v, %v", ok, err)
	}

	// The last post of a server and ruling is the newest thread. A post
	// without a thread, a bad ruling ID and an unknown ruling save nothing.
	err = s.SavePosts(ctx, []Post{
		{GuildID: "111", RulingID: id, ThreadID: "900", Open: true},
		{GuildID: "111", RulingID: id, ThreadID: "1001", Open: false},
		{GuildID: "222", RulingID: id, ThreadID: "1002", Open: true},
		{GuildID: "111", RulingID: id},
		{GuildID: "111", RulingID: "nope", ThreadID: "1003"},
		{GuildID: "111", RulingID: "00000000-0000-4000-8000-000000000000", ThreadID: "1004"},
	})
	if err != nil {
		t.Fatal(err)
	}

	// An open post comes first, in any server.
	p, ok, err := s.DiscordPost(ctx, id)
	if err != nil || !ok ||
		p != (Post{GuildID: "222", RulingID: id, ThreadID: "1002", Open: true}) {
		t.Fatalf("the open post %+v, %v, %v", p, ok, err)
	}

	var n int
	if err := s.db.QueryRow(ctx,
		`SELECT count(*) FROM keyforge_codex.discord_posts`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("rows %d, %v", n, err)
	}

	// The same report writes nothing: the update time stays.
	var before time.Time
	if err := s.db.QueryRow(ctx,
		`SELECT min(updated_at) FROM keyforge_codex.discord_posts`).Scan(&before); err != nil {
		t.Fatal(err)
	}

	same := []Post{
		{GuildID: "111", RulingID: id, ThreadID: "1001", Open: false},
		{GuildID: "222", RulingID: id, ThreadID: "1002", Open: true},
	}
	if err := s.SavePosts(ctx, same); err != nil {
		t.Fatal(err)
	}

	var after time.Time
	if err := s.db.QueryRow(ctx,
		`SELECT min(updated_at) FROM keyforge_codex.discord_posts`).Scan(&after); err != nil ||
		!after.Equal(before) {
		t.Fatalf("an unchanged post was written: %v, %v, %v", before, after, err)
	}

	// A closed post changes its row; a newer thread replaces the old one,
	// and the post that changed last comes first when no post is open.
	err = s.SavePosts(ctx, []Post{{GuildID: "222", RulingID: id, ThreadID: "1002", Open: false}})
	if err == nil {
		err = s.SavePosts(
			ctx,
			[]Post{{GuildID: "111", RulingID: id, ThreadID: "1005", Open: false}},
		)
	}

	if err != nil {
		t.Fatal(err)
	}

	p, ok, err = s.DiscordPost(ctx, id)
	if err != nil || !ok || p.ThreadID != "1005" || p.Open {
		t.Fatalf("the newest closed post %+v, %v, %v", p, ok, err)
	}

	if _, ok, err := s.DiscordPost(ctx, "not-an-id"); err != nil || ok {
		t.Errorf("a bad ID: %v, %v", ok, err)
	}
}

func TestAskedAndMany(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	if _, err := s.Import(ctx, []Imported{draft("sheet:31"), draft("sheet:32")}); err != nil {
		t.Fatal(err)
	}

	w, err := s.Waiting(ctx)
	if err != nil || len(w) != 2 {
		t.Fatalf("waiting %+v, %v", w, err)
	}

	id := w[0].Ruling.ID
	judge := Reviewer{ID: "j1", Name: "Judge One", Judge: true}

	if a, err := s.Asked(ctx); err != nil || len(a) != 0 {
		t.Fatalf("asked before a verdict %+v, %v", a, err)
	}

	if _, err := s.AddReview(ctx, id, 1, judge, VerdictChanges, "Name the card."); err != nil {
		t.Fatal(err)
	}

	a, err := s.Asked(ctx)
	if err != nil || len(a) != 1 || a[0].Ruling.ID != id {
		t.Fatalf("asked %+v, %v", a, err)
	}

	if w, err := s.Waiting(ctx); err != nil || len(w) != 1 || w[0].Ruling.ID == id {
		t.Fatalf("waiting after the ask %+v, %v", w, err)
	}

	got, err := s.ReviewsOf(ctx, []string{id, "not-an-id"})
	if err != nil || len(got) != 1 || len(got[id]) != 1 || got[id][0].Note != "Name the card." {
		t.Fatalf("reviews %+v, %v", got, err)
	}

	if got, err := s.ReviewsOf(ctx, nil); err != nil || len(got) != 0 {
		t.Errorf("no IDs %+v, %v", got, err)
	}

	many, err := s.Many(ctx, []string{"not-an-id", id})
	if err != nil || len(many) != 1 || many[0].ID != id {
		t.Fatalf("many %+v, %v", many, err)
	}
}

func TestSavePostsLimits(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	if _, err := s.Import(ctx, []Imported{draft("sheet:31")}); err != nil {
		t.Fatal(err)
	}

	list, err := s.List(ctx, Filter{Text: "A note on sheet:31"})
	if err != nil || len(list) != 1 {
		t.Fatalf("list %+v, %v", list, err)
	}

	id := list[0].ID
	rows := func() int {
		var n int
		if err := s.db.QueryRow(ctx,
			`SELECT count(*) FROM keyforge_codex.discord_posts`).Scan(&n); err != nil {
			t.Fatal(err)
		}

		return n
	}

	// An ID that is not a Discord snowflake saves nothing.
	bad := []Post{
		{GuildID: "g1", RulingID: id, ThreadID: "1001"},
		{GuildID: "111", RulingID: id, ThreadID: "t1"},
		{GuildID: "111", RulingID: id, ThreadID: "1001; drop table x"},
		{GuildID: "111", RulingID: id, ThreadID: "123456789012345678901"},
		{GuildID: "", RulingID: id, ThreadID: "1001"},
	}
	if err := s.SavePosts(ctx, bad); err != nil || rows() != 0 {
		t.Fatalf("bad IDs: %d rows, %v", rows(), err)
	}

	// Only the first MaxPosts posts count: a valid post after them is dropped.
	many := make([]Post, MaxPosts, MaxPosts+1)
	for i := range many {
		many[i] = Post{GuildID: "x", RulingID: id, ThreadID: "1"}
	}

	many = append(many, Post{GuildID: "111", RulingID: id, ThreadID: "1001"})
	if err := s.SavePosts(ctx, many); err != nil || rows() != 0 {
		t.Fatalf("over the limit: %d rows, %v", rows(), err)
	}

	// The post at the limit is kept, and a 20-digit ID passes.
	many = many[:MaxPosts-1]
	many = append(many, Post{GuildID: "12345678901234567890", RulingID: id, ThreadID: "1001"})

	if err := s.SavePosts(ctx, many); err != nil || rows() != 1 {
		t.Fatalf("at the limit: %d rows, %v", rows(), err)
	}
}
