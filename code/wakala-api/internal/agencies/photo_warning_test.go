package agencies

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	catalogmodels "github.com/aosanya/mwanachama-backend-catalog/models"
	commmodels "github.com/aosanya/mwanachama-backend-comm/models"
)

type recordingRaiser struct {
	raised  []commmodels.Notification
	failing bool
}

func (r *recordingRaiser) Raise(_ context.Context, n commmodels.Notification) (commmodels.Notification, error) {
	if r.failing {
		return commmodels.Notification{}, errors.New("comm down")
	}
	r.raised = append(r.raised, n)
	return n, nil
}

type warningFixture struct {
	*expiryFixture
	raiser *recordingRaiser
	adults map[string][]string
	rules  photoWarningRules
}

func newWarningFixture(t *testing.T) *warningFixture {
	base := newExpiryFixture(t)
	return &warningFixture{
		expiryFixture: base,
		raiser:        &recordingRaiser{},
		adults:        map[string][]string{"ada": {"ada-parent"}, "ben": {"ben-parent"}},
		rules: photoWarningRules{
			photoExpiryRules: base.rules,
			WarningDays:      7,
			ExportRoute:      "/instances/school/holders/{holder_id}/export",
			NamePath:         "title",
		},
	}
}

func (f *warningFixture) titledWork(holder, scope, title string, sentDaysAgo int, extra map[string]any, fileIDs ...string) {
	f.t.Helper()
	doc := map[string]any{"title": title, "photos": fileIDs, "sent_at": daysAgo(sentDaysAgo)}
	for key, value := range extra {
		doc[key] = value
	}
	text, _ := json.Marshal(doc)
	if _, err := f.records.PutRecord(context.Background(), catalogmodels.Record{SubjectID: "work", HolderID: holder, ScopeID: scope, Doc: string(text)}); err != nil {
		f.t.Fatal(err)
	}
}

func (f *warningFixture) warn() (int, error) {
	f.t.Helper()
	adults := func(_ context.Context, member string) ([]string, error) { return f.adults[member], nil }
	return warnAboutPhotos(context.Background(), photoWarningSources{records: f.records, adults: adults, raiser: f.raiser}, f.rules, expiryNow)
}

func TestTheResponsibleAdultIsToldOnceAWeekBeforeMarkedWorkIsDeleted(t *testing.T) {
	f := newWarningFixture(t)
	f.titledWork("ada", "w1", "Fractions page", 40, nil, f.file())
	f.mark("ada", "w1", 26)
	sent, err := f.warn()
	if err != nil || sent != 1 || len(f.raiser.raised) != 1 {
		t.Fatalf("sent = %d, raised = %d, err = %v", sent, len(f.raiser.raised), err)
	}
	got := f.raiser.raised[0]
	if got.ActorID != "ada-parent" || got.SubjectKind != commmodels.SubjectRecord || got.SubjectID == "" {
		t.Fatalf("notification = %+v", got)
	}
	want := map[string]string{"work": "Fractions page", "delete_on": expiryNow.AddDate(0, 0, 4).Format(dueDateLayout), "export_route": "/instances/school/holders/ada/export"}
	for key, value := range want {
		if got.Names[key] != value {
			t.Fatalf("names[%s] = %q, want %q (all %v)", key, got.Names[key], value, got.Names)
		}
	}
	if f.doc("work", "ada", "w1")[warnedAtField] != expiryNow.Format(instantLayout) {
		t.Fatal("the work was not stamped as warned")
	}
}

func TestASecondRunTheSameDaySendsNothingMore(t *testing.T) {
	f := newWarningFixture(t)
	f.titledWork("ada", "w1", "Fractions page", 40, nil, f.file())
	f.mark("ada", "w1", 26)
	f.titledWork("ben", "w1", "Ratios page", 85, nil, f.file())
	if sent, err := f.warn(); err != nil || sent != 2 {
		t.Fatalf("first run sent = %d, err = %v", sent, err)
	}
	if sent, err := f.warn(); err != nil || sent != 0 || len(f.raiser.raised) != 2 {
		t.Fatalf("second run sent = %d, raised = %d, err = %v", sent, len(f.raiser.raised), err)
	}
}

func TestMarkedWorkNotYetWithinTheWarningIsLeftAlone(t *testing.T) {
	f := newWarningFixture(t)
	f.titledWork("ada", "w1", "Fractions page", 40, nil, f.file())
	f.mark("ada", "w1", 20)
	if sent, err := f.warn(); err != nil || sent != 0 {
		t.Fatalf("sent = %d, err = %v", sent, err)
	}
}

func TestTheWarningDaysComeFromTheRules(t *testing.T) {
	f := newWarningFixture(t)
	f.rules.WarningDays = 3
	f.titledWork("ada", "w1", "Fractions page", 40, nil, f.file())
	f.mark("ada", "w1", 26)
	if sent, err := f.warn(); err != nil || sent != 0 {
		t.Fatalf("sent = %d, err = %v, want none four days out with a three day warning", sent, err)
	}
	f.mark("ada", "w1", 28)
	if sent, err := f.warn(); err != nil || sent != 1 {
		t.Fatalf("sent = %d, err = %v", sent, err)
	}
}

