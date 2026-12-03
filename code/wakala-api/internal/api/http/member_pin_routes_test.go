package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	mwanachamaactor "github.com/aosanya/mwanachama-backend-actor"

	"wakalaserver/internal/agencies"
	"wakalaserver/internal/memberpin"
	"wakalaserver/internal/scopedsettings"
)

type memberWorld struct {
	walk        stepRunWalk
	store       *memberpin.Store
	groupID     string
	otherGroup  string
	leader      *http.Cookie
	otherLeader *http.Cookie
	stranger    *http.Cookie
}

func memberWorldOf(t *testing.T) memberWorld {
	t.Helper()
	w := newStepRunWalk(t, nil)
	store, err := memberpin.NewStore(w.db)
	if err != nil {
		t.Fatalf("memberpin.NewStore: %v", err)
	}
	w.deps.MemberPins = store
	w.handler = NewRouter(w.deps)

	ctx := context.Background()
	um, err := w.deps.Registry.ActorManager(ctx, w.instance)
	if err != nil {
		t.Fatalf("ActorManager: %v", err)
	}
	groupID := w.newGroup(t, "Group A")
	otherGroup := w.newGroup(t, "Group B")
	kind, err := um.CreateRoleKind(ctx, mwanachamaactor.RoleKind{Name: "Helper", LeadsGroup: true})
	if err != nil {
		t.Fatalf("CreateRoleKind: %v", err)
	}
	if _, err := um.SetRoleKindLeadsGroup(ctx, kind.ID, true); err != nil {
		t.Fatalf("SetRoleKindLeadsGroup: %v", err)
	}
	seat := func(name, group string) *http.Cookie {
		actor, err := um.CreateActor(ctx, mwanachamaactor.Actor{DisplayName: name})
		if err != nil {
			t.Fatalf("CreateActor %s: %v", name, err)
		}
		if err := w.deps.Registry.AddMember(ctx, w.instance, actor.ID, agencies.RoleResident); err != nil {
			t.Fatalf("AddMember %s: %v", name, err)
		}
		if group != "" {
			if _, err := um.GrantRole(ctx, mwanachamaactor.ActorRoleAssignment{ActorID: actor.ID, GroupID: group, KindID: kind.ID}); err != nil {
				t.Fatalf("GrantRole %s: %v", name, err)
			}
		}
		return w.cookieFor(t, actor.ID)
	}
	return memberWorld{
		walk: w, store: store, groupID: groupID, otherGroup: otherGroup,
		leader: seat("Ms Okoro", groupID), otherLeader: seat("Mr Banda", otherGroup), stranger: seat("Visitor", ""),
	}
}

func (c memberWorld) memberrenPath(group string) string {
	return "/instances/" + c.walk.instance + "/groups/" + group + "/members"
}

func (c memberWorld) pinPath(member string) string {
	return "/instances/" + c.walk.instance + "/members/" + member + "/pin"
}

func (c memberWorld) addMember(t *testing.T, as *http.Cookie, group, name, pin string) (memberID, code string) {
	t.Helper()
	rec := c.walk.call(t, "POST", c.memberrenPath(group), map[string]any{"name": name, "pin": pin}, as)
	if rec.Code != http.StatusCreated {
		t.Fatalf("add member %s: %d %s", name, rec.Code, rec.Body.String())
	}
	out := decodeObject(t, rec)
	memberID, _ = out["member_id"].(string)
	code, _ = out["sign_in_code"].(string)
	if memberID == "" || code == "" {
		t.Fatalf("add member answered %s, want member_id and sign_in_code", rec.Body.String())
	}
	return memberID, code
}

