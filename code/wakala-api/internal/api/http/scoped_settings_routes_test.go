package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"wakalaserver/internal/scopedsettings"
)

func TestAMemberReadsTheDefaultsAndTheOwnerSetsAGroup(t *testing.T) {
	p := newSettingsWorld(t)

	first := p.read("resident-1", "group", "g1", "")
	if first.Code != http.StatusOK {
		t.Fatalf("read: %d %s", first.Code, first.Body.String())
	}
	got := decodeBody(t, first)
	if got["marking"] != "aiHelp" || got["wrong"] != "anotherChance" || got["chances"] != float64(2) || got["keepFileDays"] != float64(30) {
		t.Fatalf("defaults: %v", got)
	}
	if got["from"].(map[string]any)["chances"] != "default" {
		t.Fatalf("from: %v", got["from"])
	}

	put := p.write("owner-1", "group", "g1", `{"chances":5,"marking":"byHand"}`)
	if put.Code != http.StatusOK {
		t.Fatalf("owner writes: %d %s", put.Code, put.Body.String())
	}
	if row := decodeBody(t, put); row["chances"] != float64(5) || row["wrong"] != nil {
		t.Fatalf("the stored row of that scope: %v", row)
	}

	again := decodeBody(t, p.read("resident-1", "group", "g1", ""))
	if again["chances"] != float64(5) || again["from"].(map[string]any)["chances"] != "group" {
		t.Fatalf("kept: %v", again)
	}
}

func TestAReadNamesTheWiderScopesAndTheNarrowestWins(t *testing.T) {
	p := newSettingsWorld(t)
	p.write("owner-1", "group", "g1", `{"chances":5,"keepFileDays":90}`)
	p.write("owner-1", "seat", "m1", `{"chances":3}`)
	p.write("owner-1", "task", "t1", `{"chances":7}`)

	seat := decodeBody(t, p.read("owner-1", "seat", "m1", "?group=g1"))
	if seat["chances"] != float64(3) || seat["keepFileDays"] != float64(90) {
		t.Fatalf("seat read: %v", seat)
	}
	task := decodeBody(t, p.read("owner-1", "task", "t1", "?seat=m1&group=g1"))
	if task["chances"] != float64(7) || task["from"].(map[string]any)["chances"] != "task" || task["keepFileDays"] != float64(90) {
		t.Fatalf("task read: %v", task)
	}
	alone := decodeBody(t, p.read("owner-1", "seat", "m1", ""))
	if alone["keepFileDays"] != float64(30) {
		t.Fatalf("without ?group= only the seat row and the defaults count: %v", alone)
	}
}

func TestANullInAWriteClearsThatValue(t *testing.T) {
	p := newSettingsWorld(t)
	p.write("owner-1", "group", "g1", `{"chances":5}`)
	p.write("owner-1", "seat", "m1", `{"chances":3}`)
	put := p.write("owner-1", "seat", "m1", `{"chances":null}`)
	if put.Code != http.StatusOK || decodeBody(t, put)["chances"] != nil {
		t.Fatalf("clear: %d %s", put.Code, put.Body.String())
	}
	got := decodeBody(t, p.read("owner-1", "seat", "m1", "?group=g1"))
	if got["chances"] != float64(5) {
		t.Fatalf("back to the group: %v", got)
	}
}

func TestBadWritesAreFourHundredAndUnknownScopesAreFourOhFour(t *testing.T) {
	p := newSettingsWorld(t)
	for _, body := range []string{
		`{"marking":"robot"}`,
		`{"wrong":"retry"}`,
		`{"chances":0}`,
		`{"chances":11}`,
		`{"keepFileDays":0}`,
		`{"keepFileDays":366}`,
		`{"chances":`,
		`{"colour":"red"}`,
	} {
		if got := p.write("owner-1", "group", "g1", body); got.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s, want 400", body, got.Code, got.Body.String())
		}
	}
	if got := p.write("owner-1", "task", "t1", `{"submitsOwnWork":false}`); got.Code != http.StatusBadRequest {
		t.Errorf("submitsOwnWork on a task: %d", got.Code)
	}
	if got := p.write("owner-1", "school", "s1", `{"chances":3}`); got.Code != http.StatusNotFound {
		t.Errorf("write on an unknown scope: %d", got.Code)
	}
	if got := p.read("owner-1", "school", "s1", ""); got.Code != http.StatusNotFound {
		t.Errorf("read on an unknown scope: %d", got.Code)
	}
	if kept := p.read("owner-1", "group", "g1", ""); decodeBody(t, kept)["chances"] != float64(2) {
		t.Errorf("a refused write must store nothing: %s", kept.Body.String())
	}
}

func TestOnlyAdmittedCallersMayReadOrWrite(t *testing.T) {
	p := newSettingsWorld(t)
	for _, caller := range []string{"stranger", ""} {
		if got := p.read(caller, "group", "g1", ""); got.Code != http.StatusNotFound {
			t.Errorf("%q reading: %d", caller, got.Code)
		}
		if got := p.write(caller, "group", "g1", `{"chances":3}`); got.Code != http.StatusNotFound {
			t.Errorf("%q writing: %d", caller, got.Code)
		}
	}
}

func TestWhoMayWriteEachScope(t *testing.T) {
	p := newSettingsWorld(t)
	cases := []struct {
		name         string
		caller       string
		scope, id    string
		wantStatus   int
		wantNotStore bool
	}{
		{"leader writes own group", "leader-1", "group", "g1", http.StatusOK, false},
		{"leader of another group cannot write g1", "leader-2", "group", "g1", http.StatusForbidden, true},
		{"plain resident cannot write a group", "resident-1", "group", "g1", http.StatusForbidden, true},
		{"leader writes a seat of the group", "leader-1", "seat", "m1", http.StatusOK, false},
		{"leader of another group cannot write that seat", "leader-2", "seat", "m1", http.StatusForbidden, true},
		{"plain resident cannot write a seat", "resident-1", "seat", "m1", http.StatusForbidden, true},
		{"a group leader writes a task", "leader-2", "task", "t1", http.StatusOK, false},
		{"plain resident cannot write a task", "resident-1", "task", "t1", http.StatusForbidden, true},
		{"the owner writes anything", "owner-1", "seat", "m1", http.StatusOK, false},
	}
	for _, c := range cases {
		got := p.write(c.caller, c.scope, c.id, `{"chances":4}`)
		if got.Code != c.wantStatus {
			t.Errorf("%s: %d %s, want %d", c.name, got.Code, got.Body.String(), c.wantStatus)
		}
	}
	if kept, _ := p.store.Row(context.Background(), p.instanceID, scopedsettings.Seat, "m1"); kept.Chances == nil || *kept.Chances != 4 {
		t.Errorf("the allowed seat write is stored: %+v", kept)
	}
}

func TestScopedSettingsRoutesAreOnlyMountedWithEveryPart(t *testing.T) {
	p := newSettingsWorld(t)
	target := "/instances/" + p.instanceID + "/scoped-settings/group/g1"
	for name, mount := range map[string]func(*http.ServeMux){
		"no registry":  func(m *http.ServeMux) { registerScopedSettingsRoutes(m, nil, p.store, p.directoryFor, callers{}) },
		"no store":     func(m *http.ServeMux) { registerScopedSettingsRoutes(m, p.reg, nil, p.directoryFor, callers{}) },
		"no directory": func(m *http.ServeMux) { registerScopedSettingsRoutes(m, p.reg, p.store, nil, callers{}) },
	} {
		mux := http.NewServeMux()
		mount(mux)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: nothing is mounted, got %d", name, rec.Code)
		}
	}
}
