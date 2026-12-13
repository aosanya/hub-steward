package http

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	catalog "github.com/aosanya/mwanachama-backend-catalog"
	files "github.com/aosanya/mwanachama-backend-files"

	"wakalaserver/internal/agencies"
)

type heldCopy struct {
	fileID string
}

func (w marksWorld) storedFile(t *testing.T, uploader string) string {
	t.Helper()
	ctx := context.Background()
	store, err := w.deps.Registry.FileManager(ctx, w.instance)
	if err != nil {
		t.Fatalf("FileManager: %v", err)
	}
	folder, err := store.CreateFolder(ctx, files.Folder{Name: "Work", Audience: "staff"})
	if err != nil {
		t.Fatalf("CreateFolder: %v", err)
	}
	file, err := store.CreateFile(ctx, files.File{FolderID: folder.ID, Name: "page.png"})
	if err != nil {
		t.Fatalf("CreateFile: %v", err)
	}
	if _, err := store.AddVersion(ctx, files.Version{FileID: file.ID, Content: []byte("ink"), UploadedBy: uploader}); err != nil {
		t.Fatalf("AddVersion: %v", err)
	}
	return file.ID
}

func (w marksWorld) copyHeldBy(t *testing.T, holderID string) heldCopy {
	t.Helper()
	ctx := context.Background()
	fileID := w.storedFile(t, holderID)
	copies, err := w.deps.Registry.CatalogManager(ctx, w.instance, agencies.DocumentCatalogueMount("copies"))
	if err != nil {
		t.Fatalf("CatalogManager: %v", err)
	}
	doc := fmt.Sprintf(`{"design":"d1","sent_at":"2026-12-13T09:00:00Z","sends":[{"id":"s1","pages":[{"index":0,"file_id":%q}]}]}`, fileID)
	if _, err := copies.PutRecord(ctx, catalog.Record{SubjectID: "as-1", HolderID: holderID, Doc: doc}); err != nil {
		t.Fatalf("PutRecord: %v", err)
	}
	return heldCopy{fileID: fileID}
}

func (w marksWorld) copiesLeftOf(t *testing.T, holderID string) int {
	t.Helper()
	copies, err := w.deps.Registry.CatalogManager(context.Background(), w.instance, agencies.DocumentCatalogueMount("copies"))
	if err != nil {
		t.Fatalf("CatalogManager: %v", err)
	}
	left, err := copies.ListAllRecordsOfHolder(context.Background(), holderID)
	if err != nil {
		t.Fatalf("ListAllRecordsOfHolder: %v", err)
	}
	return len(left)
}

func (w marksWorld) fileIsGone(t *testing.T, fileID string) bool {
	t.Helper()
	store, err := w.deps.Registry.FileManager(context.Background(), w.instance)
	if err != nil {
		t.Fatalf("FileManager: %v", err)
	}
	_, err = store.GetFile(context.Background(), fileID)
	return errors.Is(err, files.ErrFileNotFound)
}

func TestWithdrawalServices_AGuardianWithdrawalDeletesTheChildsCopyAndItsPicture(t *testing.T) {
	w, _ := newMarksWorld(t).wiredForWithdrawal(t)
	held := w.copyHeldBy(t, w.memberID)
	guardian := w.guardianOf(t, w.memberID, true)

	if rec := w.call(t, "POST", w.withdrawalPath(w.memberID), nil, guardian); rec.Code != http.StatusOK {
		t.Fatalf("the guardian withdraws the child: %d %s", rec.Code, rec.Body.String())
	}

	if left := w.copiesLeftOf(t, w.memberID); left != 0 {
		t.Fatalf("the child still holds %d copies", left)
	}
	if !w.fileIsGone(t, held.fileID) {
		t.Fatal("the picture the child sent survived the withdrawal")
	}
}

func TestWithdrawalServices_ErasingAPersonByTheActorRouteDeletesTheirCopyAndItsPicture(t *testing.T) {
	w, _ := newMarksWorld(t).wiredForWithdrawal(t)
	held := w.copyHeldBy(t, w.memberID)
	path := "/instances/" + w.instance + "/actor/actors/" + w.memberID + "/erase"

	if rec := w.call(t, "POST", path, map[string]any{}, w.owner); rec.Code >= 300 {
		t.Fatalf("erase: %d %s", rec.Code, rec.Body.String())
	}

	if left := w.copiesLeftOf(t, w.memberID); left != 0 || !w.fileIsGone(t, held.fileID) {
		t.Fatalf("the actor route left %d copies and the picture gone = %v", left, w.fileIsGone(t, held.fileID))
	}
}

func TestWithdrawalServices_ACopyOfSomeoneElseSurvivesAWithdrawal(t *testing.T) {
	w, _ := newMarksWorld(t).wiredForWithdrawal(t)
	w.copyHeldBy(t, w.memberID)
	other := w.copyHeldBy(t, w.leaderID)
	guardian := w.guardianOf(t, w.memberID, true)

	w.call(t, "POST", w.withdrawalPath(w.memberID), nil, guardian)

	if w.copiesLeftOf(t, w.leaderID) != 1 || w.fileIsGone(t, other.fileID) {
		t.Fatal("a withdrawal took someone else's copy or picture")
	}
}
