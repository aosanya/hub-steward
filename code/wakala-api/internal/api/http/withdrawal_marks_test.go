package http

import (
	"context"
	"net/http"
	"slices"
	"testing"

	catalog "github.com/aosanya/mwanachama-backend-catalog"

	"wakalaserver/internal/agencies"
)

func TestWithdrawalServices_TheMarksAndTheirHistoryAreAlwaysSearchedForPictures(t *testing.T) {
	got := withMarkSubjects([]string{"work", "mark"})

	if want := []string{"work", "mark", "mark_history"}; !slices.Equal(got, want) {
		t.Fatalf("subjects = %v, want %v", got, want)
	}
	if got := withMarkSubjects(nil); !slices.Equal(got, []string{"mark", "mark_history"}) {
		t.Fatalf("with none wired = %v", got)
	}
}

func (w marksWorld) markedPictureOf(t *testing.T, holderID string) string {
	t.Helper()
	fileID := w.storedFile(t, w.leaderID)
	marks, err := w.deps.Registry.CatalogManager(context.Background(), w.instance, agencies.MountFormRecords)
	if err != nil {
		t.Fatalf("CatalogManager: %v", err)
	}
	doc := `{"mark":true,"evidence_file_id":"` + fileID + `"}`
	if _, err := marks.PutRecord(context.Background(), catalog.Record{SubjectID: markLatestSubject, HolderID: holderID, ScopeID: "w1", Doc: doc}); err != nil {
		t.Fatalf("PutRecord: %v", err)
	}
	return fileID
}

func TestWithdrawalServices_AGuardianWithdrawalDeletesTheTeachersMarkedPicture(t *testing.T) {
	w, _ := newMarksWorld(t).wiredForWithdrawal(t)
	pictureID := w.markedPictureOf(t, w.memberID)
	guardian := w.guardianOf(t, w.memberID, true)

	if rec := w.call(t, "POST", w.withdrawalPath(w.memberID), nil, guardian); rec.Code != http.StatusOK {
		t.Fatalf("the guardian withdraws the child: %d %s", rec.Code, rec.Body.String())
	}

	if !w.fileIsGone(t, pictureID) {
		t.Fatal("the teacher's marked picture survived the withdrawal")
	}
}
