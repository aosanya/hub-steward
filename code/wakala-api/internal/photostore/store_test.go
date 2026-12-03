package photostore

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	mwanachamafiles "github.com/aosanya/mwanachama-backend-files"
	formsmodels "github.com/aosanya/mwanachama-backend-forms/models"

	"wakalaserver/internal/agencies"
)

var databases atomic.Int64

type mounted struct {
	files   mwanachamafiles.FileManager
	bytes   *mwanachamafiles.DBStore
	created []string
}

type recordingFiles struct {
	mwanachamafiles.FileManager
	created *[]string
}

func (r recordingFiles) CreateFile(ctx context.Context, in mwanachamafiles.File) (mwanachamafiles.File, error) {
	out, err := r.FileManager.CreateFile(ctx, in)
	if err == nil {
		*r.created = append(*r.created, out.ID)
	}
	return out, err
}

func mount(t *testing.T) (*Store, *mounted) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:photostore_%d?mode=memory&cache=shared", databases.Add(1))), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			sqlDB.Close()
		}
	})
	reg, err := agencies.NewRegistry(db)
	if err != nil {
		t.Fatal(err)
	}
	inst, err := reg.CreateInstance(context.Background(), "Agency A")
	if err != nil {
		t.Fatal(err)
	}
	manager, err := reg.FileManager(context.Background(), inst.ID)
	if err != nil {
		t.Fatal(err)
	}
	s, err := mwanachamafiles.SpecForMount(inst.TableSlug, agencies.MountFiles)
	if err != nil {
		t.Fatal(err)
	}
	store, err := mwanachamafiles.NewDBStore(db, s)
	if err != nil {
		t.Fatal(err)
	}
	m := &mounted{files: manager, bytes: store}
	return New(recordingFiles{FileManager: manager, created: &m.created}), m
}

func (m *mounted) storedBytes(t *testing.T, fileID string) []byte {
	t.Helper()
	versions, err := m.files.ListVersions(context.Background(), fileID)
	if err != nil || len(versions) != 1 {
		t.Fatalf("versions = %v, %v, want one", versions, err)
	}
	reader, err := m.bytes.Get(context.Background(), versions[0].StorageKey)
	if err != nil {
		t.Fatalf("the bytes are not in the database store: %v", err)
	}
	defer reader.Close()
	var out bytes.Buffer
	out.ReadFrom(reader)
	return out.Bytes()
}

func TestAPhotoIsStoredThroughTheFilesBackendWithItsBytesInTheDatabase(t *testing.T) {
	store, m := mount(t)
	photo := encodeJPEG(t, noisyImage(40, 30, 255))
	id, err := store.Save(context.Background(), "u-1", Photo{Name: "page.jpg", Content: photo})
	if err != nil {
		t.Fatal(err)
	}
	if id == "" {
		t.Fatal("no file id")
	}
	if _, err := m.files.GetFile(context.Background(), id); err != nil {
		t.Fatalf("the file is not in the files backend: %v", err)
	}
	format, _ := decodeSize(t, m.storedBytes(t, id))
	if format != "jpeg" {
		t.Fatalf("stored format = %q", format)
	}
}

func TestAPhotoOverFiveMebibytesIsShrunkAndStoredNeverRefused(t *testing.T) {
	store, m := mount(t)
	photo := encodePNG(t, noisyImage(1600, 1200, 255))
	if len(photo) <= MaxBytes {
		t.Fatalf("fixture is %d bytes, not over %d", len(photo), MaxBytes)
	}
	id, err := store.Save(context.Background(), "u-1", Photo{Name: "page.png", Content: photo})
	if err != nil {
		t.Fatalf("a large photo was refused: %v", err)
	}
	stored := m.storedBytes(t, id)
	if len(stored) > MaxBytes {
		t.Fatalf("stored %d bytes, over %d", len(stored), MaxBytes)
	}
	if format, _ := decodeSize(t, stored); format != "jpeg" {
		t.Fatalf("stored format = %q", format)
	}
}

