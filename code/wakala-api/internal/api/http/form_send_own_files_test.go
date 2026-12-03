package http

import (
	"net/http"
	"testing"
)

type photoSendWorld struct {
	marksWorld
	photoForm     string
	photoQuestion string
}

func newPhotoSendWorld(t *testing.T) photoSendWorld {
	t.Helper()
	w := photoSendWorld{marksWorld: newMarksWorld(t)}
	form := w.created(t, w.forms, w.formBody(nil))
	w.photoForm, _ = form["id"].(string)
	q := w.created(t, w.forms+"/"+w.photoForm+"/questions", map[string]any{"prompt": "Your page", "answer_type": "photo"})
	w.photoQuestion, _ = q["question"].(map[string]any)["id"].(string)
	w.created(t, w.forms+"/"+w.photoForm+"/targets", map[string]any{"chapter_id": w.groupID})
	if rec := w.call(t, "POST", w.forms+"/"+w.photoForm+"/publish", map[string]any{}, w.owner); rec.Code != http.StatusOK {
		t.Fatalf("publish: %d %s", rec.Code, rec.Body.String())
	}
	return w
}

func (w photoSendWorld) pictureOf(t *testing.T, cookie *http.Cookie) string {
	t.Helper()
	w.people = map[string]*http.Cookie{"uploader": cookie}
	id, _ := uploadAs(t, w.stepRunWalk, "uploader", "kind=photo", smallJPEG(t))["file_id"].(string)
	return id
}

func (w photoSendWorld) photoAnswers(field string, ids ...string) map[string]any {
	return map[string]any{"answers": []map[string]any{{"question_id": w.photoQuestion, field: ids}}}
}

func (w photoSendWorld) sendPath() string { return w.forms + "/" + w.photoForm + "/answers" }

func (w photoSendWorld) filePath() string {
	return w.forms + "/" + w.photoForm + "/submissions/" + w.memberID + "/answers"
}

func TestSendOwnFiles_AnotherPersonsFileAndAnUnknownOneAreRefusedAlike(t *testing.T) {
	w := newPhotoSendWorld(t)
	own := w.pictureOf(t, w.member)
	theirs := w.pictureOf(t, w.leader)

	other := w.call(t, "POST", w.sendPath(), w.photoAnswers("file_ids", own, theirs), w.member)
	unknown := w.call(t, "POST", w.sendPath(), w.photoAnswers("file_ids", own, "no-such-file"), w.member)
	if other.Code != http.StatusBadRequest {
		t.Fatalf("another person's file: %d %s, want 400", other.Code, other.Body.String())
	}
	if unknown.Code != other.Code || unknown.Body.String() != other.Body.String() {
		t.Fatalf("unknown file answered %d %s, another person's %d %s", unknown.Code, unknown.Body.String(), other.Code, other.Body.String())
	}
	if rec := w.call(t, "POST", w.sendPath(), w.photoAnswers("file_ids", own), w.member); rec.Code >= 300 {
		t.Fatalf("the member's own file: %d %s", rec.Code, rec.Body.String())
	}
}

func TestSendOwnFiles_AFiledSendTakesTheFilersAndThePersonsFilesAndNobodyElses(t *testing.T) {
	w := newPhotoSendWorld(t)
	clerks := w.pictureOf(t, w.owner)
	persons := w.pictureOf(t, w.member)
	strangers := w.pictureOf(t, w.leader)

	if rec := w.call(t, "POST", w.filePath(), w.photoAnswers("file_ids", strangers), w.owner); rec.Code != http.StatusBadRequest {
		t.Fatalf("filing a stranger's file: %d %s, want 400", rec.Code, rec.Body.String())
	}
	if rec := w.call(t, "POST", w.filePath(), w.photoAnswers("file_ids", clerks, persons), w.owner); rec.Code >= 300 {
		t.Fatalf("filing the filer's and the person's files: %d %s", rec.Code, rec.Body.String())
	}
	if rec := w.call(t, "POST", w.sendPath(), w.photoAnswers("file_ids", clerks, persons), w.member); rec.Code >= 300 {
		t.Fatalf("the person sends again what was filed for them: %d %s", rec.Code, rec.Body.String())
	}
}
