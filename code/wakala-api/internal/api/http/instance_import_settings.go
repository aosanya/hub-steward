package http

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/aosanya/mwanachama-backend-shared/spec"

	"wakalaserver/internal/agencies"
	"wakalaserver/internal/standing"
)

func limitOf(key string) (agencies.AgencyLimit, bool) {
	at := slices.IndexFunc(agencies.AgencyLimits, func(l agencies.AgencyLimit) bool { return l.Key == key })
	if at < 0 {
		return agencies.AgencyLimit{}, false
	}
	return agencies.AgencyLimits[at], true
}

func wholeNumberOf(raw json.RawMessage) (string, bool) {
	n, err := strconv.Atoi(string(bytes.TrimSpace(raw)))
	if err != nil || n < 1 {
		return "", false
	}
	return strconv.Itoa(n), true
}

func textOf(raw json.RawMessage) (string, bool) {
	var text string
	if err := json.Unmarshal(raw, &text); err != nil || strings.TrimSpace(text) == "" {
		return "", false
	}
	return text, true
}

func docPathOf(raw json.RawMessage) (string, bool) {
	text, ok := textOf(raw)
	return text, ok && spec.DocPathPattern.MatchString(text)
}

func percentOf(raw json.RawMessage) (string, bool) {
	text, ok := wholeNumberOf(raw)
	n, _ := strconv.Atoi(text)
	return text, ok && n <= standing.LargestPercent
}

func conceptTotalsOf(raw json.RawMessage) (string, bool) {
	totals, err := standing.ParseConceptTotals(raw)
	if err != nil {
		return "", false
	}
	text, err := json.Marshal(totals)
	return string(text), err == nil
}

func (in importRequest) valueOf(limit agencies.AgencyLimit) (string, bool) {
	raw := in.Settings[limit.Key]
	switch limit.Kind {
	case agencies.Text:
		return textOf(raw)
	case agencies.DocPath:
		return docPathOf(raw)
	case agencies.Percent:
		return percentOf(raw)
	case agencies.ConceptTotals:
		return conceptTotalsOf(raw)
	}
	return wholeNumberOf(raw)
}

func (in importRequest) checkSettings() error {
	keys := make([]string, 0, len(in.Settings))
	for key := range in.Settings {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		limit, known := limitOf(key)
		if !known {
			return fmt.Errorf("settings: %q is not a setting an agency file can carry; the keys are %s", key, strings.Join(agencies.AgencyLimitKeys(), ", "))
		}
		if _, ok := in.valueOf(limit); !ok {
			return fmt.Errorf("settings: %q must be %s, got %s", key, expectedValue(limit.Kind), in.Settings[key])
		}
	}
	return nil
}

func expectedValue(kind agencies.SettingKind) string {
	switch kind {
	case agencies.Text:
		return "a non-empty text"
	case agencies.DocPath:
		return "a document path written as text"
	case agencies.Percent:
		return "a whole number from 1 to 100"
	case agencies.ConceptTotals:
		return "an object of concept id and whole number of at least 1"
	}
	return "a whole number of at least 1"
}

func (in importRequest) settingValues() map[string]string {
	if in.Settings == nil {
		return nil
	}
	values := map[string]string{}
	for _, limit := range agencies.AgencyLimits {
		if _, given := in.Settings[limit.Key]; given {
			values[limit.Key], _ = in.valueOf(limit)
		} else if limit.Default != "" {
			values[limit.Key] = limit.Default
		}
	}
	return values
}

func (im *importer) applySettings(ctx context.Context, reg agencies.Registry, instanceID string, in importRequest) {
	im.applyInvitedSeatKind(ctx, reg, instanceID, in)
	values := in.settingValues()
	if len(values) == 0 {
		return
	}
	catalog, err := reg.CatalogManager(ctx, instanceID, agencies.MountFormRecords)
	if err != nil {
		im.fail("settings: %v", err)
		return
	}
	for _, limit := range agencies.AgencyLimits {
		value, held := values[limit.Key]
		if !held {
			continue
		}
		if _, err := catalog.PutSetting(ctx, limit.Key, value); err != nil {
			im.fail("setting %q: %v", limit.Key, err)
			continue
		}
		im.counted("settings")
	}
}
