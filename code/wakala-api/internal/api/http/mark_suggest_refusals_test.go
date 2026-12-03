package http

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"
	"testing"

	ai "github.com/aosanya/mwanachama-backend-ai"
)

func TestMarkSuggest_AnswerThatIsNotStrictJSONOfEverySumIsUnreadable(t *testing.T) {
	replies := map[string]string{
		"prose":             "Sum one is right and sum two is wrong.",
		"fenced":            "```json\n" + rightAndWrong + "\n```",
		"trailing words":    rightAndWrong + " Hope that helps.",
		"empty":             "",
		"a sum missing":     `{"marks":[{"sum":1,"right":true}]}`,
		"a sum twice":       `{"marks":[{"sum":1,"right":true},{"sum":1,"right":false}]}`,
		"a sum not asked":   `{"marks":[{"sum":1,"right":true},{"sum":2,"right":true},{"sum":3,"right":true}]}`,
		"right not a bool":  `{"marks":[{"sum":1,"right":"yes"},{"sum":2,"right":true}]}`,
		"right missing":     `{"marks":[{"sum":1},{"sum":2,"right":true}]}`,
		"an unknown field":  `{"marks":[{"sum":1,"right":true,"score":9},{"sum":2,"right":true}]}`,
		"a step on a right": `{"marks":[{"sum":1,"right":true,"step":"x"},{"sum":2,"right":true}]}`,
		"no marks key":      `[{"sum":1,"right":true},{"sum":2,"right":true}]`,
	}
	for name, reply := range replies {
		w, _ := suggestWalk(t, reply)
		rec := suggestAs(t, w, "alice", suggestBody(inlinePicture(t)))
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s, want 422", name, rec.Code, rec.Body.String())
			continue
		}
		if got := decodeObject(t, rec)["error"]; got != "unreadable" {
			t.Errorf("%s: error = %v, want unreadable", name, got)
		}
	}
}

func jpegOfSize(n int) []byte {
	return append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, make([]byte, n-4)...)
}

func TestMarkSuggest_ABigPictureWithinTheLimitPassesTheBodyCap(t *testing.T) {
	w, fake := suggestWalk(t, rightAndWrong)
	big := map[string]any{"image": base64.StdEncoding.EncodeToString(jpegOfSize(3 << 19))}
	if rec := suggestAs(t, w, "alice", suggestBody(big)); rec.Code != http.StatusOK {
		t.Fatalf("a 1.5 MiB picture: %d %s", rec.Code, rec.Body.String())
	}
	if fake.calls != 1 {
		t.Fatalf("calls = %d", fake.calls)
	}
}

func TestMarkSuggest_APictureThatIsTooBigOrWrongOrMissingIsRefusedBeforeTheModel(t *testing.T) {
	gif := []byte("GIF89a" + strings.Repeat("\x00", 40))
	cases := map[string]map[string]any{
		"over 1.5 MiB":       {"image": base64.StdEncoding.EncodeToString(jpegOfSize(3<<19 + 1))},
		"a gif":              {"image": base64.StdEncoding.EncodeToString(gif)},
		"text":               {"image": base64.StdEncoding.EncodeToString([]byte("not a picture"))},
		"not base64":         {"image": "***"},
		"a stated type lies": {"image": base64.StdEncoding.EncodeToString(smallJPEG(t)), "media_type": "image/png"},
		"nothing":            {},
		"both":               {"image": base64.StdEncoding.EncodeToString(smallJPEG(t)), "file_id": "x"},
	}
	for name, picture := range cases {
		w, fake := suggestWalk(t, rightAndWrong)
		rec := suggestAs(t, w, "alice", suggestBody(picture))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s, want 400", name, rec.Code, rec.Body.String())
		}
		if fake.calls != 0 {
			t.Errorf("%s: the model was called", name)
		}
	}
}

func TestMarkSuggest_AStoredPictureOverTheLimitIsRefused(t *testing.T) {
	w, fake := suggestWalk(t, rightAndWrong)
	id := uploadAs(t, w, "alice", "kind=photo", noisyJPEG(t, 3<<19+1))["file_id"].(string)
	rec := suggestAs(t, w, "alice", suggestBody(map[string]any{"file_id": id}))
	if rec.Code != http.StatusBadRequest || fake.calls != 0 {
		t.Fatalf("%d %s calls %d, want 400 and no call", rec.Code, rec.Body.String(), fake.calls)
	}
}

