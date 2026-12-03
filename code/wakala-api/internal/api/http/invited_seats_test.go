package http

import (
	"context"
	"errors"
	"net/http"
	"testing"

	mwanachamaactor "github.com/aosanya/mwanachama-backend-actor"
)

func TestInvitedSeats_AddListsTheInvitedSeatWithEmailAsName(t *testing.T) {
	tw := newInvitedSeatWorld(t, true)
	code, body := tw.add(t, tw.groupID, helperEmail, tw.walk.owner)
	if code != http.StatusAccepted {
		t.Fatalf("invite seat: %d %v, want 202", code, body)
	}
	if body["id"] == "" || body["email"] != helperEmail || body["state"] != "invited" {
		t.Fatalf("add answer: %v", body)
	}
	rows := tw.list(t, tw.groupID, tw.walk.owner)
	if len(rows) != 1 || rows[0]["id"] != body["id"] || rows[0]["name"] != helperEmail || rows[0]["state"] != "invited" || rows[0]["linked_seat_count"] != float64(0) {
		t.Fatalf("list: %v", rows)
	}
	if len(tw.list(t, tw.otherID, tw.walk.owner)) != 0 {
		t.Fatalf("a seat invited to one group is listed in another")
	}
}

func TestInvitedSeats_AcceptGrantsTheSeatAndListsItActive(t *testing.T) {
	tw := newInvitedSeatWorld(t, true)
	_, added := tw.add(t, tw.groupID, helperEmail, tw.walk.owner)
	invited := tw.walk.cookieFor(t, "invited-"+helperEmail)
	code, body := tw.accept(t, added["id"].(string), invited)
	if code != http.StatusOK || body["id"] != "invited-"+helperEmail || body["state"] != "active" {
		t.Fatalf("accept: %d %v", code, body)
	}
	if !tw.holdsSeat(t, "invited-"+helperEmail) {
		t.Fatalf("the invited person does not hold the seat in the group")
	}
	rows := tw.list(t, tw.groupID, tw.walk.owner)
	if len(rows) != 1 || rows[0]["id"] != "invited-"+helperEmail || rows[0]["state"] != "active" || rows[0]["linked_seat_count"] != float64(0) {
		t.Fatalf("list after accept: %v", rows)
	}
}

func TestInvitedSeats_AddingAnAddressThatHoldsTheSeatAnswers409(t *testing.T) {
	tw := newInvitedSeatWorld(t, true)
	_, added := tw.add(t, tw.groupID, helperEmail, tw.walk.owner)
	tw.accept(t, added["id"].(string), tw.walk.cookieFor(t, "invited-"+helperEmail))
	if code, body := tw.add(t, tw.groupID, helperEmail, tw.walk.owner); code != http.StatusConflict {
		t.Fatalf("second add: %d %v, want 409", code, body)
	}
}

func TestInvitedSeats_AcceptByAnotherPersonIsRefusedAndGrantsNothing(t *testing.T) {
	tw := newInvitedSeatWorld(t, true)
	_, added := tw.add(t, tw.groupID, helperEmail, tw.walk.owner)
	stranger := tw.walk.cookieFor(t, "invited-stranger@example.test")
	if code, _ := tw.accept(t, added["id"].(string), stranger); code != http.StatusNotFound {
		t.Fatalf("accept by another person: %d, want 404", code)
	}
	if tw.holdsSeat(t, "invited-"+helperEmail) {
		t.Fatalf("the seat was granted without the invited person accepting")
	}
}

func TestInvitedSeats_AcceptingTwiceAnswers409(t *testing.T) {
	tw := newInvitedSeatWorld(t, true)
	_, added := tw.add(t, tw.groupID, helperEmail, tw.walk.owner)
	invited := tw.walk.cookieFor(t, "invited-"+helperEmail)
	tw.accept(t, added["id"].(string), invited)
	if code, _ := tw.accept(t, added["id"].(string), invited); code != http.StatusConflict {
		t.Fatalf("second accept: %d, want 409", code)
	}
}

