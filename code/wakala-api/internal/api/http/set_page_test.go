package http

import (
	"net/http"
	"testing"
)

func TestSetTargets_ListGroupsFirstThenTheLearnersOfAGroupTheCallerLeads(t *testing.T) {
	w := newSetPageWorld(t)
	rows := w.targets(t, w.teacher)
	kinds := []string{}
	for _, row := range rows {
		kinds = append(kinds, row["kind"].(string))
	}
	seenPerson := false
	for _, kind := range kinds {
		if kind == "person" {
			seenPerson = true
		}
		if kind == "group" && seenPerson {
			t.Fatalf("a group is listed after a learner: %v", kinds)
		}
	}
	names := map[string]string{}
	for _, row := range rows {
		names[row["id"].(string)] = row["name"].(string)
	}
	if names[w.groupID] != "Maths circle" || names[w.otherGroup] != "Reading circle" {
		t.Errorf("groups missing in %v", rows)
	}
	if names[w.learnerID] != "Wren" || names[w.sibling] != "Ada" {
		t.Errorf("learners missing in %v", rows)
	}
	if _, listed := names[w.teacherID]; listed {
		t.Errorf("the caller is listed as a learner in %v", rows)
	}
}

func TestSetTargets_ALeaderOfAnotherGroupAndTheOwnerSeeNoLearnerOfThisGroup(t *testing.T) {
	w := newSetPageWorld(t)
	for name, as := range map[string]*http.Cookie{"owner": w.owner, "leader elsewhere": w.elsewhere} {
		for _, row := range w.targets(t, as) {
			if row["id"] == w.learnerID {
				t.Errorf("%s sees the learner: %v", name, row)
			}
		}
	}
}

func TestSetTargets_AreRefusedAsMissingWithoutTheAimPermission(t *testing.T) {
	w := newSetPageWorld(t)
	for name, as := range map[string]*http.Cookie{"leader without permission": w.unpermitted, "learner": w.learner} {
		if rec := w.call(t, "GET", w.path("set-targets"), nil, as); rec.Code != http.StatusNotFound {
			t.Errorf("%s: %d %s, want 404", name, rec.Code, rec.Body.String())
		}
	}
}

func TestSetPage_ACallCreatesAimsAndPublishesAPageForAGroup(t *testing.T) {
	w := newSetPageWorld(t)
	rec := w.call(t, "POST", w.path("set-pages"), w.setBody("group", w.groupID), w.owner)
	if rec.Code != http.StatusCreated {
		t.Fatalf("set page: %d %s", rec.Code, rec.Body.String())
	}
	formID, _ := decodeObject(t, rec)["form_id"].(string)
	if formID == "" {
		t.Fatalf("no form id in %s", rec.Body.String())
	}
	form := decodeObject(t, w.call(t, "GET", w.path("forms/"+formID), nil, w.owner))
	if form["status"] != "open" || form["title"] != "Sums for the week" {
		t.Errorf("form %v", form)
	}
	aims := decodeObjects(t, w.call(t, "GET", w.path("forms/"+formID+"/targets"), nil, w.owner))
	if len(aims) != 1 || aims[0]["chapter_id"] != w.groupID {
		t.Errorf("aims %v", aims)
	}
	questions := decodeObjects(t, w.call(t, "GET", w.path("forms/"+formID+"/questions"), nil, w.owner))
	if len(questions) != 2 || questions[0]["prompt"] != "7 + 5" || questions[0]["helper"] != "add-1" {
		t.Errorf("questions %v", questions)
	}
	if !w.myWork(t, w.learner)[formID] {
		t.Errorf("a learner of the group does not find the page in their work")
	}
}

