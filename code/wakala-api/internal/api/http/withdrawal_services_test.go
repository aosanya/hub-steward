package http

import (
	"context"
	"net/http"
	"testing"

	"wakalaserver/internal/memberpin"
)

func (w marksWorld) wiredForWithdrawal(t *testing.T) (marksWorld, *memberpin.Store) {
	t.Helper()
	pins, err := memberpin.NewStore(w.db)
	if err != nil {
		t.Fatalf("memberpin.NewStore: %v", err)
	}
	w.deps.WithdrawalServices = NewWithdrawalServices(w.deps.Registry, pins)
	w.handler = NewRouter(w.deps)
	return w, pins
}

func (w marksWorld) rowsHeldFor(t *testing.T, memberID string) (answers, sends int) {
	t.Helper()
	ctx := context.Background()
	forms, err := w.deps.Registry.FormManager(ctx, w.instance)
	if err != nil {
		t.Fatalf("FormManager: %v", err)
	}
	live, err := forms.ListAllAnswers(ctx, w.formID, memberID, "")
	if err != nil {
		t.Fatalf("ListAllAnswers: %v", err)
	}
	hidden, err := forms.ListHiddenAnswers(ctx, memberID)
	if err != nil {
		t.Fatalf("ListHiddenAnswers: %v", err)
	}
	sent, err := forms.ListSubmissionsOfPerson(ctx, memberID, "")
	if err != nil {
		t.Fatalf("ListSubmissionsOfPerson: %v", err)
	}
	hiddenSends, err := forms.ListHiddenSends(ctx, memberID)
	if err != nil {
		t.Fatalf("ListHiddenSends: %v", err)
	}
	return len(live) + len(hidden), len(sent) + len(hiddenSends)
}

func TestWithdrawalServices_AGuardianWithdrawalDeletesTheChildsAnswersAndSends(t *testing.T) {
	w, _ := newMarksWorld(t).wiredForWithdrawal(t)
	guardian := w.guardianOf(t, w.memberID, true)
	if answers, sends := w.rowsHeldFor(t, w.memberID); answers == 0 || sends == 0 {
		t.Fatalf("before the withdrawal the child holds %d answers and %d sends", answers, sends)
	}

	if rec := w.call(t, "POST", w.withdrawalPath(w.memberID), nil, guardian); rec.Code != http.StatusOK {
		t.Fatalf("the guardian withdraws the child: %d %s", rec.Code, rec.Body.String())
	}

	if answers, sends := w.rowsHeldFor(t, w.memberID); answers != 0 || sends != 0 {
		t.Fatalf("after the withdrawal the child still holds %d answers and %d sends", answers, sends)
	}
}

func TestWithdrawalServices_NothingTheEraseNeedsIsLeftUnset(t *testing.T) {
	w, pins := newMarksWorld(t).wiredForWithdrawal(t)

	services, err := withdrawalServicesOf(context.Background(), w.deps.Registry, pins, w.instance)

	if err != nil {
		t.Fatalf("withdrawalServicesOf: %v", err)
	}
	if services.Answers == nil || services.Copies == nil {
		t.Fatalf("a withdrawal would report erased and leave rows behind: answers %v, copies %v", services.Answers, services.Copies)
	}
}

func TestWithdrawalServices_ErasingAPersonByTheActorRouteDeletesTheirAnswersAndSendsToo(t *testing.T) {
	w, _ := newMarksWorld(t).wiredForWithdrawal(t)
	if answers, sends := w.rowsHeldFor(t, w.memberID); answers == 0 || sends == 0 {
		t.Fatalf("before the erase the child holds %d answers and %d sends", answers, sends)
	}
	path := "/instances/" + w.instance + "/actor/actors/" + w.memberID + "/erase"

	if rec := w.call(t, "POST", path, map[string]any{}, w.owner); rec.Code >= 300 {
		t.Fatalf("erase: %d %s", rec.Code, rec.Body.String())
	}

	if answers, sends := w.rowsHeldFor(t, w.memberID); answers != 0 || sends != 0 {
		t.Fatalf("the actor route left %d answers and %d sends behind", answers, sends)
	}
}

func TestWithdrawalServices_ErasingAPersonRefusesWhenTheSendsCannotBeReached(t *testing.T) {
	w := newMarksWorld(t)
	path := "/instances/" + w.instance + "/actor/actors/" + w.memberID + "/erase"

	if rec := w.call(t, "POST", path, map[string]any{}, w.owner); rec.Code < 400 {
		t.Fatalf("erase with nothing wired to reach the sends: %d %s", rec.Code, rec.Body.String())
	}

	if answers, sends := w.rowsHeldFor(t, w.memberID); answers == 0 || sends == 0 {
		t.Fatalf("the refused erase left %d answers and %d sends", answers, sends)
	}
}
