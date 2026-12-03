package picturereader_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"sync/atomic"
	"testing"
	"time"

	mwanachamaactor "github.com/aosanya/mwanachama-backend-actor"
	mwanachamafiles "github.com/aosanya/mwanachama-backend-files"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"wakalaserver/internal/agencies"
	"wakalaserver/internal/guardianship"
	"wakalaserver/internal/photostore"
	"wakalaserver/internal/picturereader"
)

var databases atomic.Int64

type world struct {
	directory  mwanachamaactor.UserManager
	files      mwanachamafiles.FileManager
	reader     *mwanachamafiles.Reader
	member     string
	guardian   string
	mentor     string
	otherGroup string
	stranger   string
	siblingsOf string
	fileID     string
	picture    []byte
}

func smallJPEG(t *testing.T) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := jpeg.Encode(&out, image.NewRGBA(image.Rect(0, 0, 40, 30)), nil); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func (w *world) actor(t *testing.T, name string) string {
	t.Helper()
	a, err := w.directory.CreateActor(context.Background(), mwanachamaactor.Actor{DisplayName: name})
	if err != nil {
		t.Fatal(err)
	}
	return a.ID
}

func (w *world) group(t *testing.T, name string) string {
	t.Helper()
	g, err := w.directory.CreateGroup(context.Background(), mwanachamaactor.Group{Name: name})
	if err != nil {
		t.Fatal(err)
	}
	return g.ID
}

func (w *world) lead(t *testing.T, actorID, groupID string) {
	t.Helper()
	ctx := context.Background()
	kinds, err := w.directory.ListRoleKinds(ctx)
	if err != nil {
		t.Fatal(err)
	}
	kindID := ""
	for _, k := range kinds {
		if k.LeadsGroup {
			kindID = k.ID
		}
	}
	if kindID == "" {
		k, err := w.directory.CreateRoleKind(ctx, mwanachamaactor.RoleKind{Name: "Mentor", LeadsGroup: true})
		if err != nil {
			t.Fatal(err)
		}
		kindID = k.ID
	}
	if _, err := w.directory.GrantRole(ctx, mwanachamaactor.ActorRoleAssignment{ActorID: actorID, GroupID: groupID, KindID: kindID}); err != nil {
		t.Fatal(err)
	}
}

func (w *world) sit(t *testing.T, actorID, groupID string) {
	t.Helper()
	if _, err := w.directory.AssignGroup(context.Background(), mwanachamaactor.ActorGroupAssignment{ActorID: actorID, GroupID: groupID}); err != nil {
		t.Fatal(err)
	}
}

func newWorld(t *testing.T) *world {
	t.Helper()
	ctx := context.Background()
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:picturereader_%d?mode=memory&cache=shared", databases.Add(1))), &gorm.Config{})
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
	inst, err := reg.CreateInstance(ctx, "Agency A")
	if err != nil {
		t.Fatal(err)
	}
	w := &world{}
	if w.directory, err = reg.ActorManager(ctx, inst.ID); err != nil {
		t.Fatal(err)
	}
	if w.files, err = reg.FileManager(ctx, inst.ID); err != nil {
		t.Fatal(err)
	}
	w.reader, err = mwanachamafiles.NewReader(w.files, picturereader.Check(w.directory, time.Now), bytes.Repeat([]byte("k"), 32), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	w.member = w.actor(t, "member")
	w.guardian = w.actor(t, "responsible adult")
	w.mentor = w.actor(t, "mentor")
	w.otherGroup = w.actor(t, "mentor of another group")
	w.stranger = w.actor(t, "stranger")
	w.siblingsOf = w.actor(t, "adult of a sibling")

	delegation, err := w.directory.CreateDelegation(ctx, w.mentor, mwanachamaactor.DelegationGrant{DelegateID: w.guardian, SubjectID: w.member, Kind: guardianship.GuardianKind})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.directory.AcceptDelegation(ctx, delegation.ID, w.guardian); err != nil {
		t.Fatal(err)
	}

	sitting, elsewhere := w.group(t, "Class A"), w.group(t, "Class B")
	w.sit(t, w.member, sitting)
	w.lead(t, w.mentor, sitting)
	w.lead(t, w.otherGroup, elsewhere)

	w.picture = smallJPEG(t)
	saved, err := photostore.New(w.files).Put(ctx, w.member, photostore.Photo{Name: "page.jpg", Content: w.picture})
	if err != nil {
		t.Fatal(err)
	}
	w.fileID = saved.FileID
	return w
}

func (w *world) read(t *testing.T, caller, fileID string) ([]byte, error) {
	t.Helper()
	ctx := context.Background()
	link, err := w.reader.Link(ctx, caller, fileID, 0)
	if err != nil {
		return nil, err
	}
	_, body, err := w.reader.Open(ctx, link.Token)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	return io.ReadAll(body)
}

func TestTheMemberTheResponsibleAdultAndTheMentorOfTheirGroupReadThePictureBytes(t *testing.T) {
	w := newWorld(t)
	for name, caller := range map[string]string{"member": w.member, "responsible adult": w.guardian, "mentor": w.mentor} {
		got, err := w.read(t, caller, w.fileID)
		if err != nil || !bytes.Equal(got, w.picture) {
			t.Errorf("%s: read %d bytes, err %v, want the stored %d bytes", name, len(got), err, len(w.picture))
		}
	}
}

func TestEveryoneElseGetsTheAnswerAnUnknownFileGets(t *testing.T) {
	w := newWorld(t)
	_, unknown := w.read(t, w.member, "no-such-file")
	if !errors.Is(unknown, mwanachamafiles.ErrFileNotFound) {
		t.Fatalf("unknown file: %v, want not found", unknown)
	}
	for name, caller := range map[string]string{
		"stranger":                w.stranger,
		"mentor of another group": w.otherGroup,
		"adult of a sibling":      w.siblingsOf,
		"no one":                  "",
	} {
		_, err := w.read(t, caller, w.fileID)
		if err == nil || err.Error() != unknown.Error() {
			t.Errorf("%s: %v, want %v", name, err, unknown)
		}
	}
}

func TestAMentorWhoLeavesTheGroupLosesTheReadAtOnce(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	seats, err := w.directory.ListRoleAssignmentsForActor(ctx, w.mentor, true)
	if err != nil || len(seats) == 0 {
		t.Fatalf("seats = %v, %v", seats, err)
	}
	if err := w.directory.RevokeRole(ctx, seats[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := w.read(t, w.mentor, w.fileID); !errors.Is(err, mwanachamafiles.ErrFileNotFound) {
		t.Fatalf("mentor after leaving: %v, want not found", err)
	}
}

func TestAFileOutsideThePictureFoldersIsNotReadThroughTheCheck(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	folder, err := w.files.CreateFolder(ctx, mwanachamafiles.Folder{Name: "minutes", Audience: "staff", CreatedBy: w.member})
	if err != nil {
		t.Fatal(err)
	}
	file, err := w.files.CreateFile(ctx, mwanachamafiles.File{FolderID: folder.ID, Name: "minutes.txt", CreatedBy: w.member})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.read(t, w.member, file.ID); !errors.Is(err, mwanachamafiles.ErrFileNotFound) {
		t.Fatalf("a non-picture file: %v, want not found", err)
	}
}
