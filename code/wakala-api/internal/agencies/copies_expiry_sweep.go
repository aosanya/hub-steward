package agencies

import (
	"context"
	"errors"
	"time"

	mwanachamacatalog "github.com/aosanya/mwanachama-backend-catalog"
	mwanachamafiles "github.com/aosanya/mwanachama-backend-files"

	"wakalaserver/internal/retention"
)

const (
	assignmentsCatalogueName = "assignments"
	copiesCatalogueName      = "copies"
	assignmentsPage          = 100
)

type goneFiles struct {
	files mwanachamafiles.FileManager
}

func (g goneFiles) DeleteFile(ctx context.Context, fileID string) error {
	_, err := g.files.DeleteFile(ctx, fileID)
	if errors.Is(err, mwanachamafiles.ErrFileGone) {
		return nil
	}
	return err
}

func sweepCopiesExpiry(ctx context.Context, reg Registry, instanceID string, now time.Time) (int, error) {
	declared, err := DocumentCatalogues(ctx, reg, instanceID)
	if err != nil || !declaresBoth(declared) {
		return 0, err
	}
	settings, err := settingsCatalog(ctx, reg, instanceID)
	if err != nil {
		return 0, err
	}
	days, err := daysSetting(ctx, settings, DaysKeptAfterSendingUnmarkedSetting, DefaultDaysKeptAfterSendingUnmarked)
	if err != nil {
		return 0, err
	}
	assignments, err := reg.CatalogManager(ctx, instanceID, DocumentCatalogueMount(assignmentsCatalogueName))
	if err != nil {
		return 0, err
	}
	copies, err := reg.CatalogManager(ctx, instanceID, DocumentCatalogueMount(copiesCatalogueName))
	if err != nil {
		return 0, err
	}
	files, err := reg.FileManager(ctx, instanceID)
	if err != nil {
		return 0, err
	}
	sweep := retention.CopySweep{
		Copies:   copies,
		Files:    goneFiles{files: files},
		Subjects: assignmentSlugs(assignments),
		Now:      func() time.Time { return now },
		Days:     days,
	}
	return sweep.Run(ctx)
}

func declaresBoth(declared []DocumentCatalogue) bool {
	has := map[string]bool{}
	for _, c := range declared {
		has[c.Name] = true
	}
	return has[assignmentsCatalogueName] && has[copiesCatalogueName]
}

func assignmentSlugs(assignments mwanachamacatalog.CatalogManager) func(ctx context.Context) ([]string, error) {
	return func(ctx context.Context) ([]string, error) {
		var slugs []string
		for offset := 0; ; offset += assignmentsPage {
			page, err := assignments.ListEntries(ctx, mwanachamacatalog.ListFilter{Limit: assignmentsPage, Offset: offset})
			if err != nil {
				return nil, err
			}
			for _, entry := range page {
				slugs = append(slugs, entry.Slug)
			}
			if len(page) < assignmentsPage {
				return slugs, nil
			}
		}
	}
}
