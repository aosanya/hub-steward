package http

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"testing"

	agencymodels "github.com/aosanya/mwanachama-backend-agency/models"

	"wakalaserver/internal/agencies"
)

func (w stepRunWalk) residentIn(t *testing.T, subject, role, groupID string) *http.Cookie {
	t.Helper()
	if err := w.deps.Registry.AddMember(context.Background(), w.instance, subject, agencies.RoleResident); err != nil {
		t.Fatalf("AddMember %s: %v", subject, err)
	}
	w.grantSeat(t, subject, groupID, w.roles[role])
	as := w.cookieFor(t, subject)
	w.assumeDirectly(t, as, subject, groupID)
	return as
}

func (w fieldCutWalk) seedLedBy(t *testing.T, tender, lead string) {
	t.Helper()
	if _, err := w.manager.CreateRecordRow(context.Background(), agencymodels.RecordRow{
		DraftID: w.liveID, RecordID: w.record.ID, RoleID: addingRoleOf(t, w.manager, w.liveID, w.record), AddedBy: "seed",
		Answers: map[string]string{"Tender": tender, "Lead": lead}, Tags: []string{w.tagID(t, "all")},
	}); err != nil {
		t.Fatalf("seed row %s: %v", tender, err)
	}
}

func (w fieldCutWalk) peopleListedFor(t *testing.T, subject string) (int, map[string]string) {
	t.Helper()
	out := designAgentWalk{stepRunWalk: w.stepRunWalk}.mcpCall(t, subject, listLiveRecordRowsTool, map[string]any{"instance_id": w.instance, "record_code": w.record.Code})
	if out.IsError {
		t.Fatalf("%s as %s: %s, want a list", listLiveRecordRowsTool, subject, toolErrorText(out))
	}
	encoded, err := json.Marshal(out.StructuredContent)
	if err != nil {
		t.Fatalf("structured content does not encode: %v", err)
	}
	var body struct {
		Items  []agencymodels.RecordRow `json:"items"`
		People map[string]string        `json:"people"`
	}
	if err := json.Unmarshal(encoded, &body); err != nil {
		t.Fatalf("structured content %s: %v", encoded, err)
	}
	return len(body.Items), body.People
}

func TestTheRowListNamesThePeopleItsRowsPickForASeatThatMayNotReadPeople(t *testing.T) {
	w := newFieldCutWalk(t)
	lead := w.subjects["Volunteer"]
	w.seedLedBy(t, "Road survey", lead)
	w.seedLedBy(t, "Bridge survey", lead)
	w.seedLedBy(t, "Dam survey", "someone-nobody-holds")
	seat := w.residentIn(t, "seated", "Liaison", w.everyRow)

	refused := w.call(t, "GET", "/instances/"+w.instance+"/actor/actors/batch?id="+lead, nil, seat)
	if refused.Code != http.StatusNotFound {
		t.Fatalf("the seat reads people: %d %s, want 404", refused.Code, refused.Body.String())
	}
	count, people := w.peopleListedFor(t, "seated")

	if count != 3 {
		t.Fatalf("the seat lists %d rows, want 3", count)
	}
	want := map[string]string{lead: "Volunteer", "someone-nobody-holds": unnamedPerson}
	if !reflect.DeepEqual(people, want) {
		t.Errorf("the people named = %v, want %v", people, want)
	}
}

func TestTheRowListNamesNobodyFromAFieldTheCallerMayNotView(t *testing.T) {
	w := newFieldCutWalk(t)
	w.seedLedBy(t, "Road survey", w.subjects["Volunteer"])
	w.residentIn(t, "seated", "Coordinator", w.everyRow)

	count, people := w.peopleListedFor(t, "seated")

	if count != 1 {
		t.Fatalf("the seat lists %d rows, want 1", count)
	}
	if len(people) != 0 {
		t.Errorf("the people named = %v, want none: Lead is hidden from this seat", people)
	}
}
