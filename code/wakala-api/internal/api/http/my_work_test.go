package http

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func (w marksWorld) myWork(t *testing.T, as *http.Cookie) map[string]map[string]any {
	t.Helper()
	rec := w.call(t, "GET", "/instances/"+w.instance+"/forms/my-work", nil, as)
	if rec.Code != http.StatusOK {
		t.Fatalf("my work: %d %s", rec.Code, rec.Body.String())
	}
	out := map[string]map[string]any{}
	raw, _ := decodeObject(t, rec)["items"].([]any)
	for _, item := range raw {
		row := item.(map[string]any)
		id, _ := row["form_id"].(string)
		out[id] = row
	}
	return out
}

func (w marksWorld) standingTask(t *testing.T) (string, string) {
	t.Helper()
	form := w.created(t, w.forms, w.formBody(map[string]any{"title": "Sums again", "standing": true}))
	formID, _ := form["id"].(string)
	q := w.created(t, w.forms+"/"+formID+"/questions", map[string]any{"prompt": "3 + 3", "answer_type": "free_text"})
	questionID, _ := q["question"].(map[string]any)["id"].(string)
	w.created(t, w.forms+"/"+formID+"/targets", map[string]any{"chapter_id": w.groupID})
	if rec := w.call(t, "POST", w.forms+"/"+formID+"/publish", map[string]any{}, w.owner); rec.Code != http.StatusOK {
		t.Fatalf("publish: %d %s", rec.Code, rec.Body.String())
	}
	return formID, questionID
}

func (w marksWorld) sendTo(t *testing.T, formID, questionID, text string) {
	t.Helper()
	rec := w.call(t, "POST", w.forms+"/"+formID+"/answers", map[string]any{"answers": []map[string]any{{"question_id": questionID, "value_text": text}}}, w.member)
	if rec.Code >= 300 {
		t.Fatalf("the member sends: %d %s", rec.Code, rec.Body.String())
	}
}

func wantFields(t *testing.T, row map[string]any, want map[string]any) {
	t.Helper()
	if row == nil {
		t.Fatalf("the row is not listed, want %v", want)
	}
	for field, value := range want {
		if row[field] != value {
			t.Errorf("%s is %#v, want %#v in %v", field, row[field], value, row)
		}
	}
}

func TestMyWork_SentWorkWaitsAndShowsNothingOfTheMarksUntilMarkingIsDone(t *testing.T) {
	w := newMarksWorld(t)
	w.mark(t, w.leader, true, "Well done")
	row := w.myWork(t, w.member)[w.formID]
	wantFields(t, row, map[string]any{"state": "waiting", "can_send": false, "work_id": w.sendID, "group_id": w.groupID, "criteria_total": 2.0, "criteria_answered": 1.0})
	for _, hidden := range []string{"criteria_right", "marking_done_at"} {
		if _, shown := row[hidden]; shown {
			t.Errorf("%s is shown before marking is done: %v", hidden, row)
		}
	}
	w.markDone(t, w.leader)
	row = w.myWork(t, w.member)[w.formID]
	wantFields(t, row, map[string]any{"state": "marked", "criteria_right": 2.0})
	if at, _ := row["marking_done_at"].(string); at == "" {
		t.Errorf("a marked row carries no marking_done_at: %v", row)
	}
}

func TestMyWork_AStandingTaskIsOpenThenFollowsTheLatestSend(t *testing.T) {
	w := newMarksWorld(t)
	formID, questionID := w.standingTask(t)
	wantFields(t, w.myWork(t, w.member)[formID], map[string]any{"state": "open", "can_send": true, "standing": true, "title": "Sums again", "group_id": w.groupID, "criteria_total": 1.0, "criteria_answered": 0.0})
	w.sendTo(t, formID, questionID, "5")
	first := w.myWork(t, w.member)[formID]
	wantFields(t, first, map[string]any{"state": "waiting", "can_send": true, "criteria_answered": 1.0})
	again := w
	again.formID, again.criteria = formID, []string{questionID}
	again.sendID, _ = first["work_id"].(string)
	if code := again.mark(t, w.leader, false, "Count again"); code != http.StatusOK {
		t.Fatalf("mark: %d", code)
	}
	again.markDone(t, w.leader)
	wantFields(t, w.myWork(t, w.member)[formID], map[string]any{"state": "marked", "can_send": true, "criteria_right": 0.0})
	marked := decodeObject(t, w.call(t, "GET", again.sendPath(), nil, w.member))
	if marks := marksOf(t, marked); len(marks) != 1 || marks[questionID]["comment"] != "Count again" {
		t.Fatalf("the marked result carries %v", marks)
	}
	w.sendTo(t, formID, questionID, "6")
	next := w.myWork(t, w.member)[formID]
	wantFields(t, next, map[string]any{"state": "waiting"})
	if next["work_id"] == again.sendID {
		t.Errorf("the row still follows the earlier send: %v", next)
	}
}

func TestMyWork_ListsOnlyWhatReachedTheCaller(t *testing.T) {
	w := newMarksWorld(t)
	formID, _ := w.standingTask(t)
	for who, cookie := range map[string]*http.Cookie{"a mentor of another group": w.elsewhere, "the owner": w.owner} {
		if rows := w.myWork(t, cookie); rows[formID] != nil || rows[w.formID] != nil {
			t.Errorf("%s is shown the member's work: %v", who, rows)
		}
	}
	signedOut := httptest.NewRecorder()
	w.handler.ServeHTTP(signedOut, httptest.NewRequest("GET", "/instances/"+w.instance+"/forms/my-work", nil))
	if signedOut.Code != http.StatusUnauthorized {
		t.Errorf("a signed-out caller gets %d, want 401", signedOut.Code)
	}
	stranger := w.cookieFor(t, "a-stranger")
	w.sameAnswer(t, "a stranger", stranger, "/instances/"+w.instance+"/forms/my-work", "/instances/no-such-instance/forms/my-work")
}

func TestMyWork_AnotherMemberReadsTheTasksAndTheResultAsUnknown(t *testing.T) {
	w := newMarksWorld(t)
	w.mark(t, w.leader, true, "Well done")
	w.markDone(t, w.leader)
	if rec := w.call(t, "GET", w.formPath()+"/questions", nil, w.member); rec.Code != http.StatusOK || len(decodeObjects(t, rec)) != 2 {
		t.Fatalf("the member reads the criteria: %d %s", rec.Code, rec.Body.String())
	}
	w.sameAnswer(t, "an outsider reading the criteria", w.elsewhere, w.formPath()+"/questions", w.forms+"/no-such-form/questions")
	_, peer := w.person(t, "Sam", w.groupID, false)
	w.sameAnswer(t, "another member reading the result", peer, w.sendPath(), w.formPath()+"/sends/no-such-send")
	w.sameAnswer(t, "another member reading the marks", peer, w.marksPath(), w.formPath()+"/sends/no-such-send/marks?member_id="+w.memberID)
}

func (w marksWorld) sameAnswer(t *testing.T, who string, as *http.Cookie, real, unknown string) {
	t.Helper()
	got, want := w.call(t, "GET", real, nil, as), w.call(t, "GET", unknown, nil, as)
	if got.Code != want.Code || got.Body.String() != want.Body.String() {
		t.Errorf("%s gets %d %s, an unknown one gets %d %s", who, got.Code, got.Body.String(), want.Code, want.Body.String())
	}
}
