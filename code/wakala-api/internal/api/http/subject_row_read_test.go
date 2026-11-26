package http

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	mwanachamaagency "github.com/aosanya/mwanachama-backend-agency"
	agencymodels "github.com/aosanya/mwanachama-backend-agency/models"

	"wakalaserver/internal/agencies"
)

const tenderNotShown = "row_id is not a current row of Tenders"

type subjectReadWalk struct {
	fieldCutWalk
}

func subjectReadGrants(record agencymodels.Record) map[string][]string {
	star := func(action string) string {
		return mwanachamaagency.RecordPermissionCode(record.Code, action, mwanachamaagency.RecordFieldStar)
	}
	return map[string][]string{
		"Coordinator": {star(agencymodels.RowActionAdd), star(mwanachamaagency.RecordViewAction)},
		"Liaison":     {viewOf(record, "Tender"), viewOf(record, "Client")},
		"Volunteer":   {addOf(record, "Estimated value")},
	}
}

func newSubjectReadWalk(t *testing.T) subjectReadWalk {
	t.Helper()
	shape := func(_ stepRunWalk, r *agencymodels.Record) { r.Questions = fieldCutQuestions() }
	w := reachWalk{rowStepWalk: newRowStepWalkGranting(t, shape, subjectReadGrants)}
	ctx := context.Background()
	workflow, err := w.manager.GetWorkflow(ctx, w.workflow)
	if err != nil {
		t.Fatalf("GetWorkflow: %v", err)
	}
	workflow.SubjectRecord = w.record.Key
	if _, err := w.manager.UpdateWorkflow(ctx, workflow); err != nil {
		t.Fatalf("UpdateWorkflow: %v", err)
	}
	w.publish(t)
	if w.liveID, err = liveDraftOf(ctx, w.manager); err != nil {
		t.Fatalf("liveDraftOf: %v", err)
	}
	return subjectReadWalk{fieldCutWalk: fieldCutWalk{reachWalk: w}}
}

func (w subjectReadWalk) seedTender(t *testing.T, name, replaces string) agencymodels.RecordRow {
	t.Helper()
	row, err := w.manager.CreateRecordRow(context.Background(), agencymodels.RecordRow{
		DraftID: w.liveID, RecordID: w.record.ID, RoleID: addingRoleOf(t, w.manager, w.liveID, w.record), AddedBy: "seed",
		Answers:   map[string]string{"Tender": name, "Client": "Ministry", "Estimated value": "900000", "Lead": "person-1"},
		PlaceRefs: map[string]string{"Client": "address:1", "Estimated value": "address:2"},
		Replaces:  replaces, Tags: []string{w.tagID(t, "emea")},
	})
	if err != nil {
		t.Fatalf("seed tender: %v", err)
	}
	return row
}

func (w subjectReadWalk) holder(t *testing.T, subject, role, tag string) *http.Cookie {
	t.Helper()
	return w.callerIn(t, subject, role, w.groupCarrying(t, subject+" group", tag))
}

func (w subjectReadWalk) holderWithoutAGroup(t *testing.T, subject, role string) *http.Cookie {
	t.Helper()
	if err := w.deps.Registry.AddMember(context.Background(), w.instance, subject, agencies.RoleResident); err != nil {
		t.Fatalf("AddMember %s: %v", subject, err)
	}
	w.grantSeat(t, subject, w.groupCarrying(t, subject+" group", "emea"), w.roles[role])
	return w.cookieFor(t, subject)
}

func (w subjectReadWalk) readRow(t *testing.T, as *http.Cookie, rowID string) (int, string, []agencymodels.RecordRow) {
	t.Helper()
	rec := w.call(t, "GET", "/instances/"+w.instance+"/live-records/"+w.record.Key+"/rows?row_id="+rowID, nil, as)
	if rec.Code != http.StatusOK {
		said, _ := decodeObject(t, rec)["error"].(string)
		return rec.Code, said, nil
	}
	var rows []agencymodels.RecordRow
	decodeInto(t, rec, &rows)
	return rec.Code, "", rows
}

func (w subjectReadWalk) wantRefused(t *testing.T, who string, as *http.Cookie, rowID string) {
	t.Helper()
	status, said, rows := w.readRow(t, as, rowID)
	if status != http.StatusBadRequest || said != tenderNotShown {
		t.Errorf("%s reads row %s: %d %q with %d rows, want 400 %q", who, rowID, status, said, len(rows), tenderNotShown)
	}
}

func (w subjectReadWalk) startRunOn(t *testing.T, rowID string) {
	t.Helper()
	rec := w.call(t, "POST", "/instances/"+w.instance+"/steps/"+w.steps["Report a referral"]+"/answers",
		map[string]any{"answers": referralAnswers(), "row_id": rowID}, w.people["Volunteer"])
	if rec.Code != http.StatusCreated {
		t.Fatalf("start on the tender: %d %s, want 201", rec.Code, rec.Body.String())
	}
}

