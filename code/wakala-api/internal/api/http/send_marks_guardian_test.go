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
	return cookie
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
