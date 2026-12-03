package standing

import (
	"context"
	"errors"
	"testing"

	catalog "github.com/aosanya/mwanachama-backend-catalog"
)

type heldRecords struct {
	rows     []catalog.Record
	refusing string
	settings map[string]string
}

func (h *heldRecords) GetSetting(_ context.Context, key string) (catalog.Setting, error) {
	value, ok := h.settings[key]
	if !ok {
		return catalog.Setting{}, catalog.ErrSettingNotFound
	}
	return catalog.Setting{Key: key, Value: value}, nil
}

var errHeld = errors.New("refused by the test store")

func (h *heldRecords) PutRecord(_ context.Context, r catalog.Record) (catalog.Record, error) {
	if h.refusing != "" && r.ScopeID == h.refusing {
		return catalog.Record{}, errHeld
	}
	for i, old := range h.rows {
		if old.SubjectID == r.SubjectID && old.HolderID == r.HolderID && old.ScopeID == r.ScopeID {
			h.rows[i] = r
			return r, nil
		}
	}
	h.rows = append(h.rows, r)
	return r, nil
}

func (h *heldRecords) ListRecordsOfHolder(_ context.Context, subject, holder, scope string) ([]catalog.Record, error) {
	var out []catalog.Record
	for _, r := range h.rows {
		if r.SubjectID == subject && r.HolderID == holder && (scope == "" || r.ScopeID == scope) {
			out = append(out, r)
		}
	}
	return out, nil
}

func setBar(t *testing.T, b Book, groupID string, total, percent int) {
	t.Helper()
	if _, err := b.SetPassmark(context.Background(), Passmark{GroupID: groupID, ConceptID: "skill-1", Total: total, Percent: percent}); err != nil {
		t.Fatalf("SetPassmark: %v", err)
	}
}

func work(id string, groups []string, rights ...bool) Work {
	w := Work{MemberID: "m-1", WorkID: id, GroupIDs: groups}
	for i, right := range rights {
		w.Questions = append(w.Questions, Answered{QuestionID: string(rune('a' + i)), ConceptIDs: []string{"skill-1"}, Right: right})
	}
	return w
}

func count(t *testing.T, b Book, w Work) {
	t.Helper()
	if err := b.Count(context.Background(), w); err != nil {
		t.Fatalf("Count: %v", err)
	}
}

func standingOf(t *testing.T, b Book) MemberStanding {
	t.Helper()
	all, err := b.StandingsOf(context.Background(), "m-1")
	if err != nil || len(all) != 1 {
		t.Fatalf("standings: %v %v", all, err)
	}
	return all[0]
}

func TestCount_RightAnswersAddUpAcrossWorkUntilTheTotal(t *testing.T) {
	b := NewBook(&heldRecords{})
	setBar(t, b, "g-1", 4, 75)
	count(t, b, work("w-1", []string{"g-1"}, true, true))
	if got := standingOf(t, b); got.Level != 1 || got.Rounds[0].Answered != 2 || got.Rounds[0].ClosedAt != "" {
		t.Fatalf("half a round: %+v", got)
	}
	count(t, b, work("w-2", []string{"g-1"}, true, false, true))
	got := standingOf(t, b)
	if got.Level != 2 || len(got.Rounds) != 2 {
		t.Fatalf("after the total: %+v", got)
	}
	first, second := got.Rounds[0], got.Rounds[1]
	if !first.Passed || first.Answered != 4 || first.Right != 3 || first.Total != 4 || first.Percent != 75 {
		t.Fatalf("first round: %+v", first)
	}
	if second.Number != 2 || second.Answered != 1 || second.Right != 1 || second.ClosedAt != "" {
		t.Fatalf("the rest opens a new round: %+v", second)
	}
}

