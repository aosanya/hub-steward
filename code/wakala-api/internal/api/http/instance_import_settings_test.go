package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	mwanachamacatalog "github.com/aosanya/mwanachama-backend-catalog"

	"wakalaserver/internal/agencies"
)

const (
	windowSizeKey        = "attempt_window_size"
	daysAfterMarkingKey  = "days_kept_after_marking"
	daysAfterSendingKey  = "days_kept_after_sending_unmarked"
	warningDaysKey       = "warning_days"
	settingsAgencyName   = "Agency with limits"
	settingsAgencyBefore = `{"name": "` + settingsAgencyName + `"`
)

func settingsAgencyWith(t *testing.T, settings string) json.RawMessage {
	t.Helper()
	body := settingsAgencyBefore
	if settings != "" {
		body += `, "settings": ` + settings
	}
	return json.RawMessage(body + `}`)
}

func importedSettings(t *testing.T, w stepRunWalk, body json.RawMessage) string {
	t.Helper()
	rec := w.call(t, "POST", "/instances/import", body, w.owner)
	if rec.Code != http.StatusCreated {
		t.Fatalf("import: %d %s", rec.Code, rec.Body.String())
	}
	var result importResult
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode import result: %v", err)
	}
	if len(result.Errors) > 0 {
		t.Fatalf("import errors: %v", result.Errors)
	}
	return result.Instance.ID
}

func settingOf(t *testing.T, w stepRunWalk, instance, key string) (string, error) {
	t.Helper()
	catalog, err := w.deps.Registry.CatalogManager(context.Background(), instance, agencies.MountFormRecords)
	if err != nil {
		t.Fatalf("CatalogManager: %v", err)
	}
	setting, err := catalog.GetSetting(context.Background(), key)
	return setting.Value, err
}

func TestAnImportedAgencyCarriesItsSettingsIntoTheCatalog(t *testing.T) {
	t.Run("writes every key of the block, readable through the catalog's setting read", func(t *testing.T) {
		w := newStepRunWalk(t, nil)
		instance := importedSettings(t, w, settingsAgencyWith(t, `{"attempt_window_size": 50, "days_kept_after_marking": 30, "days_kept_after_sending_unmarked": 90, "warning_days": 7}`))

		for key, want := range map[string]string{windowSizeKey: "50", daysAfterMarkingKey: "30", daysAfterSendingKey: "90", warningDaysKey: "7"} {
			got, err := settingOf(t, w, instance, key)
			if err != nil || got != want {
				t.Errorf("%s: got %q, %v; want %q", key, got, err, want)
			}
		}
	})

	t.Run("a block without the window size gets the default of 100 and leaves the other limits unset", func(t *testing.T) {
		w := newStepRunWalk(t, nil)
		instance := importedSettings(t, w, settingsAgencyWith(t, `{"days_kept_after_marking": 30}`))

		if got, err := settingOf(t, w, instance, windowSizeKey); err != nil || got != "100" {
			t.Errorf("%s: got %q, %v; want the default 100", windowSizeKey, got, err)
		}
		for _, key := range []string{daysAfterSendingKey, warningDaysKey} {
			if got, err := settingOf(t, w, instance, key); !errors.Is(err, mwanachamacatalog.ErrSettingNotFound) {
				t.Errorf("%s: got %q, %v; want no setting, the owner has not set it", key, got, err)
			}
		}
	})

	t.Run("an agency with no block writes no setting at all", func(t *testing.T) {
		w := newStepRunWalk(t, nil)
		instance := importedSettings(t, w, settingsAgencyWith(t, ""))

		for _, key := range []string{windowSizeKey, daysAfterMarkingKey, daysAfterSendingKey, warningDaysKey} {
			if got, err := settingOf(t, w, instance, key); !errors.Is(err, mwanachamacatalog.ErrSettingNotFound) {
				t.Errorf("%s: got %q, %v; want no setting", key, got, err)
			}
		}
	})
}

func TestAnImportRefusesASettingItDoesNotKnowOrCannotRead(t *testing.T) {
	refused := map[string]struct{ block, name string }{
		"a key nobody declared":               {`{"days_kept_after_marking": 30, "attempt_window": 50}`, "attempt_window"},
		"a window of zero":                    {`{"attempt_window_size": 0}`, windowSizeKey},
		"a negative number of days":           {`{"days_kept_after_marking": -3}`, daysAfterMarkingKey},
		"days given as words":                 {`{"days_kept_after_sending_unmarked": "ninety"}`, daysAfterSendingKey},
		"a fractional number of warning days": {`{"warning_days": 7.5}`, warningDaysKey},
	}
	for name, c := range refused {
		t.Run(name, func(t *testing.T) {
			w := newStepRunWalk(t, nil)
			before := instanceCount(t, w)
			body := settingsAgencyWith(t, c.block)

			rec := w.call(t, "POST", "/instances/import", body, w.owner)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("the HTTP import answered %d %s, want 400", rec.Code, rec.Body.String())
			}
			refusal, _ := decodeObject(t, rec)["error"].(string)
			if !strings.Contains(refusal, c.name) {
				t.Errorf("the refusal %q does not name %q", refusal, c.name)
			}
			if after := instanceCount(t, w); after != before {
				t.Errorf("the refused import left %d new Instances behind", after-before)
			}

			err := ImportIntoLaunched(context.Background(), w.db, "Launched agency", body)
			if err == nil || !strings.Contains(err.Error(), c.name) {
				t.Errorf("the launch import answered %v, want a refusal naming %q", err, c.name)
			}
		})
	}
}
