package http

import (
	"net/http"
	"strings"
	"testing"
)

func TestAddMemberRefusesANameAnotherLearnerHolds(t *testing.T) {
	c := memberWorldOf(t)
	c.addMember(t, c.leader, c.groupID, "Amina", "1234")

	for _, name := range []string{"Amina", "  amina ", "AMINA", "Amina\t"} {
		rec := c.walk.call(t, "POST", c.memberrenPath(c.groupID), map[string]any{"name": name, "pin": "5678"}, c.leader)
		if rec.Code != http.StatusConflict {
			t.Fatalf("name %q: want 409, got %d %s", name, rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "already") {
			t.Fatalf("name %q: the refusal should say the name is already used: %s", name, rec.Body.String())
		}
	}
}

func TestAddMemberRefusesTheSameNameInAnotherClassOfTheAgency(t *testing.T) {
	c := memberWorldOf(t)
	c.addMember(t, c.leader, c.groupID, "Amina", "1234")

	rec := c.walk.call(t, "POST", c.memberrenPath(c.otherGroup), map[string]any{"name": "Amina", "pin": "5678"}, c.otherLeader)
	if rec.Code != http.StatusConflict {
		t.Fatalf("want 409, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestAddMemberAllowsANameHeldOnlyByAnAdult(t *testing.T) {
	c := memberWorldOf(t)

	rec := c.walk.call(t, "POST", c.memberrenPath(c.groupID), map[string]any{"name": "Ms Okoro", "pin": "1234"}, c.leader)
	if rec.Code != http.StatusCreated {
		t.Fatalf("want 201, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestAddMemberAllowsADifferentName(t *testing.T) {
	c := memberWorldOf(t)
	c.addMember(t, c.leader, c.groupID, "Amina", "1234")
	c.addMember(t, c.leader, c.groupID, "Amina B", "5678")
}
