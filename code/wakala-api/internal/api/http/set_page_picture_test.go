package http

import (
	"net/http"
	"testing"
)

func (w setPageWorld) photoPageBody() map[string]any {
	required := true
	return map[string]any{"kind": "group", "target_id": w.groupID, "page": map[string]any{
		"title": "Write the sum",
		"questions": []map[string]any{
			{"prompt": "7 + 5", "answer_type": "photo", "required": &required},
		},
	}}
}

func (w setPageWorld) canvasPictureOf(t *testing.T, as *http.Cookie) string {
	t.Helper()
	w.people["picture-sender"] = as
	id, _ := uploadAs(t, w.stepRunWalk, "picture-sender", "kind=canvas", smallJPEG(t))["file_id"].(string)
	return id
}

func TestSetPagePicture_ASendOfOnePictureAndNoNumberIsAcceptedAndReadBackToMark(t *testing.T) {
	w := newSetPageWorld(t)
	rec := w.call(t, "POST", w.path("set-pages"), w.photoPageBody(), w.teacher)
	if rec.Code != http.StatusCreated {
		t.Fatalf("set page: %d %s", rec.Code, rec.Body.String())
	}
	formID, _ := decodeObject(t, rec)["form_id"].(string)
	questions := decodeObjects(t, w.call(t, "GET", w.path("forms/"+formID+"/questions"), nil, w.owner))
	if len(questions) != 1 || questions[0]["answer_type"] != "photo" || questions[0]["required"] != true {
		t.Fatalf("questions %v", questions)
	}
	questionID, _ := questions[0]["id"].(string)

	pictureID := w.canvasPictureOf(t, w.learner)
	send := map[string]any{"answers": []map[string]any{{"question_id": questionID, "file_ids": []string{pictureID}}}}
	if rec := w.call(t, "POST", w.path("forms/"+formID+"/answers"), send, w.learner); rec.Code >= 300 {
		t.Fatalf("send of a picture with no value_number: %d %s", rec.Code, rec.Body.String())
	}

	sendID := ""
	for _, row := range decodeObjects(t, w.call(t, "GET", w.path("forms/"+formID+"/submissions"), nil, w.owner)) {
		if row["member_id"] == w.learnerID {
			sendID, _ = row["id"].(string)
		}
	}
	if sendID == "" {
		t.Fatalf("the learner's send is not listed")
	}
	toMark := w.path("forms/" + formID + "/sends/" + sendID + "/to-mark?member_id=" + w.learnerID)
	read := w.call(t, "GET", toMark, nil, w.teacher)
	if read.Code != http.StatusOK {
		t.Fatalf("to-mark read: %d %s", read.Code, read.Body.String())
	}
	criteria, _ := decodeObject(t, read)["criteria"].([]any)
	if len(criteria) != 1 {
		t.Fatalf("criteria %v", criteria)
	}
	criterion, _ := criteria[0].(map[string]any)
	if criterion["typed_answer"] != "" {
		t.Errorf("typed_answer = %v, want empty", criterion["typed_answer"])
	}
	files, _ := criterion["working_file_ids"].([]any)
	if len(files) != 1 || files[0] != pictureID {
		t.Errorf("working_file_ids = %v, want [%s]", files, pictureID)
	}
}

func TestSetPagePicture_AChildSignedInByMemberPinUploadsACanvasPicture(t *testing.T) {
	c := memberWorldOf(t)
	_, code := c.addMember(t, c.leader, c.groupID, "Amina", "4821")
	signed := c.signIn(code, "4821", "192.0.2.71")
	if signed.Code != http.StatusCreated || len(signed.Result().Cookies()) == 0 {
		t.Fatalf("sign in: %d %s", signed.Code, signed.Body.String())
	}
	c.walk.people["child"] = signed.Result().Cookies()[0]
	rec := postBytes(c.walk, "/instances/"+c.walk.instance+"/pictures?kind=canvas", smallJPEG(t), "child")
	if rec.Code != http.StatusCreated {
		t.Fatalf("a PIN session uploads a canvas picture: %d %s", rec.Code, rec.Body.String())
	}
	if id, _ := decodeObject(t, rec)["file_id"].(string); id == "" {
		t.Fatalf("no file id in %s", rec.Body.String())
	}
}
