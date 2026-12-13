package agencies

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	mwanachamacatalog "github.com/aosanya/mwanachama-backend-catalog"
	catalogmodels "github.com/aosanya/mwanachama-backend-catalog/models"
	mwanachamafiles "github.com/aosanya/mwanachama-backend-files"
)

const copyLayout = "2006-01-02T15:04:05.000000000Z"

type copiesWorld struct {
	t          *testing.T
	reg        Registry
	instanceID string
	copies     mwanachamacatalog.CatalogManager
	files      mwanachamafiles.FileManager
	folder     string
}

func newCopiesWorld(t *testing.T) copiesWorld {
	t.Helper()
	ctx := context.Background()
	reg, err := NewRegistry(sharedMemoryDB(t))
	if err != nil {
		t.Fatal(err)
	}
	inst, err := reg.CreateInstance(ctx, "School")
	if err != nil {
		t.Fatal(err)
	}
	declared := []DocumentCatalogue{{Name: "assignments", Title: "Assignments"}, {Name: "copies", Title: "Copies"}}
	if err := DeclareDocumentCatalogues(ctx, reg, inst.ID, declared); err != nil {
		t.Fatal(err)
	}
	assignments, err := reg.CatalogManager(ctx, inst.ID, DocumentCatalogueMount("assignments"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := assignments.UpsertEntry(ctx, catalogmodels.Entry{Slug: "as-1", Name: "Sums", Doc: "{}"}); err != nil {
		t.Fatal(err)
	}
	copies, err := reg.CatalogManager(ctx, inst.ID, DocumentCatalogueMount("copies"))
	if err != nil {
		t.Fatal(err)
	}
	files, err := reg.FileManager(ctx, inst.ID)
	if err != nil {
		t.Fatal(err)
	}
	folder, err := files.CreateFolder(ctx, mwanachamafiles.Folder{Name: "photos", Audience: "staff", CreatedBy: "ada"})
	if err != nil {
		t.Fatal(err)
	}
	return copiesWorld{t: t, reg: reg, instanceID: inst.ID, copies: copies, files: files, folder: folder.ID}
}

func (w copiesWorld) file() string {
	w.t.Helper()
	made, err := w.files.CreateFile(context.Background(), mwanachamafiles.File{FolderID: w.folder, Name: "page.jpg", CreatedBy: "ada"})
	if err != nil {
		w.t.Fatal(err)
	}
	return made.ID
}

func (w copiesWorld) put(person string, doc map[string]any) {
	w.t.Helper()
	text, _ := json.Marshal(doc)
	if _, err := w.copies.PutRecord(context.Background(), catalogmodels.Record{SubjectID: "as-1", HolderID: person, Doc: string(text)}); err != nil {
		w.t.Fatal(err)
	}
}

func (w copiesWorld) kept(person string) bool {
	w.t.Helper()
	held, err := w.copies.ListRecordsOfHolder(context.Background(), "as-1", person, "")
	if err != nil {
		w.t.Fatal(err)
	}
	return len(held) == 1
}

func (w copiesWorld) fileKept(id string) bool {
	w.t.Helper()
	_, err := w.files.GetFile(context.Background(), id)
	if err != nil && !errors.Is(err, mwanachamafiles.ErrFileNotFound) {
		w.t.Fatal(err)
	}
	return err == nil
}

func (w copiesWorld) sweptAfter(days int) SweepReport {
	w.t.Helper()
	report, err := Sweep(context.Background(), w.reg, time.Now().Add(time.Duration(days)*24*time.Hour), nil)
	if err != nil {
		w.t.Fatal(err)
	}
	return report
}

func touched() string { return time.Now().UTC().Format(copyLayout) }

func TestTheSweepRemovesACopyNeverSentAfterNinetyDaysWithItsPictures(t *testing.T) {
	w := newCopiesWorld(t)
	picture := w.file()
	w.put("ada", map[string]any{"opened_at": touched(), "touched_at": touched(), "pages": []any{map[string]any{"index": 0, "file_id": picture}}})

	if report := w.sweptAfter(89); report.CopiesRemoved != 0 || !w.kept("ada") || !w.fileKept(picture) {
		t.Fatalf("a copy 89 days old was removed: %+v", report)
	}
	if report := w.sweptAfter(91); report.CopiesRemoved != 1 || w.kept("ada") || w.fileKept(picture) {
		t.Fatalf("a copy 91 days old was kept with its picture: %+v", report)
	}
}

func TestTheSweepKeepsASentCopyHoweverOld(t *testing.T) {
	w := newCopiesWorld(t)
	picture := w.file()
	w.put("ada", map[string]any{"touched_at": touched(), "sent_at": touched(), "pages": []any{map[string]any{"index": 0, "file_id": picture}}})
	w.put("bo", map[string]any{"touched_at": touched(), "sends": []any{map[string]any{"id": "s1", "at": touched()}}})

	if report := w.sweptAfter(400); report.CopiesRemoved != 0 || !w.kept("ada") || !w.kept("bo") || !w.fileKept(picture) {
		t.Fatalf("a sent copy was swept: %+v", report)
	}
}

func TestTheSweepCountsAnUnsentCopyFromItsLastTouch(t *testing.T) {
	w := newCopiesWorld(t)
	w.put("ada", map[string]any{"opened_at": touched(), "touched_at": time.Now().Add(-100 * 24 * time.Hour).UTC().Format(copyLayout)})
	w.put("bo", map[string]any{"opened_at": time.Now().Add(-200 * 24 * time.Hour).UTC().Format(copyLayout), "touched_at": touched()})

	report := w.sweptAfter(0)

	if report.CopiesRemoved != 1 || w.kept("ada") || !w.kept("bo") {
		t.Fatalf("expected only the copy untouched for 100 days to go: %+v", report)
	}
}

func TestTheSweepKeepsACopyForAsLongAsTheAgencyKeepsAnUnmarkedPhoto(t *testing.T) {
	w := newCopiesWorld(t)
	w.put("ada", map[string]any{"touched_at": touched()})
	settings, err := settingsCatalog(context.Background(), w.reg, w.instanceID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := settings.PutSetting(context.Background(), DaysKeptAfterSendingUnmarkedSetting, "10"); err != nil {
		t.Fatal(err)
	}

	if report := w.sweptAfter(9); report.CopiesRemoved != 0 || !w.kept("ada") {
		t.Fatalf("a copy 9 days old was removed: %+v", report)
	}
	if report := w.sweptAfter(11); report.CopiesRemoved != 1 || w.kept("ada") {
		t.Fatalf("a copy 11 days old was kept: %+v", report)
	}
}

func TestTheSweepLeavesAnAgencyWithoutCopyCataloguesAlone(t *testing.T) {
	reg, err := NewRegistry(sharedMemoryDB(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reg.CreateInstance(context.Background(), "Bare"); err != nil {
		t.Fatal(err)
	}

	report, err := Sweep(context.Background(), reg, time.Now(), nil)

	if err != nil || report.CopiesRemoved != 0 || len(report.FailedAgencies) != 0 {
		t.Fatalf("report %+v, err %v", report, err)
	}
}
