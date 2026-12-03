package http

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	mwanachamaactor "github.com/aosanya/mwanachama-backend-actor"

	"wakalaserver/internal/agencies"
)

func getPicture(w stepRunWalk, id string, as *http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest("GET", "/instances/"+w.instance+"/pictures/"+id, nil)
	if as != nil {
		req.AddCookie(as)
	}
	rec := httptest.NewRecorder()
	w.handler.ServeHTTP(rec, req)
	return rec
}

func (w stepRunWalk) mentorOfAGroupSeating(t *testing.T, memberID string) *http.Cookie {
	t.Helper()
	ctx := context.Background()
	um, err := w.deps.Registry.ActorManager(ctx, w.instance)
	if err != nil {
		t.Fatal(err)
	}
	group, err := um.CreateGroup(ctx, mwanachamaactor.Group{Name: "Class A"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := um.AssignGroup(ctx, mwanachamaactor.ActorGroupAssignment{ActorID: memberID, GroupID: group.ID}); err != nil {
		t.Fatal(err)
	}
	mentor, err := um.CreateActor(ctx, mwanachamaactor.Actor{DisplayName: "Mentor"})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.deps.Registry.AddMember(ctx, w.instance, mentor.ID, agencies.RoleResident); err != nil {
		t.Fatal(err)
	}
	kind, err := um.CreateRoleKind(ctx, mwanachamaactor.RoleKind{Name: "Mentor", LeadsGroup: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := um.GrantRole(ctx, mwanachamaactor.ActorRoleAssignment{ActorID: mentor.ID, GroupID: group.ID, KindID: kind.ID}); err != nil {
		t.Fatal(err)
	}
	return w.cookieFor(t, mentor.ID)
}

func TestPictureRead_TheMemberAndTheMentorOfTheirGroupGetTheBytes(t *testing.T) {
	w := pictureWalk(t, "alice")
	sent := smallJPEG(t)
	id := uploadAs(t, w, "alice", "kind=photo", sent)["file_id"].(string)
	mentor := w.mentorOfAGroupSeating(t, "alice")

	for name, cookie := range map[string]*http.Cookie{"member": w.people["alice"], "mentor": mentor} {
		rec := getPicture(w, id, cookie)
		if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), sent) {
			t.Errorf("%s: %d with %d bytes, want 200 with the %d sent", name, rec.Code, rec.Body.Len(), len(sent))
		}
		if got := rec.Header().Get("Content-Type"); got != "image/jpeg" {
			t.Errorf("%s: content type %q, want image/jpeg", name, got)
		}
	}
}

func TestPictureRead_AStrangerAnAdminAndASignedOutCallerGetWhatAnUnknownFileGets(t *testing.T) {
	w := pictureWalk(t, "alice", "bob")
	id := uploadAs(t, w, "alice", "kind=photo", smallJPEG(t))["file_id"].(string)
	unknown := getPicture(w, "no-such-file", w.people["alice"])
	if unknown.Code != http.StatusNotFound {
		t.Fatalf("unknown file: %d, want 404", unknown.Code)
	}
	for name, cookie := range map[string]*http.Cookie{"another member": w.people["bob"], "admin": w.owner} {
		rec := getPicture(w, id, cookie)
		if rec.Code != http.StatusNotFound || rec.Body.String() != unknown.Body.String() {
			t.Errorf("%s: %d %s, want %d %s", name, rec.Code, rec.Body.String(), unknown.Code, unknown.Body.String())
		}
	}
	if rec := getPicture(w, id, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("signed out: %d, want 401", rec.Code)
	}
}
