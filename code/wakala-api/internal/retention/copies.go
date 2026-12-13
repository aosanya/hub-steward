package retention

import (
	"context"
	"errors"
	"fmt"
	"time"

	catmodels "github.com/aosanya/mwanachama-backend-catalog/models"
)

const DefaultCopyDays = 90

type CopyStore interface {
	ListRecords(ctx context.Context, subjectID, scopeID string) ([]catmodels.Record, error)
	DeleteRecordsWhere(ctx context.Context, subjectID string, drop func(doc string) bool) (int, error)
}

type CopyFiles interface {
	DeleteFile(ctx context.Context, fileID string) error
}

type CopySweep struct {
	Copies   CopyStore
	Files    CopyFiles
	Subjects func(ctx context.Context) ([]string, error)
	Now      func() time.Time
	Days     int
}

func (s CopySweep) Run(ctx context.Context) (int, error) {
	subjects, err := s.Subjects(ctx)
	if err != nil {
		return 0, err
	}
	cutoff := s.cutoff()
	removed := 0
	var failed []error
	for _, subject := range subjects {
		count, err := s.sweepSubject(ctx, subject, cutoff)
		removed += count
		if err != nil {
			failed = append(failed, fmt.Errorf("copies of %s: %w", subject, err))
		}
	}
	return removed, errors.Join(failed...)
}

func (s CopySweep) sweepSubject(ctx context.Context, subject string, cutoff time.Time) (int, error) {
	candidates := map[string][]string{}
	drop := func(doc string) bool {
		if !neverSentBefore(doc, cutoff) {
			return false
		}
		candidates[doc] = PictureIDsIn(doc)
		return true
	}
	removed, err := s.Copies.DeleteRecordsWhere(ctx, subject, drop)
	if len(candidates) == 0 {
		return removed, err
	}
	return removed, errors.Join(err, s.deleteFilesOfGone(ctx, subject, candidates))
}

func (s CopySweep) deleteFilesOfGone(ctx context.Context, subject string, candidates map[string][]string) error {
	held, err := s.Copies.ListRecords(ctx, subject, "")
	if err != nil {
		return err
	}
	remaining := map[string]bool{}
	for _, record := range held {
		remaining[record.Doc] = true
	}
	var failed []error
	for doc, ids := range candidates {
		if remaining[doc] {
			continue
		}
		for _, id := range ids {
			failed = append(failed, s.Files.DeleteFile(ctx, id))
		}
	}
	return errors.Join(failed...)
}

func (s CopySweep) cutoff() time.Time {
	return s.now().Add(-time.Duration(s.days()) * 24 * time.Hour)
}

func (s CopySweep) days() int {
	if s.Days < 1 {
		return DefaultCopyDays
	}
	return s.Days
}

func (s CopySweep) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}
