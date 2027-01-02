//go:build devsignin

package main

import (
	"context"
	"errors"
	"time"

	"github.com/dmikalova/keyforge-codex/internal/rulings"
	"github.com/dmikalova/keyforge-codex/internal/server"
)

// errDevReadOnly answers each write to the sample rulings.
var errDevReadOnly = errors.New("the sample rulings of the dev sign-in are read-only")

// devRulings is a read-only store of three sample rulings, for the review
// pages of a local run without a database. A write fails.
type devRulings struct{ list []rulings.Ruling }

var _ server.Rulings = devRulings{}

func newDevRulings() devRulings {
	day := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

	mk := func(id, status, q, a string) rulings.Ruling {
		return rulings.Ruling{
			ID: id, Kind: rulings.KindFAQ, Authority: rulings.AuthorityCommunity,
			Status: status, ImportKey: "mrb-faq:" + id[len(id)-1:], UpdatedAt: day, Revisions: 1,
			Editors: []string{"Roles Tester"}, First: rulings.ChangeNew,
			Latest: rulings.Revision{
				Number: 1, Change: rulings.ChangeNew, AuthorName: "Roles Tester",
				CreatedAt: day, Content: rulings.Content{Question: q, Answer: a},
			},
		}
	}

	return devRulings{list: []rulings.Ruling{
		mk("00000000-0000-4000-8000-00000000e001", rulings.StatusDraft,
			"Does a creature that is stunned still use its Elusive?",
			"Yes. Stun changes what the next use of the creature does."),
		mk("00000000-0000-4000-8000-00000000e002", rulings.StatusInReview,
			"Can a card be played when no house is active?",
			"No. A card is played from the active house."),
		mk("00000000-0000-4000-8000-00000000e003", rulings.StatusPublished,
			"What is the Gigantic rule?",
			"Gigantic cards are played as two parts."),
	}}
}

func (d devRulings) List(_ context.Context, f rulings.Filter) ([]rulings.Ruling, error) {
	var out []rulings.Ruling

	for i := range d.list {
		r := &d.list[i]
		if (f.Kind == "" || r.Kind == f.Kind) && f.StatusMatches(r.Status) {
			out = append(out, *r)
		}
	}

	return out, nil
}

func (d devRulings) Unremoved(ctx context.Context) ([]rulings.Ruling, error) {
	return d.List(ctx, rulings.Filter{})
}

func (devRulings) ResolveSources(_ context.Context, l []rulings.Ruling) ([]rulings.Ruling, error) {
	return l, nil
}

func (d devRulings) Get(_ context.Context, id string) (rulings.Ruling, []rulings.Revision, error) {
	for i := range d.list {
		if d.list[i].ID == id {
			return d.list[i], []rulings.Revision{d.list[i].Latest}, nil
		}
	}

	return rulings.Ruling{}, nil, rulings.ErrNotFound
}

func (d devRulings) Counts(context.Context) (map[string]map[string]int, error) {
	out := map[string]map[string]int{}

	for i := range d.list {
		r := &d.list[i]
		if out[r.Kind] == nil {
			out[r.Kind] = map[string]int{}
		}

		out[r.Kind][r.Status]++
	}

	return out, nil
}

func (devRulings) Page(context.Context, string) (string, time.Time, error) {
	return "", time.Time{}, rulings.ErrNoPage
}

func (devRulings) Pages(context.Context, string) (map[string]string, error) { return nil, nil }

func (d devRulings) Next(ctx context.Context, rv rulings.Reviewer) (rulings.Queued, error) {
	q, _ := d.Waiting(ctx)
	if len(q) == 0 || !rv.Judge {
		return rulings.Queued{}, rulings.ErrNotFound
	}

	q[0].Waiting = len(q)

	return q[0], nil
}

func (d devRulings) Waiting(context.Context) ([]rulings.Queued, error) {
	var out []rulings.Queued

	for i := range d.list {
		if r := d.list[i]; r.Status == rulings.StatusDraft || r.Status == rulings.StatusInReview {
			out = append(out, rulings.Queued{Ruling: r, Role: rulings.RoleJudge})
		}
	}

	return out, nil
}

