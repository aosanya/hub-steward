package http

import (
	"context"
	"slices"
	"testing"

	mwanachamaactor "github.com/aosanya/mwanachama-backend-actor"
	mwanachamaagency "github.com/aosanya/mwanachama-backend-agency"
	agencymodels "github.com/aosanya/mwanachama-backend-agency/models"

	"wakalaserver/internal/agencies"
)

const consentListAction = "custody.consent_version.list"

func (w groupRoleWalk) republishRole(t *testing.T, fromVersion, role string, change func(*agencymodels.Role)) string {
	t.Helper()
	ctx := context.Background()
	mgr, err := w.deps.Registry.AgencyManager(ctx, w.instance)
	if err != nil {
		t.Fatalf("AgencyManager: %v", err)
	}
	draft, err := mgr.CreateDraft(ctx, "republish "+role, fromVersion, "publication")
	if err != nil {
		t.Fatalf("fork %s: %v", fromVersion, err)
	}
	roles, err := mgr.ListRoles(ctx, draft.ID, mwanachamaagency.RoleFilter{})
	if err != nil {
		t.Fatalf("ListRoles: %v", err)
	}
	forkedID := ""
	for _, r := range roles {
		if r.Name == role {
			change(&r)
			if _, err := mgr.UpdateRole(ctx, r); err != nil {
				t.Fatalf("UpdateRole %s: %v", role, err)
			}
			forkedID = r.ID
		}
	}
	w.draftID = draft.ID
	w.publish(t)
	return forkedID
}

func (w groupRoleWalk) agentIn(t *testing.T, name, group string) string {
	t.Helper()
	ctx := context.Background()
	um := w.directory(t)
	actor, err := um.CreateActor(ctx, mwanachamaactor.Actor{DisplayName: name})
	if err != nil {
		t.Fatalf("CreateActor: %v", err)
	}
	if err := w.deps.Registry.AddMember(ctx, w.instance, actor.ID, agencies.RoleAgent); err != nil {
		t.Fatalf("AddMember: %v", err)
	}
	groupID := w.group(t, group)
	w.tagGroup(t, groupID)
	if _, err := um.AssignGroup(ctx, mwanachamaactor.ActorGroupAssignment{ActorID: actor.ID, GroupID: groupID}); err != nil {
		t.Fatalf("AssignGroup %s: %v", group, err)
	}
	w.joinedGroup(t, actor.ID, groupID, true)
	return actor.ID
}

func (w groupRoleWalk) callerCtx(subject string) context.Context {
	return withPartitionContext(w.asSubject(subject), w.instance)
}

func grantingPermissions(codes ...string) func(*agencymodels.Role) {
	return func(r *agencymodels.Role) { r.Permissions = codes }
}

func TestRepublishedRole_AdmissionReadsThePermissionAddedAtTheRepublish(t *testing.T) {
	w := consentRepublishedWalk(t)
	id, _ := w.resident(t, "Director", "Directors")
	w.giveRole(t, "Directors", "Reader")
	w.republishRole(t, "v1", "Reader", grantingPermissions("consent.publish"))

	if !w.deps.admittedByAgency(w.callerCtx(id), id, consentListAction) {
		t.Fatal("a resident seated before the republish is refused the permission the live role now carries")
	}
	if !w.deps.callerHoldsAction(w.callerCtx(id), agencies.RoleResident, consentListAction) {
		t.Fatal("the audit check refuses a resident the permission the live role now carries")
	}
}

func TestRepublishedRole_AdmissionRefusesThePermissionDroppedAtTheRepublish(t *testing.T) {
	w := consentRepublishedWalk(t)
	id, _ := w.resident(t, "Director", "Directors")
	granted := w.republishRole(t, "v1", "Reader", grantingPermissions("consent.publish"))
	w.giveRoleByID(t, "Directors", granted)
	w.republishRole(t, "v2", "Reader", grantingPermissions("task.read"))

	if w.deps.admittedByAgency(w.callerCtx(id), id, consentListAction) {
		t.Fatal("a resident keeps a permission the live role no longer carries")
	}
}

func TestRepublishedRole_AnAgentHoldsThePermissionAddedAtTheRepublish(t *testing.T) {
	w := consentRepublishedWalk(t)
	agent := w.agentIn(t, "Clerk agent", "Clerks")
	w.giveRole(t, "Clerks", "Reader")
	w.republishRole(t, "v1", "Reader", grantingPermissions("consent.publish"))

	gate := agentPermissioned(agencies.RoleAgent, w.deps.Registry, w.deps.agencyRolePermissions, nil)
	if err := gate(w.callerCtx(agent), consentListAction); err != nil {
		t.Fatalf("an agent seated before the republish is refused the permission the live role now carries: %v", err)
	}
	if !w.deps.callerHoldsAction(w.callerCtx(agent), agencies.RoleAgent, consentListAction) {
		t.Fatal("the audit check refuses an agent the permission the live role now carries")
	}
}

func TestRepublishedRole_AnAgentSeatedBeforeTheRepublishHoldsTheLiveStepRole(t *testing.T) {
	w := consentRepublishedWalk(t)
	agent := w.agentIn(t, "Clerk agent", "Clerks")
	w.giveRole(t, "Clerks", "Reader")
	live := w.republishRole(t, "v1", "Reader", grantingPermissions("task.read"))

	ctx := withPartitionContext(context.Background(), w.instance)
	mgr, err := w.deps.Registry.AgencyManager(ctx, w.instance)
	if err != nil {
		t.Fatalf("AgencyManager: %v", err)
	}
	holders, err := w.deps.declarationHolders(ctx, mgr, w.instance, live)
	if err != nil {
		t.Fatalf("declarationHolders: %v", err)
	}
	if !slices.Contains(holders, agent) {
		t.Fatalf("the holders of the live step role are %v, want the agent seated at v1", holders)
	}
}
