package http

import (
	"context"
	"errors"
	"strings"

	actor "github.com/aosanya/mwanachama-backend-actor"
	"github.com/aosanya/mwanachama-backend-actor/models"

	"wakalaserver/internal/withdrawal"
)

var errErasureUnavailable = errors.New("erase: what this person holds cannot be reached, so nothing was erased")

type erasesWhatItHolds struct {
	actor.UserManager
	services   withdrawal.ServicesFor
	instanceID string
}

func (e erasesWhatItHolds) EraseActor(ctx context.Context, actorID, erasedBy string) (models.ActorErasure, error) {
	if strings.TrimSpace(actorID) == "" || strings.TrimSpace(erasedBy) == "" {
		return e.UserManager.EraseActor(ctx, actorID, erasedBy)
	}
	if e.services == nil {
		return models.ActorErasure{}, errErasureUnavailable
	}
	held, ok := e.services(ctx, e.instanceID)
	if !ok {
		return models.ActorErasure{}, errErasureUnavailable
	}
	if err := withdrawal.RefuseWhileSoleLeader(ctx, e.UserManager, actorID); err != nil {
		return models.ActorErasure{}, err
	}
	if err := withdrawal.EraseHeld(ctx, held, actorID); err != nil {
		return models.ActorErasure{}, err
	}
	return e.UserManager.EraseActor(ctx, actorID, erasedBy)
}
