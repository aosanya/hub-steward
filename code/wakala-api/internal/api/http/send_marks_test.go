package http

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"wakalaserver/internal/agencies"
)

func TestSendMarks_ASendWithNoMarkIsWaitingWithTheMembersNameAndCriterionCounts(t *testing.T) {
	w := newMarksWorld(t)
	rec := w.call(t, "GET", w.toMarkListPath(), nil, w.leader)
	if rec.Code != http.StatusOK {
		t.Fatalf("to-mark list: %d %s", rec.Code, rec.Body.String())
	}
	rows := decodeObject(t, rec)["items"].([]any)
	if len(rows) != 1 {
		t.Fatalf("waiting sends = %d, want 1: %s", len(rows), rec.Body.String())
	}
	row := rows[0].(map[string]any)
	if row["work_id"] != w.sendID || row["member_name"] != "Wren" || row["criteria_total"] != float64(2) || row["criteria_marked"] != float64(0) {
		t.Fatalf("waiting row = %v", row)
	}
}

func TestSendMarks_TheWorkToMarkHasARowForEveryCriterionEvenWithNoTypedAnswer(t *testing.T) {
	w := newMarksWorld(t)
	rec := w.call(t, "GET", w.toMarkPath(), nil, w.leader)
	if rec.Code != http.StatusOK {
		t.Fatalf("to-mark read: %d %s", rec.Code, rec.Body.String())
	}
	body := decodeObject(t, rec)
	criteria := body["criteria"].([]any)
	if body["member_name"] != "Wren" || len(criteria) != 2 {
		t.Fatalf("work to mark = %v", body)
	}
	first, second := criteria[0].(map[string]any), criteria[1].(map[string]any)
	if first["question_id"] != w.criteria[0] || first["prompt"] != "7 + 5" || first["typed_answer"] != "12" {
		t.Errorf("first criterion = %v", first)
	}
	if second["question_id"] != w.criteria[1] || second["prompt"] != "9 - 4" || second["typed_answer"] != "" {
		t.Errorf("second criterion = %v", second)
	}
}

func TestSendMarks_OneCallMarksEveryCriterionAndTheMemberReadsThem(t *testing.T) {
	w := newMarksWorld(t)
	if code := w.mark(t, w.leader, true, "Well done"); code != http.StatusOK {
		t.Fatalf("the leader marks: %d", code)
	}
	waiting := decodeObject(t, w.call(t, "GET", w.toMarkListPath(), nil, w.leader))["items"].([]any)
	if len(waiting) != 0 {
		t.Fatalf("a fully marked send is still waiting: %v", waiting)
	}
	rec := w.call(t, "GET", w.sendPath(), nil, w.member)
	if rec.Code != http.StatusOK {
		t.Fatalf("the member reads the send: %d %s", rec.Code, rec.Body.String())
	}
	marks := marksOf(t, decodeObject(t, rec))
	if len(marks) != 2 {
		t.Fatalf("the member sees %d marks, want 2: %s", len(marks), rec.Body.String())
	}
	m := marks[w.criteria[0]]
	if m["right"] != true || m["comment"] != "Well done" || m["marked_by"] != w.leaderID || m["marked_at"] == "" || m["evidence"] == nil {
		t.Fatalf("mark = %v", m)
	}
}

func TestSendMarks_ALaterMarkReplacesTheEarlierAndNamesWhoMarkedIt(t *testing.T) {
	w := newMarksWorld(t)
	w.mark(t, w.leader, false, "Check the carry")
	secondID, second := w.otherMentor(t)
	if code := w.mark(t, second, true, "Fixed now"); code != http.StatusOK {
		t.Fatalf("a second mentor revises: %d", code)
	}
	marks := marksOf(t, decodeObject(t, w.call(t, "GET", w.sendPath(), nil, w.member)))
	m := marks[w.criteria[1]]
	if len(marks) != 2 || m["right"] != true || m["comment"] != "Fixed now" || m["marked_by"] != secondID {
		t.Fatalf("after the revision: %v", marks)
	}
}

func TestSendMarks_TheMemberSeesNoMarksBeforeTheSendIsMarked(t *testing.T) {
	w := newMarksWorld(t)
	rec := w.call(t, "GET", w.sendPath(), nil, w.member)
	if rec.Code != http.StatusOK {
		t.Fatalf("the member reads the send: %d %s", rec.Code, rec.Body.String())
	}
	if marks := marksOf(t, decodeObject(t, rec)); len(marks) != 0 {
		t.Fatalf("marks before marking: %v", marks)
	}
}

func TestSendMarks_AMemberCannotMarkTheirOwnSend(t *testing.T) {
	w := newMarksWorld(t)
	if code := w.mark(t, w.member, true, "Perfect"); code != http.StatusForbidden {
		t.Fatalf("the member marks their own send: %d, want 403", code)
	}
}

func TestSendMarks_ALeaderOfAnotherGroupCannotMarkOrReadTheWork(t *testing.T) {
	w := newMarksWorld(t)
	if code := w.mark(t, w.elsewhere, true, "x"); code != http.StatusForbidden {
		t.Fatalf("a leader of another group marks: %d, want 403", code)
	}
	if code := w.call(t, "GET", w.toMarkPath(), nil, w.elsewhere).Code; code != http.StatusForbidden {
		t.Fatalf("a leader of another group reads the work: %d, want 403", code)
	}
	rows := decodeObject(t, w.call(t, "GET", w.toMarkListPath(), nil, w.elsewhere))["items"].([]any)
	if len(rows) != 0 {
		t.Fatalf("a leader of another group sees waiting sends: %v", rows)
	}
}

