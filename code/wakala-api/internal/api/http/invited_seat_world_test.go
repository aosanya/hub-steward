package http

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	mwanachamaactor "github.com/aosanya/mwanachama-backend-actor"

	"wakalaserver/internal/seatinvites"
	"wakalaserver/internal/shopauth"
)

const (
	helperEmail  = "helper@example.test"
	seatKindName = "Helper"
)

type invitedSeatWorld struct {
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

func newInvitedSeatWorld(t *testing.T, withKind bool) invitedSeatWorld {
	t.Helper()
	w := newStepRunWalk(t, referralPlan())
	store, err := seatinvites.NewStore(w.db)
	if err != nil {
		t.Fatalf("seatinvites.NewStore: %v", err)
	}
	w.deps.SeatInvites = store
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
	world := invitedSeatWorld{walk: w, path: path, groupID: group["id"].(string), otherID: other["id"].(string), um: um}
	if withKind {
		kind, err := um.CreateRoleKind(context.Background(), mwanachamaactor.RoleKind{Name: seatKindName})
		if err != nil {
			t.Fatalf("CreateRoleKind: %v", err)
		}
		world.kindID = kind.ID
		world.nameInvitedKind(t, kind.Name)
	}
	return world
}

func (tw invitedSeatWorld) nameInvitedKind(t *testing.T, name string) {
	t.Helper()
	settings, err := tw.walk.deps.Registry.CatalogManager(context.Background(), tw.walk.instance, formsCatalogMount)
	if err != nil {
		t.Fatalf("CatalogManager: %v", err)
	}
	if _, err := settings.PutSetting(context.Background(), invitedSeatKindSetting, name); err != nil {
		t.Fatalf("PutSetting: %v", err)
	}
}

func (tw invitedSeatWorld) add(t *testing.T, groupID, email string, as *http.Cookie) (int, map[string]any) {
	t.Helper()
	rec := tw.walk.call(t, "POST", tw.path+"/groups/"+groupID+"/invited-seats", map[string]any{"email": email}, as)
	return rec.Code, decodeMaybeObject(rec.Body.Bytes())
}

func (tw invitedSeatWorld) list(t *testing.T, groupID string, as *http.Cookie) []map[string]any {
	t.Helper()
	rec := tw.walk.call(t, "GET", tw.path+"/groups/"+groupID+"/invited-seats", nil, as)
	if rec.Code != http.StatusOK {
		t.Fatalf("list invited seats: %d %s", rec.Code, rec.Body.String())
	}
	var rows []map[string]any
	for _, row := range decodeObject(t, rec)["seats"].([]any) {
		rows = append(rows, row.(map[string]any))
	}
	return rows
}

func (tw invitedSeatWorld) accept(t *testing.T, invitationID string, as *http.Cookie) (int, map[string]any) {
	t.Helper()
	rec := tw.walk.call(t, "POST", tw.path+"/invited-seats/"+invitationID+"/accept", nil, as)
	return rec.Code, decodeMaybeObject(rec.Body.Bytes())
}

func (tw invitedSeatWorld) holdsSeat(t *testing.T, actorID string) bool {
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
