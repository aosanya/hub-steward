package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	agencymodels "github.com/aosanya/mwanachama-backend-agency/models"
	ai "github.com/aosanya/mwanachama-backend-ai"
)

func (w groupRoleWalk) aiMappedTo(t *testing.T, name, agencyRoleID string) (ai.Manager, ai.AIRole) {
	t.Helper()
	ctx := context.Background()
	w.deps.AI = NewAIResolver(w.db, w.deps.Registry, []byte("0123456789abcdef0123456789abcdef"))
	manager, err := w.deps.AI(ctx, w.instance)
	if err != nil {
		t.Fatalf("AI manager: %v", err)
	}
	made, err := manager.CreateAIRole(ctx, w.instance, ai.AIRoleInput{Name: name, Status: "enabled"})
	if err != nil {
		t.Fatalf("CreateAIRole: %v", err)
	}
	mapped, err := manager.SetAIRoleMapping(ctx, w.instance, made.ID, ai.AIRoleMappingInput{AgencyRoleID: agencyRoleID})
	if err != nil {
		t.Fatalf("SetAIRoleMapping: %v", err)
	}
	return manager, mapped
}

func TestRepublishedRole_TheAIGatewayFindsTheAIRoleMappedBeforeTheRepublish(t *testing.T) {
	w := consentRepublishedWalk(t)
	agent := w.agentIn(t, "Writer agent", "Writers")
	w.giveRole(t, "Writers", "Reader")
	manager, mapped := w.aiMappedTo(t, "Writer", w.roles["Reader"])
	w.republishRole(t, "v1", "Reader", grantingPermissions("ai.use"))

	req := httptest.NewRequest(http.MethodPost, "/", nil).WithContext(w.asSubject(agent))
	req.SetPathValue("instanceID", w.instance)
	_, roleID, ok := w.deps.aiGatewayCaller(w.deps.Registry)(req)
	if !ok {
		t.Fatal("the gateway does not know an agent whose live role carries ai.use")
	}
	found, err := manager.ResolveAgencyRole(context.Background(), w.instance, roleID)
	if err != nil {
		t.Fatalf("no AI role speaks for the seat the gateway named (%s): %v", roleID, err)
	}
	if found.AIRoleID != mapped.ID {
		t.Fatalf("the gateway reached AI role %s, want %s", found.AIRoleID, mapped.ID)
	}
}

func TestRepublishedRole_TheSeatBriefOfAnAIRoleReadsTheLiveRole(t *testing.T) {
	w := consentRepublishedWalk(t)
	manager, mapped := w.aiMappedTo(t, "Reader assistant", w.roles["Reader"])
	w.republishRole(t, "v1", "Reader", func(r *agencymodels.Role) { r.Description = "Reads the board after the republish" })

	source := seatBriefSource{reg: w.deps.Registry, ai: manager}
	text, err := source.AgencyInstructions(context.Background(), w.instance, mapped.ID)
	if err != nil {
		t.Fatalf("AgencyInstructions: %v", err)
	}
	if !strings.Contains(text, "Reads the board after the republish") {
		t.Fatalf("the seat brief reads %q, want the live role's description", text)
	}
	parts, err := source.AgencyInstructionParts(context.Background(), w.instance, mapped.ID)
	if err != nil {
		t.Fatalf("AgencyInstructionParts: %v", err)
	}
	if len(parts) == 0 || !strings.Contains(parts[0].Text, "Reads the board after the republish") {
		t.Fatalf("the seat parts read %+v, want the live role's description", parts)
	}
}

func TestRepublishedRole_TheGroupRolesListNamesTheLiveRoleAndTakesItByItsLiveID(t *testing.T) {
	w := consentRepublishedWalk(t)
	group := w.group(t, "Support")
	if rec := w.call(t, "POST", w.groupRolesPath(), map[string]any{"group_id": group, "agency_role_id": w.roles["Reader"]}, w.owner); rec.Code != http.StatusCreated {
		t.Fatalf("owner gives the role: %d %s", rec.Code, rec.Body.String())
	}
	live := w.republishRole(t, "v1", "Reader", grantingPermissions("task.read"))

	rec := w.call(t, "GET", w.groupRolesPath()+"?group_id="+group, nil, w.owner)
	items, _ := decodeObject(t, rec)["items"].([]any)
	if rec.Code != http.StatusOK || len(items) != 1 {
		t.Fatalf("list the group's roles: %d %s", rec.Code, rec.Body.String())
	}
	if first, _ := items[0].(map[string]any); first["agency_role_id"] != live || first["role_name"] != "Reader" {
		t.Fatalf("listed group role = %v, want the live Reader %s", items[0], live)
	}
	if rec := w.call(t, "DELETE", w.groupRolesPath()+"/"+group+"/"+live, nil, w.owner); rec.Code != http.StatusOK {
		t.Fatalf("owner takes the role by its live id: %d %s", rec.Code, rec.Body.String())
	}
	rec = w.call(t, "GET", w.groupRolesPath()+"?group_id="+group, nil, w.owner)
	if items, _ := decodeObject(t, rec)["items"].([]any); len(items) != 0 {
		t.Fatalf("after taking the live role the group still holds %v", items)
	}
}
