package http

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"wakalaserver/internal/shopauth"
)

func signInProject(t *testing.T, bodies chan<- map[string]any) shopauth.Verifier {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		bodies <- body
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)
	return shopauth.Verifier{URL: server.URL, AnonKey: "anon"}
}

func TestMagicLinkRouteAsksTheProjectToCreateTheAccountWhenTheAddressHasNone(t *testing.T) {
	bodies := make(chan map[string]any, 1)
	sender := newMagicLinkSender(signInProject(t, bodies), []string{"https://app.example"})
	req := httptest.NewRequest(http.MethodPost, "/auth/magic-link", strings.NewReader(`{"email":"New@Example.org","redirect_to":"https://app.example/home"}`))
	rec := httptest.NewRecorder()

	sender.handle(rec, req)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	select {
	case body := <-bodies:
		if body["email"] != "new@example.org" || body["create_user"] != true {
			t.Fatalf("the project was asked %v", body)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the project was never asked for a link")
	}
}

func TestMagicLinkRouteStillRefusesARedirectOutsideTheAllowList(t *testing.T) {
	bodies := make(chan map[string]any, 1)
	sender := newMagicLinkSender(signInProject(t, bodies), []string{"https://app.example"})
	req := httptest.NewRequest(http.MethodPost, "/auth/magic-link", strings.NewReader(`{"email":"a@b.co","redirect_to":"https://evil.example/"}`))
	rec := httptest.NewRecorder()

	sender.handle(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d", rec.Code)
	}
	if len(bodies) != 0 {
		t.Fatal("the project was asked despite the refused redirect")
	}
}

func TestInvitationLinksStillDoNotCreateAccounts(t *testing.T) {
	bodies := make(chan map[string]any, 1)
	sender := newMagicLinkSender(signInProject(t, bodies), []string{"https://app.example"})
	sender.slots <- struct{}{}

	sender.sendReserved("guest@example.org", "https://app.example/")

	select {
	case body := <-bodies:
		if body["create_user"] != false {
			t.Fatalf("the project was asked %v", body)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the project was never asked for a link")
	}
}
