# Split of Codex from learn

Codex moves from keyforge-learn to this repository. The plan is in Notion,
on the "Projects / KeyForge" page, under "Split Codex into keyforge-codex".
Remove this file and `cmd/split-copy` after the cleanup.

## 1. Back up the learn schema

Do this before the cutover. The backup uses the session URL of learn,
because the learn role owns the schema.

```sh
cd ~/Code/github.com/dmikalova/keyforge-codex
LEARN_URL="$(gcloud secrets versions access latest --secret=keyforge-learn-config \
  --project=mklv-infrastructure | jq -r .DATABASE_URL_SESSION)"
pg_dump "$LEARN_URL" -n keyforge_learn -Fc -f ~/keyforge_learn-2026-12-23.dump
pg_restore -l ~/keyforge_learn-2026-12-23.dump | grep -c "TABLE DATA"
```

The last command prints 10: one line for each table. Keep the file until
the cleanup is done and Codex works.

## 2. Check before the copy

`cmd/split-copy` without `-write` changes nothing. It prints the row count
and a checksum of each table in both schemas.

```sh
cd ~/Code/github.com/dmikalova/keyforge-codex
export ADMIN_DATABASE_URL="$(gcloud secrets versions access latest --secret=supabase-mklv \
  --project=mklv-infrastructure | jq -r \
  '"postgres://\(.db_user):\(.db_password|@uri)@\(.db_session_host):\(.db_session_port)/\(.db_name)?sslmode=require"')"
go run ./cmd/split-copy
```

Before the copy, the keyforge_codex tables are empty, so each line says
DIFFERENT. The command must connect and list the 10 tables.

## 3. Copy at the cutover

Run the copy after the cutover commit of infrastructure moves
codex.keyforge.cards to this service. Then no one can write to the learn
tables.

```sh
go run ./cmd/split-copy -write
```

The copy runs in one transaction:

1. It gives the admin the 2 app roles.
2. It empties the keyforge_codex tables with DELETE.
3. It copies each table by column name.
4. It compares the row count and the checksum of each table.
5. It takes the 2 roles back and commits.

If a table is different, it rolls back and nothing changes. The last line
says "copied: the schemas are the same". Run `go run ./cmd/split-copy` again
to see the same result without a change.

## 4. Undo

The copy does not change keyforge_learn. To go back, move the domain mapping
back to the learn stack. If keyforge_learn is gone, restore the backup:

```sh
pg_restore -d "$LEARN_URL" --no-owner ~/keyforge_learn-2026-12-23.dump
```
