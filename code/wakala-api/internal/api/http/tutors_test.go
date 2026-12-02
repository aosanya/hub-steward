package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	mwanachamaactor "github.com/aosanya/mwanachama-backend-actor"

	"wakalaserver/internal/shopauth"
	"wakalaserver/internal/tutorseats"
)

const tutorEmail = "tutor@example.test"

type tutorWorld struct {
	walk    stepRunWalk
	path    string
	groupID string
	otherID string
	kindID  string
	um      mwanachamaactor.UserManager
}

func decodeMaybeObject(raw []byte) map[string]any {
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return out
}

func newTutorWorld(t *testing.T, withKind bool) tutorWorld {
	t.Helper()
	w := newStepRunWalk(t, referralPlan())
	store, err := tutorseats.NewStore(w.db)
	if err != nil {
		t.Fatalf("tutorseats.NewStore: %v", err)
	}
	w.deps.TutorSeats = store
	w.deps.MemberAccounts = &invitedAccounts{}
	w.deps.CatalogAuth = shopauth.Verifier{URL: "http://127.0.0.1:1", AnonKey: "anon"}
	w.deps.MemberOrigins = []string{"http://localhost:5062"}
	w.handler = NewRouter(w.deps)
	path := "/instances/" + w.instance
	group := decodeObject(t, w.call(t, "POST", path+"/actor/groups", map[string]any{"name": "Maths circle"}, w.owner))
	other := decodeObject(t, w.call(t, "POST", path+"/actor/groups", map[string]any{"name": "Other circle"}, w.owner))
	um, err := w.deps.Registry.ActorManager(context.Background(), w.instance)
	if err != nil {
		t.Fatalf("ActorManager: %v", err)
	}
	world := tutorWorld{walk: w, path: path, groupID: group["id"].(string), otherID: other["id"].(string), um: um}
	if withKind {
		kind, err := um.CreateRoleKind(context.Background(), mwanachamaactor.RoleKind{Name: "Tutor"})
		if err != nil {
			t.Fatalf("CreateRoleKind: %v", err)
		}
		world.kindID = kind.ID
	}
	return world
}

func (tw tutorWorld) add(t *testing.T, groupID, email string, as *http.Cookie) (int, map[string]any) {
	t.Helper()
	rec := tw.walk.call(t, "POST", tw.path+"/groups/"+groupID+"/tutors", map[string]any{"email": email}, as)
	return rec.Code, decodeMaybeObject(rec.Body.Bytes())
}

func (tw tutorWorld) list(t *testing.T, groupID string, as *http.Cookie) []map[string]any {
	t.Helper()
	rec := tw.walk.call(t, "GET", tw.path+"/groups/"+groupID+"/tutors", nil, as)
	if rec.Code != http.StatusOK {
		t.Fatalf("list tutors: %d %s", rec.Code, rec.Body.String())
	}
	var rows []map[string]any
	for _, row := range decodeObject(t, rec)["tutors"].([]any) {
		rows = append(rows, row.(map[string]any))
	}
	return rows
}

func (tw tutorWorld) accept(t *testing.T, invitationID string, as *http.Cookie) (int, map[string]any) {
	t.Helper()
	rec := tw.walk.call(t, "POST", tw.path+"/tutor-invitations/"+invitationID+"/accept", nil, as)
	return rec.Code, decodeMaybeObject(rec.Body.Bytes())
}

func (tw tutorWorld) holdsSeat(t *testing.T, actorID string) bool {
	t.Helper()
	seats, err := tw.um.ListRoleAssignmentsForActor(context.Background(), actorID, true)
	if err != nil {
		t.Fatalf("ListRoleAssignmentsForActor: %v", err)
	}
	for _, seat := range seats {
		if seat.GroupID == tw.groupID && seat.KindID == tw.kindID {
			return true
		}
	}
	return false
}

func TestTutors_AddListsInvitedTutorWithEmailAsName(t *testing.T) {
	tw := newTutorWorld(t, true)
	code, body := tw.add(t, tw.groupID, tutorEmail, tw.walk.owner)
	if code != http.StatusAccepted {
		t.Fatalf("add tutor: %d %v, want 202", code, body)
	}
	if body["id"] == "" || body["email"] != tutorEmail || body["state"] != "invited" {
		t.Fatalf("add answer: %v", body)
	}
	rows := tw.list(t, tw.groupID, tw.walk.owner)
	if len(rows) != 1 || rows[0]["id"] != body["id"] || rows[0]["name"] != tutorEmail || rows[0]["state"] != "invited" || rows[0]["learner_count"] != float64(0) {
		t.Fatalf("list: %v", rows)
	}
	if len(tw.list(t, tw.otherID, tw.walk.owner)) != 0 {
		t.Fatalf("a tutor added to one group is listed in another")
	}
}

