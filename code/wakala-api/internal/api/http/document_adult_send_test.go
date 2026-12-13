package http

import (
	"context"
	"net/http"
	"testing"

	"github.com/aosanya/mwanachama-backend-actor/models"

	"wakalaserver/internal/guardianship"
)

func (w deliveryWorld) guardian(t *testing.T, accepted bool) *http.Cookie {
	t.Helper()
	ctx := context.Background()
	id, cookie := w.person(t, "Mrs Wren", w.otherGroup, false, false)
	um := w.directory(t)
	d, err := um.CreateDelegation(ctx, w.teacherID, models.DelegationGrant{DelegateID: id, SubjectID: w.learnerID, Kind: guardianship.GuardianKind})
	if err != nil {
		t.Fatalf("CreateDelegation: %v", err)
	}
	if accepted {
		if _, err := um.AcceptDelegation(ctx, d.ID, id); err != nil {
			t.Fatalf("AcceptDelegation: %v", err)
		}
	}
	return cookie
}

func (w deliveryWorld) openedCopy(t *testing.T) string {
	t.Helper()
	w.assign(t, "asg-1", "ex-1", w.groupID, "group")
	at := w.copyAt("asg-1", w.learnerID)
	w.expect(t, http.StatusOK, "PUT", at+"?create_only=true", aCopy(map[string]any{"opened_at": "2026-12-13T09:00:00Z"}), w.learner)
	return at
}

func aPhotoSend(id, at, file string) map[string]any {
	return map[string]any{"id": id, "at": at, "pages": []any{map[string]any{"index": 0, "file_id": file}}}
}

func photoBody(sent string, sends ...any) map[string]any {
	return aCopy(map[string]any{
		"opened_at": "2030-01-01T00:00:00Z", "touched_at": "2030-01-01T00:00:00Z", "sent_at": sent,
		"pages": []any{map[string]any{"index": 0, "file_id": "f-new"}}, "sends": sends,
	})
}

func TestAdultSend_ATeacherOrTheOwnerAddsASendAndNeverMovesOpenedOrTouched(t *testing.T) {
	w := newDeliveryWorld(t)
	at := w.openedCopy(t)
	before := docOf(t, w.expect(t, http.StatusOK, "GET", at, nil, w.teacher))

	sent := docOf(t, w.expect(t, http.StatusOK, "PUT", at, photoBody("2026-12-13T10:00:00Z", aPhotoSend("s1", "2026-12-13T10:00:00Z", "f-new")), w.teacher))
	if sent["sent_at"] != "2026-12-13T10:00:00Z" || len(sent["sends"].([]any)) != 1 || len(sent["pages"].([]any)) != 1 {
		t.Fatalf("the teacher's send did not land: %v", sent)
	}
	if sent["opened_at"] != "2026-12-13T09:00:00Z" || sent["touched_at"] != before["touched_at"] {
		t.Fatalf("the teacher's send moved opened_at or touched_at: %v", sent)
	}
	again := docOf(t, w.expect(t, http.StatusOK, "PUT", at, photoBody("2026-12-13T11:00:00Z", aPhotoSend("s1", "2026-12-13T10:00:00Z", "f-other"), aPhotoSend("s2", "2026-12-13T11:00:00Z", "f-two")), w.owner))
	sends := again["sends"].([]any)
	first := sends[0].(map[string]any)["pages"].([]any)[0].(map[string]any)["file_id"]
	if len(sends) != 2 || first != "f-new" || again["sent_at"] != "2026-12-13T11:00:00Z" {
		t.Fatalf("the second send rewrote the first or lost itself: %v", again)
	}
	back := docOf(t, w.expect(t, http.StatusOK, "PUT", at, photoBody("2026-12-01T00:00:00Z", sends...), w.teacher))
	if back["sent_at"] != "2026-12-13T11:00:00Z" {
		t.Fatalf("sent_at moved back: %v", back["sent_at"])
	}
}

func TestAdultSend_TheMarksOfTheFirstSendMoveIntoItsEntryWhenASecondSendIsAdded(t *testing.T) {
	w := newDeliveryWorld(t)
	at := w.openedCopy(t)
	w.expect(t, http.StatusOK, "PUT", at, aSentCopy(map[string]any{"marks": theMarks, "marked_at": "2026-12-13T11:00:00Z"}), w.teacher)

	first := aPhotoSend("s1", "2026-12-13T10:00:00Z", "f1")
	first["marks"], first["marked_at"] = theMarks, "2026-12-13T11:00:00Z"
	moved := docOf(t, w.expect(t, http.StatusOK, "PUT", at, photoBody("2026-12-13T12:00:00Z", first, aPhotoSend("s2", "2026-12-13T12:00:00Z", "f2")), w.teacher))
	sends := moved["sends"].([]any)
	if len(sends) != 2 || sends[0].(map[string]any)["marks"] == nil || sends[1].(map[string]any)["marks"] != nil {
		t.Fatalf("the marks did not stay with the first send: %v", moved)
	}
	if moved["marks"] != nil || moved["marked_at"] != nil {
		t.Fatalf("the first send's marks are also left at the top: %v", moved)
	}
}

