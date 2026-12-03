package guardianship

import (
	"context"
	"errors"
	"time"

	actor "github.com/aosanya/mwanachama-backend-actor"
	formsmodels "github.com/aosanya/mwanachama-backend-forms/models"
)

var (
	ErrNoSuchChild    = errors.New("guardianship: no such child")
	ErrPictureNotMine = errors.New("guardianship: a picture is not the caller's")
)

type Child struct {
	ID   string `json:"child_id"`
	Name string `json:"name"`
}

type Page struct {
	ID              string `json:"form_id"`
	Title           string `json:"title"`
	PhotoQuestionID string `json:"photo_question_id"`
}

type Work struct {
	QuestionID string   `json:"question_id"`
	FileIDs    []string `json:"file_ids"`
}

type Named struct {
	FileIDs         []string
	CapturedFileIDs []string
}

type Actors interface {
	GetActor(ctx context.Context, id string) (actor.Actor, error)
}

type PagesReaching interface {
	ListReachingPerson(ctx context.Context, personID string) ([]formsmodels.Form, error)
	ListQuestions(ctx context.Context, formID string) ([]formsmodels.Question, error)
}

type Pictures interface {
	Name(ctx context.Context, ownerID string, fileIDs []string) (Named, error)
}

type Filer interface {
	FileSubmission(ctx context.Context, formID, memberID, answeringAs, language, periodKey, channel, recordRowID, filedBy string, answers []formsmodels.Answer) ([]formsmodels.Answer, error)
}

type Desk struct {
	Delegations DelegationLister
	Actors      Actors
	Pages       PagesReaching
	Pictures    Pictures
	Filer       Filer
	Now         func() time.Time
}

func (d Desk) mayAct(ctx context.Context, callerID, childID string) error {
	ok, err := IsGuardian(ctx, d.Delegations, callerID, childID, d.Now())
	if err != nil {
		return err
	}
	if !ok {
		return ErrNoSuchChild
	}
	return nil
}
