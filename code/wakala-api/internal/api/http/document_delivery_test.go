package http

import (
	"context"
	"net/http"
	"testing"
	"time"

	"wakalaserver/internal/agencies"
)

type deliveryWorld struct {
	documentWorld
	otherKidID string
	otherKid   *http.Cookie
}

func newDeliveryWorld(t *testing.T) deliveryWorld {
	t.Helper()
	w := deliveryWorld{documentWorld: documentWorld{setPageWorld: newSetPageWorld(t)}}
	w.colleagueID, w.colleague = w.person(t, "Mr Diaz", w.groupID, true, true)
	w.otherKidID, w.otherKid = w.person(t, "Tau", w.otherGroup, false, false)
	w.handler = mountPermissionsAndReports(t, w.deps)
	declared := []agencies.DocumentCatalogue{
		{Name: "assignments", Title: "Assignments"},
		{Name: "exercises", Title: "Exercises"},
		{Name: "copies", Title: "Copies"},
		{Name: "skills", Title: "Skills"},
	}
	if err := agencies.DeclareDocumentCatalogues(context.Background(), w.deps.Registry, w.instance, declared); err != nil {
		t.Fatalf("DeclareDocumentCatalogues: %v", err)
	}
	return w
}

func (w deliveryWorld) entry(catalogue, slug string) string {
	return "/instances/" + w.instance + "/catalogues/" + catalogue + "/entries/" + slug
}

func (w deliveryWorld) copyAt(subject, person string) string {
	return "/instances/" + w.instance + "/catalogues/copies/copies/" + subject + "/" + person
}

func (w deliveryWorld) copiesOf(subject string) string {
	return "/instances/" + w.instance + "/catalogues/copies/copies/" + subject
}

func (w deliveryWorld) assign(t *testing.T, slug, design, recipient, kind string) {
	t.Helper()
	w.expect(t, http.StatusCreated, "PUT", w.entry("assignments", slug), map[string]any{
		"name": "Sums", "doc": map[string]any{"design": design, "recipient": recipient, "kind": kind, "title": "Sums"},
	}, w.teacher)
}

func (w deliveryWorld) design(t *testing.T, slug string) {
	t.Helper()
	w.expect(t, http.StatusCreated, "PUT", w.entry("exercises", slug), map[string]any{
		"name": slug, "doc": map[string]any{"name": slug, "questions": []any{}},
	}, w.teacher)
}

func docOf(t *testing.T, reply map[string]any) map[string]any {
	t.Helper()
	doc, ok := reply["doc"].(map[string]any)
	if !ok {
		t.Fatalf("reply has no doc: %v", reply)
	}
	return doc
}

func aCopy(fields map[string]any) map[string]any { return map[string]any{"doc": fields} }

func TestDelivery_ALearnerReadsOnlyTheAssignmentAimedAtThemAndItsDesign(t *testing.T) {
	w := newDeliveryWorld(t)
	w.design(t, "ex-1")
	w.design(t, "ex-2")
	w.assign(t, "asg-1", "ex-1", w.groupID, "group")
	w.assign(t, "asg-2", "ex-2", w.otherGroup, "group")
	w.assign(t, "asg-3", "ex-2", w.learnerID, "learner")

	if got := docOf(t, w.expect(t, http.StatusOK, "GET", w.entry("assignments", "asg-1"), nil, w.learner))["design"]; got != "ex-1" {
		t.Fatalf("the learner reads design %v, want ex-1", got)
	}
	w.expect(t, http.StatusOK, "GET", w.entry("assignments", "asg-3"), nil, w.learner)
	w.expect(t, http.StatusNotFound, "GET", w.entry("assignments", "asg-2"), nil, w.learner)
	w.expect(t, http.StatusNotFound, "GET", w.entry("assignments", "asg-1"), nil, w.otherKid)
	w.expect(t, http.StatusForbidden, "PUT", w.entry("assignments", "asg-1"), documentOf("Sums", 1), w.learner)
	w.expect(t, http.StatusNotFound, "PUT", w.entry("assignments", "mine"), documentOf("Mine", 1), w.learner)

	w.expect(t, http.StatusOK, "GET", w.entry("exercises", "ex-1"), nil, w.learner)
	w.expect(t, http.StatusOK, "GET", w.entry("exercises", "ex-2"), nil, w.learner)
	w.expect(t, http.StatusNotFound, "GET", w.entry("exercises", "ex-1"), nil, w.otherKid)
	w.expect(t, http.StatusNotFound, "GET", "/instances/"+w.instance+"/catalogues/exercises/entries", nil, w.learner)
	w.expect(t, http.StatusNotFound, "PUT", w.entry("exercises", "ex-9"), documentOf("Nine", 1), w.learner)
}

