package guardianship

import (
	"context"

	"github.com/aosanya/mwanachama-backend-actor/models"
)

func (d Desk) Children(ctx context.Context, callerID string) ([]Child, error) {
	out := []Child{}
	if callerID == "" {
		return out, nil
	}
	delegations, err := d.Delegations.ListDelegationsOfKind(ctx, callerID, GuardianKind)
	if err != nil {
		return nil, err
	}
	at := d.Now().UTC().Format(models.TimeLayout)
	seen := map[string]bool{}
	for _, delegation := range delegations {
		if delegation.DelegateID != callerID || seen[delegation.SubjectID] || delegation.StateAt(at) != models.DelegationAccepted {
			continue
		}
		seen[delegation.SubjectID] = true
		child, err := d.Actors.GetActor(ctx, delegation.SubjectID)
		if err != nil {
			return nil, err
		}
		out = append(out, Child{ID: child.ID, Name: child.DisplayName})
	}
	return out, nil
}

func (d Desk) PagesFor(ctx context.Context, callerID, childID string) ([]Page, error) {
	if err := d.mayAct(ctx, callerID, childID); err != nil {
		return nil, err
	}
	forms, err := d.Pages.ListReachingPerson(ctx, childID)
	if err != nil {
		return nil, err
	}
	out := make([]Page, 0, len(forms))
	for _, form := range forms {
		out = append(out, Page{ID: form.ID, Title: form.Title})
	}
	return out, nil
}
