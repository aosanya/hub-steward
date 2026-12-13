package http

import (
	"net/http"
	"sync"
	"testing"
)

func (w deliveryWorld) assignClosed(t *testing.T, slug, recipient string) {
	t.Helper()
	w.expect(t, http.StatusOK, "PUT", w.entry("assignments", slug), map[string]any{
		"name": "Sums", "doc": map[string]any{"design": "ex-1", "recipient": recipient, "kind": "group", "title": "Sums", "closed_at": "2026-12-13T12:00:00Z"},
	}, w.teacher)
}

func (w deliveryWorld) shelfOf(t *testing.T, as *http.Cookie) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	items, _ := w.expect(t, http.StatusOK, "GET", "/instances/"+w.instance+"/catalogues/assignments/entries", nil, as)["items"].([]any)
	for _, item := range items {
		slug, _ := item.(map[string]any)["slug"].(string)
		out[slug] = true
	}
	return out
}

func TestShelf_ALearnerListsOnlyWhatIsAimedAtThemAndNothingElse(t *testing.T) {
	w := newDeliveryWorld(t)
	w.assign(t, "asg-1", "ex-1", w.groupID, "group")
	w.assign(t, "asg-2", "ex-2", w.otherGroup, "group")
	w.assign(t, "asg-3", "ex-3", w.learnerID, "learner")
	w.assign(t, "asg-4", "ex-4", w.sibling, "learner")

	if got := w.shelfOf(t, w.learner); len(got) != 2 || !got["asg-1"] || !got["asg-3"] {
		t.Fatalf("the learner's shelf = %v, want asg-1 and asg-3", got)
	}
	if got := w.shelfOf(t, w.otherKid); len(got) != 1 || !got["asg-2"] {
		t.Fatalf("the other learner's shelf = %v, want asg-2", got)
	}
	if got := w.shelfOf(t, w.teacher); len(got) != 4 {
		t.Fatalf("the teacher's list = %v, want all four", got)
	}
	w.expect(t, http.StatusNotFound, "GET", "/instances/"+w.instance+"/catalogues/exercises/entries", nil, w.learner)
	w.expect(t, http.StatusNotFound, "GET", "/instances/"+w.instance+"/catalogues/copies/entries", nil, w.learner)
}

func aSentCopy(extra map[string]any) map[string]any {
	doc := map[string]any{"opened_at": "2026-12-13T09:00:00Z", "sent_at": "2026-12-13T10:00:00Z", "pages": []any{map[string]any{"index": 0, "file_id": "f1"}}}
	for k, v := range extra {
		doc[k] = v
	}
	return aCopy(doc)
}

var theMarks = map[string]any{"0": map[string]any{"mark": true, "comment": "well done"}}

func TestMarks_ALearnerDoesNotSeeMarksUntilMarkingIsDone(t *testing.T) {
	w := newDeliveryWorld(t)
	w.assign(t, "asg-1", "ex-1", w.groupID, "group")
	at := w.copyAt("asg-1", w.learnerID)
	w.expect(t, http.StatusOK, "PUT", at+"?create_only=true", aSentCopy(nil), w.learner)
	w.expect(t, http.StatusOK, "PUT", at, aSentCopy(map[string]any{"marks": theMarks}), w.teacher)

	if _, shown := docOf(t, w.expect(t, http.StatusOK, "GET", at, nil, w.learner))["marks"]; shown {
		t.Fatal("the learner sees marks before marked_at")
	}
	if _, shown := docOf(t, w.expect(t, http.StatusOK, "GET", at, nil, w.teacher))["marks"]; !shown {
		t.Fatal("the teacher does not see the marks they wrote")
	}
	w.expect(t, http.StatusOK, "PUT", at, aSentCopy(map[string]any{"marks": theMarks, "marked_at": "2026-12-13T11:00:00Z"}), w.teacher)
	if _, shown := docOf(t, w.expect(t, http.StatusOK, "GET", at, nil, w.learner))["marks"]; !shown {
		t.Fatal("the learner does not see the marks after marked_at")
	}
}

