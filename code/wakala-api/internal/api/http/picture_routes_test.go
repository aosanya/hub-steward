package http

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/jpeg"
	"image/png"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"testing"

	"wakalaserver/internal/agencies"
)

func smallJPEG(t *testing.T) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := jpeg.Encode(&out, image.NewRGBA(image.Rect(0, 0, 40, 30)), nil); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func bigTransparentPNG(t *testing.T) []byte {
	t.Helper()
	rng := rand.New(rand.NewSource(3))
	img := image.NewNRGBA(image.Rect(0, 0, 1600, 1600))
	for i := range img.Pix {
		img.Pix[i] = uint8(rng.Intn(256))
	}
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 200
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	if out.Len() <= 5<<20 {
		t.Fatalf("fixture is %d bytes, want over 5 MiB", out.Len())
	}
	return out.Bytes()
}

func pictureWalk(t *testing.T, members ...string) stepRunWalk {
	t.Helper()
	w := newStepRunWalk(t, nil)
	for _, name := range members {
		if err := w.deps.Registry.AddMember(context.Background(), w.instance, name, agencies.RoleResident); err != nil {
			t.Fatalf("AddMember %s: %v", name, err)
		}
		w.people[name] = w.cookieFor(t, name)
	}
	return w
}

func postBytes(w stepRunWalk, path string, body []byte, as string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", path, bytes.NewReader(body))
	if as != "" {
		req.AddCookie(w.people[as])
	}
	rec := httptest.NewRecorder()
	w.handler.ServeHTTP(rec, req)
	return rec
}

func uploadAs(t *testing.T, w stepRunWalk, as, query string, body []byte) map[string]any {
	t.Helper()
	rec := postBytes(w, "/instances/"+w.instance+"/pictures?"+query, body, as)
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload as %s: %d %s", as, rec.Code, rec.Body.String())
	}
	return decodeObject(t, rec)
}

func nameAs(w stepRunWalk, as string, ids ...string) *httptest.ResponseRecorder {
	b, _ := json.Marshal(map[string]any{"file_ids": ids})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/instances/"+w.instance+"/pictures/name", bytes.NewReader(b))
	req.AddCookie(w.people[as])
	w.handler.ServeHTTP(rec, req)
	return rec
}

func TestPictureRoute_AMemberPostsBytesAndGetsAFileId(t *testing.T) {
	w := pictureWalk(t, "alice")
	got := uploadAs(t, w, "alice", "kind=photo", smallJPEG(t))
	if got["file_id"] == "" || got["file_id"] == nil {
		t.Fatalf("no file id: %v", got)
	}
	if got["kind"] != "photo" || got["content_type"] != "image/jpeg" || got["captured"] != false {
		t.Fatalf("answer = %v", got)
	}
}

func TestPictureRoute_AnOverCapTransparentPngIsShrunkAndStaysAPng(t *testing.T) {
	w := pictureWalk(t, "alice")
	got := uploadAs(t, w, "alice", "kind=canvas", bigTransparentPNG(t))
	if got["content_type"] != "image/png" {
		t.Fatalf("content type = %v, want image/png", got["content_type"])
	}
	if size, _ := got["size"].(float64); size <= 0 || size > 5<<20 {
		t.Fatalf("size = %v, want within 5 MiB", got["size"])
	}
}

func TestPictureRoute_TheIdCanBeNamedByItsOwnerAndNotByAStranger(t *testing.T) {
	w := pictureWalk(t, "alice", "bob")
	id := uploadAs(t, w, "alice", "kind=photo", smallJPEG(t))["file_id"].(string)

	own := nameAs(w, "alice", id)
	if own.Code != http.StatusOK {
		t.Fatalf("owner naming: %d %s", own.Code, own.Body.String())
	}
	named := decodeObject(t, own)
	if ids, _ := named["file_ids"].([]any); len(ids) != 1 || ids[0] != id {
		t.Fatalf("named = %v", named)
	}
	if captured, _ := named["captured_file_ids"].([]any); len(captured) != 0 {
		t.Fatalf("captured = %v, want none", captured)
	}
	if rec := nameAs(w, "bob", id); rec.Code != http.StatusNotFound {
		t.Fatalf("another member naming it: %d %s, want 404", rec.Code, rec.Body.String())
	}
	if rec := nameAs(w, "alice", id, "no-such-file"); rec.Code != http.StatusNotFound {
		t.Fatalf("naming a missing file: %d, want 404", rec.Code)
	}
}

func TestPictureRoute_ASignedOutCallerAndANonMemberAreTurnedAway(t *testing.T) {
	w := pictureWalk(t, "alice")
	path := "/instances/" + w.instance + "/pictures?kind=photo"
	if rec := postBytes(w, path, smallJPEG(t), ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("signed out: %d, want 401", rec.Code)
	}
	w.people["outsider"] = w.cookieFor(t, "outsider")
	if rec := postBytes(w, path, smallJPEG(t), "outsider"); rec.Code != http.StatusNotFound {
		t.Fatalf("non-member: %d %s, want 404", rec.Code, rec.Body.String())
	}
}

func TestPictureRoute_RefusalsByKindBodyAndSize(t *testing.T) {
	w := pictureWalk(t, "alice")
	base := "/instances/" + w.instance + "/pictures"
	cases := []struct {
		name  string
		query string
		body  []byte
		want  int
	}{
		{"no kind", "", smallJPEG(t), http.StatusBadRequest},
		{"unknown kind", "?kind=scan", smallJPEG(t), http.StatusBadRequest},
		{"empty body", "?kind=photo", nil, http.StatusBadRequest},
		{"canvas asked to be captured", "?kind=canvas&capture=true", smallJPEG(t), http.StatusBadRequest},
		{"not an image", "?kind=photo", []byte("just some words"), http.StatusUnsupportedMediaType},
		{"capture without time and place", "?kind=photo&capture=true", smallJPEG(t), http.StatusUnprocessableEntity},
		{"over the path cap", "?kind=photo", make([]byte, maxPictureBody+1), http.StatusRequestEntityTooLarge},
	}
	for _, c := range cases {
		if rec := postBytes(w, base+c.query, c.body, "alice"); rec.Code != c.want {
			t.Errorf("%s: %d %s, want %d", c.name, rec.Code, rec.Body.String(), c.want)
		}
	}
}

func TestPictureRoute_TheRaisedCapAppliesToThatPathOnly(t *testing.T) {
	w := pictureWalk(t, "alice")
	other := "/instances/" + w.instance + "/me/name"
	req := httptest.NewRequest("PUT", other, bytes.NewReader(make([]byte, maxRequestBody+1)))
	req.AddCookie(w.people["alice"])
	rec := httptest.NewRecorder()
	w.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("another route with %d bytes: %d, want 413", maxRequestBody+1, rec.Code)
	}
}
