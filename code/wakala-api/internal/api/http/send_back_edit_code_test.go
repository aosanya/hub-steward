package http

import (
	"context"
	"net/http"
	"slices"
	"testing"

	mwanachamaagency "github.com/aosanya/mwanachama-backend-agency"
	agencymodels "github.com/aosanya/mwanachama-backend-agency/models"
)

const budgetIsWrong = "The budget is wrong"

func (w stepRunWalk) fieldCode(t *testing.T, form, action, prompt string) string {
	t.Helper()
	ctx := context.Background()
	m, err := w.deps.Registry.AgencyManager(ctx, w.instance)
	if err != nil {
		t.Fatalf("AgencyManager: %v", err)
	}
	draftID, err := liveDraftOf(ctx, m)
	if err != nil {
		t.Fatalf("liveDraftOf: %v", err)
	}
	records, err := m.ListRecords(ctx, draftID, mwanachamaagency.RecordFilter{})
	if err != nil {
		t.Fatalf("ListRecords: %v", err)
	}
	for _, r := range records {
		if r.Name != form {
			continue
		}
		if prompt == "" {
			return mwanachamaagency.RecordPermissionCode(r.Code, action, mwanachamaagency.RecordFieldStar)
		}
		at := slices.IndexFunc(r.Questions, func(q agencymodels.StepQuestion) bool { return q.Prompt == prompt })
		if at < 0 {
			t.Fatalf("the record %q has no field %q", form, prompt)
		}
		return mwanachamaagency.RecordPermissionCode(r.Code, action, r.Questions[at].Code)
	}
	t.Fatalf("no record named %q", form)
	return ""
}

func (w stepRunWalk) budgetRunAwaitingTheDirector(t *testing.T) string {
	t.Helper()
	return w.startedRun(t, chainedProposalPlan(), map[string]map[string]string{
		"Write the proposal": {"Summary": "Clean water for six villages"},
		"Check the budget":   {"Budget fits": "no"},
	})
}

func (w stepRunWalk) directorSendsBack(t *testing.T, order string) int {
	t.Helper()
	code, _ := w.sendBack(t, w.people["Director"], "Approval for submission", map[string]any{"order_id": order, "reason": budgetIsWrong})
	return code
}

func sentBackItems(items []map[string]any) []map[string]any {
	var out []map[string]any
	for _, item := range items {
		if item["sent_back"] != nil {
			out = append(out, item)
		}
	}
	return out
}

func TestASendBackIsRefusedToARoleHoldingNoEditCodeOfTheReturnedRecord(t *testing.T) {
	w := newStepRunWalk(t, chainedProposalPlan(), "Lead", "Finance", "Director")
	order := w.budgetRunAwaitingTheDirector(t)
	w.holdingOnly("Director", w.fieldCode(t, "Check the budget", mwanachamaagency.RecordViewAction, ""))

	if code := w.directorSendsBack(t, order); code != http.StatusForbidden {
		t.Errorf("a send back by a role with view but no edit code of the budget check: %d, want 403", code)
	}
	if w.waitingFor(t, w.people["Finance"], "Check the budget") != nil {
		t.Errorf("the refused send back reopened the budget step")
	}
}

func TestASendBackGoesThroughWithAnEditCodeOfOneFieldOfTheReturnedRecord(t *testing.T) {
	w := newStepRunWalk(t, chainedProposalPlan(), "Lead", "Finance", "Director")
	order := w.budgetRunAwaitingTheDirector(t)
	w.holdingOnly("Director", w.fieldCode(t, "Check the budget", agencymodels.RowActionEdit, "Budget fits"))

	if code := w.directorSendsBack(t, order); code != http.StatusOK {
		t.Fatalf("a send back by a role with edit of one field of the budget check: %d, want 200", code)
	}
}

func TestASendBackIsRefusedWhenTheAssumedGroupDoesNotReachTheReturnedRow(t *testing.T) {
	w := newStepRunWalk(t, chainedProposalPlan(), "Lead", "Finance", "Director")
	order := w.budgetRunAwaitingTheDirector(t)
	w.holdingOnly("Director", w.fieldCode(t, "Check the budget", agencymodels.RowActionEdit, ""))
	elsewhere := w.groupCarrying(t, "Elsewhere")
	w.grantSeat(t, w.subjects["Director"], elsewhere, w.roles["Director"])
	w.assumeDirectly(t, w.people["Director"], w.subjects["Director"], elsewhere)

	if code := w.directorSendsBack(t, order); code != http.StatusForbidden {
		t.Errorf("a send back from a group with no tag the row carries: %d, want 403", code)
	}
}

