package agencies

import (
	"context"
	"fmt"
	"strings"

	"github.com/aosanya/mwanachama-backend-shared/spec"
)

const (
	FileExpiryExportRouteSetting  = "file_expiry.export_route"
	FileExpiryWorkNamePathSetting = "file_expiry.work_name_path"

	DefaultWarningDays    = 7
	DefaultExportRoute    = "/instances/{instance_id}/holders/{holder_id}/export"
	holderIDPlaceholder   = "{holder_id}"
	instanceIDPlaceholder = "{instance_id}"
)

type photoWarningRules struct {
	photoExpiryRules
	WarningDays int
	ExportRoute string
	NamePath    string
}

func loadPhotoWarningRules(ctx context.Context, instanceID string, settings photoExpirySettings, forms photoExpiryForms) (*photoWarningRules, error) {
	base, err := loadPhotoExpiryRules(ctx, settings, forms)
	if err != nil || base == nil {
		return nil, err
	}
	warning, err := daysSetting(ctx, settings, WarningDaysSetting, DefaultWarningDays)
	if err != nil {
		return nil, err
	}
	route, found, err := textSetting(ctx, settings, FileExpiryExportRouteSetting)
	if err != nil {
		return nil, err
	}
	if !found {
		route = DefaultExportRoute
	}
	namePath, _, err := textSetting(ctx, settings, FileExpiryWorkNamePathSetting)
	if err != nil {
		return nil, err
	}
	if namePath != "" && !spec.DocPathPattern.MatchString(namePath) {
		return nil, fmt.Errorf("setting %s: %q cannot be addressed as a document path", FileExpiryWorkNamePathSetting, namePath)
	}
	route = strings.ReplaceAll(route, instanceIDPlaceholder, instanceID)
	return &photoWarningRules{photoExpiryRules: *base, WarningDays: warning, ExportRoute: route, NamePath: namePath}, nil
}
