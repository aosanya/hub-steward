package http

import (
	"context"
	"errors"
	"log/slog"
	"time"

	mwanachamaactor "github.com/aosanya/mwanachama-backend-actor"
	mwanachamacomm "github.com/aosanya/mwanachama-backend-comm"
	commmodels "github.com/aosanya/mwanachama-backend-comm/models"
	forms "github.com/aosanya/mwanachama-backend-forms"
	formsmodels "github.com/aosanya/mwanachama-backend-forms/models"

	"wakalaserver/internal/guardianship"
)

const (
	sendSenderKey = "sender"
	sendTaskKey   = "task"
)

type noticeAudience interface {
	CommManager(ctx context.Context, id string) (*mwanachamacomm.CommManager, error)
	ActorManager(ctx context.Context, id string) (mwanachamaactor.UserManager, error)
}

type sendsNoticed struct {
	forms.FormManager
	audience   noticeAudience
	instanceID string
}

func (s sendsNoticed) SubmitAnswersFor(ctx context.Context, formID, memberID, answeringAs, language, periodKey, recordRowID string, in []formsmodels.Answer) ([]formsmodels.Answer, error) {
	stored, err := s.FormManager.SubmitAnswersFor(ctx, formID, memberID, answeringAs, language, periodKey, recordRowID, in)
	if err == nil {
		s.tell(ctx, formID, memberID, stored)
	}
	return stored, err
}

func (s sendsNoticed) FileSubmission(ctx context.Context, formID, memberID, answeringAs, language, periodKey, channel, recordRowID, filedBy string, in []formsmodels.Answer) ([]formsmodels.Answer, error) {
	stored, err := s.FormManager.FileSubmission(ctx, formID, memberID, answeringAs, language, periodKey, channel, recordRowID, filedBy, in)
	if err == nil {
		s.tell(ctx, formID, memberID, stored)
	}
	return stored, err
}

func (s sendsNoticed) tell(ctx context.Context, formID, seatID string, stored []formsmodels.Answer) {
	if err := s.raiseFor(ctx, formID, seatID, stored); err != nil {
		slog.Default().Warn("a sent work raised no notification",
			"instance", s.instanceID, "form", formID, "seat", seatID,
			"event", string(commmodels.EventWorkSubmitted), "error", err.Error())
	}
}

func (s sendsNoticed) raiseFor(ctx context.Context, formID, seatID string, stored []formsmodels.Answer) error {
	directory, err := s.audience.ActorManager(ctx, s.instanceID)
	if err != nil {
		return err
	}
	adults, err := guardianship.ResponsibleAdults(ctx, directory, seatID, time.Now())
	if err != nil || len(adults) == 0 {
		return err
	}
	cm, err := s.audience.CommManager(ctx, s.instanceID)
	if err != nil {
		return err
	}
	names := s.namesOf(ctx, directory, formID, seatID)
	var failures []error
	for _, adultID := range adults {
		_, err := cm.Raise(ctx, mwanachamacomm.Notification{
			ActorID:     adultID,
			Category:    commmodels.CategoryPractice,
			Event:       commmodels.EventWorkSubmitted,
			SubjectKind: commmodels.SubjectSend,
			SubjectID:   sendIDIn(stored, formID),
			Names:       names,
		})
		if err != nil && !errors.Is(err, commmodels.ErrNotificationMuted) && !errors.Is(err, commmodels.ErrNotificationCapSpent) {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func (s sendsNoticed) namesOf(ctx context.Context, directory mwanachamaactor.UserManager, formID, seatID string) map[string]string {
	names := map[string]string{}
	if seat, err := directory.GetActor(ctx, seatID); err == nil {
		names[sendSenderKey] = seat.DisplayName
	}
	if task, err := s.FormManager.Get(ctx, formID); err == nil {
		names[sendTaskKey] = task.Title
	}
	return names
}

func sendIDIn(stored []formsmodels.Answer, formID string) string {
	for _, a := range stored {
		if a.SendID != "" {
			return a.SendID
		}
	}
	return formID
}
