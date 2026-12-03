package http

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	mwanachamaagency "github.com/aosanya/mwanachama-backend-agency"
)

var penPaperTabletRoles = map[string][]string{
	"Adult":        {"group.manage", "group.view", "member.view", "notification.read"},
	"Group leader": {"ai.use", "application.decide", "application.file", "form.compose", "form.manage", "form.results", "form.send", "group.manage", "group.settings", "group.view", "join_request.decide", "member.add", "member.edit", "member.invite", "member.remove", "member.view", "notification.read", "role.assign"},
	"Tutor":        {"ai.use", "application.decide", "application.file", "form.compose", "form.manage", "form.results", "form.send", "group.view", "member.edit", "member.view", "notification.read"},
	"Learner":      {"chat.post", "chat.thread", "form.answer", "notification.raise"},
}

func penPaperTabletTemplate(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "console", "public", "templates", "penpapertablet.json"))
	if err != nil {
		t.Fatalf("the PenPaperTablet template is not in the console templates folder: %v", err)
	}
	return raw
}

func TestThePenPaperTabletTemplateImportsItsFourRolesWithTheirPermissions(t *testing.T) {
	walk, result := importDemoAgency(t, penPaperTabletTemplate(t))
	ctx := context.Background()
	mgr, err := walk.deps.Registry.AgencyManager(ctx, result.Instance.ID)
	if err != nil {
		t.Fatalf("AgencyManager: %v", err)
	}
	roles, err := mgr.ListRoles(ctx, result.DraftID, mwanachamaagency.RoleFilter{})
	if err != nil {
		t.Fatalf("ListRoles: %v", err)
	}
	got := map[string][]string{}
	for _, role := range roles {
		permissions := append([]string(nil), role.Permissions...)
		sort.Strings(permissions)
		got[role.Name] = permissions
	}
	if !reflect.DeepEqual(got, penPaperTabletRoles) {
		t.Fatalf("roles after import:\n got %v\nwant %v", got, penPaperTabletRoles)
	}
}

func TestThePenPaperTabletTemplateSwitchesOnActorCommAndForms(t *testing.T) {
	walk, result := importDemoAgency(t, penPaperTabletTemplate(t))
	ctx := context.Background()
	mgr, err := walk.deps.Registry.AgencyManager(ctx, result.Instance.ID)
	if err != nil {
		t.Fatalf("AgencyManager: %v", err)
	}
	modules, err := mgr.ListModules(ctx, result.DraftID, mwanachamaagency.ModuleFilter{})
	if err != nil {
		t.Fatalf("ListModules: %v", err)
	}
	var on []string
	for _, module := range modules {
		if module.Enabled {
			on = append(on, module.Code)
		}
	}
	sort.Strings(on)
	for _, code := range []string{"actor", "comm", "forms"} {
		if !contains(on, code) {
			t.Errorf("module %q is not on after import; on: %v", code, on)
		}
	}
	if contains(on, "custody") {
		t.Errorf("custody is on, the design leaves it to the owner (Q-152); on: %v", on)
	}
}

func TestThePenPaperTabletTemplateNamesNoCommunityAddressOrPerson(t *testing.T) {
	text := strings.ToLower(string(penPaperTabletTemplate(t)))
	for _, word := range []string{"siaya", "frankfurt", "http", "@", "street"} {
		if strings.Contains(text, word) {
			t.Errorf("the template contains %q", word)
		}
	}
}

func TestThePenPaperTabletTemplateNamesTheRoleKindOfInvitedSeats(t *testing.T) {
	walk, result := importDemoAgency(t, penPaperTabletTemplate(t))
	got, err := settingOf(t, walk, result.Instance.ID, "invited_seat_kind")
	if err != nil || got != "Tutor" {
		t.Fatalf("invited_seat_kind = %q, %v; want Tutor", got, err)
	}
}
