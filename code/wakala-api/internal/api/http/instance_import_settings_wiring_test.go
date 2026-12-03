package http

import (
	"net/http"
	"strings"
	"testing"
)

const wiringBlock = `{"invited_seat_kind": "Helper", "export_minutes_between": 30, "file_expiry.work_form": "form-work", "file_expiry.sent_path": "sent.at", "file_expiry.mark_form": "form-mark", "file_expiry.marked_path": "marked.at"}`

func TestAnImportedAgencyCarriesItsFileWiringAndExportInterval(t *testing.T) {
	w := newStepRunWalk(t, nil)
	instance := importedSettings(t, w, settingsAgencyWith(t, wiringBlock))

	want := map[string]string{
		"export_minutes_between":  "30",
		"invited_seat_kind":       "Helper",
		"file_expiry.work_form":   "form-work",
		"file_expiry.sent_path":   "sent.at",
		"file_expiry.mark_form":   "form-mark",
		"file_expiry.marked_path": "marked.at",
	}
	for key, value := range want {
		got, err := settingOf(t, w, instance, key)
		if err != nil || got != value {
			t.Errorf("%s: got %q, %v; want %q", key, got, err, value)
		}
	}
}

func TestAnImportRefusesAFileWiringValueOfTheWrongShape(t *testing.T) {
	refused := map[string]struct{ block, name string }{
		"an interval of zero minutes":    {`{"export_minutes_between": 0}`, "export_minutes_between"},
		"an interval given as words":     {`{"export_minutes_between": "hourly"}`, "export_minutes_between"},
		"a form id given as a number":    {`{"file_expiry.work_form": 7}`, "file_expiry.work_form"},
		"a blank form id":                {`{"file_expiry.mark_form": "  "}`, "file_expiry.mark_form"},
		"a sent path that is not a path": {`{"file_expiry.sent_path": "sent at"}`, "file_expiry.sent_path"},
		"a marked path given as a list":  {`{"file_expiry.marked_path": ["marked", "at"]}`, "file_expiry.marked_path"},
	}
	for name, c := range refused {
		t.Run(name, func(t *testing.T) {
			w := newStepRunWalk(t, nil)
			before := instanceCount(t, w)

			rec := w.call(t, "POST", "/instances/import", settingsAgencyWith(t, c.block), w.owner)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("the import answered %d %s, want 400", rec.Code, rec.Body.String())
			}
			refusal, _ := decodeObject(t, rec)["error"].(string)
			if !strings.Contains(refusal, c.name) {
				t.Errorf("the refusal %q does not name %q", refusal, c.name)
			}
			if after := instanceCount(t, w); after != before {
				t.Errorf("the refused import left %d new Instances behind", after-before)
			}
		})
	}
}

func TestAnImportedAgencyCarriesItsPhotoWarningSettings(t *testing.T) {
	w := newStepRunWalk(t, nil)
	instance := importedSettings(t, w, settingsAgencyWith(t, `{"file_expiry.export_route": "/export/{holder_id}", "file_expiry.work_name_path": "page.title"}`))

	want := map[string]string{"file_expiry.export_route": "/export/{holder_id}", "file_expiry.work_name_path": "page.title"}
	for key, value := range want {
		got, err := settingOf(t, w, instance, key)
		if err != nil || got != value {
			t.Errorf("%s: got %q, %v; want %q", key, got, err, value)
		}
	}
}
