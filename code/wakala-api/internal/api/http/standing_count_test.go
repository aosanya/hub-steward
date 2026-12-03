package http

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"testing"

	"wakalaserver/internal/agencies"
	"wakalaserver/internal/standing"
)

func (w marksWorld) markSkill(t *testing.T, rights ...bool) {
	t.Helper()
	marks := []map[string]any{}
	for i, right := range rights {
		marks = append(marks, map[string]any{"question_id": w.criteria[i], "right": right, "concept_ids": []string{"skill-1"}})
	}
	if rec := w.call(t, "PUT", w.marksPath(), map[string]any{"marks": marks}, w.leader); rec.Code != http.StatusOK {
		t.Fatalf("mark: %d %s", rec.Code, rec.Body.String())
	}
}

func (w marksWorld) heldStanding(t *testing.T) (level int, rounds []standing.Round) {
	t.Helper()
	ctx := context.Background()
	cm, err := w.deps.Registry.CatalogManager(ctx, w.instance, agencies.MountFormRecords)
	if err != nil {
		t.Fatalf("CatalogManager: %v", err)
	}
	levels, err := cm.ListRecordsOfHolder(ctx, standing.StandingSubject, w.memberID, "")
	if err != nil {
		t.Fatalf("standings: %v", err)
	}
	for _, r := range levels {
		var s standing.Standing
		if err := json.Unmarshal([]byte(r.Doc), &s); err != nil {
			t.Fatalf("standing: %v", err)
		}
		level = s.Level
	}
	records, err := cm.ListRecordsOfHolder(ctx, standing.RoundSubject, w.memberID, "")
	if err != nil {
		t.Fatalf("rounds: %v", err)
	}
	for _, r := range records {
		var round standing.Round
		if err := json.Unmarshal([]byte(r.Doc), &round); err != nil {
			t.Fatalf("round: %v", err)
		}
		rounds = append(rounds, round)
	}
	return level, rounds
}

func (w marksWorld) extraMarksPath(groupID string, number int) string {
	return "/instances/" + w.instance + "/groups/" + groupID + "/members/" + w.memberID + "/concepts/skill-1/rounds/" + strconv.Itoa(number) + "/extra-marks"
}

func TestStandingCount_MarkingDoneCountsTheWorkAndAPassRaisesTheLevel(t *testing.T) {
	w := newMarksWorld(t)
	w.setPassmark(t, "skill-1", 2, 100)
	w.markSkill(t, true, true)
	if level, rounds := w.heldStanding(t); level != 0 || len(rounds) != 0 {
		t.Fatalf("counted before marking is done: %d %+v", level, rounds)
	}
	w.markDone(t, w.leader)
	level, rounds := w.heldStanding(t)
	if level != 2 || len(rounds) != 1 || !rounds[0].Passed || rounds[0].GroupID != w.groupID {
		t.Fatalf("after done: %d %+v", level, rounds)
	}
	if rec := w.call(t, "GET", "/instances/"+w.instance+"/forms-catalog/records/standing_round", nil, w.owner); rec.Code != http.StatusNotFound {
		t.Errorf("the generic record list of rounds answered %d", rec.Code)
	}
}

func TestStandingCount_AnUnansweredQuestionMarkedWrongIsNotCounted(t *testing.T) {
	w := newMarksWorld(t)
	w.setPassmark(t, "skill-1", 5, 50)
	w.markSkill(t, false, false)
	w.markDone(t, w.leader)
	if level, rounds := w.heldStanding(t); level != 1 || len(rounds) != 1 || rounds[0].Answered != 1 {
		t.Fatalf("counted: %d %+v", level, rounds)
	}
}

func TestStandingCount_NothingIsCountedWhenNoTotalIsSet(t *testing.T) {
	w := newMarksWorld(t)
	w.markSkill(t, true, true)
	w.markDone(t, w.leader)
	if level, rounds := w.heldStanding(t); level != 0 || len(rounds) != 0 {
		t.Fatalf("counted with no total: %d %+v", level, rounds)
	}
}

func TestStandingCount_AMentorsExtraMarksPassAFailedRound(t *testing.T) {
	w := newMarksWorld(t)
	w.setPassmark(t, "skill-1", 1, 100)
	w.markSkill(t, false, false)
	w.markDone(t, w.leader)
	if level, rounds := w.heldStanding(t); level != 1 || len(rounds) != 1 || rounds[0].Passed || rounds[0].ClosedAt == "" {
		t.Fatalf("a fail: %d %+v", level, rounds)
	}
	body := map[string]any{"marks": 1}
	for name, as := range map[string]*http.Cookie{"member": w.member, "owner": w.owner, "mentor elsewhere": w.elsewhere} {
		if rec := w.call(t, "POST", w.extraMarksPath(w.groupID, 1), body, as); rec.Code != http.StatusNotFound {
			t.Errorf("%s awarded: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	if rec := w.call(t, "POST", w.extraMarksPath(w.groupID, 7), body, w.leader); rec.Code != http.StatusNotFound {
		t.Errorf("an unknown round: %d", rec.Code)
	}
	if rec := w.call(t, "POST", w.extraMarksPath(w.groupID, 1), map[string]any{"marks": 0}, w.leader); rec.Code != http.StatusBadRequest {
		t.Errorf("no marks: %d", rec.Code)
	}
	rec := w.call(t, "POST", w.extraMarksPath(w.groupID, 1), body, w.leader)
	if rec.Code != http.StatusOK {
		t.Fatalf("award: %d %s", rec.Code, rec.Body.String())
	}
	level, rounds := w.heldStanding(t)
	if level != 2 || !rounds[0].Passed || len(rounds[0].Extra) != 1 || rounds[0].Extra[0].By != w.leaderID {
		t.Fatalf("after the award: %d %+v", level, rounds)
	}
}

func TestStandingCount_AConceptIdWithTheScopeSeparatorIsRefused(t *testing.T) {
	w := newMarksWorld(t)
	marks := []map[string]any{}
	for _, id := range w.criteria {
		marks = append(marks, map[string]any{"question_id": id, "right": true, "concept_ids": []string{"a:b"}})
	}
	if rec := w.call(t, "PUT", w.marksPath(), map[string]any{"marks": marks}, w.leader); rec.Code != http.StatusBadRequest {
		t.Fatalf("answered %d %s", rec.Code, rec.Body.String())
	}
}
