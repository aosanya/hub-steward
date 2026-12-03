package http

import (
	"context"

	mwanachamaactor "github.com/aosanya/mwanachama-backend-actor"

	"wakalaserver/internal/accounts"
	"wakalaserver/internal/agencies"
)

const groupCreateAction = "actor.group.create"

type groupStarterLeads struct {
	mwanachamaactor.UserManager
}

func startersLeadTheirGroups(m mwanachamaactor.UserManager, role, action string) mwanachamaactor.UserManager {
	if action != groupCreateAction || role == agencies.RoleOwner {
		return m
	}
	return groupStarterLeads{m}
}

func (g groupStarterLeads) CreateGroup(ctx context.Context, in mwanachamaactor.Group) (mwanachamaactor.Group, error) {
	group, err := g.UserManager.CreateGroup(ctx, in)
	if err != nil {
		return group, err
	}
	return group, g.seatStarter(ctx, group.ID)
}

func (g groupStarterLeads) seatStarter(ctx context.Context, groupID string) error {
	kindID, found, err := g.onlyLeadingKind(ctx)
	if err != nil || !found {
		return err
	}
	starter, err := g.UserManager.EnsureActor(ctx, accounts.IDFromContext(ctx))
	if err != nil {
		return err
	}
	_, err = g.UserManager.GrantRole(ctx, mwanachamaactor.ActorRoleAssignment{ActorID: starter.ID, GroupID: groupID, KindID: kindID})
	return err
}

func (g groupStarterLeads) onlyLeadingKind(ctx context.Context) (string, bool, error) {
	kinds, err := g.UserManager.ListRoleKinds(ctx)
	if err != nil {
		return "", false, err
	}
	var leading []string
	for _, kind := range kinds {
		if kind.LeadsGroup && !kind.Retired() {
			leading = append(leading, kind.ID)
		}
	}
	if len(leading) != 1 {
		return "", false, nil
	}
	return leading[0], true, nil
}
