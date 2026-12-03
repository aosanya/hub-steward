package http

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"wakalaserver/internal/agencies"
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

func (in importRequest) checkSettings() error {
	keys := make([]string, 0, len(in.Settings))
	for key := range in.Settings {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		if _, known := limitOf(key); !known {
			return fmt.Errorf("settings: %q is not a setting an agency file can carry; the keys are %s", key, strings.Join(agencies.AgencyLimitKeys(), ", "))
		}
		if _, ok := wholeNumberOf(in.Settings[key]); !ok {
			return fmt.Errorf("settings: %q must be a whole number of at least 1, got %s", key, in.Settings[key])
		}
	}
	return nil
}

func (in importRequest) settingValues() map[string]string {
	if in.Settings == nil {
		return nil
	}
	values := map[string]string{}
	for _, limit := range agencies.AgencyLimits {
		if raw, given := in.Settings[limit.Key]; given {
			values[limit.Key], _ = wholeNumberOf(raw)
		} else if limit.Default != "" {
			values[limit.Key] = limit.Default
		}
	}
	return values
}

func (im *importer) applySettings(ctx context.Context, reg agencies.Registry, instanceID string, in importRequest) {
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
