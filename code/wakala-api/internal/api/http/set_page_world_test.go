package http

import (
	"context"
	"net/http"
	"testing"

	mwanachamaactor "github.com/aosanya/mwanachama-backend-actor"

	"wakalaserver/internal/agencies"
)

type setPageWorld struct {
	stepRunWalk
	groupID     string
	otherGroup  string
	learnerID   string
	learner     *http.Cookie
	sibling     string
	teacherID   string
	teacher     *http.Cookie
	unpermitted *http.Cookie
	elsewhere   *http.Cookie
}

func (w setPageWorld) directory(t *testing.T) mwanachamaactor.UserManager {
	t.Helper()
	um, err := w.deps.Registry.ActorManager(context.Background(), w.instance)
	if err != nil {
		t.Fatalf("ActorManager: %v", err)
	}
	return um
}

func (w setPageWorld) person(t *testing.T, name, groupID string, leads, permitted bool) (string, *http.Cookie) {
	t.Helper()
	ctx := context.Background()
	um := w.directory(t)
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
	cookie := w.cookieFor(t, actor.ID)
	if permitted {
		w.grantSeat(t, actor.ID, groupID, w.roles["Aimer"])
		w.assumeDirectly(t, cookie, actor.ID, groupID)
	}
	return actor.ID, cookie
}

func newSetPageWorld(t *testing.T) setPageWorld {
	t.Helper()
	plan := []stepSpec{{title: "Set a page", form: "Set", role: "Aimer", questions: boardQuestions}}
	w := setPageWorld{stepRunWalk: newStepRunWalk(t, plan)}
	w.deps.rolePermissionsOverride = func(_ context.Context, roleID string) ([]string, error) {
		if roleID == w.roles["Aimer"] {
			return []string{"form.manage"}, nil
		}
		return nil, nil
	}
	um := w.directory(t)
	group, err := um.CreateGroup(context.Background(), mwanachamaactor.Group{Name: "Maths circle"})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}
	other, err := um.CreateGroup(context.Background(), mwanachamaactor.Group{Name: "Reading circle"})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}
	w.groupID, w.otherGroup = group.ID, other.ID
	w.learnerID, w.learner = w.person(t, "Wren", w.groupID, false, false)
	w.sibling, _ = w.person(t, "Ada", w.groupID, false, false)
	w.teacherID, w.teacher = w.person(t, "Mrs Okoye", w.groupID, true, true)
	_, w.unpermitted = w.person(t, "Mr Bello", w.groupID, true, false)
	_, w.elsewhere = w.person(t, "Ms Eze", w.otherGroup, true, true)
	return w
}

func (w setPageWorld) path(tail string) string {
	return "/instances/" + w.instance + "/forms/" + tail
}

func (w setPageWorld) setBody(kind, targetID string) map[string]any {
	return map[string]any{"kind": kind, "target_id": targetID, "page": map[string]any{
		"title": "Sums for the week",
		"questions": []map[string]any{
			{"prompt": "7 + 5", "helper": "add-1"},
			{"prompt": "9 - 4", "helper": "take-1"},
		},
	}}
}

func (w setPageWorld) targets(t *testing.T, as *http.Cookie) []map[string]any {
	t.Helper()
	rec := w.call(t, "GET", w.path("set-targets"), nil, as)
	if rec.Code != http.StatusOK {
		t.Fatalf("set-targets: %d %s", rec.Code, rec.Body.String())
	}
	raw, _ := decodeObject(t, rec)["items"].([]any)
	out := []map[string]any{}
	for _, item := range raw {
		out = append(out, item.(map[string]any))
	}
	return out
}

func (w setPageWorld) formsHeld(t *testing.T) int {
	t.Helper()
	rec := w.call(t, "GET", w.path("forms"), nil, w.owner)
	if rec.Code != http.StatusOK {
		t.Fatalf("form list: %d %s", rec.Code, rec.Body.String())
	}
	total, _ := decodeObject(t, rec)["total"].(float64)
	return int(total)
}

func (w setPageWorld) myWork(t *testing.T, as *http.Cookie) map[string]bool {
	t.Helper()
	rec := w.call(t, "GET", w.path("my-work"), nil, as)
	if rec.Code != http.StatusOK {
		t.Fatalf("my work: %d %s", rec.Code, rec.Body.String())
	}
	out := map[string]bool{}
	raw, _ := decodeObject(t, rec)["items"].([]any)
	for _, item := range raw {
		id, _ := item.(map[string]any)["form_id"].(string)
		out[id] = true
	}
	return out
}