func TestWorkPastItsDeadlineIsNotWarnedAbout(t *testing.T) {
	f := newWarningFixture(t)
	f.titledWork("ada", "w1", "Fractions page", 100, nil, f.file())
	f.mark("ada", "w1", 31)
	f.titledWork("ben", "w1", "Ratios page", 100, nil, f.file())
	if sent, err := f.warn(); err != nil || sent != 0 {
		t.Fatalf("sent = %d, err = %v", sent, err)
	}
}

func TestAPhotoAlreadyDeletedSendsNothing(t *testing.T) {
	f := newWarningFixture(t)
	f.titledWork("ada", "w1", "Fractions page", 100, nil, f.file())
	f.titledWork("ben", "w1", "Ratios page", 40, nil, f.file())
	f.mark("ben", "w1", 31)
	if removed, err := f.run(); err != nil || removed != 2 {
		t.Fatalf("expiry removed = %d, err = %v", removed, err)
	}
	f.mark("ben", "w1", 26)
	if sent, err := f.warn(); err != nil || sent != 0 {
		t.Fatalf("sent = %d, err = %v", sent, err)
	}
}

func TestAPhotoAlreadyExportedSendsNothing(t *testing.T) {
	f := newWarningFixture(t)
	exported := map[string]any{exportedAtField: daysAgo(2)}
	f.titledWork("ada", "w1", "Fractions page", 40, exported, f.file())
	f.mark("ada", "w1", 26)
	f.titledWork("ben", "w1", "Ratios page", 85, exported, f.file())
	if sent, err := f.warn(); err != nil || sent != 0 {
		t.Fatalf("sent = %d, err = %v", sent, err)
	}
}

func TestUnmarkedWorkIsWarnedAboutBeforeItsSecondLimit(t *testing.T) {
	f := newWarningFixture(t)
	f.titledWork("ada", "soon", "Fractions page", 85, nil, f.file())
	f.titledWork("ada", "later", "Decimals page", 70, nil, f.file())
	f.titledWork("ada", "marked", "Ratios page", 85, nil, f.file())
	f.mark("ada", "marked", 3)
	if sent, err := f.warn(); err != nil || sent != 1 || len(f.raiser.raised) != 1 {
		t.Fatalf("sent = %d, raised = %d, err = %v", sent, len(f.raiser.raised), err)
	}
	if got := f.raiser.raised[0].Names; got["work"] != "Fractions page" || got["delete_on"] != expiryNow.AddDate(0, 0, 5).Format(dueDateLayout) {
		t.Fatalf("names = %v", got)
	}
}

func TestWorkOfAMemberWithoutAResponsibleAdultWaitsUntilThereIsOne(t *testing.T) {
	f := newWarningFixture(t)
	f.titledWork("cy", "w1", "Fractions page", 85, nil, f.file())
	if sent, err := f.warn(); err != nil || sent != 0 || len(f.raiser.raised) != 0 {
		t.Fatalf("sent = %d, err = %v", sent, err)
	}
	if _, stamped := f.doc("work", "cy", "w1")[warnedAtField]; stamped {
		t.Fatal("the work was stamped though nobody was told")
	}
	f.adults["cy"] = []string{"cy-parent"}
	if sent, err := f.warn(); err != nil || sent != 1 || f.raiser.raised[0].ActorID != "cy-parent" {
		t.Fatalf("sent = %d, err = %v", sent, err)
	}
}

func TestAFailedNotificationLeavesTheWorkUnstampedForTheNextRun(t *testing.T) {
	f := newWarningFixture(t)
	f.titledWork("ada", "w1", "Fractions page", 85, nil, f.file())
	f.raiser.failing = true
	if sent, err := f.warn(); err == nil || sent != 0 {
		t.Fatalf("sent = %d, err = %v, want a failure", sent, err)
	}
	if _, stamped := f.doc("work", "ada", "w1")[warnedAtField]; stamped {
		t.Fatal("the work was stamped though the notification failed")
	}
	f.raiser.failing = false
	if sent, err := f.warn(); err != nil || sent != 1 {
		t.Fatalf("next run sent = %d, err = %v", sent, err)
	}
}

func TestOnlyTheFirstResponsibleAdultIsTold(t *testing.T) {
	f := newWarningFixture(t)
	f.adults["ada"] = []string{"first", "second"}
	f.titledWork("ada", "w1", "Fractions page", 85, nil, f.file())
	if sent, err := f.warn(); err != nil || sent != 1 || len(f.raiser.raised) != 1 || f.raiser.raised[0].ActorID != "first" {
		t.Fatalf("sent = %d, raised = %v, err = %v", sent, f.raiser.raised, err)
	}
}
