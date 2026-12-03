package http

import (
	"context"
	"net/http"
	"strings"
	"time"

	forms "github.com/aosanya/mwanachama-backend-forms"
	formsmodels "github.com/aosanya/mwanachama-backend-forms/models"
)

const pageLifetime = 10 * 365 * 24 * time.Hour

type setQuestion struct {
	Prompt     string `json:"prompt"`
	Helper     string `json:"helper"`
	AnswerType string `json:"answer_type"`
	Required   *bool  `json:"required"`
}

type setPageBody struct {
	Kind     string `json:"kind"`
	TargetID string `json:"target_id"`
	Page     struct {
		Title     string        `json:"title"`
		Questions []setQuestion `json:"questions"`
	} `json:"page"`
}

func (b setPageBody) valid() bool {
	if strings.TrimSpace(b.Page.Title) == "" || b.TargetID == "" || len(b.Page.Questions) == 0 {
		return false
	}
	if b.Kind != targetGroup && b.Kind != targetPerson {
		return false
	}
	for _, q := range b.Page.Questions {
		if strings.TrimSpace(q.Prompt) == "" {
			return false
		}
	}
	return true
}

func (q setQuestion) draft(formID string) formsmodels.QuestionDraft {
	answerType := formsmodels.AnswerType(q.AnswerType)
	if answerType == "" {
		answerType = formsmodels.AnswerFreeText
	}
	required := q.Required == nil || *q.Required
	return formsmodels.QuestionDraft{Question: formsmodels.Question{FormID: formID, Prompt: q.Prompt, Helper: q.Helper, AnswerType: answerType, Required: required}}
}

func postSetPage(w http.ResponseWriter, r *http.Request, k setDesk) {
	var body setPageBody
	if err := readJSON(r, &body); err != nil {
		writeReadErr(w, err)
		return
	}
	if !body.valid() {
		writeSetPageErr(w, errBadPage)
		return
	}
	formID, err := k.setPage(r.Context(), body)
	if err != nil {
		writeSetPageErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"form_id": formID})
}

func (k setDesk) setPage(ctx context.Context, body setPageBody) (string, error) {
	aim := formsmodels.Target{}
	originator := ""
	var err error
	if body.Kind == targetGroup {
		originator, err = k.groupToAim(ctx, body.TargetID)
		aim.ChapterID = originator
	} else {
		originator, err = k.groupOfLearnerToAim(ctx, body.TargetID)
		aim.PersonID = body.TargetID
	}
	if err != nil {
		return "", err
	}
	form, err := k.forms.Create(ctx, formsmodels.Form{
		Title: strings.TrimSpace(body.Page.Title), OriginatorChapterID: originator,
		Audience: forms.AudienceMember, CollectionMode: forms.CollectionSelf, Standing: body.Kind == targetGroup,
		ClosesAt: time.Now().Add(pageLifetime).UTC().Format(time.RFC3339),
	})
	if err != nil {
		return "", err
	}
	if err := k.fill(ctx, form.ID, aim, body.Page.Questions); err != nil {
		_ = k.forms.Delete(ctx, form.ID)
		return "", err
	}
	return form.ID, nil
}

func (k setDesk) fill(ctx context.Context, formID string, aim formsmodels.Target, questions []setQuestion) error {
	for _, q := range questions {
		if _, _, err := k.forms.AddQuestion(ctx, q.draft(formID)); err != nil {
			return err
		}
	}
	aim.FormID = formID
	if _, err := k.forms.AddTarget(ctx, aim); err != nil {
		return err
	}
	_, _, err := k.forms.Publish(ctx, formID, "", k.caller, "")
	return err
}
