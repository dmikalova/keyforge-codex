package rulings

import (
	"context"
	"reflect"
	"slices"
	"testing"
)

func TestCachedListsFollowWrites(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	if _, err := s.Import(ctx, []Imported{draft("sheet:1")}); err != nil {
		t.Fatal(err)
	}

	waiting := func() []Queued {
		t.Helper()

		got, err := s.Waiting(ctx)
		if err != nil {
			t.Fatal(err)
		}

		return got
	}

	first := waiting()
	if len(first) != 1 {
		t.Fatalf("waiting = %d rulings, want 1", len(first))
	}

	// A copy for the caller: a change to it does not reach the cache.
	first[0].Ruling.ID = "changed"

	v1, err := s.Version(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if again := waiting(); len(again) != 1 || again[0].Ruling.ID == "changed" {
		t.Fatalf("the cached list changed: %+v", again)
	}

	if _, err := s.Import(ctx, []Imported{draft("sheet:2")}); err != nil {
		t.Fatal(err)
	}

	if got := waiting(); len(got) != 2 {
		t.Fatalf("after an import: waiting = %d rulings, want 2", len(got))
	}

	j := Reviewer{ID: "j1", Name: "Judge One", Judge: true}

	list := waiting()
	if _, err := s.AddReview(ctx, list[0].Ruling.ID, list[0].Ruling.Latest.Number, j,
		VerdictApprove, ""); err != nil {
		t.Fatal(err)
	}

	approvals := 0

	after := waiting()
	for i := range after {
		approvals += after[i].Approvals
	}

	if approvals != 1 {
		t.Fatalf("after a review: %d approvals, want 1", approvals)
	}

	if _, err := s.db.Exec(
		ctx,
		"DELETE FROM keyforge_codex.rulings WHERE import_key = 'sheet:2'",
	); err != nil {
		t.Fatal(err)
	}

	if got := waiting(); len(got) != 1 {
		t.Fatalf("after a delete: waiting = %d rulings, want 1", len(got))
	}

	v2, err := s.Version(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if v1 == v2 {
		t.Fatal("the version did not change after the writes")
	}
}

func TestUnremovedMatchesList(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	// direct reads the rulings with the whole query, as List did before the
	// set, so the set is checked against the database and not against itself.
	direct := func(where string) []Ruling {
		t.Helper()

		rows, err := s.db.Query(ctx, rulingQuery+" WHERE "+where+
			` ORDER BY split_part(r.import_key, ':', 1),
			substring(r.import_key from ':([0-9]+)$')::int, r.created_at`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()

		var out []Ruling

		for rows.Next() {
			r, err := scanRuling(rows)
			if err != nil {
				t.Fatal(err)
			}

			out = append(out, r)
		}

		return out
	}

	same := func(step string) {
		t.Helper()

		want := direct("r.status NOT IN ('deleted', 'duplicate')")

		got, err := s.Unremoved(ctx)
		if err != nil {
			t.Fatal(err)
		}

		if !reflect.DeepEqual(got, want) {
			t.Fatalf(
				"%s: Unremoved differs from the database:\n got %+v\nwant %+v",
				step,
				got,
				want,
			)
		}

		listed, err := s.List(ctx, Filter{})
		if err != nil {
			t.Fatal(err)
		}

		if !reflect.DeepEqual(listed, want) {
			t.Fatalf("%s: List differs from the database:\n got %+v\nwant %+v", step, listed, want)
		}

		// A removed ruling is not in the set, so List reads it on its own.
		removed, err := s.List(ctx, Filter{Removed: true})
		if err != nil {
			t.Fatal(err)
		}

		if all := direct("true"); !reflect.DeepEqual(removed, all) {
			t.Fatalf("%s: List with the removed differs:\n got %+v\nwant %+v", step, removed, all)
		}
	}

	if _, err := s.Import(ctx, []Imported{
		draft("sheet:1"), draft("sheet:2"), imported(KeyFAQ+":0", "Yes.", "anger-brobnar"),
	}); err != nil {
		t.Fatal(err)
	}

	same("first read")

	list, err := s.List(ctx, Filter{})
	if err != nil {
		t.Fatal(err)
	}

	i := slices.IndexFunc(list, func(r Ruling) bool { return r.Status == StatusDraft })

	j := Reviewer{ID: "j1", Name: "Judge One", Judge: true}
	if _, err := s.AddReview(
		ctx,
		list[i].ID,
		list[i].Latest.Number,
		j,
		VerdictApprove,
		"",
	); err != nil {
		t.Fatal(err)
	}

	same("after a review")

	if _, err := s.Import(
		ctx,
		[]Imported{imported(KeyFAQ+":0", "No.", "anger-brobnar", "ganger-chieftain")},
	); err != nil {
		t.Fatal(err)
	}

	same("after a new revision with new cards")

	if _, err := s.db.Exec(
		ctx,
		"UPDATE keyforge_codex.rulings SET status = 'deleted' WHERE import_key = 'sheet:2'",
	); err != nil {
		t.Fatal(err)
	}

	same("after a ruling is removed")

	if _, err := s.db.Exec(
		ctx,
		"DELETE FROM keyforge_codex.rulings WHERE import_key = 'sheet:1'",
	); err != nil {
		t.Fatal(err)
	}

	same("after a delete")
}
