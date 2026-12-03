package http

import (
	"net/http"
	"testing"
)

func (w marksWorld) donePath() string {
	return w.formPath() + "/sends/" + w.sendID + "/marking-done?member_id=" + w.memberID
}

func (w marksWorld) markDone(t *testing.T, as *http.Cookie) int {
	t.Helper()
	return w.call(t, "POST", w.donePath(), map[string]any{}, as).Code
}

func markedCriteria(t *testing.T, w marksWorld, as *http.Cookie) map[string]map[string]any {
	t.Helper()
	out := map[string]map[string]any{}
	for _, c := range decodeObject(t, w.call(t, "GET", w.toMarkPath(), nil, as))["criteria"].([]any) {
		row := c.(map[string]any)
		id, _ := row["question_id"].(string)
		mark, _ := row["mark"].(map[string]any)
		out[id] = mark
	}
	return out
}

func TestMarkingDone_AMentorSetsItOnceAndTheSecondCallAnswersAlreadyDone(t *testing.T) {
	w := newMarksWorld(t)
	w.mark(t, w.leader, true, "ok")
	if code := w.markDone(t, w.leader); code != http.StatusOK {
		t.Fatalf("the mentor sets done-marking: %d, want 200", code)
	}
	rec := w.call(t, "POST", w.donePath(), map[string]any{}, w.leader)
	if rec.Code != http.StatusConflict {
		t.Fatalf("a second done-marking: %d %s, want 409", rec.Code, rec.Body.String())
	}
}

func TestMarkingDone_AnotherMentorOfTheGroupSeesItAlreadyDone(t *testing.T) {
	w := newMarksWorld(t)
	w.mark(t, w.leader, true, "ok")
	w.markDone(t, w.leader)
	_, second := w.otherMentor(t)
	if code := w.markDone(t, second); code != http.StatusConflict {
		t.Fatalf("another mentor sets done-marking again: %d, want 409", code)
	}
}

func TestMarkingDone_AMemberAndANonMentorGetTheRefusalForUnknownWork(t *testing.T) {
	w := newMarksWorld(t)
	w.mark(t, w.leader, true, "ok")
	unknown := w.call(t, "POST", w.formPath()+"/sends/no-such-send/marking-done?member_id="+w.memberID, map[string]any{}, w.leader)
	for name, as := range map[string]*http.Cookie{"member": w.member, "leader of another group": w.elsewhere, "owner": w.owner} {
		rec := w.call(t, "POST", w.donePath(), map[string]any{}, as)
		if rec.Code != unknown.Code || rec.Body.String() != unknown.Body.String() {
			t.Errorf("%s: %d %s, want the unknown work answer %d %s", name, rec.Code, rec.Body.String(), unknown.Code, unknown.Body.String())
		}
	}
	if code := w.markDone(t, w.leader); code != http.StatusOK {
		t.Fatalf("the refusals set nothing, the mentor still can: %d", code)
	}
}

func TestMarkingDone_NeedsEveryCriterionMarkedFirst(t *testing.T) {
	w := newMarksWorld(t)
	if code := w.markDone(t, w.leader); code != http.StatusBadRequest {
		t.Fatalf("done-marking with no marks: %d, want 400", code)
	}
	w.mark(t, w.leader, true, "ok")
	if code := w.markDone(t, w.leader); code != http.StatusOK {
		t.Fatalf("done-marking after the marks: %d, want 200", code)
	}
}

func TestMarkingDone_AMarkChangedAfterDoneIsAllowedAndStampsChangedAt(t *testing.T) {
	w := newMarksWorld(t)
	w.mark(t, w.leader, true, "ok")
	before := markedCriteria(t, w, w.leader)
	if before[w.criteria[0]]["changed_at"] != nil {
		t.Fatalf("a mark before done-marking carries changed_at: %v", before[w.criteria[0]])
	}
	w.markDone(t, w.leader)
	body := w.marksBody(true, "ok")
	body["marks"].([]map[string]any)[1]["right"] = false
	if code := w.call(t, "PUT", w.marksPath(), body, w.leader).Code; code != http.StatusOK {
		t.Fatalf("the mentor changes a mark after done: %d, want 200", code)
	}
	after := markedCriteria(t, w, w.leader)
	if after[w.criteria[0]]["changed_at"] != nil {
		t.Errorf("an unchanged mark carries changed_at: %v", after[w.criteria[0]])
	}
	changed := after[w.criteria[1]]
	if changed["right"] != false || changed["changed_at"] == nil || changed["changed_at"] == "" {
		t.Errorf("the changed mark = %v, want right=false with changed_at", changed)
	}
}

func TestMarkingDone_AMarkChangedBeforeDoneCarriesNoChangedAt(t *testing.T) {
	w := newMarksWorld(t)
	w.mark(t, w.leader, false, "first")
	w.mark(t, w.leader, true, "second")
	for id, m := range markedCriteria(t, w, w.leader) {
		if m["changed_at"] != nil {
			t.Errorf("%s carries changed_at before done-marking: %v", id, m)
		}
	}
}

func TestMarkingDone_TheOwnerCannotListTheDoneRecords(t *testing.T) {
	w := newMarksWorld(t)
	w.mark(t, w.leader, true, "ok")
	w.markDone(t, w.leader)
	path := "/instances/" + w.instance + "/forms-catalog/records/marking_done"
	if code := w.call(t, "GET", path, nil, w.owner).Code; code != http.StatusNotFound {
		t.Errorf("the owner lists done records: %d, want 404", code)
	}
}