func (c memberWorld) signIn(code, pin, address string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(map[string]any{"sign_in_code": code, "pin": pin})
	req := httptest.NewRequest("POST", "/auth/member-signin", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = address + ":4000"
	rec := httptest.NewRecorder()
	c.walk.handler.ServeHTTP(rec, req)
	return rec
}

func TestMemberPin_OwnerAddsAMemberWhoBelongsToTheGroup(t *testing.T) {
	c := memberWorldOf(t)
	rec := c.walk.call(t, "POST", c.memberrenPath(c.groupID), map[string]any{"name": "Amina", "pin": "4821"}, c.walk.owner)
	if rec.Code != http.StatusCreated {
		t.Fatalf("owner adds a member: %d %s, want 201", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "4821") {
		t.Fatalf("the answer %s carries the PIN", rec.Body.String())
	}
	out := decodeObject(t, rec)
	code, _ := out["sign_in_code"].(string)
	memberID, _ := out["member_id"].(string)
	if len(code) != memberpin.CodeLength {
		t.Fatalf("sign_in_code %q, want %d characters", code, memberpin.CodeLength)
	}
	um, _ := c.walk.deps.Registry.ActorManager(context.Background(), c.walk.instance)
	actor, err := um.GetActor(context.Background(), memberID)
	if err != nil || actor.DisplayName != "Amina" {
		t.Fatalf("the member actor: %+v err=%v, want Amina", actor, err)
	}
	groups, _ := um.ListGroupsForActor(context.Background(), memberID)
	if len(groups) != 1 || groups[0].GroupID != c.groupID {
		t.Fatalf("the member's groups: %+v, want only %s", groups, c.groupID)
	}
}

func TestMemberPin_TheGroupsPinLengthIsAskedOfANewMember(t *testing.T) {
	c := memberWorldOf(t)
	settings, err := scopedsettings.NewStore(c.walk.db)
	if err != nil {
		t.Fatalf("scopedsettings.NewStore: %v", err)
	}
	c.walk.deps.ScopedSettings = settings
	c.walk.handler = NewRouter(c.walk.deps)
	six := 6
	patch := scopedsettings.Patch{PinLength: scopedsettings.Field[int]{Set: true, Value: &six}}
	if _, err := settings.Put(context.Background(), c.walk.instance, scopedsettings.Group, c.groupID, patch); err != nil {
		t.Fatalf("Put: %v", err)
	}

	short := c.walk.call(t, "POST", c.memberrenPath(c.groupID), map[string]any{"name": "Amina", "pin": "4821"}, c.leader)
	if short.Code != http.StatusBadRequest || !strings.Contains(short.Body.String(), "exactly 6 digits") {
		t.Fatalf("four digits in a six-digit group: %d %s", short.Code, short.Body.String())
	}
	_, code := c.addMember(t, c.leader, c.groupID, "Amina", "482193")
	if rec := c.signIn(code, "482193", "10.0.0.1"); rec.Code != http.StatusCreated {
		t.Fatalf("sign in with six digits: %d %s", rec.Code, rec.Body.String())
	}
	c.addMember(t, c.otherLeader, c.otherGroup, "Baraka", "1357")
}

func TestMemberPin_TheResponsibleAdultReadsTheGroupsSignInCodes(t *testing.T) {
	c := memberWorldOf(t)
	member, code := c.addMember(t, c.leader, c.groupID, "Amina", "4821")
	c.addMember(t, c.otherLeader, c.otherGroup, "Baraka", "1357")
	path := "/instances/" + c.walk.instance + "/groups/" + c.groupID + "/sign-in-codes"

	for name, as := range map[string]*http.Cookie{"owner": c.walk.owner, "leader": c.leader} {
		rec := c.walk.call(t, "GET", path, nil, as)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
		items, _ := decodeObject(t, rec)["items"].([]any)
		if len(items) != 1 {
			t.Fatalf("%s: items %v, want only the group's member", name, items)
		}
		row, _ := items[0].(map[string]any)
		if row["member_id"] != member || row["sign_in_code"] != code {
			t.Fatalf("%s: row %v, want %s %s", name, row, member, code)
		}
		if strings.Contains(rec.Body.String(), "4821") {
			t.Fatalf("%s: the answer carries the PIN", name)
		}
	}
	for name, as := range map[string]*http.Cookie{"leader of another group": c.otherLeader, "member with no seat": c.stranger} {
		if rec := c.walk.call(t, "GET", path, nil, as); rec.Code != http.StatusNotFound {
			t.Errorf("%s: %d %s, want 404", name, rec.Code, rec.Body.String())
		}
	}
}

func TestMemberPin_ANewSignInCodeReplacesTheOldOne(t *testing.T) {
	c := memberWorldOf(t)
	member, old := c.addMember(t, c.leader, c.groupID, "Amina", "4821")
	path := "/instances/" + c.walk.instance + "/members/" + member + "/sign-in-code"

	for name, as := range map[string]*http.Cookie{"leader of another group": c.otherLeader, "member with no seat": c.stranger} {
		if rec := c.walk.call(t, "POST", path, nil, as); rec.Code != http.StatusNotFound {
			t.Errorf("%s: %d %s, want 404", name, rec.Code, rec.Body.String())
		}
	}
	rec := c.walk.call(t, "POST", path, nil, c.leader)
	if rec.Code != http.StatusOK {
		t.Fatalf("leader asks a new code: %d %s", rec.Code, rec.Body.String())
	}
	fresh, _ := decodeObject(t, rec)["sign_in_code"].(string)
	if len(fresh) != memberpin.CodeLength || fresh == old {
		t.Fatalf("new code %q, old %q", fresh, old)
	}
	if got := c.signIn(old, "4821", "10.0.0.1"); got.Code != http.StatusUnauthorized {
		t.Errorf("the old code: %d, want 401", got.Code)
	}
	if got := c.signIn(fresh, "4821", "10.0.0.2"); got.Code != http.StatusCreated {
		t.Errorf("the new code with the same PIN: %d %s", got.Code, got.Body.String())
	}
}

func TestMemberPin_GroupLeaderAddsAMember(t *testing.T) {
	c := memberWorldOf(t)
	c.addMember(t, c.leader, c.groupID, "Baraka", "1357")
}

func TestMemberPin_NotResponsibleForTheGroupIsNotFound(t *testing.T) {
	c := memberWorldOf(t)
	body := map[string]any{"name": "Intruder", "pin": "1111"}
	for name, as := range map[string]*http.Cookie{"leader of another group": c.otherLeader, "member with no seat": c.stranger} {
		rec := c.walk.call(t, "POST", c.memberrenPath(c.groupID), body, as)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s adding a member: %d %s, want 404", name, rec.Code, rec.Body.String())
		}
	}
	if rec := c.walk.call(t, "POST", c.memberrenPath("no-such-group"), body, c.walk.owner); rec.Code != http.StatusNotFound {
		t.Errorf("owner adding to an unknown group: %d %s, want 404", rec.Code, rec.Body.String())
	}
	if rec := postAnonymously(c.walk, c.memberrenPath(c.groupID), `{"name":"Intruder","pin":"1111"}`); rec.Code != http.StatusUnauthorized {
		t.Errorf("no credential: %d, want 401", rec.Code)
	}
}

func TestMemberPin_APINThatIsNotFourDigitsIsRefusedAndNothingIsMade(t *testing.T) {
	c := memberWorldOf(t)
	um, _ := c.walk.deps.Registry.ActorManager(context.Background(), c.walk.instance)
	before, _ := um.ListActorsForGroup(context.Background(), c.groupID)
	for _, pin := range []string{"", "123", "12345", "12a4", "abcd"} {
		rec := c.walk.call(t, "POST", c.memberrenPath(c.groupID), map[string]any{"name": "Zawadi", "pin": pin}, c.walk.owner)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("PIN %q: %d %s, want 400", pin, rec.Code, rec.Body.String())
		}
	}
	rec := c.walk.call(t, "POST", c.memberrenPath(c.groupID), map[string]any{"name": "  ", "pin": "1234"}, c.walk.owner)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("blank name: %d %s, want 400", rec.Code, rec.Body.String())
	}
	after, _ := um.ListActorsForGroup(context.Background(), c.groupID)
	if len(after) != len(before) {
		t.Errorf("group has %d members after refused adds, want %d", len(after), len(before))
	}
}

