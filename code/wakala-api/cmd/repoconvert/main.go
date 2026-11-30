package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"

	mwanachamagit "github.com/aosanya/mwanachama-backend-git"
	"github.com/aosanya/mwanachama-backend-shared/spec"
	"github.com/glebarez/sqlite"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"wakalaserver/internal/agencies"
)

const (
	exitFailed = 1
	exitUsage  = 2

	folderVariable      = "GIT_REPOSITORY_FOLDER"
	databaseURLVariable = "DATABASE_URL"
	sqlitePathVariable  = "WAKALA_SQLITE_PATH"
)

type options struct {
	folder      string
	databaseURL string
	sqlitePath  string
	dryRun      bool
}

type tally struct {
	converted int
	planned   int
	already   int
	leftAlone int
	failed    int
}

type instanceRun struct {
	opts    options
	inst    agencies.Instance
	folder  string
	spec    *spec.Spec
	catalog mwanachamagit.RepositoryCatalog
	out     io.Writer
	tally   *tally
}

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Getenv, os.Stdout, os.Stderr))
}

func run(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	opts, ok := parseOptions(args, getenv, stderr)
	if !ok {
		return exitUsage
	}
	db, err := openHubDatabase(opts)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitFailed
	}
	defer closeDatabase(db)
	reg, err := agencies.NewRegistry(db, agencies.WithGitRepositoryFolder(opts.folder, 1))
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitFailed
	}
	instances, err := reg.ListInstances(ctx)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitFailed
	}
	if opts.dryRun {
		fmt.Fprintln(stdout, "dry run: nothing is changed")
	}
	var counts tally
	for _, inst := range instances {
		if err := convertInstance(ctx, reg, inst, opts, stdout, &counts); err != nil {
			fmt.Fprintf(stderr, "%s: %v\n", inst.Name, err)
			counts.failed++
		}
	}
	printTally(stdout, opts.dryRun, counts)
	if counts.failed > 0 {
		return exitFailed
	}
	return 0
}

func parseOptions(args []string, getenv func(string) string, stderr io.Writer) (options, bool) {
	var opts options
	set := flag.NewFlagSet("repoconvert", flag.ContinueOnError)
	set.SetOutput(stderr)
	set.StringVar(&opts.folder, "folder", getenv(folderVariable), "the hub's repositories folder ("+folderVariable+")")
	set.StringVar(&opts.databaseURL, "database-url", getenv(databaseURLVariable), "the hub's Postgres database ("+databaseURLVariable+")")
	set.StringVar(&opts.sqlitePath, "sqlite-path", getenv(sqlitePathVariable), "the hub's SQLite database when there is no Postgres one ("+sqlitePathVariable+")")
	set.BoolVar(&opts.dryRun, "dry-run", false, "list what would be converted and change nothing")
	set.Usage = func() {
		fmt.Fprintln(stderr, "usage: repoconvert [-dry-run] -folder <repositories folder> (-database-url <url> | -sqlite-path <file>)")
		set.PrintDefaults()
	}
	if err := set.Parse(args); err != nil {
		return opts, false
	}
	if opts.folder == "" || (opts.databaseURL == "" && opts.sqlitePath == "") || set.NArg() != 0 {
		set.Usage()
		return opts, false
	}
	return opts, true
}

func openHubDatabase(opts options) (*gorm.DB, error) {
	config := &gorm.Config{Logger: gormlogger.Discard}
	if opts.databaseURL != "" {
		db, err := gorm.Open(postgres.Open(opts.databaseURL), config)
		if err != nil {
			return nil, fmt.Errorf("could not open the hub database: %w", err)
		}
		return db, nil
	}
	if _, err := os.Stat(opts.sqlitePath); err != nil {
		return nil, fmt.Errorf("could not open the hub database: %w", err)
	}
	db, err := gorm.Open(sqlite.Open(opts.sqlitePath), config)
	if err != nil {
		return nil, fmt.Errorf("could not open the hub database: %w", err)
	}
	return db, nil
}

func closeDatabase(db *gorm.DB) {
	if handle, err := db.DB(); err == nil {
		_ = handle.Close()
	}
}

func convertInstance(ctx context.Context, reg agencies.Registry, inst agencies.Instance, opts options, out io.Writer, counts *tally) error {
	s, err := agencies.GitSpecOf(inst)
	if err != nil {
		return err
	}
	manager, err := reg.CatalogManager(ctx, inst.ID, agencies.RepositoriesMount)
	if err != nil {
		return err
	}
	r := instanceRun{
		opts: opts, inst: inst, folder: filepath.Join(opts.folder, inst.TableSlug), spec: s,
		catalog: agencies.NewRepositoryCatalog(manager), out: out, tally: counts,
	}
	entries, err := r.catalog.List(ctx)
	if err != nil {
		return err
	}
	oldFiles, err := filepath.Glob(filepath.Join(r.folder, "*.db"))
	if err != nil {
		return err
	}
	sort.Strings(oldFiles)
	byID := map[string]mwanachamagit.RepositoryCatalogEntry{}
	for _, entry := range entries {
		byID[entry.ID] = entry
	}
	seen := map[string]bool{}
	for _, path := range oldFiles {
		r.oldFile(ctx, path, byID, seen)
	}
	for _, entry := range entries {
		r.unseenEntry(entry, seen)
	}
	return nil
}

