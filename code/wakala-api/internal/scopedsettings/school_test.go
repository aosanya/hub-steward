package scopedsettings

import (
	"context"
	"errors"
	"testing"
)

func resolveWith(t *testing.T, s *Store, refs ...Ref) Resolved {
	t.Helper()
	got, err := s.Resolve(context.Background(), "inst", refs)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	return got
}

func TestSchoolIsAScope(t *testing.T) {
	if scope, ok := ParseScope("school"); !ok || scope != School {
		t.Fatalf("ParseScope: %q %v", scope, ok)
	}
}

func TestTheSchoolColoursApplyUntilSomethingNearerSetsThem(t *testing.T) {
	s := newStore(t)
	chain := []Ref{{Scope: Group, ID: "g1"}, {Scope: School, ID: "inst"}}
	expectColours(t, resolveWith(t, s, chain...), "default", allButRed)
	put(t, s, School, "inst", `{"penColours":["black","blue"]}`)
	expectColours(t, resolveWith(t, s, chain...), "school", []string{"black", "blue"})
	put(t, s, Group, "g1", `{"penColours":["green"]}`)
	expectColours(t, resolveWith(t, s, chain...), "group", []string{"green"})
	put(t, s, Group, "g1", `{"penColours":null}`)
	put(t, s, School, "inst", `{"penColours":null}`)
	expectColours(t, resolveWith(t, s, chain...), "default", allButRed)
}

func TestTheSchoolHoldsOnlyPenColours(t *testing.T) {
	s := newStore(t)
	for _, body := range []string{
		`{"marking":"byHand"}`,
		`{"wrong":null}`,
		`{"chances":3}`,
		`{"keepFileDays":10}`,
		`{"submitsOwnWork":false}`,
		`{"pinLength":5}`,
		`{"penColours":["black"],"chances":3}`,
		`{"penColours":[]}`,
	} {
		_, err := s.Put(context.Background(), "inst", School, "inst", patch(t, body))
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v, want ErrInvalid", body, err)
		}
	}
}