func TestTutors_AcceptGrantsTheSeatAndListsTheTutorActive(t *testing.T) {
	tw := newTutorWorld(t, true)
	_, added := tw.add(t, tw.groupID, tutorEmail, tw.walk.owner)
	tutor := tw.walk.cookieFor(t, "invited-"+tutorEmail)
	code, body := tw.accept(t, added["id"].(string), tutor)
	if code != http.StatusOK || body["id"] != "invited-"+tutorEmail || body["state"] != "active" {
		t.Fatalf("accept: %d %v", code, body)
	}
	if !tw.holdsSeat(t, "invited-"+tutorEmail) {
		t.Fatalf("the tutor does not hold the tutor seat in the group")
	}
	rows := tw.list(t, tw.groupID, tw.walk.owner)
	if len(rows) != 1 || rows[0]["id"] != "invited-"+tutorEmail || rows[0]["state"] != "active" || rows[0]["learner_count"] != float64(0) {
		t.Fatalf("list after accept: %v", rows)
	}
}

func TestTutors_AddingAnAddressThatHoldsTheSeatAnswers409(t *testing.T) {
	tw := newTutorWorld(t, true)
	_, added := tw.add(t, tw.groupID, tutorEmail, tw.walk.owner)
	tw.accept(t, added["id"].(string), tw.walk.cookieFor(t, "invited-"+tutorEmail))
	if code, body := tw.add(t, tw.groupID, tutorEmail, tw.walk.owner); code != http.StatusConflict {
		t.Fatalf("second add: %d %v, want 409", code, body)
	}
}

func TestTutors_AcceptByAnotherPersonIsRefusedAndGrantsNothing(t *testing.T) {
	tw := newTutorWorld(t, true)
	_, added := tw.add(t, tw.groupID, tutorEmail, tw.walk.owner)
	stranger := tw.walk.cookieFor(t, "invited-stranger@example.test")
	if code, _ := tw.accept(t, added["id"].(string), stranger); code != http.StatusNotFound {
		t.Fatalf("accept by another person: %d, want 404", code)
	}
	if tw.holdsSeat(t, "invited-"+tutorEmail) {
		t.Fatalf("the seat was granted without the tutor accepting")
	}
}

func TestTutors_AcceptingTwiceAnswers409(t *testing.T) {
	tw := newTutorWorld(t, true)
	_, added := tw.add(t, tw.groupID, tutorEmail, tw.walk.owner)
	tutor := tw.walk.cookieFor(t, "invited-"+tutorEmail)
	tw.accept(t, added["id"].(string), tutor)
	if code, _ := tw.accept(t, added["id"].(string), tutor); code != http.StatusConflict {
		t.Fatalf("second accept: %d, want 409", code)
	}
}

func TestTutors_AcceptingAnUnknownInvitationAnswers404(t *testing.T) {
	tw := newTutorWorld(t, true)
	if code, _ := tw.accept(t, "no-such-invitation", tw.walk.cookieFor(t, "invited-"+tutorEmail)); code != http.StatusNotFound {
		t.Fatalf("accept unknown: %d, want 404", code)
	}
}

func TestTutors_AgencyWithoutATutorKindRefusesTheAdd(t *testing.T) {
	tw := newTutorWorld(t, false)
	if code, body := tw.add(t, tw.groupID, tutorEmail, tw.walk.owner); code != http.StatusUnprocessableEntity {
		t.Fatalf("add without a Tutor kind: %d %v, want 422", code, body)
	}
}

func TestTutors_BadAddressAndUnknownGroupAreRefused(t *testing.T) {
	tw := newTutorWorld(t, true)
	if code, _ := tw.add(t, tw.groupID, "not-an-address", tw.walk.owner); code != http.StatusBadRequest {
		t.Fatalf("bad address: %d, want 400", code)
	}
	if code, _ := tw.add(t, "no-such-group", tutorEmail, tw.walk.owner); code != http.StatusNotFound {
		t.Fatalf("unknown group: %d, want 404", code)
	}
}

func TestTutors_LeaderOfAnotherGroupIsRefused(t *testing.T) {
	tw := newTutorWorld(t, true)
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
		t.Fatalf("leader of another group adding a tutor: %d %v, want 403", code, body)
	}
	if rec := w.call(t, "GET", tw.path+"/groups/"+tw.otherID+"/tutors", nil, clerk); rec.Code != http.StatusForbidden {
		t.Fatalf("leader of another group listing tutors: %d, want 403", rec.Code)
	}
	if code, body := tw.add(t, tw.groupID, "led@example.test", clerk); code != http.StatusAccepted {
		t.Fatalf("leader adding a tutor to their own group: %d %v, want 202", code, body)
	}
}
