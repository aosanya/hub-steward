package http

import (
	"context"

	mwanachamaactor "github.com/aosanya/mwanachama-backend-actor"

	"wakalaserver/internal/agencies"
)

type invitedSeatHolders struct {
	reg        agencies.Registry
	directory  mwanachamaactor.UserManager
	instanceID string
}

func (h invitedSeatHolders) in(ctx context.Context, groupID string) (map[string]bool, error) {
	held := map[string]bool{}
	if h.reg == nil {
		return held, nil
	}
	kind, found, err := invitedSeatKindOf(ctx, h.reg, h.directory, h.instanceID)
	if err != nil || !found {
		return held, err
	}
	holders, err := h.directory.ListRoleHolders(ctx, kind.ID, true)
	if err != nil {
		return nil, err
	}
	for _, holder := range holders {
		if holder.GroupID == groupID {
			held[holder.ActorID] = true
		}
	}
	return held, nil
}
