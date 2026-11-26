package http

import (
	"encoding/json"
	"net/http"
	"testing"
)

type countedTag struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Groups   *int   `json:"groups"`
	Rows     *int   `json:"rows"`
	Backlogs *int   `json:"backlogs"`
}

func (w reachWalk) countedTags(t *testing.T, as *http.Cookie) (int, map[string]countedTag) {
	t.Helper()
	rec := w.call(t, "GET", "/instances/"+w.instance+"/tags?counts=true", nil, as)
	var page struct {
		Items []countedTag `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &page)
	byName := map[string]countedTag{}
	for _, tag := range page.Items {
		byName[tag.Name] = tag
	}
	return rec.Code, byName
}

func countOf(n *int) int {
	if n == nil {
		return -1
	}
	return *n
}

func TestTheTagListCountsTheGroupsRowsAndBacklogsThatCarryEachTag(t *testing.T) {
	w := newReachWalk(t)
	w.seedTagged(t, "Emea one", "emea")
	w.seedTagged(t, "Emea two", "emea")
	w.groupCarrying(t, "EMEA", "emea")
	w.backlogCarrying(t, "Sprint 1", "emea")

	code, tags := w.countedTags(t, w.ownerInFirstGroup(t))
	if code != http.StatusOK {
		t.Fatalf("list tags with counts: %d, want 200", code)
	}
	emea := tags["emea"]
	if countOf(emea.Groups) != 1 || countOf(emea.Rows) != 2 || countOf(emea.Backlogs) != 1 {
		t.Errorf("emea counts groups %d, rows %d, backlogs %d, want 1, 2 and 1", countOf(emea.Groups), countOf(emea.Rows), countOf(emea.Backlogs))
	}
}

func TestTheTagListCountsAreWhatTheDeleteRefusalReports(t *testing.T) {
	w := newReachWalk(t)
	w.seedTagged(t, "Apac only", "apac")
	w.groupCarrying(t, "APAC", "apac")
	w.groupCarrying(t, "APAC north", "apac")
	w.backlogCarrying(t, "Apac sprint", "apac")
	w.backlogCarrying(t, "Apac later", "apac")

	_, tags := w.countedTags(t, w.ownerInFirstGroup(t))
	code, refusal := w.deleteTag(t, w.tagID(t, "apac"))
	if code != http.StatusConflict {
		t.Fatalf("delete of a carried tag: %d, want 409", code)
	}
	apac := tags["apac"]
	if countOf(apac.Groups) != refusal.Groups || countOf(apac.Rows) != refusal.Rows || countOf(apac.Backlogs) != refusal.Backlogs {
		t.Errorf("list counts groups %d, rows %d, backlogs %d; the refusal says %+v", countOf(apac.Groups), countOf(apac.Rows), countOf(apac.Backlogs), refusal)
	}
}

func TestATagNothingCarriesIsListedWithThreeZeros(t *testing.T) {
	w := newReachWalk(t)
	w.tagID(t, "spare")

	_, tags := w.countedTags(t, w.ownerInFirstGroup(t))
	spare, listed := tags["spare"]
	if !listed {
		t.Fatalf("spare is not listed: %v", tags)
	}
	if countOf(spare.Groups) != 0 || countOf(spare.Rows) != 0 || countOf(spare.Backlogs) != 0 {
		t.Errorf("spare counts groups %d, rows %d, backlogs %d, want three zeros", countOf(spare.Groups), countOf(spare.Rows), countOf(spare.Backlogs))
	}
}

func TestTheTagListWithoutCountsCarriesNoCount(t *testing.T) {
	w := newReachWalk(t)
	w.groupCarrying(t, "EMEA", "emea")

	rec := w.call(t, "GET", "/instances/"+w.instance+"/tags", nil, w.ownerInFirstGroup(t))
	var page struct {
		Items []map[string]any `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &page)
	for _, item := range page.Items {
		if _, counted := item["groups"]; counted {
			t.Errorf("a plain list carries counts: %v", item)
		}
	}
}

func TestACallerWhoMayNotListTagsIsNotToldTheCounts(t *testing.T) {
	w := newReachWalk(t)
	w.groupCarrying(t, "EMEA", "emea")
	member := w.callerIn(t, "member-1", "Coordinator", w.groupCarrying(t, "Members", "emea"))

	code, tags := w.countedTags(t, member)
	if code == http.StatusOK || len(tags) != 0 {
		t.Errorf("a member who may not list tags reads counts: %d %v, want a refusal", code, tags)
	}
}