func TestTheSenderReadsTheSendBackReasonInHerSentSteps(t *testing.T) {
	w := newStepRunWalk(t, chainedProposalPlan(), "Lead", "Finance", "Director")
	order := w.budgetRunAwaitingTheDirector(t)
	w.holdingBesidesTheirPublishedCodes(map[string][]string{w.roles["Director"]: {w.fieldCode(t, "Check the budget", agencymodels.RowActionEdit, "")}})
	if code := w.directorSendsBack(t, order); code != http.StatusOK {
		t.Fatalf("send back: %d", code)
	}

	got := sentBackItems(w.sentSteps(t, w.people["Director"], ""))
	if len(got) != 1 {
		t.Fatalf("the director's sent steps carry %d sent-back items, want 1: %v", len(got), got)
	}
	note, _ := got[0]["sent_back"].(map[string]any)
	if note["reason"] != budgetIsWrong || note["at"] == "" || got[0]["order_id"] != order {
		t.Errorf("the sent-back item = %v, want the reason, the time and the run", got[0])
	}
	if answers, _ := got[0]["answers"].(map[string]any); len(answers) != 0 {
		t.Errorf("the sent-back item carries the returned answers %v, want none: the reason is a note, not a field", answers)
	}
}

func TestNoOneButTheSenderReadsTheSendBackReasonInSentSteps(t *testing.T) {
	w := newStepRunWalk(t, chainedProposalPlan(), "Lead", "Finance", "Director")
	order := w.budgetRunAwaitingTheDirector(t)
	w.holdingBesidesTheirPublishedCodes(map[string][]string{w.roles["Director"]: {w.fieldCode(t, "Check the budget", agencymodels.RowActionEdit, "")}})
	if code := w.directorSendsBack(t, order); code != http.StatusOK {
		t.Fatalf("send back: %d", code)
	}

	for _, who := range []string{"Lead", "Finance"} {
		if got := sentBackItems(w.sentSteps(t, w.people[who], "")); len(got) != 0 {
			t.Errorf("the %s's sent steps carry %v, want no send-back reason", who, got)
		}
	}
}

func TestTheDeleteReasonIsANoteOnTheSentStepAndNotAnAnswer(t *testing.T) {
	w := newRowStepWalk(t, nil)
	row := w.seedRow(t, "Road survey", "")
	if rec := w.send(t, w.people["Volunteer"], "delete", map[string]any{"row_id": row.ID, "answers": map[string]string{agencymodels.DeleteReasonPrompt: "Entered twice"}}); rec.Code != http.StatusCreated {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body.String())
	}

	got := w.sentSteps(t, w.people["Volunteer"], "?include_generated=true")
	if len(got) != 1 {
		t.Fatalf("the volunteer's sent steps = %v, want the one delete", got)
	}
	note, _ := got[0]["note"].(map[string]any)
	if note["reason"] != "Entered twice" || note["at"] == "" {
		t.Errorf("the delete item's note = %v, want the reason and the time", got[0]["note"])
	}
	if answers, _ := got[0]["answers"].(map[string]any); answers[agencymodels.DeleteReasonPrompt] != nil {
		t.Errorf("the delete item carries the reason as an answer %v, want it only as a note", answers)
	}
}

func TestTheDesignerReturnRouteAsksAnEditCodeOfTheRecord(t *testing.T) {
	w := newReachWalk(t)
	w.roleCarrying(t, "Scout", "add.*", "view.*")
	w.roleCarrying(t, "Reviewer", "edit.*", "view.*")
	row := w.seedTagged(t, "Road survey", "emea")
	path := "/instances/" + w.instance + "/record-rows/" + row.ID + "/return"
	reason := map[string]any{"reason": "Wrong district"}

	scouting := w.groupCarrying(t, "Owner as a scout", "emea")
	w.grantSeat(t, "test-owner", scouting, w.roles["Scout"])
	w.assumeDirectly(t, w.owner, "test-owner", scouting)
	if rec := w.call(t, "POST", path, reason, w.owner); rec.Code != http.StatusForbidden {
		t.Errorf("a return on the design route through a seat with no edit code: %d %s, want 403", rec.Code, rec.Body.String())
	}
	reviewing := w.groupCarrying(t, "Owner as a reviewer", "emea")
	w.grantSeat(t, "test-owner", reviewing, w.roles["Reviewer"])
	w.assumeDirectly(t, w.owner, "test-owner", reviewing)
	if rec := w.call(t, "POST", path, reason, w.owner); rec.Code != http.StatusOK {
		t.Errorf("a return on the design route through a seat carrying edit.*: %d %s, want 200", rec.Code, rec.Body.String())
	}
}
