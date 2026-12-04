package http

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"wakalaserver/internal/agencies"
)

type documentWorld struct {
	setPageWorld
	colleagueID string
	colleague   *http.Cookie
}

func newDocumentWorld(t *testing.T) documentWorld {
	t.Helper()
	w := documentWorld{setPageWorld: newSetPageWorld(t)}
	w.colleagueID, w.colleague = w.person(t, "Mr Diaz", w.groupID, true, true)
	w.handler = mountPermissionsAndReports(t, w.deps)
	declared := []agencies.DocumentCatalogue{{Name: "shelf", Title: "Shelf"}, {Name: "copies", Title: "Copies"}}
	if err := agencies.DeclareDocumentCatalogues(context.Background(), w.deps.Registry, w.instance, declared); err != nil {
		t.Fatalf("DeclareDocumentCatalogues: %v", err)
	}
	return w
}

func (w documentWorld) shelf(tail string) string {
	return "/instances/" + w.instance + "/catalogues/shelf/entries" + tail
}

func documentOf(name string, n int) map[string]any {
	return map[string]any{"name": name, "doc": map[string]any{"n": n}}
}

func (w documentWorld) expect(t *testing.T, want int, method, path string, body any, as *http.Cookie) map[string]any {
	t.Helper()
	rec := w.call(t, method, path, body, as)
	if rec.Code != want {
		t.Fatalf("%s %s: %d %s, want %d", method, path, rec.Code, rec.Body.String(), want)
	}
	if rec.Body.Len() == 0 {
		return nil
	}
	return decodeObject(t, rec)
}

func (w documentWorld) slugs(t *testing.T, as *http.Cookie) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	items, _ := w.expect(t, http.StatusOK, "GET", w.shelf(""), nil, as)["items"].([]any)
	for _, item := range items {
		slug, _ := item.(map[string]any)["slug"].(string)
		out[slug] = true
	}
	return out
}

func TestDocumentEntries_AreKeptByTheirWriterAndSeenInTheWritersGroups(t *testing.T) {
	w := newDocumentWorld(t)
	made := w.expect(t, http.StatusCreated, "PUT", w.shelf("/halves"), documentOf("Halves", 1), w.teacher)
	if made["may_change"] != true || made["written_by"] != w.teacherID {
		t.Fatalf("the new entry reads %v; want the writer able to change it", made)
	}
	w.expect(t, http.StatusNotFound, "PUT", w.shelf("/other"), documentOf("Other", 1), w.learner)
	w.expect(t, http.StatusNotFound, "PUT", w.shelf("/other"), documentOf("Other", 1), w.unpermitted)
	w.expect(t, http.StatusNotFound, "GET", w.shelf(""), nil, w.learner)
	if !w.slugs(t, w.colleague)["halves"] || w.slugs(t, w.elsewhere)["halves"] {
		t.Fatal("an entry is seen in the writer's groups and not outside them")
	}
	w.expect(t, http.StatusForbidden, "PUT", w.shelf("/halves"), documentOf("Halves", 2), w.colleague)
	w.expect(t, http.StatusForbidden, "DELETE", w.shelf("/halves"), nil, w.colleague)
	w.expect(t, http.StatusNotFound, "PUT", w.shelf("/halves"), documentOf("Halves", 2), w.elsewhere)
	w.expect(t, http.StatusNotFound, "GET", w.shelf("/halves"), nil, w.elsewhere)
	changed := w.expect(t, http.StatusOK, "PUT", w.shelf("/halves"), documentOf("Halves", 3), w.owner)
	if changed["written_by"] != w.teacherID {
		t.Fatalf("a change by the owner names %v as writer, want the first writer", changed["written_by"])
	}
	w.expect(t, http.StatusBadRequest, "PUT", w.shelf("/Not%20A%20Slug"), documentOf("Bad", 1), w.teacher)
	w.expect(t, http.StatusBadRequest, "PUT", w.shelf("/list"), map[string]any{"name": "List", "doc": []int{1}}, w.teacher)
	w.expect(t, http.StatusNotFound, "GET", "/instances/"+w.instance+"/catalogues/forms/entries", nil, w.owner)
}

func TestDocumentEntries_StartingOnesAreSeenByEveryComposer(t *testing.T) {
	w := newDocumentWorld(t)
	w.expect(t, http.StatusCreated, "PUT", w.shelf("/starting"), documentOf("Starting", 1), w.owner)
	if !w.slugs(t, w.teacher)["starting"] || !w.slugs(t, w.elsewhere)["starting"] {
		t.Fatal("an entry the owner wrote is seen by every composer")
	}
	w.expect(t, http.StatusForbidden, "PUT", w.shelf("/starting"), documentOf("Starting", 2), w.teacher)
	w.expect(t, http.StatusNoContent, "PUT", w.shelf("/starting/keepers/"+w.teacherID), nil, w.owner)
	w.expect(t, http.StatusOK, "PUT", w.shelf("/starting"), documentOf("Starting", 2), w.teacher)
}

