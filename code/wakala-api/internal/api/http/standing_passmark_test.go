package http

import (
	"net/http"
	"testing"
)

func (w marksWorld) passmarkPath(groupID, conceptID string) string {
	return "/instances/" + w.instance + "/groups/" + groupID + "/concepts/" + conceptID + "/passmark"
}

func (w marksWorld) setPassmark(t *testing.T, conceptID string, total, percent int) {
	t.Helper()
	rec := w.call(t, "PUT", w.passmarkPath(w.groupID, conceptID), map[string]any{"total": total, "passmark_percent": percent}, w.leader)
	if rec.Code != http.StatusOK {
		t.Fatalf("set passmark: %d %s", rec.Code, rec.Body.String())
	}
}

func TestPassmark_AMentorOfTheGroupSetsAndReadsIt(t *testing.T) {
	w := newMarksWorld(t)
	w.setPassmark(t, "skill-1", 20, 80)
	w.setPassmark(t, "skill-1", 10, 100)
	rec := w.call(t, "GET", w.passmarkPath(w.groupID, "skill-1"), nil, w.leader)
	if rec.Code != http.StatusOK {
		t.Fatalf("read passmark: %d %s", rec.Code, rec.Body.String())
	}
	got := decodeObject(t, rec)
	if got["total"] != float64(10) || got["passmark_percent"] != float64(100) || got["concept_id"] != "skill-1" || got["group_id"] != w.groupID || got["set_by"] != w.leaderID {
		t.Fatalf("read %v", got)
	}
	if unset := w.call(t, "GET", w.passmarkPath(w.groupID, "skill-2"), nil, w.leader); unset.Code != http.StatusNotFound {
		t.Fatalf("an unset concept reads %d", unset.Code)
	}
}

func TestPassmark_RefusesATotalOrPercentOutOfRange(t *testing.T) {
	w := newMarksWorld(t)
	for _, bad := range []map[string]any{
		{"total": 0, "passmark_percent": 50},
		{"total": -1, "passmark_percent": 50},
		{"total": 5, "passmark_percent": 0},
		{"total": 5, "passmark_percent": 101},
		{"total": 2000000000, "passmark_percent": 50},
		{"passmark_percent": 50},
	} {
		if rec := w.call(t, "PUT", w.passmarkPath(w.groupID, "skill-1"), bad, w.leader); rec.Code != http.StatusBadRequest {
			t.Errorf("%v answered %d %s", bad, rec.Code, rec.Body.String())
		}
	}
	if rec := w.call(t, "PUT", w.passmarkPath(w.groupID, "a:b"), map[string]any{"total": 5, "passmark_percent": 50}, w.leader); rec.Code != http.StatusBadRequest {
		t.Errorf("a concept id with the scope separator answered %d", rec.Code)
	}
}

func TestPassmark_ANonMentorGetsTheAnswerOfAnUnknownGroup(t *testing.T) {
	w := newMarksWorld(t)
	w.setPassmark(t, "skill-1", 20, 80)
	unknown := w.call(t, "GET", w.passmarkPath("no-such-group", "skill-1"), nil, w.leader)
	if unknown.Code != http.StatusNotFound {
		t.Fatalf("an unknown group reads %d", unknown.Code)
	}
	body := map[string]any{"total": 1, "passmark_percent": 1}
	for name, as := range map[string]*http.Cookie{"member": w.member, "owner": w.owner, "mentor elsewhere": w.elsewhere} {
		for _, method := range []string{"GET", "PUT"} {
			var send any
			if method == "PUT" {
				send = body
			}
			rec := w.call(t, method, w.passmarkPath(w.groupID, "skill-1"), send, as)
			if rec.Code != unknown.Code || rec.Body.String() != unknown.Body.String() {
				t.Errorf("%s %s: %d %s, want %d %s", name, method, rec.Code, rec.Body.String(), unknown.Code, unknown.Body.String())
			}
		}
	}
	if rec := w.call(t, "GET", "/instances/"+w.instance+"/forms-catalog/records/passmark", nil, w.owner); rec.Code != http.StatusNotFound {
		t.Errorf("the generic record list of passmarks answered %d", rec.Code)
	}
}
