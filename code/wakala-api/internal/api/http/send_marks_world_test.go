package http

import (
	"context"
	"net/http"
	"testing"

	mwanachamaactor "github.com/aosanya/mwanachama-backend-actor"

	"wakalaserver/internal/agencies"
)

type marksWorld struct {
	freeTextWalk
	formID    string
	criteria  []string
	sendID    string
	leader    *http.Cookie
	leaderID  string
	elsewhere *http.Cookie
	memberID  string
	member    *http.Cookie
}

func (w marksWorld) formPath() string { return w.forms + "/" + w.formID }

func (w marksWorld) toMarkListPath() string { return w.formPath() + "/sends/to-mark" }

func (w marksWorld) toMarkPath() string { return w.formPath() + "/sends/" + w.sendID + "/to-mark" }

func (w marksWorld) marksPath() string { return w.formPath() + "/sends/" + w.sendID + "/marks" }

func (w marksWorld) sendPath() string { return w.formPath() + "/sends/" + w.sendID }

func (w marksWorld) person(t *testing.T, name, groupID string, leads bool) (string, *http.Cookie) {
	t.Helper()
	ctx := context.Background()
	um, err := w.deps.Registry.ActorManager(ctx, w.instance)
	if err != nil {
		t.Fatalf("ActorManager: %v", err)
	}
	actor, err := um.CreateActor(ctx, mwanachamaactor.Actor{DisplayName: name})
	if err != nil {
		t.Fatalf("CreateActor: %v", err)
	}
	if err := w.deps.Registry.AddMember(ctx, w.instance, actor.ID, agencies.RoleResident); err != nil {
		t.Fatalf("AddMember: %v", err)
	}
	if _, err := um.AssignGroup(ctx, mwanachamaactor.ActorGroupAssignment{ActorID: actor.ID, GroupID: groupID}); err != nil {
		t.Fatalf("AssignGroup: %v", err)
	}
	if leads {
		kind, err := um.CreateRoleKind(ctx, mwanachamaactor.RoleKind{Name: "Lead " + name, LeadsGroup: true})
		if err != nil {
			t.Fatalf("CreateRoleKind: %v", err)
		}
		if _, err := um.SetRoleKindLeadsGroup(ctx, kind.ID, true); err != nil {
			t.Fatalf("SetRoleKindLeadsGroup: %v", err)
		}
		if _, err := um.GrantRole(ctx, mwanachamaactor.ActorRoleAssignment{ActorID: actor.ID, GroupID: groupID, KindID: kind.ID}); err != nil {
			t.Fatalf("GrantRole: %v", err)
		}
	}
	return actor.ID, w.cookieFor(t, actor.ID)
}

func newMarksWorld(t *testing.T) marksWorld {
	t.Helper()
	w := marksWorld{freeTextWalk: newFreeTextWalk(t)}
	form := w.created(t, w.forms, w.formBody(nil))
	w.formID, _ = form["id"].(string)
	for _, prompt := range []string{"7 + 5", "9 - 4"} {
		q := w.created(t, w.forms+"/"+w.formID+"/questions", map[string]any{"prompt": prompt, "answer_type": "free_text"})
		id, _ := q["question"].(map[string]any)["id"].(string)
		w.criteria = append(w.criteria, id)
	}
	w.created(t, w.forms+"/"+w.formID+"/targets", map[string]any{"chapter_id": w.groupID})
	if rec := w.call(t, "POST", w.formPath()+"/publish", map[string]any{}, w.owner); rec.Code != http.StatusOK {
		t.Fatalf("publish: %d %s", rec.Code, rec.Body.String())
	}
	w.member = w.resident
	send := w.call(t, "POST", w.formPath()+"/answers", map[string]any{"answers": []map[string]any{{"question_id": w.criteria[0], "value_text": "12"}}}, w.member)
	if send.Code >= 300 {
		t.Fatalf("the member sends: %d %s", send.Code, send.Body.String())
	}
	list := w.call(t, "GET", w.formPath()+"/submissions", nil, w.owner)
	if list.Code != http.StatusOK {
		t.Fatalf("list sends: %d %s", list.Code, list.Body.String())
	}
	for _, row := range decodeObjects(t, list) {
		w.sendID, _ = row["id"].(string)
		w.memberID, _ = row["member_id"].(string)
	}
	if w.sendID == "" {
		t.Fatalf("no send found in %s", list.Body.String())
	}
	w.leaderID, w.leader = w.person(t, "Mrs Okoye", w.groupID, true)
	other, err := w.directory(t).CreateGroup(context.Background(), mwanachamaactor.Group{Name: "Elsewhere"})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}
	_, w.elsewhere = w.person(t, "Mr Bello", other.ID, true)
	return w
}

func (w marksWorld) otherMentor(t *testing.T) (string, *http.Cookie) {
	t.Helper()
	return w.person(t, "Mr Adeyemi", w.groupID, true)
}

func (w marksWorld) directory(t *testing.T) mwanachamaactor.UserManager {
	t.Helper()
	um, err := w.deps.Registry.ActorManager(context.Background(), w.instance)
	if err != nil {
		t.Fatalf("ActorManager: %v", err)
	}
	return um
}

func (w marksWorld) marksBody(right bool, comment string) map[string]any {
	marks := []map[string]any{}
	for _, id := range w.criteria {
		marks = append(marks, map[string]any{"question_id": id, "right": right, "comment": comment, "evidence": map[string]any{"lines": []any{[]int{1, 2, 3, 4}}}})
	}
	return map[string]any{"marks": marks}
}

func (w marksWorld) mark(t *testing.T, as *http.Cookie, right bool, comment string) int {
	t.Helper()
	return w.call(t, "PUT", w.marksPath(), w.marksBody(right, comment), as).Code
}

func marksOf(t *testing.T, body map[string]any) map[string]map[string]any {
	t.Helper()
	out := map[string]map[string]any{}
	raw, _ := body["marks"].([]any)
	for _, m := range raw {
		row := m.(map[string]any)
		id, _ := row["question_id"].(string)
		out[id] = row
	}
	return out
}
