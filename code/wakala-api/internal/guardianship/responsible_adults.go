package guardianship

import (
	"context"
	"time"

	"github.com/aosanya/mwanachama-backend-actor/models"
)

func ResponsibleAdults(ctx context.Context, lister DelegationLister, memberID string, now time.Time) ([]string, error) {
	if memberID == "" {
		return nil, nil
	}
	delegations, err := lister.ListDelegationsOfKind(ctx, memberID, GuardianKind)
	if err != nil {
		return nil, err
	}
	at := now.UTC().Format(models.TimeLayout)
	var adults []string
	for _, d := range delegations {
		if d.SubjectID == memberID && d.DelegateID != memberID && d.StateAt(at) == models.DelegationAccepted {
			adults = append(adults, d.DelegateID)
		}
	}
	return adults, nil
}
