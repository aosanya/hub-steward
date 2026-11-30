package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	mwanachamagit "github.com/aosanya/mwanachama-backend-git"
	"github.com/aosanya/mwanachama-backend-git/models"
	"github.com/aosanya/mwanachama-backend-shared/spec"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"wakalaserver/internal/agencies"
)

const oldFileName = "widgets.db"

type hubFixture struct {
	hubPath string
	root    string
	folder  string
	inst    agencies.Instance
	repo    models.Repository
	ctx     context.Context
}

func openSQLite(t *testing.T, path string) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(path), &gorm.Config{Logger: gormlogger.Discard})
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	handle, err := db.DB()
	if err != nil {
		t.Fatalf("handle of %s: %v", path, err)
	}
	handle.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = handle.Close() })
	return db
}

func closeSQLite(t *testing.T, db *gorm.DB) {
	t.Helper()
	handle, err := db.DB()
	if err != nil {
		t.Fatalf("handle: %v", err)
	}
	if err := handle.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
}

func writeOldRepositoryFile(t *testing.T, ctx context.Context, path string, s *spec.Spec) models.Repository {
	t.Helper()
	db := openSQLite(t, path)
	if err := mwanachamagit.Provision(db, s); err != nil {
		t.Fatalf("Provision: %v", err)
	}
	manager, err := mwanachamagit.NewGitManager(db, s, nil, nil, nil)
	if err != nil {
		t.Fatalf("NewGitManager: %v", err)
	}
	repo, err := manager.InitRepo(ctx, mwanachamagit.CreateRepoRequest{Name: "widgets"})
	if err != nil {
		t.Fatalf("InitRepo: %v", err)
	}
	main, err := manager.GetBranchByName(ctx, repo.ID, repo.DefaultBranch)
	if err != nil {
		t.Fatalf("GetBranchByName: %v", err)
	}
	work, err := manager.CreateBranch(ctx, mwanachamagit.CreateBranchRequest{RepositoryID: repo.ID, Name: "work", FromBranchID: main.ID})
	if err != nil {
		t.Fatalf("CreateBranch: %v", err)
	}
	if _, err := manager.WriteFile(ctx, mwanachamagit.WriteFileRequest{BranchID: work.ID, Path: "plan.md", Content: "first plan"}); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if _, err := manager.MergeBranch(ctx, work.ID); err != nil {
		t.Fatalf("MergeBranch: %v", err)
	}
	closeSQLite(t, db)
	return repo
}

