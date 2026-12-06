package http

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type pinChild struct {
	id     string
	cookie *http.Cookie
}

type childPictureWorld struct {
	memberWorld
	formID     string
	questionID string
}

func childSketchPNG(t *testing.T) []byte {
	t.Helper()
	sketch := image.NewNRGBA(image.Rect(0, 0, 24, 18))
	for x := 0; x < 24; x++ {
		sketch.Set(x, x%18, color.NRGBA{R: 20, G: 40, B: 200, A: 255})
	}
	var out bytes.Buffer
	if err := png.Encode(&out, sketch); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func (c childPictureWorld) formsPath() string {
	return "/instances/" + c.walk.instance + "/forms/forms"
}

func newChildPictureWorld(t *testing.T) childPictureWorld {
	t.Helper()
	c := childPictureWorld{memberWorld: memberWorldOf(t)}
	closes := time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
	form := map[string]any{
		"title": "Write the sum", "closes_at": closes, "originator_chapter_id": c.groupID,
		"audience": "member", "collection_mode": "self",
	}
	created := c.walk.call(t, "POST", c.formsPath(), form, c.walk.owner)
	if created.Code != http.StatusCreated {
		t.Fatalf("create form: %d %s", created.Code, created.Body.String())
	}
	c.formID, _ = decodeObject(t, created)["id"].(string)
	question := c.walk.call(t, "POST", c.formsPath()+"/"+c.formID+"/questions", map[string]any{"prompt": "7 + 5", "answer_type": "photo"}, c.walk.owner)
	if question.Code != http.StatusCreated {
		t.Fatalf("create question: %d %s", question.Code, question.Body.String())
	}
	c.questionID, _ = decodeObject(t, question)["question"].(map[string]any)["id"].(string)
	target := c.walk.call(t, "POST", c.formsPath()+"/"+c.formID+"/targets", map[string]any{"chapter_id": c.groupID}, c.walk.owner)
	if target.Code != http.StatusCreated {
		t.Fatalf("create target: %d %s", target.Code, target.Body.String())
	}
	if rec := c.walk.call(t, "POST", c.formsPath()+"/"+c.formID+"/publish", map[string]any{}, c.walk.owner); rec.Code != http.StatusOK {
		t.Fatalf("publish: %d %s", rec.Code, rec.Body.String())
	}
	return c
}

func (c childPictureWorld) childSignedIn(t *testing.T, name, pin, address string) pinChild {
	t.Helper()
	id, code := c.addMember(t, c.leader, c.groupID, name, pin)
	signed := c.signIn(code, pin, address)
	if signed.Code != http.StatusCreated || len(signed.Result().Cookies()) == 0 {
		t.Fatalf("sign in %s: %d %s", name, signed.Code, signed.Body.String())
	}
	return pinChild{id: id, cookie: signed.Result().Cookies()[0]}
}

func (c childPictureWorld) upload(t *testing.T, child pinChild, sketch []byte) string {
	t.Helper()
	req := httptest.NewRequest("POST", "/instances/"+c.walk.instance+"/pictures?kind=canvas", bytes.NewReader(sketch))
	req.AddCookie(child.cookie)
	rec := httptest.NewRecorder()
	c.walk.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
	}
	id, _ := decodeObject(t, rec)["file_id"].(string)
	if id == "" {
		t.Fatalf("no file id in %s", rec.Body.String())
	}
	return id
}

func (c childPictureWorld) sendPicture(t *testing.T, child pinChild, pictureID string) {
	t.Helper()
	send := map[string]any{"answers": []map[string]any{{"question_id": c.questionID, "file_ids": []string{pictureID}}}}
	if rec := c.walk.call(t, "POST", c.formsPath()+"/"+c.formID+"/answers", send, child.cookie); rec.Code >= 300 {
		t.Fatalf("send: %d %s", rec.Code, rec.Body.String())
	}
}

func (c childPictureWorld) sendIDOf(t *testing.T, child pinChild) string {
	t.Helper()
	rec := c.walk.call(t, "GET", c.formsPath()+"/answered", nil, child.cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("answered: %d %s", rec.Code, rec.Body.String())
	}
	for _, row := range decodeObjects(t, rec) {
		if row["form_id"] == c.formID {
			id, _ := row["send_id"].(string)
			return id
		}
	}
	t.Fatalf("answered lists no send of the form: %s", rec.Body.String())
	return ""
}