func TestDelivery_ALearnerStartsTheirCopyOnceAndTouchesItWhenTheyReturn(t *testing.T) {
	w := newDeliveryWorld(t)
	w.assign(t, "asg-1", "ex-1", w.groupID, "group")
	w.assign(t, "asg-2", "ex-2", w.otherGroup, "group")
	at := w.copyAt("asg-1", w.learnerID) + "?create_only=true"

	first := w.expect(t, http.StatusOK, "PUT", at, aCopy(map[string]any{"opened_at": "2026-12-13T09:00:00Z", "drawn": 1, "touched_at": "2001-01-01T00:00:00Z"}), w.learner)
	started := docOf(t, first)
	if first["created"] != true || started["drawn"] != float64(1) {
		t.Fatalf("first start = %v", first)
	}
	touched, _ := started["touched_at"].(string)
	if touched == "" || touched == "2001-01-01T00:00:00Z" {
		t.Fatalf("touched_at = %q, want the hub's own time and not the body's", touched)
	}

	time.Sleep(3 * time.Millisecond)
	again := w.expect(t, http.StatusOK, "PUT", at, aCopy(map[string]any{"drawn": 2}), w.learner)
	kept := docOf(t, again)
	if again["created"] != false || kept["drawn"] != float64(1) || kept["opened_at"] != "2026-12-13T09:00:00Z" {
		t.Fatalf("repeat start = %v, want the first document and created false", again)
	}
	if later, _ := kept["touched_at"].(string); later <= touched {
		t.Fatalf("touched_at after a repeat = %q, want later than %q", later, touched)
	}
	stored := docOf(t, w.expect(t, http.StatusOK, "GET", w.copyAt("asg-1", w.learnerID), nil, w.learner))
	if stored["touched_at"] != kept["touched_at"] {
		t.Fatalf("stored touched_at = %v, want %v", stored["touched_at"], kept["touched_at"])
	}

	changed := docOf(t, w.expect(t, http.StatusOK, "PUT", w.copyAt("asg-1", w.learnerID), aCopy(map[string]any{"drawn": 3, "opened_at": "2030-01-01T00:00:00Z"}), w.learner))
	if changed["drawn"] != float64(3) || changed["opened_at"] != "2026-12-13T09:00:00Z" {
		t.Fatalf("plain update = %v, want drawn 3 and the first opened_at", changed)
	}
	dropped := docOf(t, w.expect(t, http.StatusOK, "PUT", w.copyAt("asg-1", w.learnerID), aCopy(map[string]any{"drawn": 4}), w.learner))
	if dropped["opened_at"] != "2026-12-13T09:00:00Z" {
		t.Fatalf("an update that omits opened_at left %v", dropped["opened_at"])
	}

	w.expect(t, http.StatusNotFound, "PUT", w.copyAt("asg-2", w.learnerID)+"?create_only=true", aCopy(map[string]any{"a": 1}), w.learner)
	w.expect(t, http.StatusNotFound, "PUT", w.copyAt("asg-1", w.sibling)+"?create_only=true", aCopy(map[string]any{"a": 1}), w.learner)
	w.expect(t, http.StatusNotFound, "GET", w.copyAt("asg-1", w.sibling), nil, w.learner)
	w.expect(t, http.StatusNotFound, "PUT", w.copyAt("asg-1", w.otherKidID)+"?create_only=true", aCopy(map[string]any{"a": 1}), w.otherKid)
	w.expect(t, http.StatusNotFound, "PUT", w.copyAt("no-such", w.learnerID)+"?create_only=true", aCopy(map[string]any{"a": 1}), w.learner)
}

func TestDelivery_ATeacherOrTheOwnerStartsOneForALearnerAndNeverReplacesOrTouchesIt(t *testing.T) {
	w := newDeliveryWorld(t)
	w.assign(t, "asg-1", "ex-1", w.groupID, "group")
	at := w.copyAt("asg-1", w.sibling) + "?create_only=true"
	body := aCopy(map[string]any{"opened_at": "2026-12-13T09:00:00Z", "drawn": 1, "touched_at": "2001-01-01T00:00:00Z"})

	made := w.expect(t, http.StatusOK, "PUT", at, body, w.teacher)
	if made["created"] != true || docOf(t, made)["touched_at"] != nil {
		t.Fatalf("teacher start = %v, want created and no touched_at from the body", made)
	}
	again := w.expect(t, http.StatusOK, "PUT", at, aCopy(map[string]any{"drawn": 2}), w.teacher)
	if again["created"] != false || docOf(t, again)["drawn"] != float64(1) || docOf(t, again)["touched_at"] != nil {
		t.Fatalf("teacher repeat = %v, want the first document untouched", again)
	}
	byOwner := w.expect(t, http.StatusOK, "PUT", at, aCopy(map[string]any{"drawn": 3}), w.owner)
	if byOwner["created"] != false || docOf(t, byOwner)["touched_at"] != nil {
		t.Fatalf("owner repeat = %v", byOwner)
	}
	ownerFirst := w.expect(t, http.StatusOK, "PUT", w.copyAt("asg-1", w.learnerID)+"?create_only=true", aCopy(map[string]any{"drawn": 9}), w.owner)
	if ownerFirst["created"] != true {
		t.Fatalf("owner start = %v", ownerFirst)
	}

	w.expect(t, http.StatusNotFound, "PUT", at, body, w.elsewhere)
	w.expect(t, http.StatusNotFound, "PUT", at, body, w.unpermitted)
	w.expect(t, http.StatusNotFound, "PUT", at, body, w.learner)
	w.expect(t, http.StatusNotFound, "PUT", w.copyAt("asg-1", w.otherKidID)+"?create_only=true", body, w.teacher)
}

