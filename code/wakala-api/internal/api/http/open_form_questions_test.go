package http

import (
	"net/http"
	"testing"
)

func TestOpenFormQuestions_ASlotIsAddedAndAnotherRetiredOverHTTP(t *testing.T) {
	w := newSetPageWorld(t)
	rec := w.call(t, "POST", w.path("set-pages"), w.setBody("group", w.groupID), w.owner)
	if rec.Code != http.StatusCreated {
		t.Fatalf("set page: %d %s", rec.Code, rec.Body.String())
	}
	formID, _ := decodeObject(t, rec)["form_id"].(string)
	list := w.path("forms/" + formID + "/questions")
	before := decodeObjects(t, w.call(t, "GET", list, nil, w.owner))

	slot := map[string]any{"prompt": "Question 3", "answer_type": "photo", "required": true}
	if rec := w.call(t, "POST", list, slot, w.owner); rec.Code != http.StatusCreated {
		t.Fatalf("add to an open form: %d %s", rec.Code, rec.Body.String())
	}
	retired := before[1]["id"].(string)
	if rec := w.call(t, "DELETE", list+"/"+retired, nil, w.owner); rec.Code != http.StatusNoContent {
		t.Fatalf("retire: %d %s", rec.Code, rec.Body.String())
	}

	after := decodeObjects(t, w.call(t, "GET", list, nil, w.owner))
	if len(after) != 2 || after[0]["id"] != before[0]["id"] || after[1]["prompt"] != "Question 3" || after[1]["ordinal"] != float64(3) {
		t.Errorf("questions after = %v", after)
	}
}

func TestOpenFormQuestions_ALearnerCanNeitherAddNorRetire(t *testing.T) {
	w := newSetPageWorld(t)
	rec := w.call(t, "POST", w.path("set-pages"), w.setBody("group", w.groupID), w.owner)
	formID, _ := decodeObject(t, rec)["form_id"].(string)
	list := w.path("forms/" + formID + "/questions")
	before := decodeObjects(t, w.call(t, "GET", list, nil, w.owner))

	slot := map[string]any{"prompt": "Question 3", "answer_type": "photo", "required": true}
	if rec := w.call(t, "POST", list, slot, w.learner); rec.Code < 400 {
		t.Errorf("a learner added a question: %d", rec.Code)
	}
	if rec := w.call(t, "DELETE", list+"/"+before[0]["id"].(string), nil, w.learner); rec.Code < 400 {
		t.Errorf("a learner retired a question: %d", rec.Code)
	}
}
