package http

import (
	"context"

	mwanachamaactor "github.com/aosanya/mwanachama-backend-actor"
)

func ledSeats(ctx context.Context, directory mwanachamaactor.UserManager, leaderID, memberID string) ([]string, error) {
	seats, err := directory.ListGroupsForActor(ctx, memberID)
	if err != nil {
		return nil, err
	}
	var led []string
	for _, seat := range seats {
		if seat.Deleted {
			continue
		}
		leads, err := directory.IsGroupLeader(ctx, seat.GroupID, leaderID)
		if err != nil {
			return nil, err
		}
		if leads {
			led = append(led, seat.GroupID)
		}
	}
	return led, nil
}
