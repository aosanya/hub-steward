package agencies

import (
	"context"
	"testing"
)

func TestTheWarningRulesDefaultToSevenDaysAndTheExportRoute(t *testing.T) {
	rules, err := loadPhotoWarningRules(context.Background(), "school", wiredExpirySettings(), expiryForm())
	if err != nil || rules == nil {
		t.Fatalf("rules = %v, err = %v", rules, err)
	}
	if rules.WarningDays != 7 || rules.ExportRoute != "/instances/school/holders/{holder_id}/export" || rules.NamePath != "" || rules.WorkSubject != "work" {
		t.Fatalf("rules = %+v", *rules)
	}
}

func TestTheWarningRulesTakeTheirSettings(t *testing.T) {
	settings := wiredExpirySettings()
	settings[WarningDaysSetting] = "10"
	settings[FileExpiryExportRouteSetting] = "/export/{holder_id}"
	settings[FileExpiryWorkNamePathSetting] = "title"
	rules, err := loadPhotoWarningRules(context.Background(), "school", settings, expiryForm())
	if err != nil || rules == nil || rules.WarningDays != 10 || rules.ExportRoute != "/export/{holder_id}" || rules.NamePath != "title" {
		t.Fatalf("rules = %+v, err = %v", rules, err)
	}
}

func TestBadWarningSettingsStopTheStep(t *testing.T) {
	for key, value := range map[string]string{WarningDaysSetting: "0", FileExpiryWorkNamePathSetting: "not a path"} {
		settings := wiredExpirySettings()
		settings[key] = value
		if rules, err := loadPhotoWarningRules(context.Background(), "school", settings, expiryForm()); err == nil || rules != nil {
			t.Fatalf("%s = %q: rules = %v, err = %v, want an error", key, value, rules, err)
		}
	}
}

func TestAnAgencyWithoutTheWiringHasNoWarningRules(t *testing.T) {
	rules, err := loadPhotoWarningRules(context.Background(), "school", lateRules{}, expiryForm())
	if err != nil || rules != nil {
		t.Fatalf("rules = %v, err = %v", rules, err)
	}
}
