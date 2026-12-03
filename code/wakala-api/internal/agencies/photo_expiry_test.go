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

var expiryNow = time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)

type countingFiles struct {
	mwanachamafiles.FileManager
	deleted []string
	failing bool
}

func (f *countingFiles) DeleteFile(ctx context.Context, id string) (mwanachamafiles.File, error) {
	if f.failing {
		return mwanachamafiles.File{}, errors.New("backend down")
	}
	f.deleted = append(f.deleted, id)
	return f.FileManager.DeleteFile(ctx, id)
}

type expiryFixture struct {
	t       *testing.T
	records mwanachamacatalog.CatalogManager
	files   *countingFiles
	folder  string
	rules   photoExpiryRules
}

func newExpiryFixture(t *testing.T) *expiryFixture {
	t.Helper()
	db := sqliteDB(t)
	s, err := mwanachamafiles.SpecForMount("expiry", MountFiles)
	if err != nil {
		t.Fatal(err)
	}
	if err := mwanachamafiles.Provision(db, s); err != nil {
		t.Fatal(err)
	}
	bytes, err := mwanachamafiles.NewDBStore(db, s)
	if err != nil {
		t.Fatal(err)
	}
	manager, err := mwanachamafiles.NewFileManager(db, s, bytes)
	if err != nil {
		t.Fatal(err)
	}
	folder, err := manager.CreateFolder(context.Background(), mwanachamafiles.Folder{Name: "photos", Audience: "staff", CreatedBy: "child"})
	if err != nil {
		t.Fatal(err)
	}
	return &expiryFixture{
		t:       t,
		records: registerCatalog(t, sqliteDB(t)),
		files:   &countingFiles{FileManager: manager},
		folder:  folder.ID,
		rules: photoExpiryRules{
			WorkSubject: "work", FilePaths: []string{"photos"}, SentPath: "sent_at",
			MarkSubject: "mark", MarkedPath: "marked_at", DaysAfterMarking: 30, DaysAfterSending: 90,
		},
	}
}

func daysAgo(days int) string {
	return expiryNow.AddDate(0, 0, -days).Format(instantLayout)
}

func (f *expiryFixture) file() string {
	f.t.Helper()
	made, err := f.files.FileManager.CreateFile(context.Background(), mwanachamafiles.File{FolderID: f.folder, Name: "page.jpg", CreatedBy: "child"})
	if err != nil {
		f.t.Fatal(err)
	}
	return made.ID
}

func (f *expiryFixture) work(holder, scope string, sentDaysAgo int, fileIDs ...string) {
	f.t.Helper()
	doc, _ := json.Marshal(map[string]any{"text": "my answer", "photos": fileIDs, "sent_at": daysAgo(sentDaysAgo)})
	if _, err := f.records.PutRecord(context.Background(), catalogmodels.Record{SubjectID: "work", HolderID: holder, ScopeID: scope, Doc: string(doc)}); err != nil {
		f.t.Fatal(err)
	}
}

func (f *expiryFixture) mark(holder, scope string, markedDaysAgo int) {
	f.t.Helper()
	doc, _ := json.Marshal(map[string]any{"mark": "3", "marked_at": daysAgo(markedDaysAgo)})
	if _, err := f.records.PutRecord(context.Background(), catalogmodels.Record{SubjectID: "mark", HolderID: holder, ScopeID: scope, Doc: string(doc)}); err != nil {
		f.t.Fatal(err)
	}
}

func (f *expiryFixture) run() (int, error) {
	f.t.Helper()
	return expirePhotos(context.Background(), photoExpirySources{records: f.records, files: f.files}, f.rules, expiryNow)
}

func (f *expiryFixture) doc(subject, holder, scope string) map[string]any {
	f.t.Helper()
	found, err := f.records.ListRecordsOfHolder(context.Background(), subject, holder, scope)
	if err != nil || len(found) != 1 {
		f.t.Fatalf("records of %s %s %s = %v, %v", subject, holder, scope, found, err)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(found[0].Doc), &doc); err != nil {
		f.t.Fatal(err)
	}
	return doc
}

func (f *expiryFixture) photos(holder, scope string) []any {
	list, _ := f.doc("work", holder, scope)["photos"].([]any)
	return list
}

func TestWorkMarkedMoreThanTheLimitAgoLosesItsPhotoAndKeepsItsTextAndMark(t *testing.T) {
	f := newExpiryFixture(t)
	id := f.file()
	f.work("ada", "w1", 40, id)
	f.mark("ada", "w1", 31)
	removed, err := f.run()
	if err != nil || removed != 1 {
		t.Fatalf("removed = %d, err = %v", removed, err)
	}
	if len(f.files.deleted) != 1 || f.files.deleted[0] != id {
		t.Fatalf("deleted = %v, want %s", f.files.deleted, id)
	}
	doc := f.doc("work", "ada", "w1")
	if len(f.photos("ada", "w1")) != 0 || doc["text"] != "my answer" || doc[filesRemovedReasonField] != removedAfterMarking || doc[filesRemovedAtField] != expiryNow.Format(instantLayout) {
		t.Fatalf("work after expiry = %v", doc)
	}
	if f.doc("mark", "ada", "w1")["mark"] != "3" {
		t.Fatal("the mark changed")
	}
}

