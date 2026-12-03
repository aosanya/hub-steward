package agencies

import (
	"context"
	"errors"
	"time"

	catalogmodels "github.com/aosanya/mwanachama-backend-catalog/models"
	mwanachamafiles "github.com/aosanya/mwanachama-backend-files"
)

const (
	photoExpiryPage = catalogmodels.MaxFindLimit
	instantLayout   = "2006-01-02T15:04:05Z"
)

type photoExpiryRules struct {
	WorkSubject      string
	FilePaths        []string
	SentPath         string
	MarkSubject      string
	MarkedPath       string
	DaysAfterMarking int
	DaysAfterSending int
}

type photoExpirySources struct {
	records interface {
		FindRecords(ctx context.Context, find catalogmodels.RecordFind) (catalogmodels.RecordPage, error)
		ListRecordsOfHolder(ctx context.Context, subjectID, holderID, scopeID string) ([]catalogmodels.Record, error)
		PutRecord(ctx context.Context, r catalogmodels.Record) (catalogmodels.Record, error)
	}
	files interface {
		DeleteFile(ctx context.Context, fileID string) (mwanachamafiles.File, error)
	}
}

type photoExpiry struct {
	src   photoExpirySources
	rules photoExpiryRules
	now   time.Time
}

func expirePhotos(ctx context.Context, src photoExpirySources, rules photoExpiryRules, now time.Time) (int, error) {
	run := photoExpiry{src: src, rules: rules, now: now.UTC()}
	marked, markedErr := run.expireMarked(ctx)
	unmarked, unmarkedErr := run.expireUnmarked(ctx)
	return marked + unmarked, errors.Join(markedErr, unmarkedErr)
}

func (e photoExpiry) cutoff(days int) string {
	return e.now.AddDate(0, 0, -days).Format(instantLayout)
}

func (e photoExpiry) expireMarked(ctx context.Context) (int, error) {
	tests := []catalogmodels.DocTest{{Path: e.rules.MarkedPath, Is: catalogmodels.DocTestBefore, Value: e.cutoff(e.rules.DaysAfterMarking)}}
	return e.eachFound(ctx, e.rules.MarkSubject, tests, func(mark catalogmodels.Record) (int, error) {
		if mark.ScopeID == "" {
			return 0, nil
		}
		works, err := e.src.records.ListRecordsOfHolder(ctx, e.rules.WorkSubject, mark.HolderID, mark.ScopeID)
		if err != nil {
			return 0, err
		}
		return e.removeFilesOf(ctx, works, removedAfterMarking)
	})
}

func (e photoExpiry) expireUnmarked(ctx context.Context) (int, error) {
	removed := 0
	var failures []error
	for _, path := range e.rules.FilePaths {
		tests := []catalogmodels.DocTest{
			{Path: path, Is: catalogmodels.DocTestPresent},
			{Path: e.rules.SentPath, Is: catalogmodels.DocTestBefore, Value: e.cutoff(e.rules.DaysAfterSending)},
		}
		count, err := e.eachFound(ctx, e.rules.WorkSubject, tests, func(work catalogmodels.Record) (int, error) {
			marks, err := e.src.records.ListRecordsOfHolder(ctx, e.rules.MarkSubject, work.HolderID, work.ScopeID)
			if err != nil || len(marks) > 0 {
				return 0, err
			}
			return e.removeFilesOf(ctx, []catalogmodels.Record{work}, removedAfterSending)
		})
		removed += count
		failures = append(failures, err)
	}
	return removed, errors.Join(failures...)
}

func (e photoExpiry) eachFound(ctx context.Context, subject string, tests []catalogmodels.DocTest, handle func(catalogmodels.Record) (int, error)) (int, error) {
	removed := 0
	var failures []error
	cursor := ""
	for {
		page, err := e.src.records.FindRecords(ctx, catalogmodels.RecordFind{SubjectID: subject, Tests: tests, Limit: photoExpiryPage, Cursor: cursor})
		if err != nil {
			return removed, errors.Join(append(failures, err)...)
		}
		for _, record := range page.Records {
			count, err := handle(record)
			removed += count
			failures = append(failures, err)
		}
		if page.Next == "" {
			return removed, errors.Join(failures...)
		}
		cursor = page.Next
	}
}

func (e photoExpiry) removeFilesOf(ctx context.Context, works []catalogmodels.Record, reason string) (int, error) {
	removed := 0
	var failures []error
	for _, work := range works {
		done, err := e.removeFiles(ctx, work, reason)
		if done {
			removed++
		}
		failures = append(failures, err)
	}
	return removed, errors.Join(failures...)
}

func (e photoExpiry) removeFiles(ctx context.Context, work catalogmodels.Record, reason string) (bool, error) {
	ids, err := fileIDsIn(work.Doc, e.rules.FilePaths)
	if err != nil || len(ids) == 0 {
		return false, err
	}
	for _, id := range ids {
		if _, err := e.src.files.DeleteFile(ctx, id); err != nil && !errors.Is(err, mwanachamafiles.ErrFileGone) {
			return false, err
		}
	}
	doc, err := docWithoutFiles(work.Doc, e.rules.FilePaths, e.now.Format(instantLayout), reason)
	if err != nil {
		return false, err
	}
	work.Doc = doc
	_, err = e.src.records.PutRecord(ctx, work)
	return err == nil, err
}
