package http

import (
	"context"
	"errors"
	"time"

	"wakalaserver/internal/guardianship"
)

func (k markingDesk) mayMark(ctx context.Context, memberID string) error {
	if k.caller == memberID {
		return errMarkOwnWork
	}
	return k.mentors(ctx, memberID)
}

func (k markingDesk) mayRead(ctx context.Context, memberID string) error {
	err := k.mayMark(ctx, memberID)
	if !errors.Is(err, errMarkRefused) {
		return err
	}
	guardian, guardErr := guardianship.IsGuardian(ctx, k.directory, k.caller, memberID, time.Now())
	if guardErr != nil {
		return guardErr
	}
	if guardian {
		return nil
	}
	return errMarkRefused
}

func (k markingDesk) mentors(ctx context.Context, memberID string) error {
	seats, err := k.directory.ListGroupsForActor(ctx, memberID)
	if err != nil {
		return err
	}
	for _, seat := range seats {
		if seat.Deleted {
			continue
		}
		leads, err := k.directory.IsGroupLeader(ctx, seat.GroupID, k.caller)
		if err != nil {
			return err
		}
		if leads {
			return nil
		}
	}
	return errMarkRefused
}
