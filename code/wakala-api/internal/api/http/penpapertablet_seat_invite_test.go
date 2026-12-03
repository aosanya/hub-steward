package http

import (
	"encoding/json"
	"net/http"
	"testing"

	"wakalaserver/internal/seatinvites"
	"wakalaserver/internal/shopauth"
)

func TestAPersonCanBeInvitedByEmailRightAfterThePenPaperTabletTemplateIsImported(t *testing.T) {
	w := newStepRunWalk(t, nil)
	store, err := seatinvites.NewStore(w.db)
	if err != nil {
		t.Fatalf("seatinvites.NewStore: %v", err)
	}
	w.deps.SeatInvites = store
	w.deps.MemberAccounts = &invitedAccounts{}
	w.deps.CatalogAuth = shopauth.Verifier{URL: "http://127.0.0.1:1", AnonKey: "anon"}
	w.deps.MemberOrigins = []string{"http://localhost:5062"}
	w.handler = NewRouter(w.deps)
	instance := importedSettings(t, w, json.RawMessage(penPaperTabletTemplate(t)))
	path := "/instances/" + instance
	group := decodeObject(t, w.call(t, "POST", path+"/actor/groups", map[string]any{"name": "Maths circle"}, w.owner))

	rec := w.call(t, "POST", path+"/groups/"+group["id"].(string)+"/invited-seats", map[string]any{"email": helperEmail}, w.owner)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("invite seat: %d %s, want 202", rec.Code, rec.Body.String())
	}
}
