// Command split-copy copies the Codex tables from the schema keyforge_learn
// to the schema keyforge_codex, for the split of Codex from learn. It runs
// once, at the cutover, as the database admin:
//
//	ADMIN_DATABASE_URL=postgres://... go run ./cmd/split-copy          # check only
//	ADMIN_DATABASE_URL=postgres://... go run ./cmd/split-copy -write   # copy
//
// The copy runs in one transaction. It empties the keyforge_codex tables,
// copies each table by column name, and compares the row count and a
// checksum of each table in both schemas. A difference rolls the
// transaction back, so nothing changes. keyforge_learn never changes.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// The schemas of the copy.
const (
	fromSchema = "keyforge_learn"
	toSchema   = "keyforge_codex"
)

// appRoles are the owner roles of the two schemas.
const appRoles = `"keyforge-learn-role", "keyforge-codex-role"`

// tables are the Codex tables, each after the tables that it references.
var tables = []string{
	"rulings",
	"ruling_revisions",
	"revision_cards",
	"aa_pages",
	"ruling_reviews",
	"discord_servers",
	"discord_follows",
	"document_revisions",
	"document_decisions",
	"agentic_proposals",
}

// errDiff is a difference between the schemas after the copy.
var errDiff = errors.New("the schemas differ")

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error("split-copy stopped", "error", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("split-copy", flag.ContinueOnError)
	write := fs.Bool("write", false, "copy the tables; without it, only compare")

	if err := fs.Parse(args); err != nil {
		return err
	}

	url := os.Getenv("ADMIN_DATABASE_URL")
	if url == "" {
		return errors.New("ADMIN_DATABASE_URL is empty")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer func() { _ = conn.Close(ctx) }()

	tx, err := conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	// A rollback after the commit does nothing.
	defer func() { _ = tx.Rollback(ctx) }()

	// The admin does not own the app schemas. The roles give it the rights
	// for this transaction only: the end revokes them again.
	if _, err := tx.Exec(ctx, "GRANT "+appRoles+" TO CURRENT_USER"); err != nil {
		return fmt.Errorf("take the app roles: %w", err)
	}

	if *write {
		if err := copyTables(ctx, tx); err != nil {
			return err
		}
	}

	same, err := compare(ctx, tx)
	if err != nil {
		return err
	}

	if !same {
		return errDiff
	}

	if !*write {
		fmt.Println("check only: run with -write to copy")

		return nil
	}

	if _, err := tx.Exec(ctx, "REVOKE "+appRoles+" FROM CURRENT_USER"); err != nil {
		return fmt.Errorf("give back the app roles: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit: %w", err)
	}

	fmt.Println("copied: the schemas are the same")

	return nil
}

// copyTables empties the target tables and copies each table by name. It
// empties them with DELETE, the referencing tables first, because the app
// role has no TRUNCATE right.
func copyTables(ctx context.Context, tx pgx.Tx) error {
	for _, t := range slices.Backward(tables) {
		if _, err := tx.Exec(
			ctx,
			"DELETE FROM "+toSchema+"."+pgx.Identifier{t}.Sanitize(),
		); err != nil {
			return fmt.Errorf("empty %s.%s: %w", toSchema, t, err)
		}
	}

	for _, t := range tables {
		cols, err := columns(ctx, tx, t)
		if err != nil {
			return err
		}

		q := fmt.Sprintf(
			"INSERT INTO %s.%s (%s) SELECT %s FROM %s.%s",
			toSchema,
			pgx.Identifier{t}.Sanitize(),
			cols,
			cols,
			fromSchema,
			pgx.Identifier{t}.Sanitize(),
		)

		tag, err := tx.Exec(ctx, q)
		if err != nil {
			return fmt.Errorf("copy %s: %w", t, err)
		}

		fmt.Printf("copied %-20s %d rows\n", t, tag.RowsAffected())
	}

	return nil
}

// columns is the column list of a target table, in the order of the
// target. The source has the same columns, maybe in another order.
func columns(ctx context.Context, tx pgx.Tx, table string) (string, error) {
	rows, err := tx.Query(ctx, `SELECT column_name FROM information_schema.columns
		WHERE table_schema = $1 AND table_name = $2 ORDER BY ordinal_position`, toSchema, table)
	if err != nil {
		return "", fmt.Errorf("columns of %s: %w", table, err)
	}

	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return "", fmt.Errorf("columns of %s: %w", table, err)
	}

	if len(names) == 0 {
		return "", fmt.Errorf("%s.%s has no columns", toSchema, table)
	}

	for i, n := range names {
		names[i] = pgx.Identifier{n}.Sanitize()
	}

	return strings.Join(names, ", "), nil
}

// compare prints the row count and the checksum of each table in both
// schemas, and reports whether they are all the same.
func compare(ctx context.Context, tx pgx.Tx) (bool, error) {
	same := true

	for _, t := range tables {
		cols, err := columns(ctx, tx, t)
		if err != nil {
			return false, err
		}

		from, err := summary(ctx, tx, fromSchema, t, cols)
		if err != nil {
			return false, err
		}

		to, err := summary(ctx, tx, toSchema, t, cols)
		if err != nil {
			return false, err
		}

		mark := "same"
		if from != to {
			mark, same = "DIFFERENT", false
		}

		fmt.Printf("%-20s %-9s learn %s | codex %s\n", t, mark, from, to)
	}

	return same, nil
}

// summary is the row count and an md5 checksum of the rows of a table, with
// the columns in the given order.
func summary(ctx context.Context, tx pgx.Tx, schema, table, cols string) (string, error) {
	q := fmt.Sprintf(
		`SELECT count(*), coalesce(md5(string_agg(r::text, E'\n' ORDER BY r::text)), '')
		FROM (SELECT %s FROM %s.%s) r`,
		cols,
		schema,
		pgx.Identifier{table}.Sanitize(),
	)

	var (
		n   int64
		sum string
	)

	if err := tx.QueryRow(ctx, q).Scan(&n, &sum); err != nil {
		return "", fmt.Errorf("sum %s.%s: %w", schema, table, err)
	}

	return fmt.Sprintf("%6d rows %s", n, sum), nil
}
