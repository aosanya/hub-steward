package agencies

import (
	"context"
)

type HolderWiring struct {
	Subjects       []string
	PhotoPaths     []string
	MinutesBetween int
}

func HolderWiringOf(ctx context.Context, reg Registry, instanceID string) (HolderWiring, bool, error) {
	catalog, err := settingsCatalog(ctx, reg, instanceID)
	if err != nil {
		return HolderWiring{}, false, err
	}
	forms, err := reg.FormManager(ctx, instanceID)
	if err != nil {
		return HolderWiring{}, false, err
	}
	return holderWiringFrom(ctx, catalog, forms)
}

func holderWiringFrom(ctx context.Context, settings photoExpirySettings, forms photoExpiryForms) (HolderWiring, bool, error) {
	rules, err := loadPhotoExpiryRules(ctx, settings, forms)
	if err != nil || rules == nil {
		return HolderWiring{}, false, err
	}
	minutes, err := daysSetting(ctx, settings, ExportMinutesBetweenSetting, 0)
	if err != nil {
		return HolderWiring{}, false, err
	}
	return HolderWiring{
		Subjects:       []string{rules.WorkSubject, rules.MarkSubject},
		PhotoPaths:     rules.FilePaths,
		MinutesBetween: minutes,
	}, true, nil
}
