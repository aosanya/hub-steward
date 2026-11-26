package http

import (
	"context"
	"maps"
	"slices"
	"strconv"
	"strings"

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
	old, found, err := designerRowOf(ctx, m, designerRowCall{RowID: write.Replaces})
	if err != nil {
		return rowWrite{}, err
	}
	if !found {
		return rowWrite{}, errRowForbidden
	}
	chosen, err := chosenDetailsOfRecord(ctx, d.Registry, instanceID, record)
	if err != nil {
		return rowWrite{}, err
	}
	changes := write.changesAllowedBy(codes, record)
	return changes.carryingOver(old, record, allowanceOf(chosen).Extra), nil
}

func (d *Deps) rowReturnedToEditor(ctx context.Context, instanceID string, m mwanachamaagency.AgencyManager, record agencymodels.Record, row agencymodels.RecordRow) agencymodels.RecordRow {
	seen := d.questionsHeldFor(ctx, instanceID, m, record, mwanachamaagency.RecordViewAction)
	if len(seen) == 0 {
		row.Answers, row.PlaceRefs = map[string]string{}, nil
		return row
	}
	return rowSeenThrough(row, questionsOutside(record.Questions, seen))
}

func (d *Deps) refusalWithoutUnseenValues(ctx context.Context, instanceID string, m mwanachamaagency.AgencyManager, record agencymodels.Record, sent, stored map[string]string, refusal error) error {
	seen := d.questionsHeldFor(ctx, instanceID, m, record, mwanachamaagency.RecordViewAction)
	for _, q := range questionsOutside(record.Questions, seen) {
		carried := givenAnswerOf(stored, q) != givenAnswerOf(sent, q)
		if carried && strings.Contains(refusal.Error(), strconv.Quote(q.Prompt)) {
			return badRowError(q.Prompt + " holds a value this record no longer accepts, so nothing was saved")
		}
	}
	return refusal
}

func (w rowWrite) changesAllowedBy(codes rowCodes, record agencymodels.Record) rowWrite {
	notAllowed := func(name, _ string) bool {
		q, asked := questionNamed(record.Questions, name)
		return asked && !codes.mayEditField(record, q)
	}
	w.Answers, w.PlaceRefs = maps.Clone(w.Answers), maps.Clone(w.PlaceRefs)
	maps.DeleteFunc(w.Answers, notAllowed)
	maps.DeleteFunc(w.PlaceRefs, notAllowed)
	return w
}

func fieldsNamedIn(record agencymodels.Record, sent map[string]string) map[string]bool {
	named := map[string]bool{}
	for name := range sent {
		if q, asked := questionNamed(record.Questions, name); asked {
			named[fieldIdentity(q)] = true
		}
	}
	return named
}

func (w rowWrite) carryingOver(old agencymodels.RecordRow, record agencymodels.Record, extras []mwanachamaagency.ExtraDetail) rowWrite {
	changed, replaced := fieldsNamedIn(record, w.Answers), fieldsNamedIn(record, w.PlaceRefs)
	answers := map[string]string{}
	for name, value := range old.Answers {
		q, asked := questionNamed(record.Questions, name)
		added := slices.ContainsFunc(extras, func(e mwanachamaagency.ExtraDetail) bool { return e.Prompt == name })
		if (asked && !changed[fieldIdentity(q)]) || (!asked && added) {
			answers[name] = value
		}
	}
	maps.Copy(answers, w.Answers)
	refs := map[string]string{}
	for name, ref := range old.PlaceRefs {
		q, asked := questionNamed(record.Questions, name)
		if asked && !replaced[fieldIdentity(q)] && givenAnswerOf(answers, q) == answerOf(old.Answers, q) {
			refs[name] = ref
		}
	}
	maps.Copy(refs, w.PlaceRefs)
	w.Answers, w.PlaceRefs = answers, refs
	return w
}
