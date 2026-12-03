package agencies

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	"testing"

	mwanachamafiles "github.com/aosanya/mwanachama-backend-files"
)

func smallJPEG(t *testing.T) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := jpeg.Encode(&out, image.NewRGBA(image.Rect(0, 0, 8, 8)), nil); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func tableOfRole(t *testing.T, instance Instance, role string) string {
	t.Helper()
	s, err := mwanachamafiles.SpecForMount(instance.TableSlug, MountFiles)
	if err != nil {
		t.Fatal(err)
	}
	object, ok := s.ByRole(role)
	if !ok {
		t.Fatalf("no object plays %q", role)
	}
	return s.TableFor(object)
}

func TestTheFilesBackendIsMountedPerAgencyWithItsBytesInTheDatabase(t *testing.T) {
	reg, err := NewRegistry(sharedMemoryDB(t))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	inst, err := reg.CreateInstance(ctx, "Agency A")
	if err != nil {
		t.Fatal(err)
	}
	manager, err := reg.FileManager(ctx, inst.ID)
	if err != nil {
		t.Fatalf("FileManager: %v", err)
	}
	again, err := reg.FileManager(ctx, inst.ID)
	if err != nil || again != manager {
		t.Fatalf("a second call = %v, %v, want the same manager", again, err)
	}
	folder, err := manager.CreateFolder(ctx, mwanachamafiles.Folder{Name: "uploads", Audience: "staff"})
	if err != nil {
		t.Fatal(err)
	}
	file, err := manager.CreateFile(ctx, mwanachamafiles.File{FolderID: folder.ID, Name: "one.jpg"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.AddVersion(ctx, mwanachamafiles.Version{FileID: file.ID, UploadedBy: "u-1", Content: smallJPEG(t)}); err != nil {
		t.Fatalf("AddVersion: %v", err)
	}
	db := reg.(*registry).db
	var stored int64
	if err := db.Table(tableOfRole(t, inst, "stored_bytes")).Count(&stored).Error; err != nil || stored != 1 {
		t.Fatalf("stored_bytes rows = %d (%v), want 1", stored, err)
	}
	if db.Migrator().HasColumn(tableOfRole(t, inst, "version"), "content") {
		t.Fatal("the version table carries the bytes")
	}
}

func TestEachAgencyHasItsOwnFiles(t *testing.T) {
	reg, err := NewRegistry(sharedMemoryDB(t))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	first, _ := reg.CreateInstance(ctx, "Agency A")
	second, _ := reg.CreateInstance(ctx, "Agency B")
	a, err := reg.FileManager(ctx, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	b, err := reg.FileManager(ctx, second.ID)
	if err != nil {
		t.Fatal(err)
	}
	folder, _ := a.CreateFolder(ctx, mwanachamafiles.Folder{Name: "uploads", Audience: "staff"})
	file, err := a.CreateFile(ctx, mwanachamafiles.File{FolderID: folder.ID, Name: "one.jpg"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.GetFile(ctx, file.ID); !errors.Is(err, mwanachamafiles.ErrFileNotFound) {
		t.Fatalf("agency B read agency A's file: %v", err)
	}
}

func TestFilesOfAnUnknownAgencyAreRefused(t *testing.T) {
	reg, err := NewRegistry(sharedMemoryDB(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reg.FileManager(context.Background(), "nope"); err == nil {
		t.Fatal("FileManager of an unknown agency succeeded")
	}
}
