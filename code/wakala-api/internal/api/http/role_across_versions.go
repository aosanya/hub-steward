package http

import (
	"context"

	mwanachamaagency "github.com/aosanya/mwanachama-backend-agency"
)

func roleKeyOf(ctx context.Context, m mwanachamaagency.AgencyManager, roleID string) string {
	role, err := m.GetRole(ctx, roleID)
	if err != nil || role.Code == "" {
		return roleID
	}
	return role.Code
}

func sameRoleKey(ctx context.Context, m mwanachamaagency.AgencyManager, a, b string) bool {
	return a == b || roleKeyOf(ctx, m, a) == roleKeyOf(ctx, m, b)
}
