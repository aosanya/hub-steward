package http

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	mwanachamataskmanager "github.com/aosanya/mwanachama-backend-taskmanager"
	taskmodels "github.com/aosanya/mwanachama-backend-taskmanager/models"

	"wakalaserver/internal/agencies"
)

type namedTagAnswer struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type backlogReachTagsAnswer struct {
	Tags    []namedTagAnswer `json:"tags"`
	Addable []namedTagAnswer `json:"addable"`
}

func (w backlogCleanupWalk) backlogTaggedWith(t *testing.T, name string, tags ...string) string {
	t.Helper()
	ids := []string{}
	for _, tag := range tags {
		ids = append(ids, w.tagID(t, tag))
	}
	w.board.UseGroupTags(mwanachamataskmanager.GroupTags(func(context.Context, string) ([]string, error) { return ids, nil }))
	made, err := w.board.CreateBacklogAs(context.Background(), "maker", name, []string{"Open"}, nil)
	w.board.UseGroupTags(agencies.AssumedGroupTags(w.deps.Registry, w.instance))
	if err != nil {
		t.Fatalf("CreateBacklogAs %s: %v", name, err)
	}
	return made.ID
}

func (w backlogCleanupWalk) reachTags(t *testing.T, backlogID string, as *http.Cookie) (int, backlogReachTagsAnswer) {
	t.Helper()
	rec := w.call(t, "GET", "/instances/"+w.instance+"/backlogs/"+backlogID+"/reach-tags", nil, as)
	var answer backlogReachTagsAnswer
	_ = json.Unmarshal(rec.Body.Bytes(), &answer)
	return rec.Code, answer
}

func tagNamesOf(tags []namedTagAnswer) []string {
	names := []string{}
	for _, tag := range tags {
		names = append(names, tag.Name)
	}
	return names
}

type reachTagsScene struct {
	backlog          string
	editors, viewers string
}

func (w backlogCleanupWalk) reachTagsScene(t *testing.T) reachTagsScene {
	t.Helper()
	owners := w.groupCarrying(t, "Product owner")
	if err := w.board.SetBacklogOwnerGroup(context.Background(), owners); err != nil {
		t.Fatalf("SetBacklogOwnerGroup: %v", err)
	}
	scene := reachTagsScene{
		backlog: w.backlogTaggedWith(t, "Emea sprint", "emea"),
		editors: w.groupCarrying(t, "EMEA editors", "emea", "apac"),
		viewers: w.groupCarrying(t, "EMEA viewers", "emea", "apac"),
	}
	w.grant(t, scene.backlog, scene.editors, "edit")
	w.grant(t, scene.backlog, scene.viewers, "see")
	return scene
}

func TestABacklogsReachTagsAreNamedAndAnEditorIsOfferedTheAssumedGroupsOtherTags(t *testing.T) {
	w := newBacklogCleanupWalk(t)
	scene := w.reachTagsScene(t)
	editor := w.callerIn(t, "editor-1", "Coordinator", scene.editors)

	code, answer := w.reachTags(t, scene.backlog, editor)
	if code != http.StatusOK {
		t.Fatalf("reach tags: %d, want 200", code)
	}
	if got := tagNamesOf(answer.Tags); !sameTags(got, "emea") {
		t.Errorf("tags %v, want emea by name", got)
	}
	if got := tagNamesOf(answer.Addable); !sameTags(got, "apac") {
		t.Errorf("addable %v, want apac, the assumed group's tag the backlog does not carry", got)
	}
}

func TestAPersonWithoutCanEditReadsTheReachTagsButIsOfferedNone(t *testing.T) {
	w := newBacklogCleanupWalk(t)
	scene := w.reachTagsScene(t)
	viewer := w.callerIn(t, "viewer-1", "Coordinator", scene.viewers)

	code, answer := w.reachTags(t, scene.backlog, viewer)
	if code != http.StatusOK {
		t.Fatalf("reach tags: %d, want 200", code)
	}
	if got := tagNamesOf(answer.Tags); !sameTags(got, "emea") {
		t.Errorf("tags %v, want emea", got)
	}
	if len(answer.Addable) != 0 {
		t.Errorf("addable %v for a person with Can see, want none", tagNamesOf(answer.Addable))
	}
}

func TestAPersonWhoDoesNotSeeTheBacklogReadsNoReachTags(t *testing.T) {
	w := newBacklogCleanupWalk(t)
	scene := w.reachTagsScene(t)
	stranger := w.callerIn(t, "stranger-1", "Coordinator", w.groupCarrying(t, "APAC", "apac"))

	if code, answer := w.reachTags(t, scene.backlog, stranger); code != http.StatusNotFound {
		t.Errorf("reach tags for a person who does not see the backlog: %d %+v, want 404", code, answer)
	}
}

func TestASmartBacklogOffersNoReachTagToAdd(t *testing.T) {
	w := newBacklogCleanupWalk(t)
	scene := w.reachTagsScene(t)
	smart, err := w.board.CreateBacklogWithRules(context.Background(), "Sprint view", nil, &mwanachamataskmanager.BacklogRules{
		Match: "all", Rules: []taskmodels.BacklogRule{{Field: "tag", Operator: "has", Value: "sprint 1"}},
	})
	if err != nil {
		t.Fatalf("CreateBacklogWithRules: %v", err)
	}
	w.grant(t, smart.ID, scene.editors, "edit")
	editor := w.callerIn(t, "editor-1", "Coordinator", scene.editors)

	code, answer := w.reachTags(t, smart.ID, editor)
	if code != http.StatusOK || len(answer.Tags) != 0 || len(answer.Addable) != 0 {
		t.Errorf("smart backlog: %d %+v, want 200 with no tags and nothing to add", code, answer)
	}
}
