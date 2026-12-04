package http

import (
	"context"
	"net/http"
	"testing"

	"wakalaserver/internal/agencies"
)

func TestMemberPin_ANewMemberBelongsToTheAgencyAndReadsTheirWork(t *testing.T) {
	c := memberWorldOf(t)
	member, code := c.addMember(t, c.leader, c.groupID, "Amina", "4821")

	role, err := c.walk.deps.Registry.RoleOf(context.Background(), c.walk.instance, member)
	if err != nil || role != agencies.RoleResident {
		t.Fatalf("role of the new member %q err=%v, want resident", role, err)
	}
	signed := c.signIn(code, "4821", "192.0.2.70")
	if signed.Code != http.StatusCreated || len(signed.Result().Cookies()) == 0 {
		t.Fatalf("sign in: %d %s", signed.Code, signed.Body.String())
	}
	cookie := signed.Result().Cookies()[0]
	rec := c.walk.call(t, "GET", "/instances/"+c.walk.instance+"/forms/my-work", nil, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("the new member reads their work: %d %s, want 200", rec.Code, rec.Body.String())
	}
}

func TestMemberPin_AMemberWhosePINCannotBeKeptIsLeftNowhere(t *testing.T) {
	c := memberWorldOf(t)
	ctx := context.Background()
	um, err := c.walk.deps.Registry.ActorManager(ctx, c.walk.instance)
	if err != nil {
		t.Fatalf("ActorManager: %v", err)
	}
	before, err := c.walk.deps.Registry.Members(ctx, c.walk.instance)
	if err != nil {
		t.Fatalf("Members: %v", err)
	}
	var tables []string
	if err := c.walk.db.Raw("SELECT name FROM sqlite_master WHERE type = 'table' AND name LIKE '%member_pin%'").Scan(&tables).Error; err != nil || len(tables) == 0 {
		t.Fatalf("PIN tables %v err=%v", tables, err)
	}
	for _, table := range tables {
		if err := c.walk.db.Migrator().DropTable(table); err != nil {
			t.Fatalf("DropTable %s: %v", table, err)
		}
	}

	rec := c.walk.call(t, "POST", c.memberrenPath(c.groupID), map[string]any{"name": "Amina", "pin": "4821"}, c.leader)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("add with nowhere to keep the PIN: %d %s, want 500", rec.Code, rec.Body.String())
	}
	after, err := c.walk.deps.Registry.Members(ctx, c.walk.instance)
	if err != nil || len(after) != len(before) {
		t.Fatalf("agency members %d err=%v, want the %d held before", len(after), err, len(before))
	}
	page, err := um.ListGroupMembers(ctx, c.groupID, 0, 50, "")
	if err != nil || page.Total != 0 {
		t.Fatalf("group members %+v err=%v, want none", page, err)
	}
}
