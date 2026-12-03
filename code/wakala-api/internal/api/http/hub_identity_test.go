package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func getAnonymously(w stepRunWalk, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("GET", path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	w.handler.ServeHTTP(rec, req)
	return rec
}

func TestHubIdentity_AnswersWithoutASessionWithKindAndNameOnly(t *testing.T) {
	w := newStepRunWalk(t, nil)
	if rec := w.call(t, "PUT", "/instances/"+w.instance+"/kind", map[string]any{"kind": "school"}, w.owner); rec.Code != http.StatusOK {
		t.Fatalf("set kind: %d %s", rec.Code, rec.Body.String())
	}

	rec := getAnonymously(w, "/agency", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /agency without a session: %d %s, want 200", rec.Code, rec.Body.String())
	}
	var rows []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil {
		t.Fatalf("answer is not a list of objects: %v %s", err, rec.Body.String())
	}
	if len(rows) != 1 {
		t.Fatalf("got %d agencies, want 1: %s", len(rows), rec.Body.String())
	}
	if len(rows[0]) != 2 || rows[0]["kind"] != "school" || rows[0]["name"] != "Health program" {
		t.Errorf("row %v, want exactly kind school and name Health program", rows[0])
	}
}

func TestHubIdentity_ListsEveryAgencyOnTheHub(t *testing.T) {
	w := newStepRunWalk(t, nil)
	if rec := w.call(t, "POST", "/instances", map[string]any{"name": "Second"}, w.owner); rec.Code != http.StatusCreated {
		t.Fatalf("create second instance: %d %s", rec.Code, rec.Body.String())
	}
	rec := getAnonymously(w, "/agency", "")
	var rows []map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil || len(rows) != 2 {
		t.Fatalf("want two agencies, got %s (%v)", rec.Body.String(), err)
	}
}

func TestHubIdentity_AnAnonymousBodyOverTheCapIsRefused(t *testing.T) {
	w := newStepRunWalk(t, nil)
	rec := getAnonymously(w, "/agency", jsonBodyOfLength(anonymousJSONBodyBytes+1))
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("GET /agency with %d body bytes: %d %s, want 413", anonymousJSONBodyBytes+1, rec.Code, rec.Body.String())
	}
}
