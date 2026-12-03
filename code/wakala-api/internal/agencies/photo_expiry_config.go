package agencies

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	mwanachamacatalog "github.com/aosanya/mwanachama-backend-catalog"
	catalogmodels "github.com/aosanya/mwanachama-backend-catalog/models"
	formsmodels "github.com/aosanya/mwanachama-backend-forms/models"
	"github.com/aosanya/mwanachama-backend-shared/spec"
)

const (
	FileExpiryWorkFormSetting   = "file_expiry.work_form"
	FileExpirySentPathSetting   = "file_expiry.sent_path"
	FileExpiryMarkFormSetting   = "file_expiry.mark_form"
	FileExpiryMarkedPathSetting = "file_expiry.marked_path"

	DefaultDaysKeptAfterMarking         = 30
	DefaultDaysKeptAfterSendingUnmarked = 90
)

type photoExpirySettings interface {
	GetSetting(ctx context.Context, key string) (catalogmodels.Setting, error)
}

type photoExpiryForms interface {
	Get(ctx context.Context, id string) (formsmodels.Form, error)
	ListQuestions(ctx context.Context, formID string) ([]formsmodels.Question, error)
}

func loadPhotoExpiryRules(ctx context.Context, settings photoExpirySettings, forms photoExpiryForms) (*photoExpiryRules, error) {
	wiring := map[string]string{}
	for _, key := range []string{FileExpiryWorkFormSetting, FileExpirySentPathSetting, FileExpiryMarkFormSetting, FileExpiryMarkedPathSetting} {
		value, found, err := textSetting(ctx, settings, key)
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, nil
		}
		wiring[key] = value
	}
	for _, key := range []string{FileExpirySentPathSetting, FileExpiryMarkedPathSetting} {
		if !spec.DocPathPattern.MatchString(wiring[key]) {
			return nil, fmt.Errorf("setting %s: %q cannot be addressed as a document path", key, wiring[key])
		}
	}
	workSubject, paths, err := workFormTarget(ctx, forms, wiring[FileExpiryWorkFormSetting])
	if err != nil || len(paths) == 0 {
		return nil, err
	}
	markSubject, err := formSubject(ctx, forms, wiring[FileExpiryMarkFormSetting])
	if err != nil {
		return nil, err
	}
	afterMarking, err := daysSetting(ctx, settings, DaysKeptAfterMarkingSetting, DefaultDaysKeptAfterMarking)
	if err != nil {
		return nil, err
	}
	afterSending, err := daysSetting(ctx, settings, DaysKeptAfterSendingUnmarkedSetting, DefaultDaysKeptAfterSendingUnmarked)
	if err != nil {
		return nil, err
	}
	return &photoExpiryRules{
		WorkSubject:      workSubject,
		FilePaths:        paths,
		SentPath:         wiring[FileExpirySentPathSetting],
		MarkSubject:      markSubject,
		MarkedPath:       wiring[FileExpiryMarkedPathSetting],
		DaysAfterMarking: afterMarking,
		DaysAfterSending: afterSending,
	}, nil
}

func workFormTarget(ctx context.Context, forms photoExpiryForms, formID string) (string, []string, error) {
	form, err := forms.Get(ctx, formID)
	if err != nil {
		return "", nil, err
	}
	subject, err := catalogSubjectOf(form)
	if err != nil {
		return "", nil, err
	}
	questions, err := forms.ListQuestions(ctx, formID)
	if err != nil {
		return "", nil, err
	}
	paths, err := fileFieldPaths(form.LandsIn, questions)
	return subject, paths, err
}

func formSubject(ctx context.Context, forms photoExpiryForms, formID string) (string, error) {
	form, err := forms.Get(ctx, formID)
	if err != nil {
		return "", err
	}
	return catalogSubjectOf(form)
}

func catalogSubjectOf(form formsmodels.Form) (string, error) {
	module, name, err := form.LandsIn.Target()
	if err != nil {
		return "", err
	}
	if module != moduleCatalog {
		return "", fmt.Errorf("form %s lands in module %q, not %q", form.ID, module, moduleCatalog)
	}
	return name, nil
}

func textSetting(ctx context.Context, settings photoExpirySettings, key string) (string, bool, error) {
	setting, err := settings.GetSetting(ctx, key)
	if errors.Is(err, mwanachamacatalog.ErrSettingNotFound) {
		return "", false, nil
	}
	return setting.Value, err == nil, err
}

func daysSetting(ctx context.Context, settings photoExpirySettings, key string, fallback int) (int, error) {
	value, found, err := textSetting(ctx, settings, key)
	if err != nil {
		return 0, err
	}
	if !found {
		return fallback, nil
	}
	days, err := strconv.Atoi(value)
	if err != nil || days < 1 {
		return 0, fmt.Errorf("setting %s: %q is not a whole number of at least 1", key, value)
	}
	return days, nil
}
