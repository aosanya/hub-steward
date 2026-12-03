package agencies

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	mwanachamacatalog "github.com/aosanya/mwanachama-backend-catalog"
)

const (
	attemptedField = "attempted"
	rightField     = "right"
)

var (
	ErrTallyAfterSave      = errors.New("the record was saved but the tally was not brought up to date")
	errTallyWithoutGroup   = errors.New("a tallied record needs a value in its group field")
	errTallyWindowNotWhole = errors.New("the window size setting is not a whole number of at least 1")
)

type TallyWiring struct {
	Subject      string
	TallySubject string
	GroupField   string
	RightField   string
}

func DefaultTallyWiring() TallyWiring {
	return TallyWiring{Subject: "round", TallySubject: "tally", GroupField: "group", RightField: "right"}
}

func (t TallyWiring) covers(subject string) bool {
	return t.Subject != "" && t.Subject == subject
}

func (t TallyWiring) count(ctx context.Context, cm mwanachamacatalog.CatalogManager, saved mwanachamacatalog.Record, fields map[string]any) error {
	group, err := groupOf(fields, t.GroupField)
	if err != nil {
		return err
	}
	_, err = cm.AddToRecord(ctx, mwanachamacatalog.RecordAdd{
		SubjectID: t.TallySubject,
		HolderID:  saved.HolderID,
		ScopeID:   group,
		Adds: []mwanachamacatalog.NumberAdd{
			{Field: attemptedField, Amount: 1},
			{Field: rightField, Amount: rightAmount(fields[t.RightField])},
		},
	})
	if err != nil {
		return err
	}
	keep, err := windowSize(ctx, cm)
	if err != nil {
		return err
	}
	_, err = cm.TrimRecordsOfHolder(ctx, mwanachamacatalog.RecordTrim{
		SubjectID:  saved.SubjectID,
		HolderID:   saved.HolderID,
		GroupPath:  t.GroupField,
		GroupValue: group,
		Keep:       keep,
	})
	return err
}

func groupOf(fields map[string]any, field string) (string, error) {
	value, found := fields[field]
	if !found || value == nil {
		return "", errTallyWithoutGroup
	}
	group := strings.TrimSpace(fmt.Sprint(value))
	if group == "" {
		return "", errTallyWithoutGroup
	}
	return group, nil
}

func rightAmount(value any) int64 {
	switch v := value.(type) {
	case bool:
		if v {
			return 1
		}
	case string:
		if answer := strings.ToLower(strings.TrimSpace(v)); answer == "yes" || answer == "true" {
			return 1
		}
	}
	return 0
}

func windowSize(ctx context.Context, cm mwanachamacatalog.CatalogManager) (int, error) {
	setting, err := cm.GetSetting(ctx, AttemptWindowSizeSetting)
	if errors.Is(err, mwanachamacatalog.ErrSettingNotFound) {
		setting.Value = DefaultAttemptWindowSize
	} else if err != nil {
		return 0, err
	}
	size, err := strconv.Atoi(strings.TrimSpace(setting.Value))
	if err != nil || size < 1 {
		return 0, fmt.Errorf("%w: %q", errTallyWindowNotWhole, setting.Value)
	}
	return size, nil
}

func isNewRecord(saved mwanachamacatalog.Record) bool {
	var times []string
	if err := json.Unmarshal([]byte(saved.Changes), &times); err != nil {
		return false
	}
	return len(times) == 1
}
