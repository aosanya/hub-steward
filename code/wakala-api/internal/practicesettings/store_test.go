package practicesettings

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
	dsn := fmt.Sprintf("file:practice_settings_%d?mode=memory&cache=shared", databases.Add(1))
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

var pageChildGroup = []Ref{{Page, "p1"}, {Child, "c1"}, {Group, "g1"}}

func TestNothingSetAnswersThePlatformDefaults(t *testing.T) {
	got, err := newStore(t).Resolve(context.Background(), "inst", pageChildGroup)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if got.Marking != "aiHelp" || got.Wrong != "anotherChance" || got.Chances != 2 || got.KeepPhotoDays != 30 {
		t.Fatalf("defaults: %+v", got)
	}
	for name, from := range got.From {
		if from != "default" {
			t.Errorf("%s came from %q, want default", name, from)
		}
	}
	if len(got.From) != 5 {
		t.Errorf("from names every value: %v", got.From)
	}
}

func TestTheNarrowestScopeThatIsSetWins(t *testing.T) {
	s := newStore(t)
	put(t, s, Group, "g1", `{"chances":5,"marking":"byHand","keepPhotoDays":90}`)
	put(t, s, Child, "c1", `{"chances":3,"marking":"aiHelp"}`)
	put(t, s, Page, "p1", `{"chances":7}`)

	got, err := s.Resolve(context.Background(), "inst", pageChildGroup)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if got.Chances != 7 || got.From["chances"] != "page" {
		t.Errorf("chances: %d from %s", got.Chances, got.From["chances"])
	}
	if got.Marking != "aiHelp" || got.From["marking"] != "child" {
		t.Errorf("marking: %s from %s", got.Marking, got.From["marking"])
	}
	if got.KeepPhotoDays != 90 || got.From["keepPhotoDays"] != "group" {
		t.Errorf("keepPhotoDays: %d from %s", got.KeepPhotoDays, got.From["keepPhotoDays"])
	}
	if got.Wrong != "anotherChance" || got.From["wrong"] != "default" {
		t.Errorf("wrong: %s from %s", got.Wrong, got.From["wrong"])
	}
}

func TestAGroupWriteDoesNotOverwriteANarrowerRow(t *testing.T) {
	s := newStore(t)
	put(t, s, Child, "c1", `{"chances":3}`)
	put(t, s, Group, "g1", `{"chances":9}`)

	got, _ := s.Resolve(context.Background(), "inst", pageChildGroup)
	if got.Chances != 3 || got.From["chances"] != "child" {
		t.Fatalf("the child row still wins: %d from %s", got.Chances, got.From["chances"])
	}
}

func TestAPartialWriteLeavesTheOtherValuesAlone(t *testing.T) {
	s := newStore(t)
	put(t, s, Group, "g1", `{"chances":5,"marking":"byHand"}`)
	row := put(t, s, Group, "g1", `{"keepPhotoDays":60}`)

	if row.Chances == nil || *row.Chances != 5 || row.Marking == nil || *row.Marking != "byHand" || row.KeepPhotoDays == nil || *row.KeepPhotoDays != 60 {
		t.Fatalf("row after a partial write: %+v", row)
	}
}

func TestANullClearsAValueBackToTheWiderScope(t *testing.T) {
	s := newStore(t)
	put(t, s, Group, "g1", `{"chances":5}`)
	put(t, s, Child, "c1", `{"chances":3}`)
	row := put(t, s, Child, "c1", `{"chances":null}`)
	if row.Chances != nil {
		t.Fatalf("cleared: %+v", row)
	}
	got, _ := s.Resolve(context.Background(), "inst", pageChildGroup)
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
		`{"keepPhotoDays":0}`,
		`{"keepPhotoDays":366}`,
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
	for _, body := range []string{`{"chances":1}`, `{"chances":10}`, `{"keepPhotoDays":1}`, `{"keepPhotoDays":365}`} {
		if err := patch(t, body).Validate(Page); err != nil {
			t.Errorf("%s: %v", body, err)
		}
	}
}

func TestLearnerTakesIsNotForAPage(t *testing.T) {
	if err := patch(t, `{"learnerTakes":false}`).Validate(Page); !errors.Is(err, ErrInvalid) {
		t.Fatalf("page: %v", err)
	}
	for _, scope := range []Scope{Child, Group} {
		if err := patch(t, `{"learnerTakes":false}`).Validate(scope); err != nil {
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

func TestLearnerTakesDefaultsToTrue(t *testing.T) {
	got, _ := newStore(t).Resolve(context.Background(), "inst", pageChildGroup)
	if !got.LearnerTakes || got.From["learnerTakes"] != "default" {
		t.Fatalf("%+v", got)
	}
}

func TestTurningOffForEveryoneWritesEveryChildAndTheGroup(t *testing.T) {
	s := newStore(t)
	put(t, s, Child, "c1", `{"learnerTakes":true}`)
	if err := s.TurnOffForGroup(context.Background(), "inst", "g1", []string{"c1", "c2"}); err != nil {
		t.Fatalf("TurnOffForGroup: %v", err)
	}
	for _, child := range []string{"c1", "c2", "later-joiner"} {
		got, _ := s.Resolve(context.Background(), "inst", []Ref{{Child, child}, {Group, "g1"}})
		if got.LearnerTakes {
			t.Errorf("%s still takes the photo: %+v", child, got)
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

func TestOnlyTheThreeScopesAreKnown(t *testing.T) {
	for _, name := range []string{"group", "child", "page"} {
		if _, ok := ParseScope(name); !ok {
			t.Errorf("%s unknown", name)
		}
	}
	if _, ok := ParseScope("school"); ok {
		t.Error("school is not a scope")
	}
}
