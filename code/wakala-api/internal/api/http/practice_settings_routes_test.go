package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	mwanachamaactor "github.com/aosanya/mwanachama-backend-actor"
	actormodels "github.com/aosanya/mwanachama-backend-actor/models"

	"wakalaserver/internal/accounts"
	"wakalaserver/internal/agencies"
	"wakalaserver/internal/practicesettings"
)

type practiceDirectory struct {
	leaders map[string][]string
	members map[string][]actormodels.GroupMember
	groups  map[string][]string
}

func (d practiceDirectory) IsGroupLeader(_ context.Context, groupID, actorID string) (bool, error) {
	for _, leader := range d.leaders[groupID] {
		if leader == actorID {
			return true, nil
		}
	}
	return false, nil
}

func (d practiceDirectory) ListLedGroups(_ context.Context, actorID string) ([]mwanachamaactor.Group, error) {
	var led []mwanachamaactor.Group
	for groupID, leaders := range d.leaders {
		for _, leader := range leaders {
			if leader == actorID {
				led = append(led, mwanachamaactor.Group{ID: groupID})
			}
		}
	}
	return led, nil
}

func (d practiceDirectory) ListGroupsForActor(_ context.Context, actorID string) ([]actormodels.ActorGroupAssignment, error) {
	var out []actormodels.ActorGroupAssignment
	for _, groupID := range d.groups[actorID] {
		out = append(out, actormodels.ActorGroupAssignment{ActorID: actorID, GroupID: groupID})
	}
	return out, nil
}

func (d practiceDirectory) ListGroupMembers(_ context.Context, groupID string, offset, _ int, _ string) (actormodels.GroupMemberPage, error) {
	all := d.members[groupID]
	if offset >= len(all) {
		return actormodels.GroupMemberPage{Total: len(all)}, nil
	}
	return actormodels.GroupMemberPage{Items: all[offset:], Total: len(all)}, nil
}

type practiceWorld struct {
	applyWorld
	store *practicesettings.Store
	dir   practiceDirectory
}

func newPracticeWorld(t *testing.T) practiceWorld {
	t.Helper()
	w := newApplyWorld(t)
	store, err := practicesettings.NewStore(stepRunDB(t))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	for _, resident := range []string{"leader-1", "leader-2", "resident-1"} {
		if err := w.reg.AddMember(context.Background(), w.instanceID, resident, agencies.RoleResident); err != nil {
			t.Fatalf("AddMember: %v", err)
		}
	}
	dir := practiceDirectory{
		leaders: map[string][]string{"g1": {"leader-1"}, "g2": {"leader-2"}},
		members: map[string][]actormodels.GroupMember{"g1": {{ActorID: "c1", DisplayName: "Amani"}, {ActorID: "c2", DisplayName: "Baraka"}}},
		groups:  map[string][]string{"c1": {"g1"}, "c2": {"g1"}},
	}
	return practiceWorld{applyWorld: w, store: store, dir: dir}
}

func (p practiceWorld) directoryFor(context.Context, string) (practiceGroupDirectory, error) {
	return p.dir, nil
}

func (p practiceWorld) call(h http.HandlerFunc, method, caller, target string, pathValues map[string]string, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	r.SetPathValue("instanceID", p.instanceID)
	for k, v := range pathValues {
		r.SetPathValue(k, v)
	}
	if caller != "" {
		r = r.WithContext(accounts.WithID(r.Context(), caller))
	}
	w := httptest.NewRecorder()
	h(w, r)
	return w
}

func (p practiceWorld) read(caller, scope, id, query string) *httptest.ResponseRecorder {
	return p.call(readPracticeSettings(p.reg, p.store), http.MethodGet, caller, "/practice-settings/"+scope+"/"+id+query, map[string]string{"scope": scope, "id": id}, "")
}

func (p practiceWorld) write(caller, scope, id, body string) *httptest.ResponseRecorder {
	return p.call(writePracticeSettings(p.reg, p.store, p.directoryFor), http.MethodPut, caller, "/practice-settings/"+scope+"/"+id, map[string]string{"scope": scope, "id": id}, body)
}

func decodeBody(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("body %q: %v", rec.Body.String(), err)
	}
	return out
}