func TestWorkMarkedWithinTheLimitKeepsItsPhoto(t *testing.T) {
	f := newExpiryFixture(t)
	f.work("ada", "w1", 40, f.file())
	f.mark("ada", "w1", 29)
	if removed, err := f.run(); err != nil || removed != 0 || len(f.photos("ada", "w1")) != 1 {
		t.Fatalf("removed = %d, err = %v, photos = %v", removed, err, f.photos("ada", "w1"))
	}
}

func TestTheMarkingLimitComesFromTheRules(t *testing.T) {
	f := newExpiryFixture(t)
	f.rules.DaysAfterMarking = 5
	f.work("ada", "w1", 20, f.file())
	f.mark("ada", "w1", 10)
	if removed, err := f.run(); err != nil || removed != 1 {
		t.Fatalf("removed = %d, err = %v", removed, err)
	}
}

func TestUnmarkedWorkSentMoreThanTheSecondLimitAgoLosesItsPhoto(t *testing.T) {
	f := newExpiryFixture(t)
	f.work("ada", "old", 91, f.file())
	f.work("ada", "recent", 89, f.file())
	removed, err := f.run()
	if err != nil || removed != 1 {
		t.Fatalf("removed = %d, err = %v", removed, err)
	}
	if len(f.photos("ada", "old")) != 0 || len(f.photos("ada", "recent")) != 1 {
		t.Fatalf("old = %v, recent = %v", f.photos("ada", "old"), f.photos("ada", "recent"))
	}
	if f.doc("work", "ada", "old")[filesRemovedReasonField] != removedAfterSending {
		t.Fatal("reason is not after_sending")
	}
}

func TestWorkThatWasMarkedIsNotJudgedByTheUnmarkedLimit(t *testing.T) {
	f := newExpiryFixture(t)
	f.work("ada", "w1", 200, f.file())
	f.mark("ada", "w1", 3)
	if removed, err := f.run(); err != nil || removed != 0 || len(f.photos("ada", "w1")) != 1 {
		t.Fatalf("removed = %d, err = %v", removed, err)
	}
}

func TestDueWorkOfSeveralChildrenIsFound(t *testing.T) {
	f := newExpiryFixture(t)
	f.work("ada", "w1", 100, f.file())
	f.work("ben", "w1", 100, f.file())
	f.work("cy", "w1", 100, f.file(), f.file())
	if removed, err := f.run(); err != nil || removed != 3 || len(f.files.deleted) != 4 {
		t.Fatalf("removed = %d, deleted = %d, err = %v", removed, len(f.files.deleted), err)
	}
}

func TestASecondRunDeletesNothingMore(t *testing.T) {
	f := newExpiryFixture(t)
	f.work("ada", "w1", 100, f.file())
	f.work("ben", "w2", 40, f.file())
	f.mark("ben", "w2", 35)
	if removed, err := f.run(); err != nil || removed != 2 {
		t.Fatalf("first run removed = %d, err = %v", removed, err)
	}
	before := len(f.files.deleted)
	if removed, err := f.run(); err != nil || removed != 0 || len(f.files.deleted) != before {
		t.Fatalf("second run removed = %d, deleted %d more, err = %v", removed, len(f.files.deleted)-before, err)
	}
}

func TestAFileThatCannotBeDeletedLeavesTheRecordForTheNextRun(t *testing.T) {
	f := newExpiryFixture(t)
	id := f.file()
	f.work("ada", "w1", 100, id)
	f.files.failing = true
	removed, err := f.run()
	if err == nil || removed != 0 {
		t.Fatalf("removed = %d, err = %v, want a failure", removed, err)
	}
	if photos := f.photos("ada", "w1"); len(photos) != 1 || photos[0] != id {
		t.Fatalf("photos = %v, want the record unchanged", photos)
	}
	if _, stamped := f.doc("work", "ada", "w1")[filesRemovedAtField]; stamped {
		t.Fatal("the record was stamped though its file stayed")
	}
	f.files.failing = false
	if removed, err := f.run(); err != nil || removed != 1 || len(f.photos("ada", "w1")) != 0 {
		t.Fatalf("next run removed = %d, err = %v", removed, err)
	}
}

func TestOneFailureDoesNotStopTheOtherRecords(t *testing.T) {
	f := newExpiryFixture(t)
	f.work("ada", "w1", 100, "missing-file")
	f.work("ben", "w1", 100, f.file())
	removed, err := f.run()
	if err != nil || removed != 2 {
		t.Fatalf("removed = %d, err = %v", removed, err)
	}
}

func TestAFileAlreadyGoneFromTheBackendCountsAsDone(t *testing.T) {
	f := newExpiryFixture(t)
	f.work("ada", "w1", 100, "never-stored")
	if removed, err := f.run(); err != nil || removed != 1 || len(f.photos("ada", "w1")) != 0 {
		t.Fatalf("removed = %d, err = %v, photos = %v", removed, err, f.photos("ada", "w1"))
	}
}
