package http

import (
	"context"
	"net/http"
	"testing"

	"github.com/aosanya/mwanachama-backend-actor/models"

	"wakalaserver/internal/guardianship"
)

func (w marksWorld) readMarks(t *testing.T, as *http.Cookie) (int, map[string]map[string]any) {
	t.Helper()
	rec := w.call(t, "GET", w.marksPath(), nil, as)
	if rec.Code != http.StatusOK {
		return rec.Code, nil
	}
	return rec.Code, marksOf(t, decodeObject(t, rec))
}

func (w marksWorld) responsibleAdult(t *testing.T, accepted bool) *http.Cookie {
	t.Helper()
	ctx := context.Background()
	id, cookie := w.person(t, "Mrs Wren", w.groupID, false)
	um := w.directory(t)
	d, err := um.CreateDelegation(ctx, w.leaderID, models.DelegationGrant{DelegateID: id, SubjectID: w.memberID, Kind: guardianship.GuardianKind})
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

func TestMarksRead_TheMemberSeesNoMarksUntilTheMentorSaysMarkingIsDone(t *testing.T) {
	w := newMarksWorld(t)
	w.mark(t, w.leader, true, "Well done")
	if code, marks := w.readMarks(t, w.member); code != http.StatusOK || len(marks) != 0 {
		t.Fatalf("before done-marking the member reads %d with %d marks, want 200 with none", code, len(marks))
	}
	w.markDone(t, w.leader)
	if code, marks := w.readMarks(t, w.member); code != http.StatusOK || len(marks) != 2 {
		t.Fatalf("after done-marking the member reads %d with %d marks, want 200 with 2", code, len(marks))
	}
}

func TestMarksRead_TheSendTheMemberReadsCarriesNoMarksUntilDoneMarking(t *testing.T) {
	w := newMarksWorld(t)
	w.mark(t, w.leader, true, "Well done")
	if marks := marksOf(t, decodeObject(t, w.call(t, "GET", w.sendPath(), nil, w.member))); len(marks) != 0 {
		t.Fatalf("the send carries %d marks before done-marking", len(marks))
	}
	w.markDone(t, w.leader)
	if marks := marksOf(t, decodeObject(t, w.call(t, "GET", w.sendPath(), nil, w.member))); len(marks) != 2 {
		t.Fatalf("the send carries %d marks after done-marking, want 2", len(marks))
	}
}

func TestMarksRead_TheResponsibleAdultSeesNoMarksUntilDoneMarking(t *testing.T) {
	w := newMarksWorld(t)
	adult := w.responsibleAdult(t, true)
	w.mark(t, w.leader, true, "Well done")
	if code, marks := w.readMarks(t, adult); code != http.StatusOK || len(marks) != 0 {
		t.Fatalf("before done-marking the responsible adult reads %d with %d marks, want 200 with none", code, len(marks))
	}
	w.markDone(t, w.leader)
	if code, marks := w.readMarks(t, adult); code != http.StatusOK || len(marks) != 2 {
		t.Fatalf("after done-marking the responsible adult reads %d with %d marks, want 200 with 2", code, len(marks))
	}
}

func TestMarksRead_AnAdultWhoHasNotAcceptedIsTurnedAwayAsForUnknownWork(t *testing.T) {
	w := newMarksWorld(t)
	pending := w.responsibleAdult(t, false)
	w.mark(t, w.leader, true, "Well done")
	w.markDone(t, w.leader)
	if code, _ := w.readMarks(t, pending); code != http.StatusNotFound {
		t.Fatalf("a pending responsible adult reads: %d, want 404", code)
	}
}

func TestMarksRead_TheMentorSeesTheMarksInBothStates(t *testing.T) {
	w := newMarksWorld(t)
	w.mark(t, w.leader, true, "Well done")
	if code, marks := w.readMarks(t, w.leader); code != http.StatusOK || len(marks) != 2 {
		t.Fatalf("before done-marking the mentor reads %d with %d marks, want 200 with 2", code, len(marks))
	}
	w.markDone(t, w.leader)
	if code, marks := w.readMarks(t, w.leader); code != http.StatusOK || len(marks) != 2 {
		t.Fatalf("after done-marking the mentor reads %d with %d marks, want 200 with 2", code, len(marks))
	}
}

func TestMarksRead_ALeaderOfAnotherGroupAndTheOwnerAreTurnedAwayAsForUnknownWork(t *testing.T) {
	w := newMarksWorld(t)
	w.mark(t, w.leader, true, "Well done")
	w.markDone(t, w.leader)
	for name, as := range map[string]*http.Cookie{"leader of another group": w.elsewhere, "owner": w.owner} {
		if code, _ := w.readMarks(t, as); code != http.StatusNotFound {
			t.Errorf("%s reads the marks: %d, want 404", name, code)
		}
	}
}

func TestMarksRead_AMarkChangedAfterDoneMarkingShowsChangedAtToTheMember(t *testing.T) {
	w := newMarksWorld(t)
	w.mark(t, w.leader, true, "Well done")
	w.markDone(t, w.leader)
	w.mark(t, w.leader, false, "Look again")
	_, marks := w.readMarks(t, w.member)
	for id, m := range marks {
		if m["changed_at"] == nil || m["changed_at"] == "" {
			t.Errorf("%s shows no changed_at to the member: %v", id, m)
		}
	}
}