func TestMarkSuggest_ASumListThatIsEmptyOrBlankOrRepeatedIsRefused(t *testing.T) {
	bad := map[string][]map[string]any{
		"none":      {},
		"blank id":  {{"id": " "}},
		"repeated":  {{"id": "a"}, {"id": "a"}},
		"too many":  manySums(51),
		"long text": {{"id": "a", "text": strings.Repeat("x", 501)}},
	}
	for name, sums := range bad {
		w, fake := suggestWalk(t, rightAndWrong)
		rec := suggestAs(t, w, "alice", map[string]any{"picture": inlinePicture(t), "sums": sums})
		if rec.Code != http.StatusBadRequest || fake.calls != 0 {
			t.Errorf("%s: %d %s calls %d, want 400 and no call", name, rec.Code, rec.Body.String(), fake.calls)
		}
	}
}

func manySums(n int) []map[string]any {
	out := make([]map[string]any, n)
	for i := range out {
		out[i] = map[string]any{"id": fmt.Sprintf("s%d", i)}
	}
	return out
}

func TestMarkSuggest_ALimitOfTheAccountOrThePersonAnswers429(t *testing.T) {
	for name, err := range map[string]error{
		"the person's limit":  fmt.Errorf("%w: day, spent", ai.ErrAssistantLimit),
		"the account's limit": fmt.Errorf("%w: day tokens", ai.ErrLimitReached),
	} {
		w, fake := suggestWalk(t, "")
		fake.err = err
		rec := suggestAs(t, w, "alice", suggestBody(inlinePicture(t)))
		if rec.Code != http.StatusTooManyRequests {
			t.Errorf("%s: %d %s, want 429", name, rec.Code, rec.Body.String())
			continue
		}
		if got, _ := decodeObject(t, rec)["error"].(string); !strings.HasPrefix(got, "limit reached") {
			t.Errorf("%s: error = %q", name, got)
		}
	}
}

func TestMarkSuggest_TheOtherRefusalsOfTheChatKeepTheirOwnStatus(t *testing.T) {
	cases := map[string]struct {
		err  error
		want int
	}{
		"no default account": {ai.ErrNoDefaultAccount, http.StatusConflict},
		"account turned off": {ai.ErrAccountOff, http.StatusConflict},
		"model unreached":    {ai.ErrModelUnreached, http.StatusBadGateway},
		"invalid chat":       {fmt.Errorf("%w: x", ai.ErrInvalidChat), http.StatusBadRequest},
	}
	for name, c := range cases {
		w, fake := suggestWalk(t, "")
		fake.err = c.err
		if rec := suggestAs(t, w, "alice", suggestBody(inlinePicture(t))); rec.Code != c.want {
			t.Errorf("%s: %d %s, want %d", name, rec.Code, rec.Body.String(), c.want)
		}
	}
}

func TestMarkSuggest_ARoleAndAccountOfTheBodyAreUsed(t *testing.T) {
	w, fake := suggestWalk(t, rightAndWrong)
	body := suggestBody(inlinePicture(t))
	body["account_id"], body["role_id"] = "acct-chosen", "role-marker"
	if rec := suggestAs(t, w, "alice", body); rec.Code != http.StatusOK {
		t.Fatalf("suggest: %d %s", rec.Code, rec.Body.String())
	}
	if fake.account != "acct-chosen" || fake.input.RoleID != "role-marker" {
		t.Fatalf("account %q role %q", fake.account, fake.input.RoleID)
	}
}

func TestMarkSuggest_ASignedOutCallerANonMemberAndAMissingAIAreTurnedAway(t *testing.T) {
	w, fake := suggestWalk(t, rightAndWrong)
	if rec := suggestAs(t, w, "", suggestBody(inlinePicture(t))); rec.Code != http.StatusUnauthorized {
		t.Fatalf("signed out: %d, want 401", rec.Code)
	}
	w.people["outsider"] = w.cookieFor(t, "outsider")
	if rec := suggestAs(t, w, "outsider", suggestBody(inlinePicture(t))); rec.Code != http.StatusNotFound {
		t.Fatalf("non-member: %d, want 404", rec.Code)
	}
	if fake.calls != 0 {
		t.Fatal("the model was called")
	}
	w.deps.AI = nil
	if rec := suggestAs(t, w, "alice", suggestBody(inlinePicture(t))); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("no AI: %d, want 503", rec.Code)
	}
}
