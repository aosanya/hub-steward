package agencies

import (
	"context"
	"errors"
	"strings"
	"time"

	catalogmodels "github.com/aosanya/mwanachama-backend-catalog/models"
	commmodels "github.com/aosanya/mwanachama-backend-comm/models"
)

type photoWarningSources struct {
	records interface {
		FindRecords(ctx context.Context, find catalogmodels.RecordFind) (catalogmodels.RecordPage, error)
		ListRecordsOfHolder(ctx context.Context, subjectID, holderID, scopeID string) ([]catalogmodels.Record, error)
		PutRecord(ctx context.Context, r catalogmodels.Record) (catalogmodels.Record, error)
	}
	adults func(ctx context.Context, memberID string) ([]string, error)
	raiser interface {
		Raise(ctx context.Context, n commmodels.Notification) (commmodels.Notification, error)
	}
}

type photoWarning struct {
	photoExpiry
	src   photoWarningSources
	rules photoWarningRules
}

func warnAboutPhotos(ctx context.Context, src photoWarningSources, rules photoWarningRules, now time.Time) (int, error) {
	run := photoWarning{
		photoExpiry: photoExpiry{src: photoExpirySources{records: src.records}, rules: rules.photoExpiryRules, now: now.UTC()},
		src:         src,
		rules:       rules,
	}
	marked, markedErr := run.warnMarked(ctx)
	unmarked, unmarkedErr := run.warnUnmarked(ctx)
	return marked + unmarked, errors.Join(markedErr, unmarkedErr)
}

func (w photoWarning) dueWithinWarning(path string, days int) []catalogmodels.DocTest {
	return []catalogmodels.DocTest{
		{Path: path, Is: catalogmodels.DocTestBefore, Value: w.cutoff(days - w.rules.WarningDays)},
		{Path: path, Is: catalogmodels.DocTestAfter, Value: w.cutoff(days)},
	}
}

func (w photoWarning) warnMarked(ctx context.Context) (int, error) {
	days := w.rules.DaysAfterMarking
	return w.eachFound(ctx, w.rules.MarkSubject, w.dueWithinWarning(w.rules.MarkedPath, days), func(mark catalogmodels.Record) (int, error) {
		if mark.ScopeID == "" {
			return 0, nil
		}
		due, err := dueDate(mark.Doc, w.rules.MarkedPath, days)
		if err != nil {
			return 0, err
		}
		works, err := w.src.records.ListRecordsOfHolder(ctx, w.rules.WorkSubject, mark.HolderID, mark.ScopeID)
		if err != nil {
			return 0, err
		}
		return w.warnWorks(ctx, works, due)
	})
}

func (w photoWarning) warnUnmarked(ctx context.Context) (int, error) {
	days := w.rules.DaysAfterSending
	sent := 0
	var failures []error
	for _, path := range w.rules.FilePaths {
		tests := append(w.dueWithinWarning(w.rules.SentPath, days),
			catalogmodels.DocTest{Path: path, Is: catalogmodels.DocTestPresent},
			catalogmodels.DocTest{Path: warnedAtField, Is: catalogmodels.DocTestAbsent},
			catalogmodels.DocTest{Path: exportedAtField, Is: catalogmodels.DocTestAbsent},
		)
		count, err := w.eachFound(ctx, w.rules.WorkSubject, tests, func(work catalogmodels.Record) (int, error) {
			marks, err := w.src.records.ListRecordsOfHolder(ctx, w.rules.MarkSubject, work.HolderID, work.ScopeID)
			if err != nil || len(marks) > 0 {
				return 0, err
			}
			due, err := dueDate(work.Doc, w.rules.SentPath, days)
			if err != nil {
				return 0, err
			}
			return w.warnWorks(ctx, []catalogmodels.Record{work}, due)
		})
		sent += count
		failures = append(failures, err)
	}
	return sent, errors.Join(failures...)
}

func (w photoWarning) warnWorks(ctx context.Context, works []catalogmodels.Record, due string) (int, error) {
	sent := 0
	var failures []error
	for _, work := range works {
		done, err := w.warnWork(ctx, work, due)
		if done {
			sent++
		}
		failures = append(failures, err)
	}
	return sent, errors.Join(failures...)
}

func (w photoWarning) warnWork(ctx context.Context, work catalogmodels.Record, due string) (bool, error) {
	for _, field := range []string{warnedAtField, exportedAtField, filesRemovedAtField} {
		if docHasField(work.Doc, field) {
			return false, nil
		}
	}
	ids, err := fileIDsIn(work.Doc, w.rules.FilePaths)
	if err != nil || len(ids) == 0 {
		return false, err
	}
	adults, err := w.src.adults(ctx, work.HolderID)
	if err != nil || len(adults) == 0 {
		return false, err
	}
	_, err = w.src.raiser.Raise(ctx, w.notificationFor(adults[0], work, due))
	if err != nil && !errors.Is(err, commmodels.ErrNotificationCapSpent) {
		return false, err
	}
	stamped, err := docStamped(work.Doc, warnedAtField, w.now.Format(instantLayout))
	if err != nil {
		return false, err
	}
	work.Doc = stamped
	_, err = w.src.records.PutRecord(ctx, work)
	return err == nil, err
}

func (w photoWarning) notificationFor(adultID string, work catalogmodels.Record, due string) commmodels.Notification {
	return commmodels.Notification{
		ActorID:     adultID,
		Category:    commmodels.CategoryChat,
		Event:       commmodels.EventRecordAccessEnded,
		SubjectKind: commmodels.SubjectRecord,
		SubjectID:   work.ID,
		Names: map[string]string{
			"work":         workNameIn(work.Doc, w.rules.NamePath, w.rules.WorkSubject),
			"delete_on":    due,
			"export_route": strings.ReplaceAll(w.rules.ExportRoute, holderIDPlaceholder, work.HolderID),
		},
	}
}
