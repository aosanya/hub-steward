package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	actor "github.com/aosanya/mwanachama-backend-actor"
	"github.com/aosanya/mwanachama-backend-actor/models"
	formsmodels "github.com/aosanya/mwanachama-backend-forms/models"

	"wakalaserver/internal/accounts"
	"wakalaserver/internal/guardianship"
)

type guardianLinks []models.Delegation

func (l guardianLinks) ListDelegationsOfKind(context.Context, string, string) ([]models.Delegation, error) {
	return l, nil
}

type guardianNames map[string]string

func (n guardianNames) GetActor(_ context.Context, id string) (actor.Actor, error) {
	return actor.Actor{ID: id, DisplayName: n[id]}, nil
}

type waitingPages struct{}

func (waitingPages) ListQuestions(context.Context, string) ([]formsmodels.Question, error) {
	return []formsmodels.Question{{ID: "q-photo", AnswerType: formsmodels.AnswerPhoto}}, nil
}

func (waitingPages) ListReachingPerson(context.Context, string) ([]formsmodels.Form, error) {
	return []formsmodels.Form{{ID: "page-1", Title: "Adding to 20"}}, nil
}

type guardianPictures struct{}

func (guardianPictures) Name(_ context.Context, _ string, ids []string) (guardianship.Named, error) {
	for _, id := range ids {
		if id == "theirs" {
			return guardianship.Named{}, guardianship.ErrPictureNotMine
		}
	}
	return guardianship.Named{FileIDs: ids, CapturedFileIDs: []string{}}, nil
}

type guardianFiler struct{ filed []string }

func (f *guardianFiler) FileSubmission(_ context.Context, formID, memberID, _, _, _, _, _, filedBy string, in []formsmodels.Answer) ([]formsmodels.Answer, error) {
	f.filed = append(f.filed, formID+" "+memberID+" "+filedBy)
	return in, nil
}

func guardianMux(t *testing.T) (*http.ServeMux, *guardianFiler) {
	t.Helper()
	filer := &guardianFiler{}
	accepted := time.Now().Add(-time.Hour).UTC().Format(models.TimeLayout)
	deskFor := func(context.Context, string) (guardianship.Desk, error) {
		return guardianship.Desk{
			Delegations: guardianLinks{{ID: "d-1", DelegateID: "parent", SubjectID: "amina", Kind: guardianship.GuardianKind, AcceptedAt: accepted}},
			Actors:      guardianNames{"amina": "Amina"},
			Pages:       waitingPages{},
			Pictures:    guardianPictures{},
			Filer:       filer,
			Now:         time.Now,
		}, nil
	}
	mux := http.NewServeMux()
	for pattern, handler := range guardianSendHandlers(deskFor) {
		mux.HandleFunc(pattern, handler)
	}
	return mux, filer
}

func guardianCall(mux *http.ServeMux, caller, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(accounts.WithID(context.Background(), caller))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

const guardianWork = `{"answers":[{"question_id":"q-1","file_ids":["photo-1"]}]}`

func TestAGuardianListsTheirChildrenAndPagesAndSendsWork(t *testing.T) {
	mux, filer := guardianMux(t)
	if rec := guardianCall(mux, "parent", "GET", "/instances/i/children", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"name":"Amina"`) {
		t.Fatalf("children: %d %s", rec.Code, rec.Body)
	}
	if rec := guardianCall(mux, "parent", "GET", "/instances/i/children/amina/forms", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), "Adding to 20") || !strings.Contains(rec.Body.String(), `"photo_question_id":"q-photo"`) {
		t.Fatalf("pages: %d %s", rec.Code, rec.Body)
	}
	rec := guardianCall(mux, "parent", "POST", "/instances/i/children/amina/forms/page-1/work", guardianWork)
	if rec.Code != 201 || len(filer.filed) != 1 || filer.filed[0] != "page-1 amina parent" {
		t.Fatalf("send: %d %s filed %v", rec.Code, rec.Body, filer.filed)
	}
}

func TestAStrangerAndAMissingChildGetTheSame404AndNothingIsFiled(t *testing.T) {
	mux, filer := guardianMux(t)
	stranger := guardianCall(mux, "stranger", "POST", "/instances/i/children/amina/forms/page-1/work", guardianWork)
	missing := guardianCall(mux, "parent", "POST", "/instances/i/children/nobody/forms/page-1/work", guardianWork)
	if stranger.Code != 404 || missing.Code != 404 || stranger.Body.String() != missing.Body.String() {
		t.Fatalf("stranger %d %s, missing %d %s", stranger.Code, stranger.Body, missing.Code, missing.Body)
	}
	if rec := guardianCall(mux, "stranger", "GET", "/instances/i/children/amina/forms", ""); rec.Code != 404 {
		t.Fatalf("a stranger read the pages: %d", rec.Code)
	}
	if rec := guardianCall(mux, "stranger", "GET", "/instances/i/children", ""); !strings.Contains(rec.Body.String(), `"items":[]`) {
		t.Fatalf("a stranger's children: %s", rec.Body)
	}
	if len(filer.filed) != 0 {
		t.Fatalf("filed %v", filer.filed)
	}
}

func TestAnotherMembersPictureIs404AndABadBodyIs400(t *testing.T) {
	mux, filer := guardianMux(t)
	theirs := `{"answers":[{"question_id":"q-1","file_ids":["theirs"]}]}`
	if rec := guardianCall(mux, "parent", "POST", "/instances/i/children/amina/forms/page-1/work", theirs); rec.Code != 404 {
		t.Fatalf("their picture: %d %s", rec.Code, rec.Body)
	}
	if rec := guardianCall(mux, "parent", "POST", "/instances/i/children/amina/forms/page-1/work", `{"child":"x"}`); rec.Code != 400 {
		t.Fatalf("unknown field: %d", rec.Code)
	}
	if len(filer.filed) != 0 {
		t.Fatalf("filed %v", filer.filed)
	}
}