func TestInvitedSeats_AcceptingAnUnknownInvitationAnswers404(t *testing.T) {
	tw := newInvitedSeatWorld(t, true)
	if code, _ := tw.accept(t, "no-such-invitation", tw.walk.cookieFor(t, "invited-"+helperEmail)); code != http.StatusNotFound {
		t.Fatalf("accept unknown: %d, want 404", code)
	}
}

func TestInvitedSeats_AgencyNamingNoKindRefusesTheAdd(t *testing.T) {
	tw := newInvitedSeatWorld(t, false)
	if code, body := tw.add(t, tw.groupID, helperEmail, tw.walk.owner); code != http.StatusUnprocessableEntity {
		t.Fatalf("add with no kind named: %d %v, want 422", code, body)
	}
}

func TestInvitedSeats_BadAddressAndUnknownGroupAreRefused(t *testing.T) {
	tw := newInvitedSeatWorld(t, true)
	if code, _ := tw.add(t, tw.groupID, "not-an-address", tw.walk.owner); code != http.StatusBadRequest {
		t.Fatalf("bad address: %d, want 400", code)
	}
	if code, _ := tw.add(t, "no-such-group", helperEmail, tw.walk.owner); code != http.StatusNotFound {
		t.Fatalf("unknown group: %d, want 404", code)
	}
}

func TestInvitedSeats_LeaderOfAnotherGroupIsRefused(t *testing.T) {
	tw := newInvitedSeatWorld(t, true)
	w := tw.walk
	perms := map[string][]string{"role-clerk": {"member.invite"}}
	w.deps.rolePermissionsOverride = func(_ context.Context, roleID string) ([]string, error) {
		p, ok := perms[roleID]
		if !ok {
			return nil, errors.New("unknown role")
		}
		return p, nil
	}
	w.handler = NewRouter(w.deps)
	clerk := w.cookieFor(t, "agent-clerk")
	if rec := w.call(t, "POST", tw.path+"/agents", map[string]any{"user_id": "agent-clerk"}, w.owner); rec.Code != http.StatusCreated {
		t.Fatalf("owner adds agent: %d %s", rec.Code, rec.Body.String())
	}
	w.seatAs(t, "agent-clerk", "role-clerk")
	clerkActor, err := tw.um.EnsureActor(context.Background(), "agent-clerk")
	if err != nil {
		t.Fatalf("EnsureActor: %v", err)
	}
	leaderKind, err := tw.um.CreateRoleKind(context.Background(), mwanachamaactor.RoleKind{Name: "Circle lead", LeadsGroup: true})
	if err != nil {
		t.Fatalf("CreateRoleKind: %v", err)
	}
	if _, err := tw.um.SetRoleKindLeadsGroup(context.Background(), leaderKind.ID, true); err != nil {
		t.Fatalf("SetRoleKindLeadsGroup: %v", err)
	}
	if _, err := tw.um.GrantRole(context.Background(), mwanachamaactor.ActorRoleAssignment{ActorID: clerkActor.ID, GroupID: tw.groupID, KindID: leaderKind.ID}); err != nil {
		t.Fatalf("GrantRole: %v", err)
	}
	if code, body := tw.add(t, tw.otherID, "refused@example.test", clerk); code != http.StatusForbidden {
		t.Fatalf("leader of another group inviting a seat: %d %v, want 403", code, body)
	}
	if rec := w.call(t, "GET", tw.path+"/groups/"+tw.otherID+"/invited-seats", nil, clerk); rec.Code != http.StatusForbidden {
		t.Fatalf("leader of another group listing invited seats: %d, want 403", rec.Code)
	}
	if code, body := tw.add(t, tw.groupID, "led@example.test", clerk); code != http.StatusAccepted {
		t.Fatalf("leader inviting a seat to their own group: %d %v, want 202", code, body)
	}
}
