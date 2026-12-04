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
	DefaultRoundSetting   = "default_round_total"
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
	total, err := b.defaultTotal(ctx, conceptID)
	if err != nil {
		return Passmark{}, err
	}
	percent, err := strconv.Atoi(percentText)
	if err != nil {
		return Passmark{}, fmt.Errorf("%w: %q is not a passmark percentage", ErrInvalid, percentText)
	}
	bar := Passmark{GroupID: groupID, ConceptID: conceptID, Total: total, Percent: percent}
	return bar, bar.check()
}

func (b Book) defaultTotal(ctx context.Context, conceptID string) (int, error) {
	total, listed, err := b.listedTotal(ctx, conceptID)
	if err != nil || listed {
		return total, err
	}
	text, err := b.setting(ctx, DefaultRoundSetting)
	if err != nil {
		return 0, err
	}
	total, err = strconv.Atoi(text)
	if err != nil {
		return 0, fmt.Errorf("%w: %q is not a number of questions", ErrInvalid, text)
	}
	return total, nil
}

func (b Book) listedTotal(ctx context.Context, conceptID string) (int, bool, error) {
	text, err := b.setting(ctx, DefaultTotalsSetting)
	if errors.Is(err, ErrNoPassmark) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	totals, err := ParseConceptTotals([]byte(text))
	if err != nil {
		return 0, false, err
	}
	total, listed := totals[conceptID]
	return total, listed, nil
}
