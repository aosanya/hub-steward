package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	mwanachamaagency "github.com/aosanya/mwanachama-backend-agency"
	agencymodels "github.com/aosanya/mwanachama-backend-agency/models"
)

func fieldCodedPlan() []stepSpec {
	return []stepSpec{
		{title: "Log a site visit", form: "Site visit", role: "Inspector", questions: []agencymodels.StepQuestion{
			{Prompt: "Site", AnswerType: agencymodels.AnswerFreeText, Required: true},
			{Prompt: "Hours on site", AnswerType: agencymodels.AnswerNumber, Required: true},
			{Prompt: "Remarks", AnswerType: agencymodels.AnswerFreeText},
		}},
	}
}

type fieldCodedWalk struct {
	stepRunWalk
	record agencymodels.Record
}

func newFieldCodedWalk(t *testing.T) fieldCodedWalk {
	t.Helper()
	w := newStepRunWalk(t, fieldCodedPlan(), "Inspector")
	records := w.draftRecords(t)
	at := slices.IndexFunc(records, func(r agencymodels.Record) bool {
		return !r.Deleted && slices.ContainsFunc(r.Questions, func(q agencymodels.StepQuestion) bool { return q.Prompt == "Site" })
	})
	if at < 0 {
		t.Fatalf("no register keeps the questions of Log a site visit")
	}
	return fieldCodedWalk{stepRunWalk: w, record: records[at]}
}

func (w fieldCodedWalk) fieldCode(t *testing.T, prompt string) string {
	t.Helper()
	at := slices.IndexFunc(w.record.Questions, func(q agencymodels.StepQuestion) bool { return q.Prompt == prompt })
	if at < 0 || w.record.Questions[at].Code == "" {
		t.Fatalf("the register of Log a site visit has no field code for %s: %+v", prompt, w.record.Questions)
	}
	return w.record.Questions[at].Code
}

func (w fieldCodedWalk) inspectorHoldsOnly(t *testing.T, kinds ...string) {
	t.Helper()
	inspector := w.roles["Inspector"]
	codes := []string{}
	for _, kind := range kinds {
		codes = append(codes, recordCode(w.record, kind))
	}
	w.deps.rolePermissionsOverride = func(_ context.Context, roleID string) ([]string, error) {
		if roleID == inspector {
			return codes, nil
		}
		return w.deps.cachedRolePermissions(withPartitionContext(context.Background(), w.instance), roleID)
	}
}

func (w fieldCodedWalk) sendVisit(t *testing.T, answers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	return w.call(t, "POST", "/instances/"+w.instance+"/steps/"+w.steps["Log a site visit"]+"/answers", map[string]any{"answers": answers}, w.people["Inspector"])
}

func (w fieldCodedWalk) storedVisits(t *testing.T) int {
	t.Helper()
	mgr, err := w.deps.Registry.AgencyManager(context.Background(), w.instance)
	if err != nil {
		t.Fatalf("AgencyManager: %v", err)
	}
	rows, err := mgr.ListRecordRows(context.Background(), w.draftID, mwanachamaagency.RecordRowFilter{RecordCode: w.record.Code})
	if err != nil {
		t.Fatalf("ListRecordRows: %v", err)
	}
	return len(rows)
}

func wantRefusedNaming(t *testing.T, who string, rec *httptest.ResponseRecorder, field string) {
	t.Helper()
	body := rec.Body.String()
	if rec.Code != http.StatusBadRequest || !strings.Contains(body, field) || !strings.Contains(body, "your role") {
		t.Errorf("%s: %d %s, want 400 naming %s as a field the role cannot add", who, rec.Code, body, field)
	}
}

func TestADesignedStepRefusesAValueForAFieldTheRoleCannotAdd(t *testing.T) {
	w := newFieldCodedWalk(t)
	w.inspectorHoldsOnly(t, "add."+w.fieldCode(t, "Site"), "add."+w.fieldCode(t, "Hours on site"))

	rec := w.sendVisit(t, map[string]string{"Site": "North depot", "Hours on site": "3", "Remarks": "Gate locked"})
	wantRefusedNaming(t, "a role holding the step without add for Remarks sends Remarks", rec, "Remarks")
	if n := w.storedVisits(t); n != 0 {
		t.Errorf("the refused send stored %d rows, want 0", n)
	}
}

func TestADesignedStepRefusesARequiredFieldTheRoleCannotAdd(t *testing.T) {
	w := newFieldCodedWalk(t)
	w.inspectorHoldsOnly(t, "add."+w.fieldCode(t, "Site"))

	rec := w.sendVisit(t, map[string]string{"Site": "North depot"})
	wantRefusedNaming(t, "a role holding the step without add for the required Hours on site", rec, "Hours on site")
	if n := w.storedVisits(t); n != 0 {
		t.Errorf("the refused send stored %d rows, want 0", n)
	}
}

func TestADesignedStepWritesTheFieldsTheRoleMayAdd(t *testing.T) {
	w := newFieldCodedWalk(t)
	w.inspectorHoldsOnly(t, "add."+w.fieldCode(t, "Site"), "add."+w.fieldCode(t, "Hours on site"))

	if rec := w.sendVisit(t, map[string]string{"Site": "North depot", "Hours on site": "3"}); rec.Code != http.StatusCreated {
		t.Errorf("a role with add for every field it sends: %d %s, want 201", rec.Code, rec.Body.String())
	}
}

func TestADesignedStepWritesEveryFieldWithAddStar(t *testing.T) {
	w := newFieldCodedWalk(t)
	w.inspectorHoldsOnly(t, "add."+mwanachamaagency.RecordFieldStar)

	if rec := w.sendVisit(t, map[string]string{"Site": "North depot", "Hours on site": "3", "Remarks": "Gate locked"}); rec.Code != http.StatusCreated {
		t.Errorf("a role with add.* sends every field: %d %s, want 201", rec.Code, rec.Body.String())
	}
}
