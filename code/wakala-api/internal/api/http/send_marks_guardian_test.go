package http

import (
	"context"
	"net/http"
	"testing"

	actormodels "github.com/aosanya/mwanachama-backend-actor/models"

	"wakalaserver/internal/guardianship"
)

func (w marksWorld) guardianOf(t *testing.T, childID string, accepted bool) *http.Cookie {
	t.Helper()
	_, cookie := w.guardianWithID(t, childID, accepted)
	return cookie
}

func (w marksWorld) guardianIDOf(t *testing.T, childID string, accepted bool) string {
	t.Helper()
	id, _ := w.guardianWithID(t, childID, accepted)
	return id
}

func (w marksWorld) guardianWithID(t *testing.T, childID string, accepted bool) (string, *http.Cookie) {
	t.Helper()
	ctx := context.Background()
	id, cookie := w.person(t, "Guardian of "+childID, w.groupID, false)
	delegation, err := w.directory(t).CreateDelegation(ctx, w.leaderID, actormodels.DelegationGrant{DelegateID: id, SubjectID: childID, Kind: guardianship.GuardianKind})
	if err != nil {
		t.Fatalf("CreateDelegation: %v", err)
	}
	if accepted {
		if _, err := w.directory(t).AcceptDelegation(ctx, delegation.ID, id); err != nil {
			t.Fatalf("AcceptDelegation: %v", err)
		}
	}
	return id, cookie
}

func TestSendMarks_AnAcceptedGuardianReadsTheChildsWorkButCannotMarkIt(t *testing.T) {
	w := newMarksWorld(t)
	guardian := w.guardianOf(t, w.memberID, true)
	if code := w.call(t, "GET", w.toMarkPath(), nil, guardian).Code; code != http.StatusOK {
		t.Fatalf("the guardian reads the child's work: %d, want 200", code)
	}
	if code := w.mark(t, guardian, true, "Well done"); code != http.StatusForbidden {
		t.Fatalf("the guardian marks the child's work: %d, want 403", code)
	}
}

func TestSendMarks_AGuardianWhoHasNotAcceptedCannotReadTheWork(t *testing.T) {
	w := newMarksWorld(t)
	guardian := w.guardianOf(t, w.memberID, false)
	if code := w.call(t, "GET", w.toMarkPath(), nil, guardian).Code; code != http.StatusForbidden {
		t.Fatalf("a pending guardian reads the work: %d, want 403", code)
	}
}

func TestSendMarks_AGuardianOfAnotherChildCannotReadTheWork(t *testing.T) {
	w := newMarksWorld(t)
	guardian := w.guardianOf(t, w.leaderID, true)
	if code := w.call(t, "GET", w.toMarkPath(), nil, guardian).Code; code != http.StatusForbidden {
		t.Fatalf("a guardian of another child reads the work: %d, want 403", code)
	}
}

func TestSendMarks_AGuardianSeesNoMarksOnTheWorkUntilMarkingIsDone(t *testing.T) {
	w := newMarksWorld(t)
	guardian := w.guardianOf(t, w.memberID, true)
	if code := w.mark(t, w.leader, true, "ok"); code != http.StatusOK {
		t.Fatalf("the mentor marks: %d", code)
	}
	if markedCriteria(t, w, w.leader)[w.criteria[0]] == nil {
		t.Fatal("the mentor does not see the mark")
	}
	if got := markedCriteria(t, w, guardian); got[w.criteria[0]] != nil {
		t.Fatalf("the guardian sees marks before marking is done: %v", got)
	}
	if code := w.markDone(t, w.leader); code != http.StatusOK {
		t.Fatalf("done-marking: %d", code)
	}
	if markedCriteria(t, w, guardian)[w.criteria[0]] == nil {
		t.Fatal("the guardian does not see the mark after marking is done")
	}
}