func TestTheFileIdLandsInTheAnswerAndNoBytesDo(t *testing.T) {
	store, _ := mount(t)
	first := encodeJPEG(t, noisyImage(40, 30, 255))
	second := encodeJPEG(t, noisyImage(50, 30, 255))
	answer, err := store.Attach(context.Background(), "u-1", formsmodels.Answer{QuestionID: "q-1", MemberID: "u-1"},
		[]Photo{{Name: "a.jpg", Content: first}, {Name: "b.jpg", Content: second}})
	if err != nil {
		t.Fatal(err)
	}
	if len(answer.FileIDs) != 2 || answer.FileIDs[0] == answer.FileIDs[1] {
		t.Fatalf("file ids = %v, want two distinct", answer.FileIDs)
	}
	question := formsmodels.Question{AnswerType: formsmodels.AnswerPhoto}
	if err := formsmodels.ValidateAnswerWithin(question, nil, answer, 5); err != nil {
		t.Fatalf("the forms backend refused the answer: %v", err)
	}
	raw, err := json.Marshal(answer)
	if err != nil {
		t.Fatal(err)
	}
	for _, photo := range [][]byte{first, second} {
		if bytes.Contains(raw, photo) || bytes.Contains(raw, []byte(base64.StdEncoding.EncodeToString(photo))) {
			t.Fatal("photo bytes are in the answer")
		}
	}
}

func TestAShrunkPhotoStillCarriesTimeAndPlaceWhenTheAgencyRequiresThem(t *testing.T) {
	store, _ := mount(t)
	big := jpegWithExif(t, encodeJPEG(t, noisyImage(1200, 900, 255)), timeAndPlacePayload())
	limit := len(big) / 4
	shrunk, err := Shrink(big, limit)
	if err != nil {
		t.Fatal(err)
	}
	if len(shrunk) >= len(big) {
		t.Fatalf("fixture was not shrunk: %d to %d", len(big), len(shrunk))
	}
	if _, err := store.Save(context.Background(), "u-1", Photo{Name: "now.jpg", Content: shrunk, RequireTimeAndPlace: true}); err != nil {
		t.Fatalf("a shrunk photo lost its time and place: %v", err)
	}
}

func TestAnOversizeFileThatIsNotAnImageIsReportedAndLeavesNothingBehind(t *testing.T) {
	store, m := mount(t)
	data := bytes.Repeat([]byte("not a picture "), MaxBytes/10)
	_, err := store.Save(context.Background(), "u-1", Photo{Name: "x.bin", Content: data})
	if !errors.Is(err, ErrCannotShrink) {
		t.Fatalf("err = %v, want ErrCannotShrink", err)
	}
	if len(m.created) != 0 {
		t.Fatalf("file records were made: %v", m.created)
	}
}

func TestAFailedUploadRemovesTheFileRecordItMade(t *testing.T) {
	store, m := mount(t)
	plain := encodeJPEG(t, noisyImage(40, 30, 255))
	_, err := store.Save(context.Background(), "u-1", Photo{Name: "now.jpg", Content: plain, RequireTimeAndPlace: true})
	if !errors.Is(err, mwanachamafiles.ErrTimeAndPlaceRequired) {
		t.Fatalf("err = %v, want ErrTimeAndPlaceRequired", err)
	}
	if len(m.created) != 1 {
		t.Fatalf("created = %v, want one attempt", m.created)
	}
	if _, err := m.files.GetFile(context.Background(), m.created[0]); !errors.Is(err, mwanachamafiles.ErrFileNotFound) {
		t.Fatalf("the empty file record stayed: %v", err)
	}
}

func TestEveryPhotoOfOneAgencyLandsInOneFolder(t *testing.T) {
	store, m := mount(t)
	photo := encodeJPEG(t, noisyImage(40, 30, 255))
	for i := 0; i < 3; i++ {
		if _, err := store.Save(context.Background(), "u-1", Photo{Name: "p.jpg", Content: photo}); err != nil {
			t.Fatal(err)
		}
	}
	folders, err := m.files.ListFolders(context.Background(), mwanachamafiles.FolderFilter{})
	if err != nil || len(folders) != 1 {
		t.Fatalf("folders = %v, %v, want one", folders, err)
	}
}

func TestAnAnswerWithOneBadPhotoKeepsNoFileOfTheOthers(t *testing.T) {
	store, m := mount(t)
	plain := encodeJPEG(t, noisyImage(40, 30, 255))
	good := Photo{Name: "a.jpg", Content: plain}
	bad := Photo{Name: "b.jpg", Content: plain, RequireTimeAndPlace: true}
	answer, err := store.Attach(context.Background(), "u-1", formsmodels.Answer{QuestionID: "q-1"}, []Photo{good, bad})
	if err == nil {
		t.Fatal("the bad photo was accepted")
	}
	if len(answer.FileIDs) != 0 {
		t.Fatalf("file ids = %v, want none", answer.FileIDs)
	}
	for _, id := range m.created {
		if _, err := m.files.GetFile(context.Background(), id); !errors.Is(err, mwanachamafiles.ErrFileNotFound) {
			t.Fatalf("file %s stayed: %v", id, err)
		}
	}
}
