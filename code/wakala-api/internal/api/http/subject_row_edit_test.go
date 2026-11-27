package http

import (
	"context"
	"net/http"
	"testing"

	agencymodels "github.com/aosanya/mwanachama-backend-agency/models"
)

func (w rowStepWalk) seedChildOf(t *testing.T, subject agencymodels.RecordRow, tender string) agencymodels.RecordRow {
	t.Helper()
	row, err := w.manager.CreateRecordRow(context.Background(), agencymodels.RecordRow{
		DraftID: w.liveID, RecordID: w.record.ID, RoleID: w.roles["Coordinator"], AddedBy: "seed",
		Answers: map[string]string{"Tender": tender}, OrderID: "run-of-" + subject.ID, SubjectRowID: subject.ID,
	})
	if err != nil {
		t.Fatalf("seed child row: %v", err)
	}
	return row
}

func (w rowStepWalk) editRow(t *testing.T, rowID, tender string) agencymodels.RecordRow {
	t.Helper()
	rec := w.send(t, w.people["Liaison"], "edit", map[string]any{"row_id": rowID, "answers": map[string]string{"Tender": tender}})
	if rec.Code != http.StatusCreated {
		t.Fatalf("edit of %s: %d %s, want 201", rowID, rec.Code, rec.Body.String())
	}
	for _, row := range w.rows(t, "") {
		if row.Replaces == rowID {
			return row
		}
	}
	t.Fatalf("no current row replaces %s", rowID)
	return agencymodels.RecordRow{}
}

func TestSubjectRowEdit_AChildRowIsEditedAfterItsSubjectRowIsEdited(t *testing.T) {
	w := newRowStepWalk(t, nil)
	subject := w.seedRow(t, "Road survey", "")
	child := w.seedChildOf(t, subject, "Road survey, first plan")

	w.editRow(t, subject.ID, "Road survey, renamed")
	edited := w.editRow(t, child.ID, "Road survey, second plan")

	if edited.SubjectRowID != subject.ID {
		t.Errorf("the edited child's subject row = %q, want %q", edited.SubjectRowID, subject.ID)
	}
}

func TestSubjectRowEdit_AChildRowMadeBeforeARepublishIsEdited(t *testing.T) {
	w := newRowStepWalk(t, nil)
	subject := w.seedRow(t, "Road survey", "")
	child := w.seedChildOf(t, subject, "Road survey, first plan")
	w = w.republishUnchanged(t)

	w.editRow(t, child.ID, "Road survey, second plan")
}

func TestSubjectRowEdit_AChildRowIsEditedAfterARepublishAndAnEditOfItsSubject(t *testing.T) {
	w := newRowStepWalk(t, nil)
	subject := w.seedRow(t, "Road survey", "")
	child := w.seedChildOf(t, subject, "Road survey, first plan")
	w = w.republishUnchanged(t)

	w.editRow(t, subject.ID, "Road survey, renamed")
	w.editRow(t, child.ID, "Road survey, second plan")
}

func TestSubjectRowEdit_AWaitingStepNamesTheCurrentRowOfItsEditedSubject(t *testing.T) {
	w := newSubjectWalk(t, true)
	tender := w.seedRow(t, w.tenders, map[string]string{"Tender": "Road survey"})
	if sent := w.start(t, map[string]any{"answers": referralAnswers(), "row_id": tender}); sent.Code != http.StatusCreated {
		t.Fatalf("start: %d %s", sent.Code, sent.Body.String())
	}
	edited, err := w.manager.CreateRecordRow(context.Background(), agencymodels.RecordRow{
		DraftID: w.liveID, RecordID: w.tenders.ID, RoleID: addingRoleOf(t, w.manager, w.liveID, w.tenders), AddedBy: "seed",
		Answers: map[string]string{"Tender": "Road survey, renamed"}, Replaces: tender,
	})
	if err != nil {
		t.Fatalf("edit the subject row: %v", err)
	}

	liaison := w.available(t, w.people["Liaison"])
	if len(liaison) != 1 || liaison[0]["row_id"] != edited.ID {
		t.Fatalf("the liaison's open steps = %v, want one waiting step with row_id %s, the current row of the edited subject", liaison, edited.ID)
	}
}
