package picturereader

import (
	"context"
	"time"

	mwanachamaactor "github.com/aosanya/mwanachama-backend-actor"
	mwanachamafiles "github.com/aosanya/mwanachama-backend-files"

	"wakalaserver/internal/guardianship"
	"wakalaserver/internal/photostore"
)

type Directory interface {
	guardianship.DelegationLister
	ListGroupsForActor(ctx context.Context, actorID string) ([]mwanachamaactor.ActorGroupAssignment, error)
	IsGroupLeader(ctx context.Context, groupID, actorID string) (bool, error)
}

type checker struct {
	directory Directory
	now       func() time.Time
}

func Check(directory Directory, now func() time.Time) mwanachamafiles.ReadCheck {
	c := checker{directory: directory, now: now}
	return c.standing
}

func (c checker) standing(ctx context.Context, caller string, folder mwanachamafiles.Folder, file mwanachamafiles.File) (mwanachamafiles.Standing, error) {
	if !photostore.IsPictureFolder(folder.Name) {
		return mwanachamafiles.StandingNone, nil
	}
	may, err := c.mayRead(ctx, caller, file.CreatedBy)
	if err != nil || !may {
		return mwanachamafiles.StandingNone, err
	}
	return mwanachamafiles.StandingReader, nil
}

func (c checker) mayRead(ctx context.Context, caller, memberID string) (bool, error) {
	if caller == "" || memberID == "" {
		return false, nil
	}
	if caller == memberID {
		return true, nil
	}
	responsible, err := guardianship.IsGuardian(ctx, c.directory, caller, memberID, c.now())
	if err != nil || responsible {
		return responsible, err
	}
	return c.mentorsAGroupOf(ctx, caller, memberID)
}

func (c checker) mentorsAGroupOf(ctx context.Context, caller, memberID string) (bool, error) {
	seats, err := c.directory.ListGroupsForActor(ctx, memberID)
	if err != nil {
		return false, err
	}
	for _, seat := range seats {
		if seat.Deleted || seat.GroupID == "" {
			continue
		}
		leads, err := c.directory.IsGroupLeader(ctx, seat.GroupID, caller)
		if err != nil || leads {
			return leads, err
		}
	}
	return false, nil
}
