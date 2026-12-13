package http

import (
	"net/http"
	"testing"
)

func (w deliveryWorld) skillsAt(slug string) string {
	return "/instances/" + w.instance + "/catalogues/skills/entries" + slug
}

func TestSkills_ALearnerListsAndReadsTheSkillsButNeverChangesThem(t *testing.T) {
	w := newDeliveryWorld(t)
	w.expect(t, http.StatusCreated, "PUT", w.skillsAt("/wadd-1"), map[string]any{
		"name": "Adding", "doc": map[string]any{"school_class": 4},
	}, w.teacher)

	items, _ := w.expect(t, http.StatusOK, "GET", w.skillsAt(""), nil, w.learner)["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["slug"] != "wadd-1" {
		t.Fatalf("the learner lists %v, want wadd-1", items)
	}
	shown := docOf(t, w.expect(t, http.StatusOK, "GET", w.skillsAt("/wadd-1"), nil, w.learner))
	if shown["school_class"] != float64(4) {
		t.Fatalf("the learner reads %v, want school_class 4", shown)
	}

	w.expect(t, http.StatusNotFound, "PUT", w.skillsAt("/wadd-2"), map[string]any{"name": "x", "doc": map[string]any{"school_class": 1}}, w.learner)
	w.expect(t, http.StatusForbidden, "PUT", w.skillsAt("/wadd-1"), map[string]any{"name": "x", "doc": map[string]any{"school_class": 1}}, w.learner)
	w.expect(t, http.StatusForbidden, "DELETE", w.skillsAt("/wadd-1"), nil, w.learner)
	w.expect(t, http.StatusNotFound, "GET", w.skillsAt("/nothing"), nil, w.learner)
}

func TestSkills_OtherCataloguesStayClosedToALearner(t *testing.T) {
	w := newDeliveryWorld(t)
	w.expect(t, http.StatusNotFound, "GET", "/instances/"+w.instance+"/catalogues/exercises/entries", nil, w.learner)
	w.expect(t, http.StatusNotFound, "GET", "/instances/"+w.instance+"/catalogues/copies/entries", nil, w.learner)
}
