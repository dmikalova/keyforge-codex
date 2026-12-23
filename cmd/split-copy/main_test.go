package main

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/dmikalova/project-standards/testdb"
	"github.com/jackc/pgx/v5"
)

func TestMain(m *testing.M) {
	os.Exit(testdb.Main(m, testdb.Options{
		Schema: toSchema,
		Root:   "../..",
		Env:    "CODEX_TEST_DATABASE_URL",
	}))
}

// TestCopyTables copies from a learn schema whose columns are in another
// order, and checks that the copy matches and that a changed row shows.
func TestCopyTables(t *testing.T) {
	ctx := context.Background()

	conn, err := pgx.Connect(ctx, os.Getenv("CODEX_TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()

	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	exec := func(q string) {
		t.Helper()

		if _, err := tx.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}

	exec("CREATE SCHEMA " + fromSchema)

	for _, table := range tables {
		cols, err := columns(ctx, tx, table)
		if err != nil {
			t.Fatal(err)
		}

		names := strings.Split(cols, ", ")
		slices.Reverse(names)
		exec(fmt.Sprintf("CREATE TABLE %s.%s AS SELECT %s FROM %s.%s WITH NO DATA",
			fromSchema, table, strings.Join(names, ", "), toSchema, table))
	}

	exec(`INSERT INTO keyforge_learn.aa_pages (page, source, record_key, imported_at)
		VALUES ('aa-faq', 'text', NULL, now()), ('aa-glossary:Ward', 'ward', 'mrb-glossary:ward', now())`)
	exec(
		`INSERT INTO keyforge_learn.discord_servers (guild_id, name, assessments, changed_by, seen_at)
		VALUES ('1', 'KeyChain', true, 'u1', now())`,
	)
	exec(`INSERT INTO keyforge_codex.discord_servers (guild_id) VALUES ('stale')`)

	if err := copyTables(ctx, tx); err != nil {
		t.Fatal(err)
	}

	if same, err := compare(ctx, tx); err != nil || !same {
		t.Fatalf("after the copy: same = %v, err = %v", same, err)
	}

	exec(`UPDATE keyforge_codex.aa_pages SET source = 'changed' WHERE page = 'aa-faq'`)

	if same, err := compare(ctx, tx); err != nil || same {
		t.Fatalf("after a change: same = %v, err = %v", same, err)
	}
}
