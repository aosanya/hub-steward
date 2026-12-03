package guardianship_test

import (
	"context"
	"slices"
	"testing"
	"time"

	formsmodels "github.com/aosanya/mwanachama-backend-forms/models"

	"wakalaserver/internal/guardianship"
)

type filing struct {
	formID, memberID, channel, filedBy string
	answers                            []formsmodels.Answer
}

type recordingFiler struct {
	filed []filing
	err   error
}

func (f *recordingFiler) FileSubmission(_ context.Context, formID, memberID, _, _, _, channel, _, filedBy string, in []formsmodels.Answer) ([]formsmodels.Answer, error) {
	if f.err != nil {
		return nil, f.err
	}
	f.filed = append(f.filed, filing{formID: formID, memberID: memberID, channel: channel, filedBy: filedBy, answers: in})
	return in, nil
}

type namingPictures struct {
	madeBy   map[string]string
	captured []string
	asked    int
}

func (n *namingPictures) Name(_ context.Context, ownerID string, ids []string) (guardianship.Named, error) {
	n.asked++
	out := guardianship.Named{FileIDs: []string{}, CapturedFileIDs: []string{}}
	for _, id := range ids {
		if n.madeBy[id] != ownerID {
			return guardianship.Named{}, guardianship.ErrPictureNotMine
		}
		out.FileIDs = append(out.FileIDs, id)
		if slices.Contains(n.captured, id) {
			out.CapturedFileIDs = append(out.CapturedFileIDs, id)
		}
	}
	return out, nil
}

type pagesReaching struct {
	forms     map[string][]formsmodels.Form
	questions map[string][]formsmodels.Question
	asked     []string
}

func (p *pagesReaching) ListQuestions(_ context.Context, formID string) ([]formsmodels.Question, error) {
	return p.questions[formID], nil
}

func (p *pagesReaching) ListReachingPerson(_ context.Context, personID string) ([]formsmodels.Form, error) {
	p.asked = append(p.asked, personID)
	return p.forms[personID], nil
}

type desk struct {
	world
	desk     guardianship.Desk
	filer    *recordingFiler
	pictures *namingPictures
	pages    *pagesReaching
}

func newDesk(t *testing.T) desk {
	t.Helper()
	w := newWorld(t)
	d := desk{
		world:    w,
		filer:    &recordingFiler{},
		pictures: &namingPictures{madeBy: map[string]string{"photo-1": w.guardian, "photo-2": w.guardian, "theirs": w.stranger}},
		pages: &pagesReaching{
			forms: map[string][]formsmodels.Form{w.child: {{ID: "page-1", Title: "Adding to 20"}, {ID: "page-2", Title: "A quiz with no photo"}}},
			questions: map[string][]formsmodels.Question{
				"page-1": {{ID: "q-text", AnswerType: formsmodels.AnswerFreeText}, {ID: "q-photo", AnswerType: formsmodels.AnswerPhoto}},
				"page-2": {{ID: "q-text-2", AnswerType: formsmodels.AnswerFreeText}},
			},
		},
	}
	d.desk = guardianship.Desk{
		Delegations: w.um,
		Actors:      w.um,
		Pages:       d.pages,
		Pictures:    d.pictures,
		Filer:       d.filer,
		Now:         time.Now,
	}
	w.accept(t, w.link(t, w.guardian, w.child, guardianship.GuardianKind, ""))
	return d
}