func TestDelivery_TheClassTeacherListsAndDropsOnlyUnsentCopies(t *testing.T) {
	w := newDeliveryWorld(t)
	w.assign(t, "asg-1", "ex-1", w.groupID, "group")
	w.expect(t, http.StatusOK, "PUT", w.copyAt("asg-1", w.learnerID)+"?create_only=true", aCopy(map[string]any{"opened_at": "2026-12-13T09:00:00Z"}), w.learner)
	w.expect(t, http.StatusOK, "PUT", w.copyAt("asg-1", w.sibling)+"?create_only=true", aCopy(map[string]any{"opened_at": "2026-12-13T08:00:00Z", "sent_at": "2026-12-13T10:00:00Z"}), w.teacher)

	listed, _ := w.expect(t, http.StatusOK, "GET", w.copiesOf("asg-1"), nil, w.teacher)["items"].([]any)
	if len(listed) != 2 {
		t.Fatalf("listed %v, want two copies", listed)
	}
	named := map[string]map[string]any{}
	for _, item := range listed {
		row, _ := item.(map[string]any)
		named[row["person_id"].(string)] = row
	}
	row := named[w.learnerID]
	if row["person_name"] != "Wren" || row["updated_at"] == "" || docOf(t, row)["opened_at"] != "2026-12-13T09:00:00Z" {
		t.Fatalf("the learner's row = %v", row)
	}
	w.expect(t, http.StatusOK, "GET", w.copiesOf("asg-1"), nil, w.colleague)
	w.expect(t, http.StatusOK, "GET", w.copiesOf("asg-1"), nil, w.owner)
	for who, cookie := range map[string]*http.Cookie{"another class's teacher": w.elsewhere, "a learner": w.learner, "an unpermitted tutor": w.unpermitted} {
		w.expect(t, http.StatusForbidden, "GET", w.copiesOf("asg-1"), nil, cookie)
		w.expect(t, http.StatusForbidden, "DELETE", w.copiesOf("asg-1")+"?unsent=true", nil, cookie)
		_ = who
	}
	w.expect(t, http.StatusNotFound, "GET", w.copiesOf("no-such"), nil, w.teacher)
	w.expect(t, http.StatusBadRequest, "DELETE", w.copiesOf("asg-1"), nil, w.teacher)

	dropped := w.expect(t, http.StatusOK, "DELETE", w.copiesOf("asg-1")+"?unsent=true", nil, w.teacher)
	if dropped["dropped"] != float64(1) {
		t.Fatalf("dropped = %v, want 1", dropped)
	}
	w.expect(t, http.StatusNotFound, "GET", w.copyAt("asg-1", w.learnerID), nil, w.learner)
	left, _ := w.expect(t, http.StatusOK, "GET", w.copiesOf("asg-1"), nil, w.teacher)["items"].([]any)
	if len(left) != 1 {
		t.Fatalf("after the drop %v, want only the sent copy", left)
	}
	again := w.expect(t, http.StatusOK, "DELETE", w.copiesOf("asg-1")+"?unsent=true", nil, w.owner)
	if again["dropped"] != float64(0) {
		t.Fatalf("second drop = %v, want 0", again)
	}
}

func TestDelivery_AnAssignmentToOneLearnerIsManagedByTheirTeacher(t *testing.T) {
	w := newDeliveryWorld(t)
	w.assign(t, "asg-1", "ex-1", w.learnerID, "learner")
	w.expect(t, http.StatusOK, "PUT", w.copyAt("asg-1", w.learnerID)+"?create_only=true", aCopy(map[string]any{"opened_at": "2026-12-13T09:00:00Z"}), w.learner)

	w.expect(t, http.StatusOK, "GET", w.copiesOf("asg-1"), nil, w.teacher)
	w.expect(t, http.StatusForbidden, "GET", w.copiesOf("asg-1"), nil, w.elsewhere)
}
