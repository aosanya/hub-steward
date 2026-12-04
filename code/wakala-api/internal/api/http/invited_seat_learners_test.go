package http

import (
	"context"
	"net/http"
	"strings"
	"testing"

	mwanachamaactor "github.com/aosanya/mwanachama-backend-actor"

	"wakalaserver/internal/agencies"
)

func TestInvitedSeats_AnAcceptedSeatSeesTheGroupAndIsNotListedAmongItsLearners(t *testing.T) {
	tw := newInvitedSeatWorld(t, true)
	ctx := context.Background()
	reg := tw.walk.deps.Registry
	lead, err := tw.um.CreateRoleKind(ctx, mwanachamaactor.RoleKind{Name: "Lead", LeadsGroup: true})
	if err != nil {
		t.Fatalf("CreateRoleKind: %v", err)
	}
	if _, err := tw.um.SetRoleKindLeadsGroup(ctx, lead.ID, true); err != nil {
		t.Fatalf("SetRoleKindLeadsGroup: %v", err)
	}
	person := func(name string) string {
		actor, err := tw.um.CreateActor(ctx, mwanachamaactor.Actor{DisplayName: name})
		if err != nil {
			t.Fatalf("CreateActor %s: %v", name, err)
		}
		if err := reg.AddMember(ctx, tw.walk.instance, actor.ID, agencies.RoleResident); err != nil {
			t.Fatalf("AddMember %s: %v", name, err)
		}
		if _, err := tw.um.AssignGroup(ctx, mwanachamaactor.ActorGroupAssignment{ActorID: actor.ID, GroupID: tw.groupID}); err != nil {
			t.Fatalf("AssignGroup %s: %v", name, err)
		}
		return actor.ID
	}
	leader, learner := person("Ms Okoro"), person("Amina")
	if _, err := tw.um.GrantRole(ctx, mwanachamaactor.ActorRoleAssignment{ActorID: leader, GroupID: tw.groupID, KindID: lead.ID}); err != nil {
		t.Fatalf("GrantRole: %v", err)
	}
	_, added := tw.add(t, tw.groupID, helperEmail, tw.walk.owner)
	helperID := "invited-" + helperEmail
	helper := tw.walk.cookieFor(t, helperID)
	if code, body := tw.accept(t, added["id"].(string), helper); code != http.StatusOK {
		t.Fatalf("accept: %d %v", code, body)
	}
	if _, err := tw.um.SetActorDisplayName(ctx, helperID, "Mr Banda"); err != nil {
		t.Fatalf("SetActorDisplayName: %v", err)
	}

	mine := tw.walk.call(t, "GET", tw.path+"/actor/groups/mine", nil, helper)
	if mine.Code != http.StatusOK || !strings.Contains(mine.Body.String(), tw.groupID) {
		t.Fatalf("the accepted seat's groups: %d %s", mine.Code, mine.Body.String())
	}
	rec := tw.walk.call(t, "GET", tw.path+"/groups/"+tw.groupID+"/standings", nil, tw.walk.cookieFor(t, leader))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), learner) || strings.Contains(rec.Body.String(), helperID) {
		t.Fatalf("standings: %d %s, want the learner and not the accepted seat", rec.Code, rec.Body.String())
	}
	desk := setDesk{caller: leader, directory: tw.um, invited: invitedSeatHolders{reg: reg, directory: tw.um, instanceID: tw.walk.instance}}
	targets, err := desk.learnersOf(ctx, tw.groupID)
	if err != nil || len(targets) != 1 || targets[0].ID != learner {
		t.Fatalf("people a page can be set for: %+v err=%v, want only the learner", targets, err)
	}
	if _, err := desk.groupOfLearnerToAim(ctx, helperID); err == nil {
		t.Fatalf("a page can be aimed at the accepted seat as a learner")
	}
}