func TestAdultSend_AGuardianAddsASendButNeverMarksAndNeverStartsACopy(t *testing.T) {
	w := newDeliveryWorld(t)
	guardian := w.guardian(t, true)
	w.assign(t, "asg-1", "ex-1", w.groupID, "group")
	at := w.copyAt("asg-1", w.learnerID)
	w.expect(t, http.StatusNotFound, "PUT", at+"?create_only=true", aCopy(map[string]any{"opened_at": "2026-12-13T09:00:00Z"}), guardian)
	w.expect(t, http.StatusOK, "PUT", at+"?create_only=true", aCopy(map[string]any{"opened_at": "2026-12-13T09:00:00Z"}), w.learner)

	body := photoBody("2026-12-13T10:00:00Z", aPhotoSend("s1", "2026-12-13T10:00:00Z", "f1"))
	body["doc"].(map[string]any)["marks"], body["doc"].(map[string]any)["marked_at"] = theMarks, "2026-12-13T11:00:00Z"
	sent := docOf(t, w.expect(t, http.StatusOK, "PUT", at, body, guardian))
	if sent["sent_at"] != "2026-12-13T10:00:00Z" || len(sent["sends"].([]any)) != 1 {
		t.Fatalf("the guardian's send did not land: %v", sent)
	}
	if sent["marks"] != nil || sent["marked_at"] != nil || sent["opened_at"] != "2026-12-13T09:00:00Z" {
		t.Fatalf("the guardian wrote marks or moved opened_at: %v", sent)
	}
	forged := aPhotoSend("s2", "2026-12-13T12:00:00Z", "f2")
	forged["marks"], forged["marked_at"] = theMarks, "2026-12-13T12:00:00Z"
	next := docOf(t, w.expect(t, http.StatusOK, "PUT", at, photoBody("2026-12-13T12:00:00Z", aPhotoSend("s1", "2026-12-13T10:00:00Z", "f1"), forged), guardian))
	if next["sends"].([]any)[1].(map[string]any)["marks"] != nil {
		t.Fatalf("the guardian forged marks inside a send: %v", next)
	}
	if shown := docOf(t, w.expect(t, http.StatusOK, "GET", at, nil, guardian)); shown["sends"] == nil {
		t.Fatalf("the guardian cannot read the copy: %v", shown)
	}
}

func TestAdultSend_StrangersAndUnacceptedGuardiansAreTurnedAway(t *testing.T) {
	w := newDeliveryWorld(t)
	at := w.openedCopy(t)
	body := photoBody("2026-12-13T10:00:00Z", aPhotoSend("s1", "2026-12-13T10:00:00Z", "f1"))
	w.expect(t, http.StatusNotFound, "PUT", at, body, w.guardian(t, false))
	w.expect(t, http.StatusNotFound, "PUT", at, body, w.elsewhere)
	w.expect(t, http.StatusNotFound, "PUT", at, body, w.unpermitted)
	w.expect(t, http.StatusNotFound, "PUT", at, body, w.otherKid)
	w.expect(t, http.StatusNotFound, "GET", at, nil, w.otherKid)
}

func TestAdultSend_AClosedAssignmentTakesNoSendFromAnAdultButStillTakesMarks(t *testing.T) {
	w := newDeliveryWorld(t)
	guardian := w.guardian(t, true)
	at := w.openedCopy(t)
	w.expect(t, http.StatusOK, "PUT", at, aSentCopy(nil), w.learner)
	w.assignClosed(t, "asg-1", w.groupID)

	body := photoBody("2026-12-13T12:00:00Z", aPhotoSend("s1", "2026-12-13T10:00:00Z", "f1"), aPhotoSend("s2", "2026-12-13T12:00:00Z", "f2"))
	w.expect(t, http.StatusConflict, "PUT", at, body, w.teacher)
	w.expect(t, http.StatusConflict, "PUT", at, body, guardian)
	w.expect(t, http.StatusOK, "PUT", at, aSentCopy(map[string]any{"marks": theMarks, "marked_at": "2026-12-13T13:00:00Z"}), w.teacher)
}
