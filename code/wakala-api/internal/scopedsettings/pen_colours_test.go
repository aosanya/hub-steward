package scopedsettings

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

var allButRed = []string{"orange", "yellow", "green", "blue", "indigo", "purple", "black"}

func resolved(t *testing.T, s *Store) Resolved {
	t.Helper()
	got, err := s.Resolve(context.Background(), "inst", taskSeatGroup)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	return got
}

func expectColours(t *testing.T, got Resolved, from string, colours []string) {
	t.Helper()
	if !reflect.DeepEqual(got.PenColours, colours) || got.From["penColours"] != from {
		t.Fatalf("penColours: %v from %s, want %v from %s", got.PenColours, got.From["penColours"], colours, from)
	}
}

func TestUnsetPenColoursAreEveryColourButRed(t *testing.T) {
	expectColours(t, resolved(t, newStore(t)), "default", allButRed)
}

func TestPenColoursAreKeptAndTheNarrowestWins(t *testing.T) {
	s := newStore(t)
	put(t, s, Group, "g1", `{"penColours":["black","blue"]}`)
	expectColours(t, resolved(t, s), "group", []string{"black", "blue"})
	put(t, s, Seat, "m1", `{"penColours":["red"]}`)
	expectColours(t, resolved(t, s), "seat", []string{"red"})
	put(t, s, Task, "t1", `{"penColours":["purple","indigo"]}`)
	expectColours(t, resolved(t, s), "task", []string{"purple", "indigo"})
}

func TestAnotherWriteLeavesPenColoursAndNullClearsThem(t *testing.T) {
	s := newStore(t)
	put(t, s, Group, "g1", `{"penColours":["green"]}`)
	put(t, s, Group, "g1", `{"chances":3}`)
	expectColours(t, resolved(t, s), "group", []string{"green"})
	put(t, s, Group, "g1", `{"penColours":null}`)
	expectColours(t, resolved(t, s), "default", allButRed)
}

func TestBadPenColoursAreRefused(t *testing.T) {
	s := newStore(t)
	for _, body := range []string{
		`{"penColours":[]}`,
		`{"penColours":["pink"]}`,
		`{"penColours":["red","red"]}`,
		`{"penColours":["Black"]}`,
		`{"penColours":"red"}`,
		`{"penColours":[1]}`,
	} {
		p, err := ParsePatch([]byte(body))
		if err == nil {
			_, err = s.Put(context.Background(), "inst", Group, "g1", p)
		}
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v, want ErrInvalid", body, err)
		}
	}
}

func TestRedCanBeSwitchedOnBesideEveryOtherColour(t *testing.T) {
	s := newStore(t)
	put(t, s, Group, "g1", `{"penColours":["black","red","orange","yellow","green","blue","indigo","purple"]}`)
	expectColours(t, resolved(t, s), "group", []string{"black", "red", "orange", "yellow", "green", "blue", "indigo", "purple"})
}