func TestAMemberReadsTheDefaultsAndTheOwnerSetsAGroup(t *testing.T) {
	p := newPracticeWorld(t)

	first := p.read("resident-1", "group", "g1", "")
	if first.Code != http.StatusOK {
		t.Fatalf("read: %d %s", first.Code, first.Body.String())
	}
	got := decodeBody(t, first)
	if got["marking"] != "aiHelp" || got["wrong"] != "anotherChance" || got["chances"] != float64(2) || got["keepPhotoDays"] != float64(30) {
		t.Fatalf("defaults: %v", got)
	}
	if got["from"].(map[string]any)["chances"] != "default" {
		t.Fatalf("from: %v", got["from"])
	}

	put := p.write("owner-1", "group", "g1", `{"chances":5,"marking":"byHand"}`)
	if put.Code != http.StatusOK {
		t.Fatalf("owner writes: %d %s", put.Code, put.Body.String())
	}
	if row := decodeBody(t, put); row["chances"] != float64(5) || row["wrong"] != nil {
		t.Fatalf("the stored row of that scope: %v", row)
	}

	again := decodeBody(t, p.read("resident-1", "group", "g1", ""))
	if again["chances"] != float64(5) || again["from"].(map[string]any)["chances"] != "group" {
		t.Fatalf("kept: %v", again)
	}
}

func TestAReadNamesTheWiderScopesAndTheNarrowestWins(t *testing.T) {
	p := newPracticeWorld(t)
	p.write("owner-1", "group", "g1", `{"chances":5,"keepPhotoDays":90}`)
	p.write("owner-1", "child", "c1", `{"chances":3}`)
	p.write("owner-1", "page", "p1", `{"chances":7}`)

	child := decodeBody(t, p.read("owner-1", "child", "c1", "?group=g1"))
	if child["chances"] != float64(3) || child["keepPhotoDays"] != float64(90) {
		t.Fatalf("child read: %v", child)
	}
	page := decodeBody(t, p.read("owner-1", "page", "p1", "?child=c1&group=g1"))
	if page["chances"] != float64(7) || page["from"].(map[string]any)["chances"] != "page" || page["keepPhotoDays"] != float64(90) {
		t.Fatalf("page read: %v", page)
	}
	alone := decodeBody(t, p.read("owner-1", "child", "c1", ""))
	if alone["keepPhotoDays"] != float64(30) {
		t.Fatalf("without ?group= only the child row and the defaults count: %v", alone)
	}
}

func TestANullInAWriteClearsThatValue(t *testing.T) {
	p := newPracticeWorld(t)
	p.write("owner-1", "group", "g1", `{"chances":5}`)
	p.write("owner-1", "child", "c1", `{"chances":3}`)
	put := p.write("owner-1", "child", "c1", `{"chances":null}`)
	if put.Code != http.StatusOK || decodeBody(t, put)["chances"] != nil {
		t.Fatalf("clear: %d %s", put.Code, put.Body.String())
	}
	got := decodeBody(t, p.read("owner-1", "child", "c1", "?group=g1"))
	if got["chances"] != float64(5) {
		t.Fatalf("back to the group: %v", got)
	}
}

func TestBadWritesAreFourHundredAndUnknownScopesAreFourOhFour(t *testing.T) {
	p := newPracticeWorld(t)
	for _, body := range []string{
		`{"marking":"robot"}`,
		`{"wrong":"retry"}`,
		`{"chances":0}`,
		`{"chances":11}`,
		`{"keepPhotoDays":0}`,
		`{"keepPhotoDays":366}`,
		`{"chances":`,
		`{"colour":"red"}`,
	} {
		if got := p.write("owner-1", "group", "g1", body); got.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s, want 400", body, got.Code, got.Body.String())
		}
	}
	if got := p.write("owner-1", "page", "p1", `{"learnerTakes":false}`); got.Code != http.StatusBadRequest {
		t.Errorf("learnerTakes on a page: %d", got.Code)
	}
	if got := p.write("owner-1", "school", "s1", `{"chances":3}`); got.Code != http.StatusNotFound {
		t.Errorf("write on an unknown scope: %d", got.Code)
	}
	if got := p.read("owner-1", "school", "s1", ""); got.Code != http.StatusNotFound {
		t.Errorf("read on an unknown scope: %d", got.Code)
	}
	if kept := p.read("owner-1", "group", "g1", ""); decodeBody(t, kept)["chances"] != float64(2) {
		t.Errorf("a refused write must store nothing: %s", kept.Body.String())
	}
}

