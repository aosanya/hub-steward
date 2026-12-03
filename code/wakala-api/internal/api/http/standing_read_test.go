package http

import (
	"net/http"
	"testing"
)

func (w marksWorld) memberStandingsPath(memberID string) string {
	return "/instances/" + w.instance + "/members/" + memberID + "/standings"
}

func (w marksWorld) groupStandingsPath(groupID string) string {
	return "/instances/" + w.instance + "/groups/" + groupID + "/standings"
}

func standingWorld(t *testing.T) marksWorld {
	t.Helper()
	w := newMarksWorld(t)
	w.setPassmark(t, "skill-1", 2, 100)
	w.markSkill(t, true, true)
	w.markDone(t, w.leader)
	return w
}

func levelOfSkill(t *testing.T, row map[string]any) float64 {
	t.Helper()
	held, _ := row["standings"].([]any)
	if len(held) != 1 {
		t.Fatalf("standings of %v", row)
	}
	one := held[0].(map[string]any)
	if rounds, _ := one["rounds"].([]any); one["concept_id"] != "skill-1" || len(rounds) != 1 {
		t.Fatalf("standing %v", one)
	}
	level, _ := one["level"].(float64)
	return level
}

func TestStandingRead_TheMemberTheResponsibleAdultAndAMentorReadAMember(t *testing.T) {
	w := standingWorld(t)
	for name, as := range map[string]*http.Cookie{"member": w.member, "responsible adult": w.responsibleAdult(t, true), "mentor": w.leader} {
		rec := w.call(t, "GET", w.memberStandingsPath(w.memberID), nil, as)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s reads %d %s", name, rec.Code, rec.Body.String())
		}
		got := decodeObject(t, rec)
		if got["member_id"] != w.memberID || got["name"] != "Wren" || levelOfSkill(t, got) != 2 {
			t.Fatalf("%s reads %v", name, got)
		}
	}
}

func TestStandingRead_AdminsAndStrangersGetTheAnswerOfAnUnknownMember(t *testing.T) {
	w := standingWorld(t)
	unknown := w.call(t, "GET", w.memberStandingsPath("no-such-member"), nil, w.leader)
	if unknown.Code != http.StatusNotFound {
		t.Fatalf("an unknown member reads %d", unknown.Code)
	}
	for name, as := range map[string]*http.Cookie{"owner": w.owner, "mentor elsewhere": w.elsewhere, "adult not yet accepted": w.responsibleAdult(t, false)} {
		rec := w.call(t, "GET", w.memberStandingsPath(w.memberID), nil, as)
		if rec.Code != unknown.Code || rec.Body.String() != unknown.Body.String() {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	if rec := w.call(t, "GET", "/instances/"+w.instance+"/forms-catalog/records/standing", nil, w.owner); rec.Code != http.StatusNotFound {
		t.Errorf("the generic record list of standings answered %d", rec.Code)
	}
}

func TestStandingRead_AMentorReadsTheGroupWithoutItsMentors(t *testing.T) {
	w := standingWorld(t)
	otherID, _ := w.otherMentor(t)
	rec := w.call(t, "GET", w.groupStandingsPath(w.groupID), nil, w.leader)
	if rec.Code != http.StatusOK {
		t.Fatalf("mentor reads %d %s", rec.Code, rec.Body.String())
	}
	got := decodeObject(t, rec)
	members, _ := got["members"].([]any)
	if got["group_id"] != w.groupID || len(members) != 1 {
		t.Fatalf("group %v (the other mentor is %s)", got, otherID)
	}
	row := members[0].(map[string]any)
	if row["member_id"] != w.memberID || levelOfSkill(t, row) != 2 {
		t.Fatalf("row %v", row)
	}
	unknown := w.call(t, "GET", w.groupStandingsPath("no-such-group"), nil, w.leader)
	if unknown.Code != http.StatusNotFound {
		t.Fatalf("an unknown group reads %d", unknown.Code)
	}
	for name, as := range map[string]*http.Cookie{"member": w.member, "owner": w.owner, "mentor elsewhere": w.elsewhere, "responsible adult": w.responsibleAdult(t, true)} {
		rec := w.call(t, "GET", w.groupStandingsPath(w.groupID), nil, as)
		if rec.Code != unknown.Code || rec.Body.String() != unknown.Body.String() {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
}
