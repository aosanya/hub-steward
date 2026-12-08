package scopedsettings

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

var databases atomic.Int64

func newStore(t *testing.T) *Store {
	t.Helper()
	dsn := fmt.Sprintf("file:scoped_settings_%d?mode=memory&cache=shared", databases.Add(1))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			sqlDB.Close()
		}
	})
	store, err := NewStore(db)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return store
}

func patch(t *testing.T, body string) Patch {
	t.Helper()
	p, err := ParsePatch([]byte(body))
	if err != nil {
		t.Fatalf("ParsePatch(%s): %v", body, err)
	}
	return p
}

func put(t *testing.T, s *Store, scope Scope, id, body string) Values {
	t.Helper()
	v, err := s.Put(context.Background(), "inst", scope, id, patch(t, body))
	if err != nil {
		t.Fatalf("Put %s %s: %v", scope, id, err)
	}
	return v
}

var taskSeatGroup = []Ref{{Task, "t1"}, {Seat, "m1"}, {Group, "g1"}}

func TestNothingSetAnswersThePlatformDefaults(t *testing.T) {
	got, err := newStore(t).Resolve(context.Background(), "inst", taskSeatGroup)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if got.Marking != "aiHelp" || got.Wrong != "anotherChance" || got.Chances != 2 || got.KeepFileDays != 30 {
		t.Fatalf("defaults: %+v", got)
	}
	for name, from := range got.From {
		if from != "default" {
			t.Errorf("%s came from %q, want default", name, from)
		}
	}
	if len(got.From) != 7 {
		t.Errorf("from names every value: %v", got.From)
	}
}

func TestTheNarrowestScopeThatIsSetWins(t *testing.T) {
	s := newStore(t)
	put(t, s, Group, "g1", `{"chances":5,"marking":"byHand","keepFileDays":90}`)
	put(t, s, Seat, "m1", `{"chances":3,"marking":"aiHelp"}`)
	put(t, s, Task, "t1", `{"chances":7}`)

	got, err := s.Resolve(context.Background(), "inst", taskSeatGroup)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if got.Chances != 7 || got.From["chances"] != "task" {
		t.Errorf("chances: %d from %s", got.Chances, got.From["chances"])
	}
	if got.Marking != "aiHelp" || got.From["marking"] != "seat" {
		t.Errorf("marking: %s from %s", got.Marking, got.From["marking"])
	}
	if got.KeepFileDays != 90 || got.From["keepFileDays"] != "group" {
		t.Errorf("keepFileDays: %d from %s", got.KeepFileDays, got.From["keepFileDays"])
	}
	if got.Wrong != "anotherChance" || got.From["wrong"] != "default" {
		t.Errorf("wrong: %s from %s", got.Wrong, got.From["wrong"])
	}
}

func TestAGroupWriteDoesNotOverwriteANarrowerRow(t *testing.T) {
	s := newStore(t)
	put(t, s, Seat, "m1", `{"chances":3}`)
	put(t, s, Group, "g1", `{"chances":9}`)

	got, _ := s.Resolve(context.Background(), "inst", taskSeatGroup)
	if got.Chances != 3 || got.From["chances"] != "seat" {
		t.Fatalf("the seat row still wins: %d from %s", got.Chances, got.From["chances"])
	}
}

func TestAPartialWriteLeavesTheOtherValuesAlone(t *testing.T) {
	s := newStore(t)
	put(t, s, Group, "g1", `{"chances":5,"marking":"byHand"}`)
	row := put(t, s, Group, "g1", `{"keepFileDays":60}`)

	if row.Chances == nil || *row.Chances != 5 || row.Marking == nil || *row.Marking != "byHand" || row.KeepFileDays == nil || *row.KeepFileDays != 60 {
		t.Fatalf("row after a partial write: %+v", row)
	}
}

func TestANullClearsAValueBackToTheWiderScope(t *testing.T) {
	s := newStore(t)
	put(t, s, Group, "g1", `{"chances":5}`)
	put(t, s, Seat, "m1", `{"chances":3}`)
	row := put(t, s, Seat, "m1", `{"chances":null}`)
	if row.Chances != nil {
		t.Fatalf("cleared: %+v", row)
	}
	got, _ := s.Resolve(context.Background(), "inst", taskSeatGroup)
	if got.Chances != 5 || got.From["chances"] != "group" {
		t.Fatalf("falls back to the group: %d from %s", got.Chances, got.From["chances"])
	}
}

func TestValuesOutsideTheEnumsAndRangesAreRefused(t *testing.T) {
	for _, body := range []string{
		`{"marking":"robot"}`,
		`{"wrong":"retry"}`,
		`{"chances":0}`,
		`{"chances":11}`,
		`{"keepFileDays":0}`,
		`{"keepFileDays":366}`,
		`{"chances":"two"}`,
		`{"colour":"red"}`,
	} {
		p, err := ParsePatch([]byte(body))
		if err == nil {
			err = p.Validate(Group)
		}
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v, want ErrInvalid", body, err)
		}
	}
}