func TestMarks_MarksOfAnEarlierSendShowOnlyOnceThatSendWasMarked(t *testing.T) {
	w := newDeliveryWorld(t)
	w.assign(t, "asg-1", "ex-1", w.groupID, "group")
	at := w.copyAt("asg-1", w.learnerID)
	w.expect(t, http.StatusOK, "PUT", at+"?create_only=true", aSentCopy(nil), w.learner)
	w.expect(t, http.StatusOK, "PUT", at, aSentCopy(map[string]any{"marks": theMarks, "marked_at": "2026-12-13T11:00:00Z"}), w.teacher)
	again := aCopy(map[string]any{"sends": []any{
		map[string]any{"id": "s1", "marks": theMarks, "marked_at": "2026-12-13T11:00:00Z"},
		map[string]any{"id": "s2"},
	}})
	w.expect(t, http.StatusOK, "PUT", at, again, w.learner)
	w.expect(t, http.StatusOK, "PUT", at, aCopy(map[string]any{"marks": map[string]any{"0": map[string]any{"mark": false}}}), w.teacher)

	shown := docOf(t, w.expect(t, http.StatusOK, "GET", at, nil, w.learner))
	sends, _ := shown["sends"].([]any)
	if len(sends) != 2 || sends[0].(map[string]any)["marks"] == nil {
		t.Fatalf("the learner sees %v, want the marked send's marks", shown)
	}
	if shown["marks"] != nil {
		t.Fatalf("the learner sees the unfinished marks of the second send: %v", shown["marks"])
	}
}

func TestMarks_ATeacherWritesOnlyMarksOnAnExistingCopyAndALearnerNeverDoes(t *testing.T) {
	w := newDeliveryWorld(t)
	w.assign(t, "asg-1", "ex-1", w.groupID, "group")
	at := w.copyAt("asg-1", w.learnerID)
	w.expect(t, http.StatusNotFound, "PUT", at, aSentCopy(map[string]any{"marks": theMarks}), w.teacher)
	w.expect(t, http.StatusOK, "PUT", at+"?create_only=true", aSentCopy(nil), w.learner)

	marked := docOf(t, w.expect(t, http.StatusOK, "PUT", at, aCopy(map[string]any{
		"opened_at": "2030-01-01T00:00:00Z", "sent_at": "2026-12-13T08:00:00Z", "pages": []any{}, "marks": theMarks, "marked_at": "2026-12-13T11:00:00Z",
	}), w.teacher))
	if marked["opened_at"] != "2026-12-13T09:00:00Z" || marked["sent_at"] != "2026-12-13T10:00:00Z" {
		t.Fatalf("the teacher's write changed %v", marked)
	}
	if pages, _ := marked["pages"].([]any); len(pages) != 1 {
		t.Fatalf("the teacher's write replaced the pages: %v", marked["pages"])
	}
	if marked["marked_at"] != "2026-12-13T11:00:00Z" || marked["marks"] == nil {
		t.Fatalf("the teacher's marks are missing: %v", marked)
	}

	w.expect(t, http.StatusNotFound, "PUT", at, aCopy(map[string]any{"marks": theMarks}), w.elsewhere)
	w.expect(t, http.StatusNotFound, "PUT", at, aCopy(map[string]any{"marks": theMarks}), w.unpermitted)
}