func TestSendMarks_TheAgencyOwnerCannotMarkOrReadTheWork(t *testing.T) {
	w := newMarksWorld(t)
	w.mark(t, w.leader, true, "ok")
	if code := w.mark(t, w.owner, false, "Try again"); code != http.StatusForbidden {
		t.Fatalf("the owner marks: %d, want 403", code)
	}
	if code := w.call(t, "GET", w.toMarkPath(), nil, w.owner).Code; code != http.StatusForbidden {
		t.Fatalf("the owner reads the work: %d, want 403", code)
	}
	rows := decodeObject(t, w.call(t, "GET", w.toMarkListPath(), nil, w.owner))["items"].([]any)
	if len(rows) != 0 {
		t.Fatalf("the owner sees waiting work: %v", rows)
	}
}

func TestSendMarks_TheCatalogRecordRoutesDoNotGiveMarksToTheOwner(t *testing.T) {
	w := newMarksWorld(t)
	w.mark(t, w.leader, true, "ok")
	for _, subject := range []string{"mark", "mark_history"} {
		path := "/instances/" + w.instance + "/forms-catalog/records/" + subject
		if code := w.call(t, "GET", path, nil, w.owner).Code; code != http.StatusNotFound {
			t.Errorf("the owner lists %s records: %d, want 404", subject, code)
		}
		if code := w.call(t, "GET", path+"/counts", nil, w.owner).Code; code != http.StatusNotFound {
			t.Errorf("the owner counts %s records: %d, want 404", subject, code)
		}
	}
}

func TestSendMarks_EveryMarkIsKeptAsItsOwnRecordAndTheLatestIsOneRecord(t *testing.T) {
	w := newMarksWorld(t)
	w.mark(t, w.leader, false, "first")
	w.mark(t, w.leader, true, "second")
	cm, err := w.deps.Registry.CatalogManager(context.Background(), w.instance, agencies.MountFormRecords)
	if err != nil {
		t.Fatalf("CatalogManager: %v", err)
	}
	latest, err := cm.ListRecords(context.Background(), "mark", "")
	if err != nil || len(latest) != len(w.criteria) {
		t.Fatalf("latest records = %d (%v), want %d", len(latest), err, len(w.criteria))
	}
	history, err := cm.ListRecords(context.Background(), "mark_history", "")
	if err != nil || len(history) != 2*len(w.criteria) {
		t.Fatalf("history records = %d (%v), want %d", len(history), err, 2*len(w.criteria))
	}
	for _, r := range latest {
		if r.HolderID != w.memberID || !strings.Contains(r.Doc, "second") {
			t.Fatalf("latest record = %+v", r)
		}
	}
}

func TestSendMarks_EveryCriterionNeedsAMarkAndNoOtherQuestionIsMarked(t *testing.T) {
	w := newMarksWorld(t)
	body := w.marksBody(true, "ok")
	body["marks"] = body["marks"].([]map[string]any)[:1]
	if code := w.call(t, "PUT", w.marksPath(), body, w.leader).Code; code != http.StatusBadRequest {
		t.Fatalf("one criterion left unmarked: %d, want 400", code)
	}
	body = w.marksBody(true, "ok")
	body["marks"].([]map[string]any)[1]["question_id"] = "not-a-criterion"
	if code := w.call(t, "PUT", w.marksPath(), body, w.leader).Code; code != http.StatusBadRequest {
		t.Fatalf("an unknown criterion: %d, want 400", code)
	}
	body = w.marksBody(true, "ok")
	body["marks"].([]map[string]any)[1]["question_id"] = w.criteria[0]
	if code := w.call(t, "PUT", w.marksPath(), body, w.leader).Code; code != http.StatusBadRequest {
		t.Fatalf("a criterion marked twice: %d, want 400", code)
	}
}

func TestSendMarks_EvidenceOver256KBAreRefusedAndNothingIsKept(t *testing.T) {
	w := newMarksWorld(t)
	body := w.marksBody(true, "ok")
	body["marks"].([]map[string]any)[1]["evidence"] = strings.Repeat("a", 256*1024+1)
	if code := w.call(t, "PUT", w.marksPath(), body, w.leader).Code; code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized strokes: %d, want 413", code)
	}
	waiting := decodeObject(t, w.call(t, "GET", w.toMarkListPath(), nil, w.leader))["items"].([]any)
	if len(waiting) != 1 {
		t.Fatalf("the send should still be waiting: %v", waiting)
	}
}

func TestSendMarks_AStrangerToTheAgencyIsTurnedAway(t *testing.T) {
	w := newMarksWorld(t)
	stranger := w.cookieFor(t, "a-stranger")
	if code := w.mark(t, stranger, true, "x"); code != http.StatusNotFound {
		t.Fatalf("a stranger marks: %d, want 404", code)
	}
}

func TestSendMarks_AnUnknownSendIsNotFound(t *testing.T) {
	w := newMarksWorld(t)
	rec := w.call(t, "GET", w.formPath()+"/sends/no-such-send/to-mark", nil, w.leader)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("an unknown send: %d, want 404", rec.Code)
	}
}