func TestOnlyAdmittedCallersMayReadOrWrite(t *testing.T) {
	p := newPracticeWorld(t)
	for _, caller := range []string{"stranger", ""} {
		if got := p.read(caller, "group", "g1", ""); got.Code != http.StatusNotFound {
			t.Errorf("%q reading: %d", caller, got.Code)
		}
		if got := p.write(caller, "group", "g1", `{"chances":3}`); got.Code != http.StatusNotFound {
			t.Errorf("%q writing: %d", caller, got.Code)
		}
	}
}

func TestWhoMayWriteEachScope(t *testing.T) {
	p := newPracticeWorld(t)
	cases := []struct {
		name         string
		caller       string
		scope, id    string
		wantStatus   int
		wantNotStore bool
	}{
		{"leader writes own group", "leader-1", "group", "g1", http.StatusOK, false},
		{"leader of another group cannot write g1", "leader-2", "group", "g1", http.StatusForbidden, true},
		{"plain resident cannot write a group", "resident-1", "group", "g1", http.StatusForbidden, true},
		{"leader writes a child of the group", "leader-1", "child", "c1", http.StatusOK, false},
		{"leader of another group cannot write that child", "leader-2", "child", "c1", http.StatusForbidden, true},
		{"plain resident cannot write a child", "resident-1", "child", "c1", http.StatusForbidden, true},
		{"a group leader writes a page", "leader-2", "page", "p1", http.StatusOK, false},
		{"plain resident cannot write a page", "resident-1", "page", "p1", http.StatusForbidden, true},
		{"the owner writes anything", "owner-1", "child", "c1", http.StatusOK, false},
	}
	for _, c := range cases {
		got := p.write(c.caller, c.scope, c.id, `{"chances":4}`)
		if got.Code != c.wantStatus {
			t.Errorf("%s: %d %s, want %d", c.name, got.Code, got.Body.String(), c.wantStatus)
		}
	}
	if kept, _ := p.store.Row(context.Background(), p.instanceID, practicesettings.Child, "c1"); kept.Chances == nil || *kept.Chances != 4 {
		t.Errorf("the allowed child write is stored: %+v", kept)
	}
}

