package http

import (
	"context"
	"slices"
	"strings"

	mwanachamaactor "github.com/aosanya/mwanachama-backend-actor"

	"wakalaserver/internal/agencies"
)

func (in importRequest) invitedSeatRole() (importRole, bool) {
	name, _ := textOf(in.Settings[agencies.InvitedSeatKindSetting])
	at := slices.IndexFunc(in.Roles, func(r importRole) bool {
		return strings.EqualFold(strings.TrimSpace(r.Name), strings.TrimSpace(name))
	})
	if name == "" || at < 0 {
		return importRole{}, false
	}
	return in.Roles[at], true
}

func (im *importer) applyInvitedSeatKind(ctx context.Context, reg agencies.Registry, instanceID string, in importRequest) {
	named, found := in.invitedSeatRole()
	if !found {
		return
	}
	createdID, created := im.roles.resolve(named.ID)
	if !created {
		createdID, created = im.roles.resolve(named.Code)
	}
	if !created {
		return
	}
	if err := im.createSeatKind(ctx, reg, instanceID, createdID); err != nil {
		im.fail("role kind for invited seats %q: %v", named.Name, err)
	}
}

func (im *importer) createSeatKind(ctx context.Context, reg agencies.Registry, instanceID, roleID string) error {
	role, err := im.mgr.GetRole(ctx, roleID)
	if err != nil {
		return err
	}
	directory, err := reg.ActorManager(ctx, instanceID)
	if err != nil {
		return err
	}
	definitionID := role.Code
	if definitionID == "" {
		definitionID = role.ID
	}
	_, err = directory.CreateRoleKind(ctx, mwanachamaactor.RoleKind{Name: role.Name, Description: role.Description, DefinitionRoleID: definitionID})
	return err
}
