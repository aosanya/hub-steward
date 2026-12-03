package http

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	catalog "github.com/aosanya/mwanachama-backend-catalog"

	"wakalaserver/internal/agencies"
)

func (w marksWorld) pictureBy(t *testing.T, as *http.Cookie) string {
	t.Helper()
	req := httptest.NewRequest("POST", "/instances/"+w.instance+"/pictures?kind=canvas", bytes.NewReader(smallJPEG(t)))
	req.AddCookie(as)
	rec := httptest.NewRecorder()
	w.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
	}
	id, _ := decodeObject(t, rec)["file_id"].(string)
	return id
}

func (w marksWorld) pictureBody(pictureID string) map[string]any {
	body := w.marksBody(true, "ok")
	body["marks"].([]map[string]any)[1]["evidence_file_id"] = pictureID
	return body
}

func TestSendMarks_AMarkKeepsTheMarkersPictureIdInTheMarkAndInTheHistory(t *testing.T) {
	w := newMarksWorld(t)
	id := w.pictureBy(t, w.leader)
	if rec := w.call(t, "PUT", w.marksPath(), w.pictureBody(id), w.leader); rec.Code != http.StatusOK {
		t.Fatalf("mark with a picture: %d %s", rec.Code, rec.Body.String())
	}
	toMark := decodeObject(t, w.call(t, "GET", w.toMarkPath(), nil, w.leader))["criteria"].([]any)
	if got := toMark[1].(map[string]any)["mark"].(map[string]any)["evidence_file_id"]; got != id {
		t.Fatalf("mark read back evidence_file_id = %v, want %s", got, id)
	}
	if got := toMark[0].(map[string]any)["mark"].(map[string]any)["evidence_file_id"]; got != nil {
		t.Fatalf("a mark with no picture shows %v", got)
	}
	cm := w.marksCatalog(t)
	history, err := cm.ListRecords(t.Context(), "mark_history", "")
	if err != nil || len(history) != len(w.criteria) {
		t.Fatalf("history = %d (%v)", len(history), err)
	}
	withPicture := 0
	for _, r := range history {
		if strings.Contains(r.Doc, `"evidence_file_id":"`+id+`"`) {
			withPicture++
		}
	}
	if withPicture != 1 {
		t.Fatalf("history rows carrying the picture id = %d, want 1", withPicture)
	}
}

func TestSendMarks_APictureAnotherMemberMadeCannotBeNamedOnAMark(t *testing.T) {
	w := newMarksWorld(t)
	theirs := w.pictureBy(t, w.member)
	if code := w.call(t, "PUT", w.marksPath(), w.pictureBody(theirs), w.leader).Code; code != http.StatusNotFound {
		t.Fatalf("naming the member's own picture: %d, want 404", code)
	}
	if code := w.call(t, "PUT", w.marksPath(), w.pictureBody("no-such-file"), w.leader).Code; code != http.StatusNotFound {
		t.Fatalf("naming a missing file: %d, want 404", code)
	}
	waiting := decodeObject(t, w.call(t, "GET", w.toMarkListPath(), nil, w.leader))["items"].([]any)
	if len(waiting) != 1 {
		t.Fatalf("a refused mark kept something: %v", waiting)
	}
}

func TestSendMarks_ALargeCommentIsNoLongerHeldToAnInlineEvidenceCap(t *testing.T) {
	w := newMarksWorld(t)
	body := w.marksBody(true, strings.Repeat("a", 300*1024))
	if code := w.call(t, "PUT", w.marksPath(), body, w.leader).Code; code != http.StatusOK {
		t.Fatalf("a long comment: %d, want 200", code)
	}
}

func TestSendMarks_TwoSimultaneousMarksEachKeepTheirHistoryRow(t *testing.T) {
	w := newMarksWorld(t)
	_, second := w.otherMentor(t)
	done := make(chan int, 2)
	for _, as := range []*http.Cookie{w.leader, second} {
		go func(as *http.Cookie) { done <- w.mark(t, as, true, "same time") }(as)
	}
	for range 2 {
		if code := <-done; code != http.StatusOK {
			t.Fatalf("a simultaneous mark: %d", code)
		}
	}
	history, err := w.marksCatalog(t).ListRecords(t.Context(), "mark_history", "")
	if err != nil || len(history) != 2*len(w.criteria) {
		t.Fatalf("history records = %d (%v), want %d", len(history), err, 2*len(w.criteria))
	}
}

func TestSendMarks_TheMemberMustBeNamedToFindTheirWork(t *testing.T) {
	w := newMarksWorld(t)
	path := w.formPath() + "/sends/" + w.sendID + "/to-mark"
	if code := w.call(t, "GET", path, nil, w.leader).Code; code != http.StatusBadRequest {
		t.Fatalf("no member named: %d, want 400", code)
	}
	if code := w.call(t, "GET", path+"?member_id="+w.leaderID, nil, w.leader).Code; code != http.StatusNotFound {
		t.Fatalf("another member named: %d, want 404", code)
	}
}

func (w marksWorld) marksCatalog(t *testing.T) catalog.CatalogManager {
	t.Helper()
	cm, err := w.deps.Registry.CatalogManager(t.Context(), w.instance, agencies.MountFormRecords)
	if err != nil {
		t.Fatalf("CatalogManager: %v", err)
	}
	return cm
}
