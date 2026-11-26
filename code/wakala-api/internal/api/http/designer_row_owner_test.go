package http

import (
	"context"
	"net/http"
	"slices"
	"testing"

	agencymodels "github.com/aosanya/mwanachama-backend-agency/models"
)

func (w reachWalk) fieldCodeOf(t *testing.T, prompt string) string {
	t.Helper()
	at := slices.IndexFunc(w.record.Questions, func(q agencymodels.StepQuestion) bool { return q.Prompt == prompt })
	if at < 0 || w.record.Questions[at].Code == "" {
		t.Fatalf("the record has no field code for %q: %+v", prompt, w.record.Questions)
	}
	return w.record.Questions[at].Code
}

func (w reachWalk) seedTender(t *testing.T, tender, client string, tags ...string) agencymodels.RecordRow {
	t.Helper()
	ids := []string{}
	for _, tag := range tags {
		ids = append(ids, w.tagID(t, tag))
	}
	row, err := w.manager.CreateRecordRow(context.Background(), agencymodels.RecordRow{
		DraftID: w.liveID, RecordID: w.record.ID, RoleID: addingRoleOf(t, w.manager, w.liveID, w.record), AddedBy: "seed",
		Answers: map[string]string{"Tender": tender, "Client": client}, Tags: ids,
	})
	if err != nil {
		t.Fatalf("seed row %s: %v", tender, err)
	}
	return row
}

func (w reachWalk) designerEdit(t *testing.T, role, replaces, tender, client string) int {
	t.Helper()
	body := map[string]any{"draft_id": w.liveID, "record_id": w.record.ID, "role_id": w.roles[role], "replaces": replaces, "answers": map[string]string{"Tender": tender, "Client": client}}
	return w.call(t, "POST", "/instances/"+w.instance+"/record-rows", body, w.owner).Code
}

func TestTheOwnerChangesOnTheDesignRouteOnlyTheFieldsItsRoleMayEdit(t *testing.T) {
	w := newReachWalk(t)
	w.roleCarrying(t, "Client keeper", "add.*", "view.*", "edit."+w.fieldCodeOf(t, "Client"))
	row := w.seedTender(t, "Road survey", "Ministry", "emea")
	w.ownerSeatedAs(t, "Client keeper")

	if code := w.designerEdit(t, "Client keeper", row.ID, "Bridge survey", "Ministry"); code != http.StatusForbidden {
		t.Errorf("the owner changes the tender on the design route with edit of the client only: %d, want 403", code)
	}
	if code := w.designerEdit(t, "Client keeper", row.ID, "Road survey", "Council"); code/100 != 2 {
		t.Errorf("the owner changes the client on the design route with edit of the client: %d, want 2xx", code)
	}
}

func TestTheOwnerCannotRetireOrTagOnTheDesignRouteARowItsGroupDoesNotReach(t *testing.T) {
	w := newReachWalk(t)
	w.roleCarrying(t, "Keeper", "add.*", "edit.*", "view.*", "delete")
	row := w.seedTender(t, "Apac tender", "Ministry", "apac")
	w.ownerSeatedAs(t, "Keeper")
	base := "/instances/" + w.instance + "/record-rows/" + row.ID

	if rec := w.call(t, "POST", base+"/retire", map[string]any{"reason": "Entered twice"}, w.owner); rec.Code != http.StatusForbidden {
		t.Errorf("the owner retires a row its group does not reach: %d %s, want 403", rec.Code, rec.Body.String())
	}
	if code := w.designerEdit(t, "Keeper", row.ID, "Changed", "Ministry"); code != http.StatusForbidden {
		t.Errorf("the owner edits a row its group does not reach: %d, want 403", code)
	}
}

func TestTheOwnersDirectAddIsStampedWithTheRoleItHoldsNotAnyRoleOfTheAgency(t *testing.T) {
	w := newReachWalk(t)
	w.roleCarrying(t, "Scout", "add.*", "view.*")
	w.ownerSeatedAs(t, "Scout")

	rec := w.call(t, "POST", "/instances/"+w.instance+"/live-records/"+w.record.Key+"/rows", w.addBody("Road survey"), w.owner)
	if rec.Code != http.StatusCreated {
		t.Fatalf("the owner adds directly as a scout: %d %s", rec.Code, rec.Body.String())
	}
	if got := decodeObject(t, rec)["role_id"]; got != w.roles["Scout"] {
		t.Errorf("the owner's row is stamped with role %v, want the Scout role %s it holds", got, w.roles["Scout"])
	}
}