func newHubFixture(t *testing.T) *hubFixture {
	t.Helper()
	ctx := context.Background()
	f := &hubFixture{hubPath: filepath.Join(t.TempDir(), "hub.db"), root: t.TempDir(), ctx: ctx}
	db := openSQLite(t, f.hubPath)
	reg, err := agencies.NewRegistry(db, agencies.WithGitRepositoryFolder(f.root, 4))
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	if f.inst, err = reg.CreateInstance(ctx, "Agency A"); err != nil {
		t.Fatalf("CreateInstance: %v", err)
	}
	s, err := agencies.GitSpecOf(f.inst)
	if err != nil {
		t.Fatalf("GitSpecOf: %v", err)
	}
	f.folder = filepath.Join(f.root, f.inst.TableSlug)
	if err := os.MkdirAll(f.folder, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	oldPath := filepath.Join(f.folder, oldFileName)
	f.repo = writeOldRepositoryFile(t, ctx, oldPath, s)
	info, err := os.Stat(oldPath)
	if err != nil {
		t.Fatalf("stat old file: %v", err)
	}
	manager, err := reg.CatalogManager(ctx, f.inst.ID, agencies.RepositoriesMount)
	if err != nil {
		t.Fatalf("CatalogManager: %v", err)
	}
	entry := mwanachamagit.RepositoryCatalogEntry{ID: f.repo.ID, Name: f.repo.Name, FileName: oldFileName, SizeBytes: info.Size()}
	if err := agencies.NewRepositoryCatalog(manager).Register(ctx, entry); err != nil {
		t.Fatalf("Register: %v", err)
	}
	closeSQLite(t, db)
	return f
}

func (f *hubFixture) run(t *testing.T, extra ...string) (int, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	args := append([]string{"-folder", f.root, "-sqlite-path", f.hubPath}, extra...)
	noEnvironment := func(string) string { return "" }
	code := run(f.ctx, args, noEnvironment, &stdout, &stderr)
	return code, stdout.String() + stderr.String()
}

func (f *hubFixture) openHub(t *testing.T) (agencies.Registry, mwanachamagit.RepositoryCatalog) {
	t.Helper()
	reg, err := agencies.NewRegistry(openSQLite(t, f.hubPath), agencies.WithGitRepositoryFolder(f.root, 4))
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	manager, err := reg.CatalogManager(f.ctx, f.inst.ID, agencies.RepositoriesMount)
	if err != nil {
		t.Fatalf("CatalogManager: %v", err)
	}
	return reg, agencies.NewRepositoryCatalog(manager)
}

func (f *hubFixture) entry(t *testing.T) mwanachamagit.RepositoryCatalogEntry {
	t.Helper()
	_, catalog := f.openHub(t)
	entry, err := catalog.Lookup(f.ctx, f.repo.ID)
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	return entry
}

func (f *hubFixture) requirePlanReadsBack(t *testing.T) {
	t.Helper()
	reg, _ := f.openHub(t)
	manager, err := reg.GitManager(f.ctx, f.inst.ID)
	if err != nil {
		t.Fatalf("GitManager: %v", err)
	}
	if closer, ok := manager.(io.Closer); ok {
		t.Cleanup(func() { _ = closer.Close() })
	}
	repo, err := manager.GetRepositoryByName(f.ctx, "widgets")
	if err != nil || repo.ID != f.repo.ID {
		t.Fatalf("GetRepositoryByName = %+v, %v; want the converted repository", repo, err)
	}
	main, err := manager.GetBranchByName(f.ctx, repo.ID, repo.DefaultBranch)
	if err != nil {
		t.Fatalf("GetBranchByName: %v", err)
	}
	blob, err := manager.ReadFile(f.ctx, main.ID, "plan.md")
	if err != nil || blob.Content != "first plan" {
		t.Fatalf("ReadFile = %+v, %v; want first plan", blob, err)
	}
}

func folderState(t *testing.T, folder string) []string {
	t.Helper()
	var state []string
	err := filepath.WalkDir(folder, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(folder, path)
		if d.IsDir() {
			state = append(state, rel+"/")
			return nil
		}
		state = append(state, fmt.Sprintf("%s %s %d", rel, info.ModTime(), info.Size()))
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", folder, err)
	}
	sort.Strings(state)
	return state
}

func TestRepoconvert_AnOldFileBecomesARegisteredFolderTheHubReads(t *testing.T) {
	f := newHubFixture(t)
	code, out := f.run(t)
	if code != 0 || !strings.Contains(out, "converted: Agency A / widgets.db") || !strings.Contains(out, "1 converted, 0 already folders, 0 left alone, 0 failed") {
		t.Fatalf("run = %d\n%s", code, out)
	}
	entry := f.entry(t)
	if entry.FileName != "" || entry.FolderName == "" {
		t.Fatalf("entry = %+v; want a folder entry and no file", entry)
	}
	if _, err := os.Stat(filepath.Join(f.folder, entry.FolderName, "repo.db")); err != nil {
		t.Fatalf("converted folder: %v", err)
	}
	if _, err := os.Stat(filepath.Join(f.folder, oldFileName)); err != nil {
		t.Fatalf("old file after conversion: %v; want it kept", err)
	}
	f.requirePlanReadsBack(t)
}

func TestRepoconvert_ADryRunListsTheFileAndChangesNothing(t *testing.T) {
	f := newHubFixture(t)
	before := folderState(t, f.root)
	code, out := f.run(t, "-dry-run")
	if code != 0 || !strings.Contains(out, "would convert: Agency A / widgets.db (widgets)") || !strings.Contains(out, "1 to convert, 0 already folders, 0 left alone, 0 failed") {
		t.Fatalf("dry run = %d\n%s", code, out)
	}
	after := folderState(t, f.root)
	if strings.Join(before, "\n") != strings.Join(after, "\n") {
		t.Fatalf("folder changed by a dry run:\nbefore %v\nafter  %v", before, after)
	}
	entry := f.entry(t)
	if entry.FileName != oldFileName || entry.FolderName != "" {
		t.Fatalf("entry after a dry run = %+v; want the old file entry", entry)
	}
}

func TestRepoconvert_ASecondRunRefusesAndKeepsTheConvertedFolder(t *testing.T) {
	f := newHubFixture(t)
	if code, out := f.run(t); code != 0 {
		t.Fatalf("first run = %d\n%s", code, out)
	}
	converted := f.entry(t)
	before := folderState(t, f.root)
	code, out := f.run(t)
	if code != 0 || !strings.Contains(out, "refused: Agency A / widgets.db was already converted into folder "+converted.FolderName) || !strings.Contains(out, "0 converted, 1 already folders, 0 left alone, 0 failed") {
		t.Fatalf("second run = %d\n%s", code, out)
	}
	after := folderState(t, f.root)
	if strings.Join(before, "\n") != strings.Join(after, "\n") {
		t.Fatalf("folder changed by a second run:\nbefore %v\nafter  %v", before, after)
	}
	if again := f.entry(t); again != converted {
		t.Fatalf("entry after a second run = %+v; want %+v", again, converted)
	}
	f.requirePlanReadsBack(t)
}

func TestRepoconvert_NoFolderOrNoDatabaseIsAUsageError(t *testing.T) {
	var stderr bytes.Buffer
	noEnvironment := func(string) string { return "" }
	if code := run(context.Background(), []string{"-sqlite-path", "hub.db"}, noEnvironment, io.Discard, &stderr); code != exitUsage {
		t.Fatalf("no folder = %d, want %d", code, exitUsage)
	}
	if code := run(context.Background(), []string{"-folder", t.TempDir()}, noEnvironment, io.Discard, &stderr); code != exitUsage {
		t.Fatalf("no database = %d, want %d", code, exitUsage)
	}
}
