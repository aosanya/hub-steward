package http

import (
	"net/http"
	"strings"
	"testing"
)

func TestGuardianRoutes_AGuardianListsTheChildAndAStrangerIsNotFound(t *testing.T) {
	w := newMarksWorld(t)
	guardian := w.guardianOf(t, w.memberID, true)
	base := "/instances/" + w.instance + "/children"

	listed := w.call(t, "GET", base, nil, guardian)
	if listed.Code != http.StatusOK || !strings.Contains(listed.Body.String(), w.memberID) {
		t.Fatalf("the guardian lists the children: %d %s", listed.Code, listed.Body.String())
	}
	if code := w.call(t, "GET", base+"/"+w.memberID+"/forms", nil, w.elsewhere).Code; code != http.StatusNotFound {
		t.Fatalf("a stranger lists the child's pages: %d, want 404", code)
	}
	work := map[string]any{"answers": []map[string]any{{"question_id": w.criteria[0], "file_ids": []string{"not-a-picture"}}}}
	if rec := w.call(t, "POST", base+"/"+w.memberID+"/forms/"+w.formID+"/work", work, guardian); rec.Code != http.StatusNotFound {
		t.Fatalf("the guardian names a picture that is not theirs: %d %s, want 404", rec.Code, rec.Body.String())
	}
}
