package http

import (
	"net/http"
	"testing"

	"wakalaserver/internal/standing"
)

func TestAnImportedAgencyCarriesItsDefaultPassmarkAndConceptTotals(t *testing.T) {
	w := newStepRunWalk(t, nil)
	instance := importedSettings(t, w, settingsAgencyWith(t, `{"default_passmark_percent": 80, "default_concept_totals": {"skill-2": 10, "skill-1": 20}}`))
	for key, want := range map[string]string{standing.DefaultPercentSetting: "80", standing.DefaultTotalsSetting: `{"skill-1":20,"skill-2":10}`} {
		if got, err := settingOf(t, w, instance, key); err != nil || got != want {
			t.Errorf("%s: got %q, %v; want %q", key, got, err, want)
		}
	}
	for _, refused := range []string{`{"default_passmark_percent": 101}`, `{"default_concept_totals": 20}`, `{"default_concept_totals": {"skill-1": 0}}`} {
		if rec := w.call(t, "POST", "/instances/import", settingsAgencyWith(t, refused), w.owner); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", refused, rec.Code, rec.Body.String())
		}
	}
}
