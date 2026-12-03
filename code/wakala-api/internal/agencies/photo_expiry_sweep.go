package agencies

import (
	"context"
	"time"
)

func sweepPhotoExpiry(ctx context.Context, reg Registry, instanceID string, now time.Time) (int, error) {
	catalog, err := settingsCatalog(ctx, reg, instanceID)
	if err != nil {
		return 0, err
	}
	forms, err := reg.FormManager(ctx, instanceID)
	if err != nil {
		return 0, err
	}
	rules, err := loadPhotoExpiryRules(ctx, catalog, forms)
	if err != nil || rules == nil {
		return 0, err
	}
	files, err := reg.FileManager(ctx, instanceID)
	if err != nil {
		return 0, err
	}
	return expirePhotos(ctx, photoExpirySources{records: catalog, files: files}, *rules, now)
}