func TestMarks_ALearnerCannotForgeOrLoseMarks(t *testing.T) {
	w := newDeliveryWorld(t)
	w.assign(t, "asg-1", "ex-1", w.groupID, "group")
	at := w.copyAt("asg-1", w.learnerID)
	w.expect(t, http.StatusOK, "PUT", at+"?create_only=true", aSentCopy(nil), w.learner)

	forged := docOf(t, w.expect(t, http.StatusOK, "PUT", at, aSentCopy(map[string]any{"marks": theMarks, "marked_at": "2026-12-13T11:00:00Z"}), w.learner))
	if forged["marks"] != nil || forged["marked_at"] != nil {
		t.Fatalf("a learner wrote marks: %v", forged)
	}

	w.expect(t, http.StatusOK, "PUT", at, aSentCopy(map[string]any{"marks": theMarks, "marked_at": "2026-12-13T11:00:00Z"}), w.teacher)
	resend := aSentCopy(map[string]any{"sends": []any{map[string]any{"id": "s1", "marks": theMarks, "marked_at": "2026-12-13T11:00:00Z"}, map[string]any{"id": "s2", "marks": map[string]any{"0": map[string]any{"mark": true}}}}})
	delete(resend["doc"].(map[string]any), "marks")
	delete(resend["doc"].(map[string]any), "marked_at")
	resent := docOf(t, w.expect(t, http.StatusOK, "PUT", at, resend, w.learner))
	sends, _ := resent["sends"].([]any)
	if len(sends) != 2 || sends[0].(map[string]any)["marks"] == nil {
		t.Fatalf("a resend lost the earlier marks: %v", resent)
	}
	if sends[1].(map[string]any)["marks"] != nil {
		t.Fatalf("a resend kept marks the teacher never wrote: %v", sends[1])
	}

	lost := docOf(t, w.expect(t, http.StatusOK, "PUT", at, aSentCopy(nil), w.learner))
	kept, _ := lost["sends"].([]any)
	if lost["marks"] == nil && (len(kept) == 0 || kept[0].(map[string]any)["marks"] == nil) {
		t.Fatalf("a learner's write dropped every mark: %v", lost)
	}
}

func TestClosed_AClosedAssignmentTakesNoSendAndStillAllowsReadsAndDroppingUnsent(t *testing.T) {
	w := newDeliveryWorld(t)
	w.assign(t, "asg-1", "ex-1", w.groupID, "group")
	at := w.copyAt("asg-1", w.learnerID)
	w.expect(t, http.StatusOK, "PUT", at+"?create_only=true", aCopy(map[string]any{"opened_at": "2026-12-13T09:00:00Z"}), w.learner)
	w.assignClosed(t, "asg-1", w.groupID)

	w.expect(t, http.StatusConflict, "PUT", at, aSentCopy(nil), w.learner)
	w.expect(t, http.StatusConflict, "PUT", at, aCopy(map[string]any{"sends": []any{map[string]any{"id": "s1"}}}), w.learner)
	w.expect(t, http.StatusOK, "PUT", at, aCopy(map[string]any{"drawn": 2}), w.learner)
	w.expect(t, http.StatusOK, "GET", at, nil, w.learner)
	w.expect(t, http.StatusOK, "GET", w.entry("assignments", "asg-1"), nil, w.learner)
	w.expect(t, http.StatusConflict, "PUT", w.copyAt("asg-1", w.sibling)+"?create_only=true", aCopy(map[string]any{"opened_at": "2026-12-13T09:00:00Z"}), w.teacher)
	dropped := w.expect(t, http.StatusOK, "DELETE", w.copiesOf("asg-1")+"?unsent=true", nil, w.teacher)
	if dropped["dropped"] != float64(1) {
		t.Fatalf("dropped = %v, want 1", dropped)
	}
}

func TestFirstWins_TwoStartsAtTheSameTimeLeaveOneWinner(t *testing.T) {
	w := newDeliveryWorld(t)
	w.assign(t, "asg-1", "ex-1", w.groupID, "group")
	at := w.copyAt("asg-1", w.learnerID) + "?create_only=true"
	var wait sync.WaitGroup
	made := make([]bool, 8)
	for i := range made {
		wait.Add(1)
		go func() {
			defer wait.Done()
			rec := w.call(t, "PUT", at, aCopy(map[string]any{"drawn": i}), w.learner)
			made[i] = rec.Code == http.StatusOK && decodeObject(t, rec)["created"] == true
		}()
	}
	wait.Wait()
	winners := 0
	for _, won := range made {
		if won {
			winners++
		}
	}
	if winners != 1 {
		t.Fatalf("%d starts won, want exactly one", winners)
	}
}
