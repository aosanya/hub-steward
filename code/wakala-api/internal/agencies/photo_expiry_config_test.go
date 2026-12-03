package agencies

import (
	"context"
	"reflect"
	"testing"

	formsmodels "github.com/aosanya/mwanachama-backend-forms/models"
)

type expiryForms map[string]formsmodels.Form

func (f expiryForms) Get(_ context.Context, id string) (formsmodels.Form, error) {
	return f[id], nil
}

func (f expiryForms) ListQuestions(_ context.Context, formID string) ([]formsmodels.Question, error) {
	if formID != "work-form" {
		return nil, nil
	}
	return []formsmodels.Question{question("Page photo", formsmodels.AnswerPhoto), question("Note", formsmodels.AnswerFreeText)}, nil
}

func expiryForm() expiryForms {
	return expiryForms{
		"work-form": {ID: "work-form", LandsIn: formsmodels.LandsIn{Record: "catalog.work", KeyedBy: []string{"member", "work"}, FieldMap: map[string]string{"Page photo": "photos", "Note": "text"}}},
		"mark-form": {ID: "mark-form", LandsIn: formsmodels.LandsIn{Record: "catalog.mark", KeyedBy: []string{"member", "work"}}},
	}
}

func wiredExpirySettings() lateRules {
	return lateRules{
		FileExpiryWorkFormSetting: "work-form", FileExpirySentPathSetting: "sent_at",
		FileExpiryMarkFormSetting: "mark-form", FileExpiryMarkedPathSetting: "marked_at",
	}
}

func TestAnAgencyWithoutTheWiringHasNoExpiryRules(t *testing.T) {
	rules, err := loadPhotoExpiryRules(context.Background(), lateRules{FileExpiryWorkFormSetting: "work-form"}, expiryForm())
	if err != nil || rules != nil {
		t.Fatalf("rules = %v, err = %v, want none", rules, err)
	}
}

func TestTheRulesNameTheSubjectsAndTheFilePathsOfTheForms(t *testing.T) {
	rules, err := loadPhotoExpiryRules(context.Background(), wiredExpirySettings(), expiryForm())
	if err != nil || rules == nil {
		t.Fatalf("rules = %v, err = %v", rules, err)
	}
	want := photoExpiryRules{
		WorkSubject: "work", FilePaths: []string{"photos"}, SentPath: "sent_at", MarkSubject: "mark", MarkedPath: "marked_at",
		DaysAfterMarking: 30, DaysAfterSending: 90,
	}
	if !reflect.DeepEqual(*rules, want) {
		t.Fatalf("rules = %+v, want %+v", *rules, want)
	}
}

func TestTheDayLimitsComeFromTheAgencySettings(t *testing.T) {
	settings := wiredExpirySettings()
	settings[DaysKeptAfterMarkingSetting] = "14"
	settings[DaysKeptAfterSendingUnmarkedSetting] = "60"
	rules, err := loadPhotoExpiryRules(context.Background(), settings, expiryForm())
	if err != nil || rules.DaysAfterMarking != 14 || rules.DaysAfterSending != 60 {
		t.Fatalf("rules = %+v, err = %v", rules, err)
	}
}

func TestADayLimitThatIsNotAWholeNumberDeletesNothing(t *testing.T) {
	for _, bad := range []string{"0", "-3", "soon", ""} {
		settings := wiredExpirySettings()
		settings[DaysKeptAfterMarkingSetting] = bad
		if rules, err := loadPhotoExpiryRules(context.Background(), settings, expiryForm()); err == nil || rules != nil {
			t.Fatalf("limit %q gave rules %v, err %v", bad, rules, err)
		}
	}
}

func TestAWorkFormThatLandsOutsideTheCatalogIsRefused(t *testing.T) {
	forms := expiryForm()
	form := forms["work-form"]
	form.LandsIn.Record = "ratings.work"
	forms["work-form"] = form
	if rules, err := loadPhotoExpiryRules(context.Background(), wiredExpirySettings(), forms); err == nil || rules != nil {
		t.Fatalf("rules = %v, err = %v", rules, err)
	}
}
