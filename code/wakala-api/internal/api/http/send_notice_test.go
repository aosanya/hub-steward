package http

import (
	"context"
	"errors"
	"testing"

	mwanachamaactor "github.com/aosanya/mwanachama-backend-actor"
	mwanachamacomm "github.com/aosanya/mwanachama-backend-comm"
	commmodels "github.com/aosanya/mwanachama-backend-comm/models"
	forms "github.com/aosanya/mwanachama-backend-forms"
	formsmodels "github.com/aosanya/mwanachama-backend-forms/models"
)

func (w marksWorld) noticesOf(t *testing.T, actorID string) []commmodels.Notification {
	t.Helper()
	cm, err := w.deps.Registry.CommManager(context.Background(), w.instance)
	if err != nil {
		t.Fatalf("CommManager: %v", err)
	}
	rows, err := cm.NotificationStore.List(context.Background(), actorID, 50)
	if err != nil {
		t.Fatalf("list notices: %v", err)
	}
	var sent []commmodels.Notification
	for _, row := range rows {
		if row.Event == commmodels.EventWorkSubmitted {
			sent = append(sent, row)
		}
	}
	return sent
}

func (w marksWorld) sendAgain(t *testing.T) {
	t.Helper()
	body := map[string]any{"answers": []map[string]any{{"question_id": w.criteria[0], "value_text": "13"}}}
	if rec := w.call(t, "POST", w.formPath()+"/answers", body, w.member); rec.Code >= 300 {
		t.Fatalf("the member sends: %d %s", rec.Code, rec.Body.String())
	}
}

func TestSendNotice_EachResponsibleAdultOfTheSeatIsToldWithTheNamesTheAppShows(t *testing.T) {
	w := newMarksWorld(t)
	first, second := w.guardianIDOf(t, w.memberID, true), w.guardianIDOf(t, w.memberID, true)
	pending := w.guardianIDOf(t, w.memberID, false)
	elsewhere := w.guardianIDOf(t, w.leaderID, true)

	w.sendAgain(t)

	for _, adult := range []string{first, second} {
		got := w.noticesOf(t, adult)
		if len(got) != 1 {
			t.Fatalf("responsible adult %s holds %d notices, want 1", adult, len(got))
		}
		n := got[0]
		if n.Category != commmodels.CategoryPractice || n.SubjectKind != commmodels.SubjectSend || n.SubjectID == "" {
			t.Fatalf("notice is %+v, want category practice, subject kind send and a subject id", n)
		}
		if n.Names[sendSenderKey] != "Wren" || n.Names[sendTaskKey] != "Ward consultation" {
			t.Fatalf("names are %v, want the seat's name and the task's title", n.Names)
		}
	}
	for _, other := range []string{pending, elsewhere, w.memberID, w.leaderID} {
		if got := w.noticesOf(t, other); len(got) != 0 {
			t.Fatalf("%s holds %d notices, want none", other, len(got))
		}
	}
}

type failingAudience struct{}

func (failingAudience) ActorManager(context.Context, string) (mwanachamaactor.UserManager, error) {
	return nil, errors.New("directory is down")
}

func (failingAudience) CommManager(context.Context, string) (*mwanachamacomm.CommManager, error) {
	return nil, errors.New("comm is down")
}

type filedSends struct {
	forms.FormManager
	filed int
}

func (f *filedSends) FileSubmission(_ context.Context, _, _, _, _, _, _, _, _ string, in []formsmodels.Answer) ([]formsmodels.Answer, error) {
	f.filed++
	return in, nil
}

func TestSendNotice_AFailedNoticeDoesNotFailTheSend(t *testing.T) {
	inner := &filedSends{}
	noticed := sendsNoticed{FormManager: inner, audience: failingAudience{}, instanceID: "i"}

	stored, err := noticed.FileSubmission(context.Background(), "f", "m", "", "", "", "paper", "", "g", []formsmodels.Answer{{QuestionID: "q"}})

	if err != nil || len(stored) != 1 || inner.filed != 1 {
		t.Fatalf("send answered %v %v after %d filings, want it kept", stored, err, inner.filed)
	}
}