func TestDocumentKeepers_TheWriterGrantsAndWithdraws(t *testing.T) {
	w := newDocumentWorld(t)
	w.expect(t, http.StatusCreated, "PUT", w.shelf("/thirds"), documentOf("Thirds", 1), w.teacher)
	grant := w.shelf("/thirds/keepers/" + w.colleagueID)
	w.expect(t, http.StatusForbidden, "PUT", grant, nil, w.colleague)
	w.expect(t, http.StatusNoContent, "PUT", grant, nil, w.teacher)
	w.expect(t, http.StatusNoContent, "PUT", grant, nil, w.teacher)
	held, _ := w.expect(t, http.StatusOK, "GET", w.shelf("/thirds/keepers"), nil, w.teacher)["items"].([]any)
	if len(held) != 2 {
		t.Fatalf("keepers are %v, want the writer and the colleague", held)
	}
	changed := w.expect(t, http.StatusOK, "PUT", w.shelf("/thirds"), documentOf("Thirds", 2), w.colleague)
	if changed["written_by"] != w.teacherID {
		t.Fatalf("a keeper's change names %v as writer", changed["written_by"])
	}
	w.expect(t, http.StatusForbidden, "PUT", w.shelf("/thirds/keepers/"+w.learnerID), nil, w.colleague)
	w.expect(t, http.StatusNotFound, "PUT", w.shelf("/thirds/keepers/nobody"), nil, w.teacher)
	w.expect(t, http.StatusNoContent, "DELETE", grant, nil, w.teacher)
	w.expect(t, http.StatusForbidden, "PUT", w.shelf("/thirds"), documentOf("Thirds", 3), w.colleague)
	w.expect(t, http.StatusNoContent, "DELETE", w.shelf("/thirds"), nil, w.teacher)
	if w.slugs(t, w.teacher)["thirds"] {
		t.Fatal("a removed entry is still listed")
	}
}

func TestDocumentCopies_AreWrittenOnceByALeaderAndReadByTheirPerson(t *testing.T) {
	w := newDocumentWorld(t)
	set := w.expect(t, http.StatusCreated, "POST", w.path("set-pages"), w.setBody("group", w.groupID), w.teacher)
	formID, _ := set["form_id"].(string)
	at := func(subject, person string) string {
		return "/instances/" + w.instance + "/catalogues/copies/copies/" + subject + "/" + person
	}
	body := map[string]any{"doc": map[string]any{"drawn": 47}}
	w.expect(t, http.StatusNotFound, "PUT", at(formID, w.learnerID), body, w.learner)
	w.expect(t, http.StatusNotFound, "PUT", at(formID, w.learnerID), body, w.elsewhere)
	w.expect(t, http.StatusNotFound, "PUT", at("no-such-form", w.learnerID), body, w.teacher)
	w.expect(t, http.StatusCreated, "PUT", at(formID, w.learnerID), body, w.teacher)
	w.expect(t, http.StatusConflict, "PUT", at(formID, w.learnerID), map[string]any{"doc": map[string]any{"drawn": 1}}, w.teacher)
	read := w.expect(t, http.StatusOK, "GET", at(formID, w.learnerID), nil, w.learner)
	text, _ := json.Marshal(read["doc"])
	if string(text) != `{"drawn":47}` {
		t.Fatalf("the copy reads %s, want the first one written", text)
	}
	w.expect(t, http.StatusOK, "GET", at(formID, w.learnerID), nil, w.colleague)
	w.expect(t, http.StatusNotFound, "GET", at(formID, w.learnerID), nil, w.elsewhere)
	w.expect(t, http.StatusNotFound, "GET", at(formID, w.sibling), nil, w.learner)
}

func TestImport_DeclaresCataloguesWithTheirStartingEntries(t *testing.T) {
	w := newDocumentWorld(t)
	file := func(name string) map[string]any {
		return map[string]any{
			"name":   "Imported shelf",
			"agency": map[string]any{"name": "Imported shelf"},
			"catalogues": []map[string]any{{"name": name, "title": "Shelf", "entries": []map[string]any{
				{"slug": "first", "name": "First", "doc": map[string]any{"n": 1}},
				{"slug": "second", "name": "Second", "doc": map[string]any{"n": 2}},
			}}},
		}
	}
	w.expect(t, http.StatusBadRequest, "POST", "/instances/import", file("Bad Name"), w.owner)
	made := w.expect(t, http.StatusCreated, "POST", "/instances/import", file("shelf"), w.owner)
	if errs := made["errors"]; errs != nil {
		t.Fatalf("import errors: %v", errs)
	}
	id, _ := made["instance"].(map[string]any)["id"].(string)
	listed, _ := w.expect(t, http.StatusOK, "GET", "/instances/"+id+"/catalogues/shelf/entries", nil, w.owner)["items"].([]any)
	if len(listed) != 2 {
		t.Fatalf("the imported shelf lists %v, want its two starting entries", listed)
	}
}