func TestMemberPin_AdultReplacesThePIN(t *testing.T) {
	c := memberWorldOf(t)
	memberID, code := c.addMember(t, c.leader, c.groupID, "Amina", "1111")
	for name, as := range map[string]*http.Cookie{"leader": c.leader, "owner": c.walk.owner} {
		rec := c.walk.call(t, "PUT", c.pinPath(memberID), map[string]any{"pin": "2222"}, as)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("%s replaces the PIN: %d %s, want 204", name, rec.Code, rec.Body.String())
		}
	}
	if rec := c.signIn(code, "1111", "192.0.2.10"); rec.Code != http.StatusUnauthorized {
		t.Errorf("old PIN after the reset: %d, want 401", rec.Code)
	}
	if rec := c.signIn(code, "2222", "192.0.2.10"); rec.Code != http.StatusCreated {
		t.Errorf("new PIN after the reset: %d %s, want 201", rec.Code, rec.Body.String())
	}
}

func TestMemberPin_ReplacingAMemberThatIsNotYoursIsNotFound(t *testing.T) {
	c := memberWorldOf(t)
	memberID, _ := c.addMember(t, c.walk.owner, c.groupID, "Amina", "1111")
	for name, as := range map[string]*http.Cookie{"leader of another group": c.otherLeader, "member with no seat": c.stranger} {
		rec := c.walk.call(t, "PUT", c.pinPath(memberID), map[string]any{"pin": "9999"}, as)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s replacing the PIN: %d %s, want 404", name, rec.Code, rec.Body.String())
		}
	}
	if rec := c.walk.call(t, "PUT", c.pinPath("no-such-member"), map[string]any{"pin": "9999"}, c.walk.owner); rec.Code != http.StatusNotFound {
		t.Errorf("unknown member: %d, want 404", rec.Code)
	}
	if rec := c.walk.call(t, "PUT", c.pinPath(memberID), map[string]any{"pin": "12"}, c.walk.owner); rec.Code != http.StatusBadRequest {
		t.Errorf("short PIN: %d, want 400", rec.Code)
	}
	_, code := c.addMember(t, c.walk.owner, c.groupID, "Check", "5555")
	if rec := c.signIn(code, "5555", "192.0.2.11"); rec.Code != http.StatusCreated {
		t.Errorf("the refused replacements disturbed another member: %d", rec.Code)
	}
}
