package http

import (
	"net/http"
	"reflect"
	"testing"
)

func (p settingsWorld) coloursOf(t *testing.T, caller, scope, id, query string, from string, want ...any) {
	t.Helper()
	got := p.read(caller, scope, id, query)
	if got.Code != http.StatusOK {
		t.Fatalf("read %s: %d %s", scope, got.Code, got.Body.String())
	}
	body := decodeBody(t, got)
	if !reflect.DeepEqual(body["penColours"], want) || body["from"].(map[string]any)["penColours"] != from {
		t.Fatalf("%s: %v from %v, want %v from %s", scope, body["penColours"], body["from"], want, from)
	}
}

func TestTheSchoolColoursReachClassesSeatsAndTasks(t *testing.T) {
	p := newSettingsWorld(t)
	school := p.instanceID
	p.coloursOf(t, "resident-1", "school", school, "", "default", "orange", "yellow", "green", "blue", "indigo", "purple", "black")

	put := p.write("owner-1", "school", school, `{"penColours":["blue","black"]}`)
	if put.Code != http.StatusOK {
		t.Fatalf("write: %d %s", put.Code, put.Body.String())
	}
	p.coloursOf(t, "resident-1", "school", school, "", "school", "blue", "black")
	p.coloursOf(t, "resident-1", "group", "g1", "", "school", "blue", "black")
	p.coloursOf(t, "resident-1", "seat", "m1", "?group=g1", "school", "blue", "black")
	p.coloursOf(t, "resident-1", "task", "t1", "?seat=m1&group=g1", "school", "blue", "black")

	if got := p.write("leader-1", "group", "g1", `{"penColours":["green"]}`); got.Code != http.StatusOK {
		t.Fatalf("class write: %d", got.Code)
	}
	p.coloursOf(t, "resident-1", "task", "t1", "?seat=m1&group=g1", "group", "green")
	p.coloursOf(t, "resident-1", "group", "g2", "", "school", "blue", "black")
}

func TestOnlyTheOwnerWritesTheSchool(t *testing.T) {
	p := newSettingsWorld(t)
	for caller, want := range map[string]int{
		"leader-1":   http.StatusForbidden,
		"resident-1": http.StatusForbidden,
		"stranger":   http.StatusNotFound,
		"":           http.StatusNotFound,
		"owner-1":    http.StatusOK,
	} {
		if got := p.write(caller, "school", p.instanceID, `{"penColours":["black"]}`); got.Code != want {
			t.Errorf("%q: %d %s, want %d", caller, got.Code, got.Body.String(), want)
		}
	}
}

func TestTheSchoolIdIsTheInstanceAndTakesOnlyPenColours(t *testing.T) {
	p := newSettingsWorld(t)
	if got := p.read("owner-1", "school", "another", ""); got.Code != http.StatusNotFound {
		t.Errorf("reading another school: %d", got.Code)
	}
	if got := p.write("owner-1", "school", "another", `{"penColours":["black"]}`); got.Code != http.StatusNotFound {
		t.Errorf("writing another school: %d", got.Code)
	}
	if got := p.write("owner-1", "school", p.instanceID, `{"chances":3}`); got.Code != http.StatusBadRequest {
		t.Errorf("another key: %d %s", got.Code, got.Body.String())
	}
}
