package standing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	catalog "github.com/aosanya/mwanachama-backend-catalog"
)

const (
	DefaultPercentSetting = "default_passmark_percent"
	DefaultTotalsSetting  = "default_concept_totals"
	LargestPercent        = 100
)

func ParseConceptTotals(raw []byte) (map[string]int, error) {
	var totals map[string]int
	if err := json.Unmarshal(raw, &totals); err != nil || totals == nil {
		return nil, fmt.Errorf("%w: concept totals must be an object of concept id and whole number", ErrInvalid)
	}
	for id, total := range totals {
		if !ValidConceptID(id) || total < 1 || total > LargestCount {
			return nil, fmt.Errorf("%w: %q cannot have a total of %d", ErrInvalid, id, total)
		}
	}
	return totals, nil
}

func (b Book) setting(ctx context.Context, key string) (string, error) {
	held, err := b.records.GetSetting(ctx, key)
	if errors.Is(err, catalog.ErrSettingNotFound) {
		return "", ErrNoPassmark
	}
	return held.Value, err
}

func (b Book) defaultPassmark(ctx context.Context, groupID, conceptID string) (Passmark, error) {
	percentText, err := b.setting(ctx, DefaultPercentSetting)
	if err != nil {
		return Passmark{}, err
	}
	totalsText, err := b.setting(ctx, DefaultTotalsSetting)
	if err != nil {
		return Passmark{}, err
	}
	totals, err := ParseConceptTotals([]byte(totalsText))
	if err != nil {
		return Passmark{}, err
	}
	total, listed := totals[conceptID]
	if !listed {
		return Passmark{}, ErrNoPassmark
	}
	percent, err := strconv.Atoi(percentText)
	if err != nil {
		return Passmark{}, fmt.Errorf("%w: %q is not a passmark percentage", ErrInvalid, percentText)
	}
	bar := Passmark{GroupID: groupID, ConceptID: conceptID, Total: total, Percent: percent}
	return bar, bar.check()
}