func TestTheRangeEdgesAreAccepted(t *testing.T) {
	for _, body := range []string{`{"chances":1}`, `{"chances":10}`, `{"keepFileDays":1}`, `{"keepFileDays":365}`} {
		if err := patch(t, body).Validate(Task); err != nil {
			t.Errorf("%s: %v", body, err)
		}
	}
}

func TestSubmitsOwnWorkIsNotForATask(t *testing.T) {
	if err := patch(t, `{"submitsOwnWork":false}`).Validate(Task); !errors.Is(err, ErrInvalid) {
		t.Fatalf("task: %v", err)
	}
	for _, scope := range []Scope{Seat, Group} {
		if err := patch(t, `{"submitsOwnWork":false}`).Validate(scope); err != nil {
			t.Errorf("%s: %v", scope, err)
		}
	}
}

func TestScopesAreKeptApartPerInstanceAndPerId(t *testing.T) {
	s := newStore(t)
	put(t, s, Group, "g1", `{"chances":5}`)
	other, _ := s.Resolve(context.Background(), "inst", []Ref{{Group, "g2"}})
	if other.Chances != 2 {
		t.Errorf("another group: %d", other.Chances)
	}
	elsewhere, _ := s.Resolve(context.Background(), "inst-2", []Ref{{Group, "g1"}})
	if elsewhere.Chances != 2 {
		t.Errorf("another instance: %d", elsewhere.Chances)
	}
}

func TestSubmitsOwnWorkDefaultsToTrue(t *testing.T) {
	got, _ := newStore(t).Resolve(context.Background(), "inst", taskSeatGroup)
	if !got.SubmitsOwnWork || got.From["submitsOwnWork"] != "default" {
		t.Fatalf("%+v", got)
	}
}

func TestTurningOffForEveryoneWritesEverySeatAndTheGroup(t *testing.T) {
	s := newStore(t)
	put(t, s, Seat, "m1", `{"submitsOwnWork":true}`)
	if err := s.TurnOffForGroup(context.Background(), "inst", "g1", []string{"m1", "m2"}); err != nil {
		t.Fatalf("TurnOffForGroup: %v", err)
	}
	for _, seat := range []string{"m1", "m2", "later-joiner"} {
		got, _ := s.Resolve(context.Background(), "inst", []Ref{{Seat, seat}, {Group, "g1"}})
		if got.SubmitsOwnWork {
			t.Errorf("%s still submits their own work: %+v", seat, got)
		}
	}
}

func TestPutNeedsAnInstanceAndAnId(t *testing.T) {
	s := newStore(t)
	if _, err := s.Put(context.Background(), "", Group, "g1", patch(t, `{}`)); !errors.Is(err, ErrNoInstance) {
		t.Errorf("no instance: %v", err)
	}
	if _, err := s.Put(context.Background(), "inst", Group, "", patch(t, `{}`)); !errors.Is(err, ErrInvalid) {
		t.Errorf("no id: %v", err)
	}
}

func TestOnlyTheFourScopesAreKnown(t *testing.T) {
	for _, name := range []string{"group", "seat", "task", "school"} {
		if _, ok := ParseScope(name); !ok {
			t.Errorf("%s unknown", name)
		}
	}
	if _, ok := ParseScope("instance"); ok {
		t.Error("instance is not a scope")
	}
}

func TestPinLengthDefaultsToFourAndIsSetOnAGroupOnly(t *testing.T) {
	six, seven := 6, 7
	set := Patch{PinLength: Field[int]{Set: true, Value: &six}}
	if err := set.Validate(Group); err != nil {
		t.Fatalf("six on a group: %v", err)
	}
	for _, scope := range []Scope{Seat, Task} {
		if err := set.Validate(scope); !errors.Is(err, ErrInvalid) {
			t.Errorf("pinLength on %s: %v, want ErrInvalid", scope, err)
		}
	}
	if err := (Patch{PinLength: Field[int]{Set: true, Value: &seven}}).Validate(Group); !errors.Is(err, ErrInvalid) {
		t.Errorf("seven: %v, want ErrInvalid", err)
	}
	if got := resolveLayers(nil); got.PinLength != 4 || got.From["pinLength"] != "default" {
		t.Errorf("default: %d from %s", got.PinLength, got.From["pinLength"])
	}
	held := resolveLayers([]layer{{scope: Group, values: Values{PinLength: &six}}})
	if held.PinLength != 6 || held.From["pinLength"] != "group" {
		t.Errorf("held: %d from %s", held.PinLength, held.From["pinLength"])
	}
}