func getPictureAs(c childPictureWorld, id string, child pinChild) *httptest.ResponseRecorder {
	return getPicture(c.walk, id, child.cookie)
}

func TestChildReadsPicture_TheChildGetsBackTheBytesTheyUploaded(t *testing.T) {
	c := newChildPictureWorld(t)
	amina := c.childSignedIn(t, "Amina", "4821", "192.0.2.81")
	sketch := childSketchPNG(t)
	pictureID := c.upload(t, amina, sketch)

	rec := getPictureAs(c, pictureID, amina)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET pictures/%s: %d %s, want 200", pictureID, rec.Code, rec.Body.String())
	}
	if !bytes.Equal(rec.Body.Bytes(), sketch) {
		t.Errorf("got %d bytes back, want the %d uploaded", rec.Body.Len(), len(sketch))
	}
	if got := rec.Header().Get("Content-Type"); got != "image/png" {
		t.Errorf("content type %q, want image/png", got)
	}
}

func TestChildReadsPicture_TheChildsOwnReadOfASendNamesThePictureOfEachQuestion(t *testing.T) {
	c := newChildPictureWorld(t)
	amina := c.childSignedIn(t, "Amina", "4821", "192.0.2.82")
	sketch := childSketchPNG(t)
	pictureID := c.upload(t, amina, sketch)
	c.sendPicture(t, amina, pictureID)

	sendID := c.sendIDOf(t, amina)
	rec := c.walk.call(t, "GET", c.formsPath()+"/"+c.formID+"/sends/"+sendID, nil, amina.cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET forms/%s/sends/%s: %d %s, want 200", c.formID, sendID, rec.Code, rec.Body.String())
	}
	answers, _ := decodeObject(t, rec)["answers"].([]any)
	if len(answers) != 1 {
		t.Fatalf("answers %v, want one", answers)
	}
	answer, _ := answers[0].(map[string]any)
	if answer["question_id"] != c.questionID {
		t.Errorf("question_id = %v, want %s", answer["question_id"], c.questionID)
	}
	files, _ := answer["file_ids"].([]any)
	if len(files) != 1 || files[0] != pictureID {
		t.Fatalf("file_ids = %v, want [%s]", files, pictureID)
	}

	back := getPictureAs(c, files[0].(string), amina)
	if back.Code != http.StatusOK || !bytes.Equal(back.Body.Bytes(), sketch) {
		t.Errorf("the id read from the send fetches %d with %d bytes, want 200 with the %d uploaded", back.Code, back.Body.Len(), len(sketch))
	}
}

func TestChildReadsPicture_AnotherChildCannotReadItNorSeeItInTheirSend(t *testing.T) {
	c := newChildPictureWorld(t)
	amina := c.childSignedIn(t, "Amina", "4821", "192.0.2.83")
	baraka := c.childSignedIn(t, "Baraka", "1357", "192.0.2.84")
	pictureID := c.upload(t, amina, childSketchPNG(t))
	c.sendPicture(t, amina, pictureID)
	sendID := c.sendIDOf(t, amina)

	unknown := getPictureAs(c, "no-such-file", baraka)
	refused := getPictureAs(c, pictureID, baraka)
	if refused.Code != http.StatusNotFound {
		t.Fatalf("another child reads the picture: %d %s, want 404", refused.Code, refused.Body.String())
	}
	if refused.Code != unknown.Code || refused.Body.String() != unknown.Body.String() {
		t.Errorf("another child got %d %s, an unknown file gets %d %s", refused.Code, refused.Body.String(), unknown.Code, unknown.Body.String())
	}
	if bytes.Contains(refused.Body.Bytes(), []byte("PNG")) {
		t.Errorf("the refusal carries picture bytes")
	}

	theirSend := c.walk.call(t, "GET", c.formsPath()+"/"+c.formID+"/sends/"+sendID, nil, baraka.cookie)
	if theirSend.Code != http.StatusNotFound || bytes.Contains(theirSend.Body.Bytes(), []byte(pictureID)) {
		t.Errorf("another child reads the first child's send: %d %s, want 404 with no picture id", theirSend.Code, theirSend.Body.String())
	}
}
