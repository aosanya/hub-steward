package agencies

import (
	"context"
	"reflect"
	"testing"
)

func TestTheHolderWiringNamesTheSubjectsPathsAndTheExportInterval(t *testing.T) {
	settings := wiredExpirySettings()
	settings[ExportMinutesBetweenSetting] = "15"
	got, found, err := holderWiringFrom(context.Background(), settings, expiryForm())
	want := HolderWiring{Subjects: []string{"work", "mark"}, PhotoPaths: []string{"photos"}, MinutesBetween: 15}
	if err != nil || !found || !reflect.DeepEqual(got, want) {
		t.Fatalf("wiring = %+v, found %v, err %v, want %+v", got, found, err, want)
	}
}

func TestTheHolderWiringLeavesTheIntervalToTheExportWhenNotSet(t *testing.T) {
	got, found, err := holderWiringFrom(context.Background(), wiredExpirySettings(), expiryForm())
	if err != nil || !found || got.MinutesBetween != 0 {
		t.Fatalf("wiring = %+v, found %v, err %v", got, found, err)
	}
}

func TestAnAgencyWithoutTheFileWiringHasNoHolderWiring(t *testing.T) {
	if _, found, err := holderWiringFrom(context.Background(), lateRules{}, expiryForm()); found || err != nil {
		t.Fatalf("found %v, err %v, want neither", found, err)
	}
}

func TestAnIntervalThatIsNotAWholeNumberRefusesTheHolderWiring(t *testing.T) {
	settings := wiredExpirySettings()
	settings[ExportMinutesBetweenSetting] = "hourly"
	if _, found, err := holderWiringFrom(context.Background(), settings, expiryForm()); found || err == nil {
		t.Fatalf("found %v, err %v, want an error", found, err)
	}
}
