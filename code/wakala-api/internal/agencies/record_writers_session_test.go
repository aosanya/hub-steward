package agencies

import (
	"context"
	"errors"
	"testing"

	mwanachamacatalog "github.com/aosanya/mwanachama-backend-catalog"
	mwanachamaforms "github.com/aosanya/mwanachama-backend-forms"
	formsmodels "github.com/aosanya/mwanachama-backend-forms/models"
	"wakalaserver/internal/approvals"
)

func formsLandingInCatalog(t *testing.T) (mwanachamaforms.FormManager, mwanachamacatalog.CatalogManager) {
	t.Helper()
	db := sqliteDB(t)
	cm := registerCatalog(t, db)
	fs, err := mwanachamaforms.SpecFor("landing")
	if err != nil {
		t.Fatal(err)
	}
	if err := mwanachamaforms.Provision(db, fs, mwanachamaforms.WithAgencyApprovals(approvals.FormsStore{})); err != nil {
		t.Fatal(err)
	}
	fm, err := mwanachamaforms.NewFormManager(db, fs)
	if err != nil {
		t.Fatal(err)
	}
	writer := writerOver(cm)
	fm.UseRecordWriters(func(module string) (mwanachamaforms.RecordWriter, bool) {
		if module == moduleCatalog {
			return writer, true
		}
		return nil, false
	})
	return fm, cm
}

func publishedFormKeyedBy(t *testing.T, fm mwanachamaforms.FormManager, keyPart string) (formsmodels.Form, formsmodels.Question) {
	t.Helper()
	ctx := context.Background()
	form, err := fm.Create(ctx, formsmodels.Form{
		Title: "Synthetic registration", ClosesAt: "2099-01-01T00:00:00Z", OriginatorChapterID: "g-1",
		CreatedBy: "author-1", Audience: formsmodels.AudienceMember, CollectionMode: formsmodels.CollectionSelf,
		LandsIn: formsmodels.LandsIn{Record: "catalog.person", KeyedBy: []string{keyPart}, FieldMap: map[string]string{"Typed id": keyPart}},
	})
	if err != nil {
		t.Fatal(err)
	}
	typed, _, err := fm.AddQuestion(ctx, formsmodels.QuestionDraft{Question: formsmodels.Question{FormID: form.ID, Prompt: "Typed id", AnswerType: formsmodels.AnswerFreeText}})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := fm.Publish(ctx, form.ID, "", "author-1", ""); err != nil {
		t.Fatal(err)
	}
	return form, typed
}

func TestAnAnsweredHolderCannotWriteIntoAnotherMembersRecords(t *testing.T) {
	fm, cm := formsLandingInCatalog(t)
	ctx := context.Background()
	form, typed := publishedFormKeyedBy(t, fm, "holder")
	_, err := fm.SubmitAnswers(ctx, form.ID, "mem-1", []formsmodels.Answer{{QuestionID: typed.ID, ValueText: "mem-2"}})
	if !errors.Is(err, mwanachamaforms.ErrLandingFailed) {
		t.Fatalf("SubmitAnswers = %v, want ErrLandingFailed", err)
	}
	records, err := cm.ListRecords(ctx, "person", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 0 {
		t.Fatalf("records = %+v, want none: the typed id must not become a holder", records)
	}
}

func TestATypedIdInAMemberFieldNeverReplacesTheSignedInMember(t *testing.T) {
	fm, cm := formsLandingInCatalog(t)
	ctx := context.Background()
	form, typed := publishedFormKeyedBy(t, fm, "member")
	if _, err := fm.SubmitAnswers(ctx, form.ID, "mem-1", []formsmodels.Answer{{QuestionID: typed.ID, ValueText: "mem-2"}}); err != nil {
		t.Fatal(err)
	}
	own, err := cm.ListRecordsOfHolder(ctx, "person", "mem-1", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(own) != 1 {
		t.Fatalf("records of mem-1 = %d, want 1", len(own))
	}
	other, err := cm.ListRecordsOfHolder(ctx, "person", "mem-2", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(other) != 0 {
		t.Fatalf("records of mem-2 = %+v, want none", other)
	}
}
