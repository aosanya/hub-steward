package http

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	mwanachamaactor "github.com/aosanya/mwanachama-backend-actor"

	"wakalaserver/internal/agencies"
)

func groupIDsOf(t *testing.T, um mwanachamaactor.UserManager, actorID string) []string {
	t.Helper()
	held, err := um.ListGroupsForActor(context.Background(), actorID)
	if err != nil {
		t.Fatalf("ListGroupsForActor: %v", err)
	}
	ids := []string{}
	for _, a := range held {
		ids = append(ids, a.GroupID)
	}
	slices.Sort(ids)
	return ids
}

func TestMemberPin_LeavingOneOfSeveralGroupsKeepsTheMembershipSignInAndOtherGroups(t *testing.T) {
	c := memberWorldOf(t)
	ctx := context.Background()
	reg := c.walk.deps.Registry
	um, err := reg.ActorManager(ctx, c.walk.instance)
	if err != nil {
		t.Fatalf("ActorManager: %v", err)
	}
	member, code := c.addMember(t, c.leader, c.groupID, "Amina", "4821")
	if _, err := um.AssignGroup(ctx, mwanachamaactor.ActorGroupAssignment{ActorID: member, GroupID: c.otherGroup}); err != nil {
		t.Fatalf("AssignGroup: %v", err)
	}

	rec := c.walk.call(t, "DELETE", "/instances/"+c.walk.instance+"/members/"+member+"/groups/"+c.groupID, nil, c.walk.owner)
	if rec.Code != http.StatusOK {
		t.Fatalf("remove from one group: %d %s", rec.Code, rec.Body.String())
	}
	if role, err := reg.RoleOf(ctx, c.walk.instance, member); err != nil || role != agencies.RoleResident {
		t.Fatalf("role %q err=%v, want resident still", role, err)
	}
	if got := groupIDsOf(t, um, member); !slices.Equal(got, []string{c.otherGroup}) {
		t.Fatalf("groups %v, want only %s", got, c.otherGroup)
	}
	signed := c.signIn(code, "4821", "192.0.2.71")
	if signed.Code != http.StatusCreated {
		t.Fatalf("sign in after leaving one group: %d %s", signed.Code, signed.Body.String())
	}
	work := c.walk.call(t, "GET", "/instances/"+c.walk.instance+"/forms/my-work", nil, signed.Result().Cookies()[0])
	if work.Code != http.StatusOK {
		t.Fatalf("work after leaving one group: %d %s", work.Code, work.Body.String())
	}
	codes := c.walk.call(t, "GET", "/instances/"+c.walk.instance+"/groups/"+c.otherGroup+"/sign-in-codes", nil, c.otherLeader)
	if codes.Code != http.StatusOK || !strings.Contains(codes.Body.String(), member) {
		t.Fatalf("the other group's codes: %d %s", codes.Code, codes.Body.String())
	}
}

func TestInvitedSeats_ASeatInSeveralGroupsIsLeftOutOfEachAndSurvivesLeavingOne(t *testing.T) {
	tw := newInvitedSeatWorld(t, true)
	ctx := context.Background()
	reg := tw.walk.deps.Registry
	helperID := "invited-" + helperEmail
	helper := tw.walk.cookieFor(t, helperID)
	for _, group := range []string{tw.groupID, tw.otherID} {
		code, added := tw.add(t, group, helperEmail, tw.walk.owner)
		if code != http.StatusAccepted {
			t.Fatalf("invite: %d %v", code, added)
		}
		if code, body := tw.accept(t, added["id"].(string), helper); code != http.StatusOK {
			t.Fatalf("accept: %d %v", code, body)
		}
	}
	notListed := func(group string) {
		t.Helper()
		desk := setDesk{caller: "someone", directory: tw.um, invited: invitedSeatHolders{reg: reg, directory: tw.um, instanceID: tw.walk.instance}}
		targets, err := desk.learnersOf(ctx, group)
		if err != nil || len(targets) != 0 {
			t.Fatalf("learners of %s: %+v err=%v, want none", group, targets, err)
		}
		book, err := openStandingDesk(ctx, reg, tw.walk.instance)
		if err != nil {
			t.Fatalf("openStandingDesk: %v", err)
		}
		members, err := book.membersOf(ctx, group)
		if err != nil || len(members) != 0 {
			t.Fatalf("standings of %s: %+v err=%v, want none", group, members, err)
		}
	}
	if _, err := tw.um.SetActorDisplayName(ctx, helperID, "Mr Banda"); err != nil {
		t.Fatalf("SetActorDisplayName: %v", err)
	}
	notListed(tw.groupID)
	notListed(tw.otherID)

	rec := tw.walk.call(t, "DELETE", tw.path+"/members/"+helperID+"/groups/"+tw.groupID, nil, tw.walk.owner)
	if rec.Code != http.StatusOK {
		t.Fatalf("remove from one group: %d %s", rec.Code, rec.Body.String())
	}
	if role, err := reg.RoleOf(ctx, tw.walk.instance, helperID); err != nil || role != agencies.RoleResident {
		t.Fatalf("role %q err=%v, want resident still", role, err)
	}
	if got := groupIDsOf(t, tw.um, helperID); !slices.Equal(got, []string{tw.otherID}) {
		t.Fatalf("groups %v, want only %s", got, tw.otherID)
	}
	mine := tw.walk.call(t, "GET", tw.path+"/actor/groups/mine", nil, helper)
	if mine.Code != http.StatusOK || !strings.Contains(mine.Body.String(), tw.otherID) || strings.Contains(mine.Body.String(), tw.groupID) {
		t.Fatalf("groups seen after leaving one: %d %s", mine.Code, mine.Body.String())
	}
	if rows := tw.list(t, tw.otherID, tw.walk.owner); len(rows) != 1 || rows[0]["id"] != helperID {
		t.Fatalf("the other group's seats: %v", rows)
	}
	notListed(tw.otherID)

	if _, err := tw.um.AssignGroup(ctx, mwanachamaactor.ActorGroupAssignment{ActorID: helperID, GroupID: tw.groupID}); err != nil {
		t.Fatalf("AssignGroup: %v", err)
	}
	desk := setDesk{caller: "someone", directory: tw.um, invited: invitedSeatHolders{reg: reg, directory: tw.um, instanceID: tw.walk.instance}}
	targets, err := desk.learnersOf(ctx, tw.groupID)
	if err != nil || len(targets) != 1 || targets[0].ID != helperID {
		t.Fatalf("a former seat holder added as a learner: %+v err=%v, want listed", targets, err)
	}
}
