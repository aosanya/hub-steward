package http

import (
	"context"

	mwanachamaagency "github.com/aosanya/mwanachama-backend-agency"
	agencymodels "github.com/aosanya/mwanachama-backend-agency/models"
)

func (c rowCodes) mayEditField(record agencymodels.Record, q agencymodels.StepQuestion) bool {
	if c[mwanachamaagency.RecordPermissionCode(record.Code, agencymodels.RowActionEdit, mwanachamaagency.RecordFieldStar)] {
		return true
	}
	return q.Code != "" && c.allow(record, agencymodels.RowActionEdit, q.Code)
}

func (d *Deps) editedWrite(ctx context.Context, instanceID string, m mwanachamaagency.AgencyManager, record agencymodels.Record, write rowWrite) (rowWrite, error) {
	codes, err := d.callerRowCodes(ctx, instanceID, m)
	if err != nil {
		return rowWrite{}, err
	}
	for _, q := range record.Questions {
		if !codes.mayEditField(record, q) && write.sendsAValueFor(q) {
			return rowWrite{}, badRowError(q.Prompt + " cannot be edited by your role, so nothing was saved")
		}
	}
	return write, nil
}