func (r instanceRun) label(name string) string {
	return r.inst.Name + " / " + name
}

func (r instanceRun) oldFile(ctx context.Context, path string, byID map[string]mwanachamagit.RepositoryCatalogEntry, seen map[string]bool) {
	name := filepath.Base(path)
	old, err := mwanachamagit.OldRepositoryFileEntry(ctx, path, r.spec)
	if err != nil {
		fmt.Fprintf(r.out, "failed: %s could not be read: %v\n", r.label(name), err)
		r.tally.failed++
		return
	}
	entry, catalogued := byID[old.ID]
	switch {
	case !catalogued:
		fmt.Fprintf(r.out, "left alone: %s has no catalog entry, so the hub never reads it\n", r.label(name))
		r.tally.leftAlone++
	case entry.FolderName != "":
		seen[entry.ID] = true
		fmt.Fprintf(r.out, "refused: %s was already converted into folder %s; the folder and the old file are kept\n", r.label(name), entry.FolderName)
		r.tally.already++
	case entry.FileName != name:
		fmt.Fprintf(r.out, "left alone: %s is a copy; the catalog names %s for this repository\n", r.label(name), entry.FileName)
		r.tally.leftAlone++
	case r.opts.dryRun:
		seen[entry.ID] = true
		r.plan(ctx, path, entry)
	default:
		seen[entry.ID] = true
		r.convert(ctx, path, entry)
	}
}

func (r instanceRun) unseenEntry(entry mwanachamagit.RepositoryCatalogEntry, seen map[string]bool) {
	if seen[entry.ID] {
		return
	}
	if entry.FolderName != "" {
		fmt.Fprintf(r.out, "already a folder: %s (%s)\n", r.label(entry.Name), entry.FolderName)
		r.tally.already++
		return
	}
	fmt.Fprintf(r.out, "failed: %s is catalogued as %s, which is not in %s\n", r.label(entry.Name), entry.FileName, r.folder)
	r.tally.failed++
}

func (r instanceRun) plan(ctx context.Context, path string, entry mwanachamagit.RepositoryCatalogEntry) {
	plan, err := mwanachamagit.InspectRepositoryFile(ctx, path, r.spec)
	if err != nil {
		fmt.Fprintf(r.out, "failed: %s could not be inspected: %v\n", r.label(entry.FileName), err)
		r.tally.failed++
		return
	}
	fmt.Fprintf(r.out, "would convert: %s (%s): %d commits, %d files, %d bytes\n", r.label(entry.FileName), entry.Name, plan.Commits, plan.Blobs, plan.BlobBytes)
	if len(plan.HashFailures) > 0 {
		fmt.Fprintf(r.out, "would be refused: %s has %d objects that do not match their hash\n", r.label(entry.FileName), len(plan.HashFailures))
		r.tally.failed++
		return
	}
	r.tally.planned++
}

func (r instanceRun) convert(ctx context.Context, path string, entry mwanachamagit.RepositoryCatalogEntry) {
	converted, err := mwanachamagit.ConvertRepositoryFile(ctx, path, r.folder, r.catalog, r.spec)
	if errors.Is(err, mwanachamagit.ErrRepositoryUpToDate) {
		fmt.Fprintf(r.out, "refused: %s is already up to date; nothing was changed\n", r.label(entry.FileName))
		r.tally.already++
		return
	}
	if err != nil {
		fmt.Fprintf(r.out, "failed: %s: %v\n", r.label(entry.FileName), err)
		r.tally.failed++
		return
	}
	var bytes int64
	for _, file := range converted.Files {
		bytes += file.Bytes
	}
	fmt.Fprintf(r.out, "converted: %s (%s) into folder %s, %d files, %d bytes; the old file is kept\n", r.label(entry.FileName), converted.Name, converted.FolderName, len(converted.Files), bytes)
	r.tally.converted++
}

func printTally(out io.Writer, dryRun bool, counts tally) {
	if dryRun {
		fmt.Fprintf(out, "%d to convert, %d already folders, %d left alone, %d failed\n", counts.planned, counts.already, counts.leftAlone, counts.failed)
		return
	}
	fmt.Fprintf(out, "%d converted, %d already folders, %d left alone, %d failed\n", counts.converted, counts.already, counts.leftAlone, counts.failed)
}
