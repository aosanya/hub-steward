package http

import (
	"context"
	"errors"
	"net/http"
	"testing"

	mwanachamaactor "github.com/aosanya/mwanachama-backend-actor"
)

func adultWhoMayStartGroups(t *testing.T) (stepRunWalk, string, *http.Cookie) {
	t.Helper()
	w := newStepRunWalk(t, referralPlan())
	perms := map[string][]string{"role-adult": {"group.manage", "group.view"}}
	w.deps.rolePermissionsOverride = func(_ context.Context, roleID string) ([]string, error) {
		p, ok := perms[roleID]
		if !ok {
			return nil, errors.New("unknown role")
		}
		return p, nil
	}
	path := "/instances/" + w.instance
	adult := w.cookieFor(t, "agent-adult")
	if rec := w.call(t, "POST", path+"/agents", map[string]any{"user_id": "agent-adult"}, w.owner); rec.Code != http.StatusCreated {
		t.Fatalf("owner adds agent: %d %s", rec.Code, rec.Body.String())
	}
	w.seatAs(t, "agent-adult", "role-adult")
	return w, path, adult
}

func ledGroupNames(t *testing.T, w stepRunWalk, path string, as *http.Cookie) []string {
	t.Helper()
	rec := w.call(t, "GET", path+"/actor/groups/led", nil, as)
	if rec.Code != http.StatusOK {
		t.Fatalf("list led groups: %d %s", rec.Code, rec.Body.String())
	}
	var names []string
	for _, row := range decodeObjects(t, rec) {
		name, _ := row["name"].(string)
		names = append(names, name)
	}
	return names
}

func TestGroupStarter_AdultWithOnlyTheAdultRoleLeadsTheGroupTheyStart(t *testing.T) {
	w, path, adult := adultWhoMayStartGroups(t)
	ctx := context.Background()
	um, err := w.deps.Registry.ActorManager(ctx, w.instance)
	if err != nil {
		t.Fatalf("ActorManager: %v", err)
	}
	if _, err := um.CreateRoleKind(ctx, mwanachamaactor.RoleKind{Name: "Group leader", LeadsGroup: true}); err != nil {
		t.Fatalf("CreateRoleKind: %v", err)
	}

	if rec := w.call(t, "POST", path+"/actor/groups", map[string]any{"name": "Maths circle"}, adult); rec.Code != http.StatusCreated {
		t.Fatalf("adult starts a group: %d %s", rec.Code, rec.Body.String())
	}

	got := ledGroupNames(t, w, path, adult)
	if len(got) != 1 || got[0] != "Maths circle" {
		t.Fatalf("groups led by the starter = %v, want [Maths circle]", got)
	}
}

func TestGroupStarter_NoSeatIsGrantedWhenTheAgencyHasNoLeadingSeatKind(t *testing.T) {
	w, path, adult := adultWhoMayStartGroups(t)

	if rec := w.call(t, "POST", path+"/actor/groups", map[string]any{"name": "Maths circle"}, adult); rec.Code != http.StatusCreated {
		t.Fatalf("adult starts a group: %d %s", rec.Code, rec.Body.String())
	}

	if got := ledGroupNames(t, w, path, adult); len(got) != 0 {
		t.Fatalf("groups led with no leading seat kind = %v, want none", got)
	}
}

func TestGroupStarter_NoSeatIsGrantedWhenSeveralSeatKindsLeadAGroup(t *testing.T) {
	w, path, adult := adultWhoMayStartGroups(t)
	ctx := context.Background()
	um, err := w.deps.Registry.ActorManager(ctx, w.instance)
	if err != nil {
		t.Fatalf("ActorManager: %v", err)
	}
	for _, name := range []string{"Group leader", "Co-leader"} {
		if _, err := um.CreateRoleKind(ctx, mwanachamaactor.RoleKind{Name: name, LeadsGroup: true}); err != nil {
			t.Fatalf("CreateRoleKind %s: %v", name, err)
		}
	}

	if rec := w.call(t, "POST", path+"/actor/groups", map[string]any{"name": "Maths circle"}, adult); rec.Code != http.StatusCreated {
		t.Fatalf("adult starts a group: %d %s", rec.Code, rec.Body.String())
	}

	if got := ledGroupNames(t, w, path, adult); len(got) != 0 {
		t.Fatalf("groups led with two leading seat kinds = %v, want none", got)
	}
}

func TestGroupStarter_OwnerStartingAGroupLeadsIt(t *testing.T) {
	w, path, _ := adultWhoMayStartGroups(t)
	ctx := context.Background()
	um, err := w.deps.Registry.ActorManager(ctx, w.instance)
	if err != nil {
		t.Fatalf("ActorManager: %v", err)
	}
	if _, err := um.CreateRoleKind(ctx, mwanachamaactor.RoleKind{Name: "Group leader", LeadsGroup: true}); err != nil {
		t.Fatalf("CreateRoleKind: %v", err)
	}

	if rec := w.call(t, "POST", path+"/actor/groups", map[string]any{"name": "Owner circle"}, w.owner); rec.Code != http.StatusCreated {
		t.Fatalf("owner starts a group: %d %s", rec.Code, rec.Body.String())
	}

	owner, err := um.EnsureActor(ctx, "test-owner")
	if err != nil {
		t.Fatalf("EnsureActor: %v", err)
	}
	led, err := um.ListLedGroups(ctx, owner.ID)
	if err != nil {
		t.Fatalf("ListLedGroups: %v", err)
	}
	if len(led) != 1 || led[0].Name != "Owner circle" {
		t.Fatalf("groups led by the owner = %v, want Owner circle", led)
	}
}