func (devRulings) Asked(context.Context) ([]rulings.Queued, error) { return nil, nil }

func (d devRulings) Many(ctx context.Context, ids []string) ([]rulings.Ruling, error) {
	var out []rulings.Ruling

	for _, id := range ids {
		if r, _, err := d.Get(ctx, id); err == nil {
			out = append(out, r)
		}
	}

	return out, nil
}

func (devRulings) Reviews(context.Context, string) ([]rulings.Review, error) { return nil, nil }

func (devRulings) ReviewsOf(context.Context, []string) (map[string][]rulings.Review, error) {
	return nil, nil
}

func (devRulings) Servers(context.Context) ([]rulings.Server, error) { return nil, nil }

func (devRulings) Duplicates(context.Context, string) ([]rulings.Ruling, error) { return nil, nil }

func (devRulings) IDByKey(context.Context, string) (string, error) {
	return "", rulings.ErrNotFound
}

func (devRulings) ExportVersion(context.Context) (string, error) { return "", nil }

func (devRulings) Version(context.Context) (string, error) { return "dev", nil }

func (d devRulings) Statuses(_ context.Context, ids []string) (map[string]string, error) {
	out := map[string]string{}

	for i := range d.list {
		for _, id := range ids {
			if d.list[i].ID == id {
				out[id] = d.list[i].Status
			}
		}
	}

	return out, nil
}

func (devRulings) DiscordPost(context.Context, string) (rulings.Post, bool, error) {
	return rulings.Post{}, false, nil
}

func (devRulings) DiscordFollow(context.Context, string) (bool, error) { return false, nil }

func (devRulings) DiscordFollowers(context.Context) ([]string, error) { return nil, nil }

func (devRulings) ExportUser(context.Context, string) (rulings.UserData, error) {
	return rulings.UserData{}, nil
}

// The writes all fail: the sample rulings never change.

func (devRulings) AddReview(
	context.Context, string, int, rulings.Reviewer, string, string,
) (string, error) {
	return "", errDevReadOnly
}

func (devRulings) Revise(
	context.Context, string, int, rulings.Reviewer, rulings.Wording,
) error {
	return errDevReadOnly
}

func (devRulings) DismissChanges(context.Context, string, int, rulings.Reviewer) error {
	return errDevReadOnly
}

func (devRulings) EditNote(context.Context, string, int, rulings.Reviewer, string) error {
	return errDevReadOnly
}

func (devRulings) Discard(context.Context, string, int, rulings.Reviewer) error {
	return errDevReadOnly
}

func (devRulings) Flag(context.Context, string, int, rulings.Reviewer, string) error {
	return errDevReadOnly
}

func (devRulings) DeleteOwn(context.Context, string, rulings.Reviewer) error {
	return errDevReadOnly
}

func (devRulings) Create(context.Context, rulings.Proposed, rulings.Reviewer) (string, error) {
	return "", errDevReadOnly
}

func (devRulings) Retract(
	context.Context, string, int, rulings.Reviewer, string, string,
) (string, error) {
	return "", errDevReadOnly
}

func (devRulings) ReportServers(context.Context, []rulings.Server) ([]string, error) {
	return nil, errDevReadOnly
}

func (devRulings) SetAssessments(context.Context, string, bool, string) error {
	return errDevReadOnly
}

func (devRulings) Import(context.Context, []rulings.Imported) (rulings.ImportStats, error) {
	return rulings.ImportStats{}, errDevReadOnly
}

func (devRulings) ProposeEnd(
	context.Context, string, int, rulings.Reviewer, rulings.Ending,
) error {
	return errDevReadOnly
}

func (devRulings) SyncPage(context.Context, string, string) error { return errDevReadOnly }

func (devRulings) SavePage(context.Context, string, string) error { return errDevReadOnly }

func (devRulings) LinkBlock(context.Context, string, string) error { return errDevReadOnly }

func (devRulings) SavePosts(context.Context, []rulings.Post) error { return errDevReadOnly }

func (devRulings) SetDiscordFollow(context.Context, string, bool) error { return errDevReadOnly }

func (devRulings) DeleteUser(context.Context, string) error { return errDevReadOnly }
