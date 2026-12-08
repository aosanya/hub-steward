package http

import (
	"net/http"
	"reflect"
	"testing"
)

func TestPenColoursAreServedWrittenAndRefused(t *testing.T) {
	p := newSettingsWorld(t)
	unset := []any{"orange", "yellow", "green", "blue", "indigo", "purple", "black"}

	first := decodeBody(t, p.read("resident-1", "group", "g1", ""))
	if !reflect.DeepEqual(first["penColours"], unset) || first["from"].(map[string]any)["penColours"] != "default" {
		t.Fatalf("defaults: %v", first)
	}

	put := p.write("owner-1", "group", "g1", `{"penColours":["red","black"]}`)
	if put.Code != http.StatusOK || !reflect.DeepEqual(decodeBody(t, put)["penColours"], []any{"red", "black"}) {
		t.Fatalf("write: %d %s", put.Code, put.Body.String())
	}
	for _, body := range []string{`{"penColours":[]}`, `{"penColours":["pink"]}`, `{"penColours":"red"}`} {
		if got := p.write("owner-1", "group", "g1", body); got.Code != http.StatusBadRequest {
			t.Errorf("%s: %d, want 400", body, got.Code)
		}
	}
	seat := decodeBody(t, p.read("resident-1", "seat", "m1", "?group=g1"))
	if !reflect.DeepEqual(seat["penColours"], []any{"red", "black"}) || seat["from"].(map[string]any)["penColours"] != "group" {
		t.Fatalf("seat read: %v", seat)
	}
}
