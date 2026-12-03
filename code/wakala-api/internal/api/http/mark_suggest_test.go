package http

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/jpeg"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	ai "github.com/aosanya/mwanachama-backend-ai"
)

type fakeChat struct {
	ai.Manager
	text    string
	err     error
	calls   int
	account string
	person  string
	input   ai.ChatInput
}

func (f *fakeChat) GetDefaultAccount(context.Context, string) (ai.Account, error) {
	return ai.Account{ID: "acct-default"}, nil
}

func (f *fakeChat) ChatAccountAs(_ context.Context, _, accountID, personID string, in ai.ChatInput) (ai.ChatReply, error) {
	f.calls++
	f.account, f.person, f.input = accountID, personID, in
	if f.err != nil {
		return ai.ChatReply{}, f.err
	}
	return ai.ChatReply{Message: ai.ChatMessage{Role: "assistant", Content: f.text}, InputTokens: 120, OutputTokens: 30}, nil
}

const rightAndWrong = `{"marks":[{"sum":1,"right":true},{"sum":2,"right":false,"step":"the carry"}]}`

func suggestWalk(t *testing.T, reply string) (stepRunWalk, *fakeChat) {
	t.Helper()
	w := pictureWalk(t, "alice", "bob")
	fake := &fakeChat{text: reply}
	w.deps.AI = func(context.Context, string) (ai.Manager, error) { return fake, nil }
	return w, fake
}

func suggestBody(picture map[string]any) map[string]any {
	return map[string]any{
		"picture": picture,
		"sums":    []map[string]any{{"id": "sum-a", "text": "12 + 29"}, {"id": "sum-b", "text": "47 - 18"}},
	}
}

func inlinePicture(t *testing.T) map[string]any {
	t.Helper()
	return map[string]any{"image": base64.StdEncoding.EncodeToString(smallJPEG(t))}
}

func suggestAs(t *testing.T, w stepRunWalk, as string, body any) *httptest.ResponseRecorder {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/instances/"+w.instance+"/marking/suggest", bytes.NewReader(b))
	if as != "" {
		req.AddCookie(w.people[as])
	}
	rec := httptest.NewRecorder()
	w.handler.ServeHTTP(rec, req)
	return rec
}

func sentText(in ai.ChatInput) string {
	var all []string
	for _, m := range in.Messages {
		all = append(all, m.Content)
		for _, p := range m.Parts {
			all = append(all, p.Text)
		}
	}
	return strings.Join(all, "\n")
}

func sentImages(in ai.ChatInput) []ai.ChatPart {
	var out []ai.ChatPart
	for _, m := range in.Messages {
		for _, p := range m.Parts {
			if p.Type == "image" {
				out = append(out, p)
			}
		}
	}
	return out
}

func TestMarkSuggest_AnInlinePictureGoesAsAnImagePartAndTheMarksComeBackBySumId(t *testing.T) {
	w, fake := suggestWalk(t, rightAndWrong)
	rec := suggestAs(t, w, "alice", suggestBody(inlinePicture(t)))
	if rec.Code != http.StatusOK {
		t.Fatalf("suggest: %d %s", rec.Code, rec.Body.String())
	}
	got := decodeObject(t, rec)
	marks, _ := got["marks"].([]any)
	if len(marks) != 2 {
		t.Fatalf("marks = %v", got["marks"])
	}
	first, second := marks[0].(map[string]any), marks[1].(map[string]any)
	if first["sum_id"] != "sum-a" || first["right"] != true || first["step"] != nil {
		t.Fatalf("first mark = %v", first)
	}
	if second["sum_id"] != "sum-b" || second["right"] != false || second["step"] != "the carry" {
		t.Fatalf("second mark = %v", second)
	}
	usage, _ := got["usage"].(map[string]any)
	if usage["tokens_in"] != float64(120) || usage["tokens_out"] != float64(30) {
		t.Fatalf("usage = %v", got["usage"])
	}
	images := sentImages(fake.input)
	if len(images) != 1 || images[0].MediaType != "image/jpeg" || images[0].Data != base64.StdEncoding.EncodeToString(smallJPEG(t)) {
		t.Fatalf("image parts = %v", images)
	}
	if fake.account != "acct-default" {
		t.Fatalf("account = %q, want the agency's default", fake.account)
	}
	if fake.person == "" || fake.input.Kind != "chat" {
		t.Fatalf("person %q kind %q: the call must be counted for the adult", fake.person, fake.input.Kind)
	}
}

func TestMarkSuggest_TheModelSeesTheSumsButNoNameIdOrSchool(t *testing.T) {
	w, fake := suggestWalk(t, rightAndWrong)
	if rec := suggestAs(t, w, "alice", suggestBody(inlinePicture(t))); rec.Code != http.StatusOK {
		t.Fatalf("suggest: %d %s", rec.Code, rec.Body.String())
	}
	text := sentText(fake.input)
	for _, want := range []string{"12 + 29", "47 - 18"} {
		if !strings.Contains(text, want) {
			t.Errorf("prompt lacks %q: %s", want, text)
		}
	}
	for _, leaked := range []string{"sum-a", "sum-b", w.instance, fake.person, "alice", "Health program"} {
		if strings.Contains(text, leaked) {
			t.Errorf("prompt carries %q: %s", leaked, text)
		}
	}
}

func TestMarkSuggest_APictureByFileIdIsReadForItsOwner(t *testing.T) {
	w, fake := suggestWalk(t, rightAndWrong)
	id := uploadAs(t, w, "alice", "kind=photo", smallJPEG(t))["file_id"].(string)
	rec := suggestAs(t, w, "alice", suggestBody(map[string]any{"file_id": id}))
	if rec.Code != http.StatusOK {
		t.Fatalf("suggest: %d %s", rec.Code, rec.Body.String())
	}
	if images := sentImages(fake.input); len(images) != 1 || images[0].Data != base64.StdEncoding.EncodeToString(smallJPEG(t)) {
		t.Fatalf("image parts = %v", images)
	}
	if strings.Contains(sentText(fake.input), id) {
		t.Fatal("the file id reached the model")
	}
}

func TestMarkSuggest_AFileOfAnotherMemberOrNoFileIsNotFound(t *testing.T) {
	w, fake := suggestWalk(t, rightAndWrong)
	id := uploadAs(t, w, "alice", "kind=photo", smallJPEG(t))["file_id"].(string)
	for name, picture := range map[string]map[string]any{"another member's": {"file_id": id}, "missing": {"file_id": "no-such-file"}} {
		as := "bob"
		if name == "missing" {
			as = "alice"
		}
		if rec := suggestAs(t, w, as, suggestBody(picture)); rec.Code != http.StatusNotFound {
			t.Errorf("%s file: %d %s, want 404", name, rec.Code, rec.Body.String())
		}
	}
	if fake.calls != 0 {
		t.Fatalf("the model was called %d times", fake.calls)
	}
}

func noisyJPEG(t *testing.T, atLeast int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 1000, 1000))
	rand.New(rand.NewSource(7)).Read(img.Pix)
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: 100}); err != nil {
		t.Fatal(err)
	}
	if out.Len() < atLeast || out.Len() > 5<<20 {
		t.Fatalf("fixture is %d bytes, want %d to 5 MiB", out.Len(), atLeast)
	}
	return out.Bytes()
}
