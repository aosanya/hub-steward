package http

import (
	"context"

	mwanachamaagency "github.com/aosanya/mwanachama-backend-agency"
	agencymodels "github.com/aosanya/mwanachama-backend-agency/models"
)

type reasonNote struct {
	Reason string `json:"reason"`
	At     string `json:"at"`
}

func sentBackSteps(ctx context.Context, m mwanachamaagency.AgencyManager, chains map[string][]formStep, workflows map[string]agencymodels.Workflow, drafts []string, caller string) ([]sentStep, error) {
	var sent []sentStep
	for _, chain := range chains {
		for _, link := range chain {
			rows, err := rowsReturnedBy(ctx, m, drafts, link.record.Code, caller)
			if err != nil {
				return nil, err
			}
			for _, row := range rows {
				sent = append(sent, sentStep{
					StepID: link.step.ID, Title: link.step.Title, FormName: link.step.FormName,
					WorkflowID: link.step.WorkflowID, WorkflowName: workflows[link.step.WorkflowID].Name,
					RecordCode: link.record.Identity(), OrderID: row.OrderID, RowID: row.ID, SentAt: row.ReturnedOn,
					Answers: map[string]string{}, Fields: []answerField{},
					SentBack: &reasonNote{Reason: row.ReturnedReason, At: row.ReturnedOn},
				})
			}
		}
	}
	return sent, nil
}

func rowsReturnedBy(ctx context.Context, m mwanachamaagency.AgencyManager, drafts []string, recordCode, person string) ([]agencymodels.RecordRow, error) {
	var returned []agencymodels.RecordRow
	for _, id := range drafts {
		found, err := m.ListRecordRows(ctx, id, mwanachamaagency.RecordRowFilter{RecordCode: recordCode, IncludeReturned: true})
		if err != nil {
			return nil, err
		}
		for _, row := range found {
			if row.ReturnedOn != "" && person != "" && row.ReturnedByID == person {
				returned = append(returned, row)
			}
		}
	}
	return returned, nil
}
