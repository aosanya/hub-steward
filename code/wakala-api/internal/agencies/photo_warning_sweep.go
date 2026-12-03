package agencies

import (
	"context"
	"time"

	"wakalaserver/internal/guardianship"
)

func sweepPhotoWarning(ctx context.Context, reg Registry, instanceID string, now time.Time) (int, error) {
	catalog, err := settingsCatalog(ctx, reg, instanceID)
	if err != nil {
		return 0, err
	}
	forms, err := reg.FormManager(ctx, instanceID)
	if err != nil {
		return 0, err
	}
	rules, err := loadPhotoWarningRules(ctx, instanceID, catalog, forms)
	if err != nil || rules == nil {
		return 0, err
	}
	people, err := reg.ActorManager(ctx, instanceID)
	if err != nil {
		return 0, err
	}
	rooms, err := reg.CommManager(ctx, instanceID)
	if err != nil {
		return 0, err
	}
	adults := func(ctx context.Context, memberID string) ([]string, error) {
		return guardianship.ResponsibleAdults(ctx, people, memberID, now)
	}
	return warnAboutPhotos(ctx, photoWarningSources{records: catalog, adults: adults, raiser: rooms}, *rules, now)
}