func TestSetPage_ATeacherOfTheLearnersGroupAimsAtOneLearnerAndOnlyThatLearnerFindsIt(t *testing.T) {
	w := newSetPageWorld(t)
	rec := w.call(t, "POST", w.path("set-pages"), w.setBody("person", w.learnerID), w.teacher)
	if rec.Code != http.StatusCreated {
		t.Fatalf("set page: %d %s", rec.Code, rec.Body.String())
	}
	formID, _ := decodeObject(t, rec)["form_id"].(string)
	aims := decodeObjects(t, w.call(t, "GET", w.path("forms/"+formID+"/targets"), nil, w.owner))
	if len(aims) != 1 || aims[0]["person_id"] != w.learnerID || aims[0]["chapter_id"] != "" {
		t.Errorf("aims %v", aims)
	}
	if !w.myWork(t, w.learner)[formID] {
		t.Errorf("the learner does not find the page in their work")
	}
	questions := decodeObjects(t, w.call(t, "GET", w.path("forms/"+formID+"/questions"), nil, w.owner))
	answer := map[string]any{"answers": []map[string]any{{"question_id": questions[0]["id"], "value_text": "12"}, {"question_id": questions[1]["id"], "value_text": "5"}}}
	if rec := w.call(t, "POST", w.path("forms/"+formID+"/answers"), answer, w.learner); rec.Code >= 300 {
		t.Errorf("the learner sends: %d %s", rec.Code, rec.Body.String())
	}
	siblingWork := w.call(t, "GET", w.path("my-work"), nil, w.cookieFor(t, w.sibling))
	if siblingWork.Code == http.StatusOK && w.myWork(t, w.cookieFor(t, w.sibling))[formID] {
		t.Errorf("another learner of the group finds a page set to one learner")
	}
}

func TestSetPage_OnlyAPermittedLeaderOfTheLearnersGroupMayAimAtOneLearner(t *testing.T) {
	w := newSetPageWorld(t)
	before := w.formsHeld(t)
	for name, as := range map[string]*http.Cookie{
		"owner who leads no group":  w.owner,
		"leader without permission": w.unpermitted,
		"leader of another group":   w.elsewhere,
		"the learner":               w.learner,
	} {
		if rec := w.call(t, "POST", w.path("set-pages"), w.setBody("person", w.learnerID), as); rec.Code != http.StatusNotFound {
			t.Errorf("%s: %d %s, want 404", name, rec.Code, rec.Body.String())
		}
	}
	if rec := w.call(t, "POST", w.path("set-pages"), w.setBody("person", "no-such-learner"), w.teacher); rec.Code != http.StatusNotFound {
		t.Errorf("unknown learner: %d %s, want 404", rec.Code, rec.Body.String())
	}
	if rec := w.call(t, "POST", w.path("set-pages"), w.setBody("group", w.groupID), w.unpermitted); rec.Code != http.StatusNotFound {
		t.Errorf("group aim without permission: %d %s, want 404", rec.Code, rec.Body.String())
	}
	if after := w.formsHeld(t); after != before {
		t.Errorf("a refused call left %d forms behind", after-before)
	}
}

func TestSetPage_ABadPageLeavesNoFormBehind(t *testing.T) {
	w := newSetPageWorld(t)
	before := w.formsHeld(t)
	noQuestions := w.setBody("group", w.groupID)
	noQuestions["page"] = map[string]any{"title": "Empty", "questions": []map[string]any{}}
	noTitle := w.setBody("group", w.groupID)
	noTitle["page"] = map[string]any{"title": "", "questions": []map[string]any{{"prompt": "1 + 1"}}}
	for name, body := range map[string]map[string]any{
		"no questions": noQuestions, "no title": noTitle, "unknown kind": w.setBody("adult", w.groupID),
		"unknown group": w.setBody("group", "no-such-group"),
	} {
		rec := w.call(t, "POST", w.path("set-pages"), body, w.owner)
		if rec.Code != http.StatusBadRequest && rec.Code != http.StatusNotFound {
			t.Errorf("%s: %d %s, want 400 or 404", name, rec.Code, rec.Body.String())
		}
	}
	if after := w.formsHeld(t); after != before {
		t.Errorf("bad pages left %d forms behind", after-before)
	}
}
