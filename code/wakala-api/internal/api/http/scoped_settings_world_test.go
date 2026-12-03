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
	"wakalaserver/internal/scopedsettings"
)

type settingsDirectoryFake struct {
	leaders map[string][]string
	members map[string][]actormodels.GroupMember
	groups  map[string][]string
}

func (d settingsDirectoryFake) IsGroupLeader(_ context.Context, groupID, actorID string) (bool, error) {
	for _, leader := range d.leaders[groupID] {
		if leader == actorID {
			return true, nil
		}
	}
	return false, nil
}

func (d settingsDirectoryFake) ListLedGroups(_ context.Context, actorID string) ([]mwanachamaactor.Group, error) {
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

func (d settingsDirectoryFake) ListGroupsForActor(_ context.Context, actorID string) ([]actormodels.ActorGroupAssignment, error) {
	var out []actormodels.ActorGroupAssignment
	for _, groupID := range d.groups[actorID] {
		out = append(out, actormodels.ActorGroupAssignment{ActorID: actorID, GroupID: groupID})
	}
	return out, nil
}

func (d settingsDirectoryFake) ListGroupMembers(_ context.Context, groupID string, offset, _ int, _ string) (actormodels.GroupMemberPage, error) {
	all := d.members[groupID]
	if offset >= len(all) {
		return actormodels.GroupMemberPage{Total: len(all)}, nil
	}
	return actormodels.GroupMemberPage{Items: all[offset:], Total: len(all)}, nil
}

type settingsWorld struct {
	applyWorld
	store *scopedsettings.Store
	dir   settingsDirectoryFake
}

func newSettingsWorld(t *testing.T) settingsWorld {
	t.Helper()
	w := newApplyWorld(t)
	store, err := scopedsettings.NewStore(stepRunDB(t))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	for _, resident := range []string{"leader-1", "leader-2", "resident-1"} {
		if err := w.reg.AddMember(context.Background(), w.instanceID, resident, agencies.RoleResident); err != nil {
			t.Fatalf("AddMember: %v", err)
		}
	}
	dir := settingsDirectoryFake{
		leaders: map[string][]string{"g1": {"leader-1"}, "g2": {"leader-2"}},
		members: map[string][]actormodels.GroupMember{"g1": {{ActorID: "m1", DisplayName: "Amani"}, {ActorID: "m2", DisplayName: "Baraka"}}},
		groups:  map[string][]string{"m1": {"g1"}, "m2": {"g1"}},
	}
	return settingsWorld{applyWorld: w, store: store, dir: dir}
}

func (p settingsWorld) directoryFor(context.Context, string) (settingsDirectory, error) {
	return p.dir, nil
}

func (p settingsWorld) call(h http.HandlerFunc, method, caller, target string, pathValues map[string]string, body string) *httptest.ResponseRecorder {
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

func (p settingsWorld) read(caller, scope, id, query string) *httptest.ResponseRecorder {
	return p.call(readScopedSettings(p.reg, p.store), http.MethodGet, caller, "/scoped-settings/"+scope+"/"+id+query, map[string]string{"scope": scope, "id": id}, "")
}

func (p settingsWorld) write(caller, scope, id, body string) *httptest.ResponseRecorder {
	return p.call(writeScopedSettings(p.reg, p.store, p.directoryFor), http.MethodPut, caller, "/scoped-settings/"+scope+"/"+id, map[string]string{"scope": scope, "id": id}, body)
}

func decodeBody(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("body %q: %v", rec.Body.String(), err)
	}
	return out
}
