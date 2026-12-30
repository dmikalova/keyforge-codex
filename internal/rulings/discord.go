package rulings

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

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

// MaxPosts is the most posts that one report saves. The rest are dropped.
const MaxPosts = 2000

// snowflake matches a Discord ID: only digits, at most 20.
var snowflake = regexp.MustCompile(`^[0-9]{1,20}$`)

// SavePosts saves the posts that the bot reports, one for each server and
// ruling: the newest thread, which is the last one of the list. It keeps
// the first MaxPosts posts and only the ones with Discord IDs and the ID of
// a ruling. One statement writes the posts that differ from the saved ones,
// so a report without a change writes no row.
func (s *Store) SavePosts(ctx context.Context, posts []Post) error {
	posts = posts[:min(len(posts), MaxPosts)]

	// A later post of the same server and ruling replaces the earlier one:
	// one statement cannot change a row twice.
	index := make(map[[2]string]int, len(posts))

	var guilds, rulingIDs, threads []string

	var opens []bool

	for _, p := range posts {
		if !snowflake.MatchString(p.GuildID) || !snowflake.MatchString(p.ThreadID) ||
			!IsUUID(p.RulingID) {
			continue
		}

		key := [2]string{p.GuildID, strings.ToLower(p.RulingID)}
		if i, ok := index[key]; ok {
			threads[i], opens[i] = p.ThreadID, p.Open

			continue
		}

		index[key] = len(guilds)
		guilds = append(guilds, p.GuildID)
		rulingIDs = append(rulingIDs, key[1])
		threads = append(threads, p.ThreadID)
		opens = append(opens, p.Open)
	}

	if len(guilds) == 0 {
		return nil
	}

	// The join drops a ruling that is gone.
	_, err := s.db.Exec(ctx,
		`INSERT INTO keyforge_codex.discord_posts (guild_id, ruling_id, thread_id, open)
		 SELECT p.guild_id, p.ruling_id, p.thread_id, p.open
		 FROM unnest($1::text[], $2::uuid[], $3::text[], $4::boolean[])
		        AS p(guild_id, ruling_id, thread_id, open)
		 JOIN keyforge_codex.rulings r ON r.id = p.ruling_id
		 ON CONFLICT (guild_id, ruling_id) DO UPDATE
		   SET thread_id = EXCLUDED.thread_id, open = EXCLUDED.open, updated_at = now()
		   WHERE (discord_posts.open, discord_posts.thread_id)
		         IS DISTINCT FROM (EXCLUDED.open, EXCLUDED.thread_id)`,
		guilds, rulingIDs, threads, opens)
	if err != nil {
		return fmt.Errorf("save the Discord posts: %w", err)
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
