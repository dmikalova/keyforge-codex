# keyforge-codex

Part of [keyforge.cards](https://github.com/dmikalova/keyforge.cards).

Codex, the KeyForge rules search and rulings manager, at
[codex.keyforge.cards](https://codex.keyforge.cards). The learn-to-play guide
is in [keyforge-learn](https://github.com/dmikalova/keyforge-learn).

- **The glossary** at the root has every published ruling: the rules, the
  general FAQ, the card FAQ, the FFG rulings, the commentary and the timing
  chart, plus quick answers to the questions new players ask most. The
  search is fuzzy and runs in the browser as you type.
- **The rulings manager** under `/manage` is the review of the rulings, for
  the readers with a Codex role.

## How it works

1. The glossary comes from the published rulings (`content.FromRulings`).
   The rulings feed publisher reads them every 10 minutes and after each
   publish, and the server builds the glossary again. The rules are the
   Archon Arcana glossary pages. A rule without a page, such as Turn
   Sequence, and the quick answers are kf.c-only rulings (`kfc-rule:` and
   `kfc-quick:` import keys) that the export to Archon Arcana skips. The FAQs
   group by their Master Rulebook heading, except the "Timing" heading,
   whose questions are not related: each is its own entry. An entry keeps
   the ID of its old rulebook entry in `data-ids`, so old links still open
   it.
2. `internal/content/rulebook.md` (a copy of
   `vex/docs/keyforge-master-rulebook.md`) and `internal/content/quick.md`
   are the glossary until the rulings have the rules. `go run
   ./cmd/rulings-import` reads them, with the Archon Arcana glossary pages
   from `kfdata aa-glossary`, into the rulings. A rule whose Archon Arcana
   text differs from Master Rulebook v18.4 becomes a draft with the rulebook
   text as its origin.
3. `internal/content/aliases.go` adds search words to entries, such as
   "graveyard" for the discard pile.
4. The content writes the live parts as `<kf-*>` tags, which
   `internal/web/kf.go` expands for each dataset version:

   | Tag           | Shows                                                        |
   | ------------- | ------------------------------------------------------------ |
   | `kf-icon`     | A shared icon, such as `token/aember` or `bonus/draw`        |
   | `kf-art`      | A shared art file, such as `logo/keyforge`                   |
   | `kf-anatomy`  | A card image with numbered parts and a legend                |
   | `kf-cards`    | A row of card images that link to the card gallery           |
   | `kf-ready`    | A card ready and exhausted                                   |

5. The card images come from the keyforge-data dataset in the public bucket
   (`internal/cards`). The server reads it at start and every 5 minutes.
   `DATASET_URL` sets another pointer file.
6. The icons and the art come from keyforge-data `assets/` (its ADR 0010).
   Add a new image there, not to this repository.
7. `internal/web/static/js/learn.js` builds a word index from the glossary
   page and ranks the entries as the player types. `codex.js` has the
   scripts of the manager forms and lists.
8. The page frame comes from keyforge-ui and mklv-ui: the sticky header, the
   menu, the Feedback, About and Theme dialogs, the themes and the 404
   page. The glossary header has the Manage button.

## Routes

| Route                | Purpose                                              |
| -------------------- | ---------------------------------------------------- |
| `GET /`              | The glossary; `?q=` fills the search                 |
| `GET /manage/...`    | The rulings manager, behind a Codex role             |
| `GET /{document}`    | A document page, such as the timing chart            |
| `POST /api/bot/...`  | The Discord bot API (`CODEX_BOT_SECRET`)             |
| `POST /api/feedback` | Send feedback to Discord                             |
| `GET /static/*`      | Embedded files, mklv-ui assets and the themes        |
| `GET /favicon.svg`   | The key of the default theme (keyforge-ui)           |
| `GET /sitemap.xml`   | The glossary and the document pages                  |
| `GET /health`        | Liveness                                             |

Old addresses redirect: `/glossary` goes to the root, `/rulings/...` and
the Codex paths from before `/manage` go under `/manage`, and the guide
paths (`/learn`, `/local`, `/reference`) go to learn.keyforge.cards.

## Developing

```sh
mage ci:fix && mage ci:check # must print ALL GREEN
mage templ                   # after editing a .templ file
mage ui:check                # check the pages in headless Chrome
mage dev                     # the site at http://localhost:8080, with the test sign-in
go run ./cmd/keyforge-codex  # then open http://localhost:8080
```

`mage dev` builds with the tag `devsignin` and runs `-dev-sign-in`: open
`/dev/sign-in?as=roles&next=/manage/all` to sign in with the Codex roles and
see three sample rulings from memory (read-only, no database). `as` is `user`,
`other`, `admin` or `roles`. The production binary has no such flag or route.

To update the rulebook, copy the new conversion from vex and run the tests:

```sh
cp ../vex/docs/keyforge-master-rulebook.md internal/content/rulebook.md
go test ./...
```

Image names in `internal/web/static/img/rules` drop the leading underscore of
the vex names, because `go:embed` skips files that start with `_`.

The link preview (1200 × 630) comes from keyforge-ui: `App.OG` gives its
versioned URL. Change it in keyforge-ui with `mage previews`.
