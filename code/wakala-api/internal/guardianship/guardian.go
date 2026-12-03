package guardianship

import (
	"context"
	"time"

	"github.com/aosanya/mwanachama-backend-actor/models"
)

const GuardianKind = "guardian"

type DelegationLister interface {
	ListDelegationsOfKind(ctx context.Context, actorID, kind string) ([]models.Delegation, error)
}

func IsGuardian(ctx context.Context, lister DelegationLister, callerID, childID string, now time.Time) (bool, error) {
	if callerID == "" || childID == "" {
		return false, nil
	}
	delegations, err := lister.ListDelegationsOfKind(ctx, callerID, GuardianKind)
	if err != nil {
		return false, err
	}
	at := now.UTC().Format(models.TimeLayout)
	for _, d := range delegations {
		if d.DelegateID == callerID && d.SubjectID == childID && d.StateAt(at) == models.DelegationAccepted {
			return true, nil
		}
	}
	return false, nil
}