func TestCount_AFailedRoundKeepsTheLevelAndExtraMarksCanPassItOnce(t *testing.T) {
	b := NewBook(&heldRecords{})
	setBar(t, b, "g-1", 4, 75)
	count(t, b, work("w-1", []string{"g-1"}, true, false, false, true, true))
	got := standingOf(t, b)
	if got.Level != 1 || got.Rounds[0].Passed || got.Rounds[0].ClosedAt == "" || got.Rounds[1].Answered != 1 {
		t.Fatalf("a fail: %+v", got)
	}
	setBar(t, b, "g-1", 100, 100)
	ref := RoundRef{MemberID: "m-1", ConceptID: "skill-1", GroupID: "g-1", Number: 1}
	for i := range 2 {
		round, after, err := b.AwardExtra(context.Background(), ref, 1, "mentor-1")
		if err != nil || !round.Passed || len(round.Extra) != i+1 || after.Level != 2 {
			t.Fatalf("award %d: %+v %+v %v", i, round, after, err)
		}
	}
	ref.Number = 9
	if _, _, err := b.AwardExtra(context.Background(), ref, 1, "mentor-1"); !errors.Is(err, ErrNoRound) {
		t.Fatalf("an unknown round: %v", err)
	}
	ref.Number = 1
	if _, _, err := b.AwardExtra(context.Background(), ref, 0, "mentor-1"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("no marks: %v", err)
	}
}

func TestCount_ExtraMarksOnAnOpenRoundWaitForTheTotal(t *testing.T) {
	b := NewBook(&heldRecords{})
	setBar(t, b, "g-1", 2, 100)
	count(t, b, work("w-1", []string{"g-1"}, false))
	ref := RoundRef{MemberID: "m-1", ConceptID: "skill-1", GroupID: "g-1", Number: 1}
	if round, after, err := b.AwardExtra(context.Background(), ref, 1, "mentor-1"); err != nil || round.Passed || after.Level != 1 {
		t.Fatalf("open round: %+v %+v %v", round, after, err)
	}
	count(t, b, work("w-2", []string{"g-1"}, true))
	if got := standingOf(t, b); got.Level != 2 || !got.Rounds[0].Passed {
		t.Fatalf("closing counts the extra mark: %+v", got)
	}
}

func TestCount_NothingIsCountedWithoutATotal(t *testing.T) {
	held := &heldRecords{}
	b := NewBook(held)
	count(t, b, work("w-1", []string{"g-1"}, true, true))
	if len(held.rows) != 0 {
		t.Fatalf("stored %v", held.rows)
	}
}

func TestCount_TheFirstGroupWithATotalTakesTheQuestions(t *testing.T) {
	b := NewBook(&heldRecords{})
	setBar(t, b, "g-2", 5, 50)
	setBar(t, b, "g-3", 5, 50)
	count(t, b, work("w-1", []string{"g-1", "g-2", "g-3"}, true))
	if got := standingOf(t, b); len(got.Rounds) != 1 || got.Rounds[0].GroupID != "g-2" {
		t.Fatalf("rounds: %+v", got.Rounds)
	}
}

func TestCount_SendingAHalfFinishedCountAgainCountsEachQuestionOnce(t *testing.T) {
	held := &heldRecords{}
	b := NewBook(held)
	setBar(t, b, "g-1", 2, 100)
	held.refusing = "skill-1:g-1:2"
	sent := work("w-1", []string{"g-1"}, true, true, true)
	if err := b.Count(context.Background(), sent); !errors.Is(err, errHeld) {
		t.Fatalf("the refused write: %v", err)
	}
	held.refusing = ""
	count(t, b, sent)
	count(t, b, sent)
	got := standingOf(t, b)
	if got.Level != 2 || len(got.Rounds) != 2 || got.Rounds[1].Answered != 1 {
		t.Fatalf("after sending again: %+v", got)
	}
}

func TestCount_ARoundAlreadyHoldingALoweredTotalClosesAtTheNextCount(t *testing.T) {
	b := NewBook(&heldRecords{})
	setBar(t, b, "g-1", 5, 100)
	count(t, b, work("w-1", []string{"g-1"}, true, true, true))
	setBar(t, b, "g-1", 2, 100)
	count(t, b, work("w-2", []string{"g-1"}, false))
	got := standingOf(t, b)
	if got.Level != 2 || got.Rounds[0].Answered != 3 || got.Rounds[1].Answered != 1 {
		t.Fatalf("lowered total: %+v", got)
	}
}
