package http

import (
	"context"
	"slices"
	"testing"
)

var residentConsentTools = []string{
	"custody_get_in_force_consent",
	"custody_get_my_consent",
	"custody_agree_consent",
	"custody_withdraw_consent",
}

func residentConsentWalk(t *testing.T) groupRoleWalk {
	t.Helper()
	w := newGroupRoleWalk(t)
	runsModules(t, w.instance, "custody", "comm", "forms")
	w.deps.rolePermissionsOverride = func(_ context.Context, roleID string) ([]string, error) {
		if roleID == w.roles["Reader"] {
			return []string{"task.read"}, nil
		}
		return nil, nil
	}
	return w
}

func (w groupRoleWalk) hiddenFromResident(t *testing.T, id string) []string {
	t.Helper()
	hidden, err := newMCPServers(w.deps).hiddenFrom(w.asSubject(id), id)
	if err != nil {
		t.Fatalf("hiddenFrom: %v", err)
	}
	return hidden
}

func TestResidentConsentToolsListed_AResidentWhoseGroupRoleHoldsOtherPermissionsStillSeesTheFourConsentTools(t *testing.T) {
	w := residentConsentWalk(t)
	id, _ := w.resident(t, "Amina", "Support")
	w.giveRole(t, "Support", "Reader")
	hidden := w.hiddenFromResident(t, id)
	for _, tool := range residentConsentTools {
		if slices.Contains(hidden, tool) {
			t.Errorf("%s is hidden from a resident whose group role holds task.read", tool)
		}
	}
}

func TestResidentConsentToolsListed_AResidentWithNoGroupRoleSeesTheFourConsentTools(t *testing.T) {
	w := residentConsentWalk(t)
	id, _ := w.resident(t, "Amina", "Support")
	hidden := w.hiddenFromResident(t, id)
	for _, tool := range residentConsentTools {
		if slices.Contains(hidden, tool) {
			t.Errorf("%s is hidden from a resident with no group role", tool)
		}
	}
}
