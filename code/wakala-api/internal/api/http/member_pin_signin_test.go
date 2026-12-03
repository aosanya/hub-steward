package http

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	mwanachamaactor "github.com/aosanya/mwanachama-backend-actor"
)

func TestMemberPinSignIn_RightCodeAndPINMintsADayLongSessionForTheMember(t *testing.T) {
	c := memberWorldOf(t)
	memberID, code := c.addMember(t, c.leader, c.groupID, "Amina", "4821")
	rec := c.signIn(strings.ToLower(code), "4821", "192.0.2.20")
	if rec.Code != http.StatusCreated {
		t.Fatalf("member signs in: %d %s, want 201", rec.Code, rec.Body.String())
	}
	var cookie *http.Cookie
	for _, set := range rec.Result().Cookies() {
		if set.Name == sessionCookieName {
			cookie = set
		}
	}
	if cookie == nil || !cookie.HttpOnly {
		t.Fatalf("cookies %v, want an httpOnly %s", rec.Result().Cookies(), sessionCookieName)
	}
	s, err := c.walk.deps.Sessions.Verify(context.Background(), cookie.Value)
	if err != nil || s.MemberID != memberID {
		t.Fatalf("session member %q err=%v, want the member %s", s.MemberID, err, memberID)
	}
	left := time.Until(s.ExpiresAt)
	if left > 24*time.Hour+time.Minute || left < 23*time.Hour {
		t.Fatalf("session lasts %v, want one day", left)
	}
	if _, ok := decodeObject(t, rec)["expires_at"]; !ok {
		t.Fatalf("answer %s has no expires_at", rec.Body.String())
	}
}

func TestMemberPinSignIn_EveryFailureReadsTheSame(t *testing.T) {
	c := memberWorldOf(t)
	_, code := c.addMember(t, c.leader, c.groupID, "Amina", "4821")
	_, lockedCode := c.addMember(t, c.leader, c.groupID, "Baraka", "1357")
	if err := c.store.Lock(context.Background(), lockedCode); err != nil {
		t.Fatalf("Lock: %v", err)
	}
	wrong := c.signIn(code, "0000", "192.0.2.30")
	unknown := c.signIn("ZZZZZZ", "4821", "192.0.2.31")
	locked := c.signIn(lockedCode, "1357", "192.0.2.32")
	malformed := c.signIn(code, "48", "192.0.2.33")
	for name, rec := range map[string]*httptest.ResponseRecorder{"wrong PIN": wrong, "unknown code": unknown, "locked member": locked, "malformed PIN": malformed} {
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s: %d %s, want 401", name, rec.Code, rec.Body.String())
		}
		if rec.Body.String() != wrong.Body.String() {
			t.Errorf("%s answered %s, differs from the wrong-PIN answer %s", name, rec.Body.String(), wrong.Body.String())
		}
		if len(rec.Result().Cookies()) != 0 {
			t.Errorf("%s set a cookie", name)
		}
	}
}

func TestMemberPinSignIn_FiveWrongTriesLockThatCodeAndClientForFifteenMinutes(t *testing.T) {
	c := memberWorldOf(t)
	_, code := c.addMember(t, c.leader, c.groupID, "Amina", "4821")
	var last *httptest.ResponseRecorder
	for i := 0; i < 5; i++ {
		last = c.signIn(code, fmt.Sprintf("000%d", i), "192.0.2.40")
	}
	if last.Code != http.StatusTooManyRequests {
		t.Fatalf("fifth wrong try: %d %s, want 429", last.Code, last.Body.String())
	}
	locked, _ := decodeObject(t, last)["locked_until"].(string)
	until, err := time.Parse(time.RFC3339Nano, locked)
	if err != nil || time.Until(until) < 14*time.Minute || time.Until(until) > 16*time.Minute {
		t.Fatalf("locked_until %q err=%v, want about fifteen minutes away", locked, err)
	}
	if rec := c.signIn(code, "4821", "192.0.2.40"); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("right PIN while locked: %d, want 429", rec.Code)
	}
	if rec := c.signIn(code, "4821", "192.0.2.41"); rec.Code != http.StatusCreated {
		t.Fatalf("right PIN from another client: %d %s, want 201", rec.Code, rec.Body.String())
	}
}

func TestMemberPinSignIn_TwentyWrongTriesFromManyClientsLockTheMemberUntilTheAdultResets(t *testing.T) {
	c := memberWorldOf(t)
	memberID, code := c.addMember(t, c.leader, c.groupID, "Amina", "4821")
	for i := 0; i < 20; i++ {
		c.signIn(code, "0000", fmt.Sprintf("198.51.100.%d", i+1))
	}
	if rec := c.signIn(code, "4821", "203.0.113.9"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("right PIN on a locked member: %d %s, want 401", rec.Code, rec.Body.String())
	}
	held, _, _ := c.store.ByCode(context.Background(), code)
	if !held.Locked {
		t.Fatal("the lock is not stored, so it would lapse when the hour is up instead of waiting for the adult")
	}
	if rec := c.walk.call(t, "PUT", c.pinPath(memberID), map[string]any{"pin": "7777"}, c.leader); rec.Code != http.StatusNoContent {
		t.Fatalf("adult resets the PIN: %d %s", rec.Code, rec.Body.String())
	}
	if rec := c.signIn(code, "7777", "203.0.113.9"); rec.Code != http.StatusCreated {
		t.Fatalf("new PIN after the reset: %d %s, want 201", rec.Code, rec.Body.String())
	}
}

func TestMemberPinSignIn_AnActorWithAnEmailOrPhoneCannotUseAPIN(t *testing.T) {
	c := memberWorldOf(t)
	ctx := context.Background()
	um, _ := c.walk.deps.Registry.ActorManager(ctx, c.walk.instance)
	adult, err := um.CreateActor(ctx, mwanachamaactor.Actor{DisplayName: "Grown Up", Attributes: map[string]any{"email": "grown@example.org"}})
	if err != nil {
		t.Fatalf("CreateActor: %v", err)
	}
	code, err := c.store.Add(ctx, c.walk.instance, adult.ID, "1234")
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if rec := c.signIn(code, "1234", "192.0.2.50"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("PIN sign-in for an actor with an email: %d %s, want 401", rec.Code, rec.Body.String())
	}
}

func TestMemberPinSignIn_ForeignOriginIsRefused(t *testing.T) {
	c := memberWorldOf(t)
	body, _ := json.Marshal(map[string]any{"sign_in_code": "ABCDEF", "pin": "1234"})
	req := httptest.NewRequest("POST", "/auth/member-signin", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://evil.example")
	rec := httptest.NewRecorder()
	c.walk.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("foreign origin: %d %s, want 403", rec.Code, rec.Body.String())
	}
}

func TestMemberPinSignIn_MissingFieldsAreABadRequest(t *testing.T) {
	c := memberWorldOf(t)
	if rec := c.signIn("", "1234", "192.0.2.60"); rec.Code != http.StatusBadRequest {
		t.Errorf("no code: %d, want 400", rec.Code)
	}
	if rec := c.signIn("ABCDEF", "", "192.0.2.60"); rec.Code != http.StatusBadRequest {
		t.Errorf("no PIN: %d, want 400", rec.Code)
	}
}
