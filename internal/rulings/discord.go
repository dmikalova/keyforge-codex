package rulings

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// Post is the Discord forum post of a ruling, as the bot reports it.
type Post struct {
	GuildID  string
	RulingID string
	ThreadID string
	// Open is true while the post is open.
	Open bool
}

// SavePosts saves the posts that the bot reports, one for each server and
// ruling: the newest thread, which is the last one of the list. It writes
// only the posts that differ from the last save, so the poll of each minute
// writes nothing.
func (s *Store) SavePosts(ctx context.Context, posts []Post) error {
	last := make(map[[2]string]Post, len(posts))

	for _, p := range posts {
		if p.GuildID != "" && p.ThreadID != "" && IsUUID(p.RulingID) {
			last[[2]string{p.GuildID, p.RulingID}] = p
		}
	}

	s.postsMu.Lock()
	defer s.postsMu.Unlock()

	for key, p := range last {
		if old, ok := s.posts[key]; ok && old == p {
			continue
		}

		// A ruling that is gone makes the select empty, so no row is
		// written; the next report tries it again.
		_, err := s.db.Exec(ctx,
			`INSERT INTO keyforge_codex.discord_posts (guild_id, ruling_id, thread_id, open)
			 SELECT $1, id, $3, $4 FROM keyforge_codex.rulings WHERE id = $2
			 ON CONFLICT (guild_id, ruling_id) DO UPDATE
			   SET thread_id = EXCLUDED.thread_id, open = EXCLUDED.open, updated_at = now()
			   WHERE discord_posts.thread_id IS DISTINCT FROM EXCLUDED.thread_id
			      OR discord_posts.open IS DISTINCT FROM EXCLUDED.open`,
			p.GuildID, p.RulingID, p.ThreadID, p.Open)
		if err != nil {
			return fmt.Errorf("save a Discord post: %w", err)
		}

		if s.posts == nil {
			s.posts = map[[2]string]Post{}
		}

		s.posts[key] = p
	}

	return nil
}

// DiscordPost returns the Discord post of a ruling to link to: an open post
// first, then the one that changed last. The bool is false without a post.
func (s *Store) DiscordPost(ctx context.Context, id string) (Post, bool, error) {
	if !IsUUID(id) {
		return Post{}, false, nil
	}

	var p Post

	err := s.db.QueryRow(ctx,
		`SELECT guild_id, ruling_id::text, thread_id, open FROM keyforge_codex.discord_posts
		 WHERE ruling_id = $1 ORDER BY open DESC, updated_at DESC LIMIT 1`, id,
	).Scan(&p.GuildID, &p.RulingID, &p.ThreadID, &p.Open)
	if errors.Is(err, pgx.ErrNoRows) {
		return Post{}, false, nil
	}

	if err != nil {
		return Post{}, false, fmt.Errorf("read the Discord post: %w", err)
	}

	return p, true, nil
}

// Statuses returns the status of each ruling of ids that exists.
func (s *Store) Statuses(ctx context.Context, ids []string) (map[string]string, error) {
	out := map[string]string{}

	var valid []string

	for _, id := range ids {
		if IsUUID(id) {
			valid = append(valid, id)
		}
	}

	if len(valid) == 0 {
		return out, nil
	}

	rows, err := s.db.Query(ctx,
		`SELECT id::text, status FROM keyforge_codex.rulings WHERE id = ANY($1::uuid[])`, valid)
	if err != nil {
		return nil, fmt.Errorf("read the statuses: %w", err)
	}

	type row struct{ id, status string }

	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
		var v row

		err := r.Scan(&v.id, &v.status)

		return v, err
	})
	if err != nil {
		return nil, fmt.Errorf("read the statuses: %w", err)
	}

	for _, v := range list {
		out[v.id] = v.status
	}

	return out, nil
}