func TestAGroupLeaderListsTheLearnersAndWhoTakesThePhoto(t *testing.T) {
	p := newPracticeWorld(t)
	p.call(setLearnerTakes(p.reg, p.store, p.directoryFor), http.MethodPut, "leader-1", "/photo-taking/children/c2", map[string]string{"childId": "c2"}, `{"learnerTakes":false}`)

	list := p.call(listLearners(p.reg, p.store, p.directoryFor), http.MethodGet, "leader-1", "/photo-taking/groups/g1/learners", map[string]string{"groupId": "g1"}, "")
	if list.Code != http.StatusOK {
		t.Fatalf("list: %d %s", list.Code, list.Body.String())
	}
	var body struct {
		Items []struct {
			ChildID      string `json:"childId"`
			Name         string `json:"name"`
			LearnerTakes bool   `json:"learnerTakes"`
		} `json:"items"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &body); err != nil || len(body.Items) != 2 {
		t.Fatalf("items: %s (%v)", list.Body.String(), err)
	}
	if body.Items[0].ChildID != "c1" || body.Items[0].Name != "Amani" || !body.Items[0].LearnerTakes {
		t.Errorf("first: %+v", body.Items[0])
	}
	if body.Items[1].ChildID != "c2" || body.Items[1].LearnerTakes {
		t.Errorf("second: %+v", body.Items[1])
	}
}

func TestTurningItOffForEveryoneAnswersTheListAfterTheChange(t *testing.T) {
	p := newPracticeWorld(t)
	off := p.call(turnOffPhotoTaking(p.reg, p.store, p.directoryFor), http.MethodPut, "leader-1", "/photo-taking/groups/g1", map[string]string{"groupId": "g1"}, `{"learnerTakes":false}`)
	if off.Code != http.StatusOK || strings.Contains(off.Body.String(), `"learnerTakes":true`) || !strings.Contains(off.Body.String(), `"childId":"c2"`) {
		t.Fatalf("turn off: %d %s", off.Code, off.Body.String())
	}
	later := decodeBody(t, p.read("owner-1", "child", "newcomer", "?group=g1"))
	if later["learnerTakes"] != false {
		t.Fatalf("a later joiner is covered by the group row: %v", later)
	}
}

func TestTurningItOffNeedsFalseInTheBody(t *testing.T) {
	p := newPracticeWorld(t)
	for _, body := range []string{`{"learnerTakes":true}`, `{}`, `{"learnerTakes":`} {
		got := p.call(turnOffPhotoTaking(p.reg, p.store, p.directoryFor), http.MethodPut, "leader-1", "/photo-taking/groups/g1", map[string]string{"groupId": "g1"}, body)
		if got.Code != http.StatusBadRequest {
			t.Errorf("%s: %d", body, got.Code)
		}
	}
}

func TestSettingItForOneLearnerAnswersTheChildAndTheValue(t *testing.T) {
	p := newPracticeWorld(t)
	set := p.call(setLearnerTakes(p.reg, p.store, p.directoryFor), http.MethodPut, "leader-1", "/photo-taking/children/c1", map[string]string{"childId": "c1"}, `{"learnerTakes":false}`)
	if set.Code != http.StatusOK {
		t.Fatalf("set: %d %s", set.Code, set.Body.String())
	}
	if got := decodeBody(t, set); got["childId"] != "c1" || got["learnerTakes"] != false {
		t.Fatalf("answer: %v", got)
	}
	missing := p.call(setLearnerTakes(p.reg, p.store, p.directoryFor), http.MethodPut, "leader-1", "/photo-taking/children/c1", map[string]string{"childId": "c1"}, `{}`)
	if missing.Code != http.StatusBadRequest {
		t.Errorf("no value: %d", missing.Code)
	}
}

func TestOnlyALeaderOrTheOwnerMayTouchPhotoTaking(t *testing.T) {
	p := newPracticeWorld(t)
	for _, caller := range []string{"resident-1", "leader-2"} {
		if got := p.call(listLearners(p.reg, p.store, p.directoryFor), http.MethodGet, caller, "/x", map[string]string{"groupId": "g1"}, ""); got.Code != http.StatusForbidden {
			t.Errorf("%s listing: %d", caller, got.Code)
		}
		if got := p.call(turnOffPhotoTaking(p.reg, p.store, p.directoryFor), http.MethodPut, caller, "/x", map[string]string{"groupId": "g1"}, `{"learnerTakes":false}`); got.Code != http.StatusForbidden {
			t.Errorf("%s turning off: %d", caller, got.Code)
		}
		if got := p.call(setLearnerTakes(p.reg, p.store, p.directoryFor), http.MethodPut, caller, "/x", map[string]string{"childId": "c1"}, `{"learnerTakes":false}`); got.Code != http.StatusForbidden {
			t.Errorf("%s setting one: %d", caller, got.Code)
		}
	}
	if got := p.call(listLearners(p.reg, p.store, p.directoryFor), http.MethodGet, "stranger", "/x", map[string]string{"groupId": "g1"}, ""); got.Code != http.StatusNotFound {
		t.Errorf("stranger: %d", got.Code)
	}
	if got := p.call(listLearners(p.reg, p.store, p.directoryFor), http.MethodGet, "owner-1", "/x", map[string]string{"groupId": "g1"}, ""); got.Code != http.StatusOK {
		t.Errorf("owner: %d", got.Code)
	}
}

func TestPracticeRoutesAreOnlyMountedWithEveryPart(t *testing.T) {
	p := newPracticeWorld(t)
	target := "/instances/" + p.instanceID + "/practice-settings/group/g1"
	for name, mount := range map[string]func(*http.ServeMux){
		"no registry":  func(m *http.ServeMux) { registerPracticeSettingsRoutes(m, nil, p.store, p.directoryFor, callers{}) },
		"no store":     func(m *http.ServeMux) { registerPracticeSettingsRoutes(m, p.reg, nil, p.directoryFor, callers{}) },
		"no directory": func(m *http.ServeMux) { registerPracticeSettingsRoutes(m, p.reg, p.store, nil, callers{}) },
	} {
		mux := http.NewServeMux()
		mount(mux)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: nothing is mounted, got %d", name, rec.Code)
		}
	}
}