func (w subjectReadWalk) wantOfferedTheRow(t *testing.T, who string, as *http.Cookie, rowID string) {
	t.Helper()
	rec := w.call(t, "GET", "/instances/"+w.instance+"/my-open-steps?available=true", nil, as)
	if rec.Code != http.StatusOK {
		t.Fatalf("my-open-steps: %d %s", rec.Code, rec.Body.String())
	}
	if !slices.ContainsFunc(decodeObjects(t, rec), func(item map[string]any) bool { return item["row_id"] == rowID }) {
		t.Fatalf("%s is offered no step about row %s: %s", who, rowID, rec.Body.String())
	}
}

func TestASubjectStepHolderWhoseGroupDoesNotReachTheRowIsRefusedItsRead(t *testing.T) {
	w := newSubjectReadWalk(t)
	tender := w.seedTender(t, "Road survey", "").ID
	w.startRunOn(t, tender)

	elsewhere := w.holder(t, "apac-liaison", "Liaison", "apac")
	w.wantOfferedTheRow(t, "a liaison of another tag", elsewhere, tender)
	w.wantRefused(t, "a liaison of another tag", elsewhere, tender)
	untagged := w.callerIn(t, "untagged-liaison", "Liaison", w.groupCarrying(t, "No tags"))
	w.wantRefused(t, "a liaison whose group has no tag", untagged, tender)
	w.wantRefused(t, "a liaison with no assumed group", w.holderWithoutAGroup(t, "loose-liaison", "Liaison"), tender)
}

func TestASubjectStepHolderWithViewForTwoFieldsReadsThatRowAndThoseTwoFieldsOnly(t *testing.T) {
	w := newSubjectReadWalk(t)
	tender := w.seedTender(t, "Road survey", "").ID
	w.seedTender(t, "Bridge works", "")
	w.startRunOn(t, tender)
	liaison := w.holder(t, "emea-liaison", "Liaison", "emea")
	w.wantOfferedTheRow(t, "the liaison", liaison, tender)

	status, said, rows := w.readRow(t, liaison, tender)
	if status != http.StatusOK || len(rows) != 1 || rows[0].ID != tender {
		t.Fatalf("the liaison reads the tender: %d %q %+v, want that one row", status, said, rows)
	}
	if got := w.prompts(t, w.keysOf(rows[0])); !slices.Equal(got, []string{"Client", "Tender"}) {
		t.Errorf("answers carry %v, want Client and Tender only", got)
	}
	if got := w.prompts(t, w.refsOf(rows[0])); !slices.Equal(got, []string{"Client"}) {
		t.Errorf("place_refs carry %v, want Client only", got)
	}
}

func TestASubjectStepHolderWithNoViewCodeIsRefusedTheRowRead(t *testing.T) {
	w := newSubjectReadWalk(t)
	tender := w.seedTender(t, "Road survey", "").ID

	w.wantRefused(t, "a volunteer who may view no field", w.holder(t, "emea-volunteer", "Volunteer", "emea"), tender)
}

func TestARowThatIsNotCurrentIsRefusedInTheSameWordsAsOneThatIsNotReached(t *testing.T) {
	w := newSubjectReadWalk(t)
	first := w.seedTender(t, "Road survey", "").ID
	second := w.seedTender(t, "Road survey, corrected", first).ID
	liaison := w.holder(t, "emea-liaison", "Liaison", "emea")

	w.wantRefused(t, "the liaison, of a replaced row", liaison, first)
	w.wantRefused(t, "the liaison, of a row nobody wrote", liaison, "no-such-row")
	if status, said, rows := w.readRow(t, liaison, second); status != http.StatusOK || len(rows) != 1 {
		t.Errorf("the replacing row: %d %q %d rows, want it", status, said, len(rows))
	}
}

func TestTheRowListToolReadsOneRowAndRefusesOneTheCallerMayNotBeShown(t *testing.T) {
	w := newSubjectReadWalk(t)
	tender := w.seedTender(t, "Road survey", "").ID
	w.seedTender(t, "Bridge works", "")
	w.holder(t, "emea-liaison", "Liaison", "emea")
	w.holder(t, "apac-liaison", "Liaison", "apac")

	if count, said := w.search(t, "emea-liaison", map[string]any{"row_id": tender}); count != 1 || said != "" {
		t.Errorf("the liaison's tool reads %d rows %q, want the one tender", count, said)
	}
	if count, said := w.search(t, "apac-liaison", map[string]any{"row_id": tender}); !strings.Contains(said, tenderNotShown) {
		t.Errorf("the other liaison's tool reads %d rows %q, want the refusal %q", count, said, tenderNotShown)
	}
}
