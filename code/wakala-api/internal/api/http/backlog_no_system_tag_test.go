package http

import (
	"context"
	"net/http"
	"slices"
	"testing"

	taskmodels "github.com/aosanya/mwanachama-backend-taskmanager/models"
)

func (w boardReachWalk) tagsOfBacklog(t *testing.T, backlogID string) []string {
	t.Helper()
	board, err := w.deps.Registry.TaskManager(context.Background(), w.instance)
	if err != nil {
		t.Fatalf("TaskManager: %v", err)
	}
	listed, err := board.ListBacklogs(context.Background())
	if err != nil {
		t.Fatalf("ListBacklogs: %v", err)
	}
	for _, b := range listed.Items {
		if b.ID == backlogID {
			return b.Tags
		}
	}
	t.Fatalf("backlog %s not listed", backlogID)
	return nil
}

func carriesSystemTag(tags []string, systemTagID string) bool {
	return slices.Contains(tags, taskmodels.AllTag) || slices.Contains(tags, systemTagID)
}

func TestANewBacklogTakesTheCreatorGroupsOwnTagsButNeverAll(t *testing.T) {
	w := newBoardReachWalk(t)
	w.reachingEveryRow(t, w.emea)
	maker := w.manager(t, "mia", w.emea)

	backlog := w.backlogMadeBy(t, maker, "Emea sprint", w.emea)

	got := w.tagsOfBacklog(t, backlog)
	if carriesSystemTag(got, w.systemTag(t)) {
		t.Errorf("a new backlog carries %v, want the creator group's own tags without all", got)
	}
	if !sameTags(got, w.tagID(t, "emea")) {
		t.Errorf("a new backlog carries %v, want only emea", got)
	}
	if !slices.Contains(w.visibleBacklogs(t, maker), backlog) {
		t.Error("the creator no longer sees the backlog she made")
	}
}

func TestTheBacklogTagCleanupNeverGivesTheSystemTag(t *testing.T) {
	w := newBacklogCleanupWalk(t)
	seeded := w.seedThreeBacklogs(t)
	w.reachingEveryRow(t, seeded.owners)
	system := w.systemTag(t)

	code, dry := w.cleanup(t, "GET", w.owner)
	if code != http.StatusOK {
		t.Fatalf("dry run: %d", code)
	}
	for _, p := range dry.Backlogs {
		if carriesSystemTag(p.Added, system) {
			t.Errorf("dry run adds %v to %s, want the system tag left out", p.Added, p.Name)
		}
	}

	code, applied := w.cleanup(t, "POST", w.owner)
	if code != http.StatusOK || !applied.Applied {
		t.Fatalf("apply: %d applied %v", code, applied.Applied)
	}
	for _, id := range []string{seeded.emeaOnly, seeded.emeaAndApac, seeded.nobody} {
		if got := w.tagsOf(t, id); carriesSystemTag(got, system) {
			t.Errorf("backlog %s carries %v after the apply, want no system tag", id, got)
		}
	}
	if got := w.tagsOf(t, seeded.emeaAndApac); !sameTags(got, seeded.emea, seeded.apac) {
		t.Errorf("Shared sprint carries %v, want emea and apac", got)
	}
}
