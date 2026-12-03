package agencies

import (
	"context"
	"reflect"
	"testing"

	formsmodels "github.com/aosanya/mwanachama-backend-forms/models"
)

func question(prompt string, kind formsmodels.AnswerType) formsmodels.Question {
	return formsmodels.Question{Prompt: prompt, AnswerType: kind}
}

func landsInWith(fieldMap map[string]string) formsmodels.LandsIn {
	return formsmodels.LandsIn{Record: "catalog.entry", KeyedBy: []string{"member", "week"}, FieldMap: fieldMap}
}

func TestOnlyPhotoAndFileAnswersAreNamedAsHoldingFileIds(t *testing.T) {
	landsIn := landsInWith(map[string]string{
		"Page photo": "photos", "Attachment": "files", "Score": "score", "Choices": "choices", "Note": "note", "Taken": "taken",
	})
	questions := []formsmodels.Question{
		question("Page photo", formsmodels.AnswerPhoto),
		question("Attachment", formsmodels.AnswerFile),
		question("Score", formsmodels.AnswerNumber),
		question("Choices", formsmodels.AnswerMultiSelect),
		question("Note", formsmodels.AnswerFreeText),
		question("Taken", formsmodels.AnswerDate),
	}
	got, err := fileFieldPaths(landsIn, questions)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"files", "photos"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("paths = %v, want %v", got, want)
	}
}

func TestTwoFileQuestionsMappedToOneFieldNameThatFieldOnce(t *testing.T) {
	landsIn := landsInWith(map[string]string{"Front": "photos", "Back": "photos"})
	got, err := fileFieldPaths(landsIn, []formsmodels.Question{question("Front", formsmodels.AnswerPhoto), question("Back", formsmodels.AnswerPhoto)})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"photos"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("paths = %v, want %v", got, want)
	}
}

func TestAFormWithNoFileQuestionNamesNoPath(t *testing.T) {
	got, err := fileFieldPaths(landsInWith(map[string]string{"Score": "score"}), []formsmodels.Question{question("Score", formsmodels.AnswerNumber)})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("paths = %v, want none", got)
	}
}

func TestAFileFieldTheCatalogCouldNotAddressIsRefusedNotSkipped(t *testing.T) {
	landsIn := landsInWith(map[string]string{"Page photo": "page photo"})
	if _, err := fileFieldPaths(landsIn, []formsmodels.Question{question("Page photo", formsmodels.AnswerPhoto)}); err == nil {
		t.Fatal("a file field the catalog cannot address was skipped, its files would outlive an erase")
	}
}

func TestAFileQuestionWithNoFieldInTheMapIsRefused(t *testing.T) {
	landsIn := landsInWith(map[string]string{"Score": "score"})
	if _, err := fileFieldPaths(landsIn, []formsmodels.Question{question("Page photo", formsmodels.AnswerPhoto)}); err == nil {
		t.Fatal("a file question with no field was skipped")
	}
}

func TestTheNamedPathsAreWhereTheLandedRecordHoldsTheFileIds(t *testing.T) {
	cm := registerCatalog(t, sqliteDB(t))
	ctx := context.Background()
	landsIn := landsInWith(map[string]string{"Page photo": "photos", "Score": "score"})
	paths, err := fileFieldPaths(landsIn, []formsmodels.Question{question("Page photo", formsmodels.AnswerPhoto), question("Score", formsmodels.AnswerNumber)})
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string]any{"photos": []string{"f-1", "f-2"}, "score": 3}
	if err := writerOver(cm).Write(ctx, landed("entry", map[string]string{"member": "h-1", "week": "w5"}, fields)); err != nil {
		t.Fatal(err)
	}
	erased, err := cm.EraseRecordsOfHolder(ctx, "h-1", paths...)
	if err != nil {
		t.Fatal(err)
	}
	if erased.Count != 1 || !reflect.DeepEqual(erased.FileIDs, []string{"f-1", "f-2"}) {
		t.Fatalf("erased = %+v, want one record and files f-1 f-2", erased)
	}
}
