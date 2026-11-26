package http

import (
	"context"
	"net/http"
	"slices"
	"testing"

	mwanachamataskmanager "github.com/aosanya/mwanachama-backend-taskmanager"
)

type boardReachWalk struct {
	groupRoleWalk
	emea string
	apac string
}

func newBoardReachWalk(t *testing.T) boardReachWalk {
	t.Helper()
	w := newGroupRoleWalk(t)
	if rec := w.call(t, "PUT", w.tm("/backlog-owner-group"), map[string]any{"group_id": w.group(t, "Staff")}, w.owner); rec.Code != http.StatusNoContent {
		t.Fatalf("set owner group: %d %s", rec.Code, rec.Body.String())
	}
	return boardReachWalk{groupRoleWalk: w, emea: w.groupCarrying(t, "Emea", "emea"), apac: w.groupCarrying(t, "Apac", "apac")}
}

func (w boardReachWalk) manager(t *testing.T, subject string, groups ...string) *http.Cookie {
	t.Helper()
	as := w.callerIn(t, subject, "Manager", groups[0])
	for _, group := range groups[1:] {
		w.grantSeat(t, subject, group, w.roles["Manager"])
	}
	return as
}

func (w boardReachWalk) backlogMadeBy(t *testing.T, as *http.Cookie, name, group string) string {
	t.Helper()
	rec := w.call(t, "POST", w.tm("/backlogs"), map[string]any{"name": name, "steps": []string{"Open"}}, as)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create the backlog %s: %d %s", name, rec.Code, rec.Body.String())
	}
	id, _ := decodeObject(t, rec)["id"].(string)
	board, err := w.deps.Registry.TaskManager(context.Background(), w.instance)
	if err != nil {
		t.Fatalf("TaskManager: %v", err)
	}
	if _, err := board.GiveBacklogAccess(context.Background(), id, group, "move"); err != nil {
		t.Fatalf("give move on %s: %v", id, err)
	}
	return id
}

func (w boardReachWalk) issueMadeBy(t *testing.T, as *http.Cookie, backlog string) string {
	t.Helper()
	rec := w.call(t, "POST", w.tm("/tasks"), map[string]any{"title": "An issue in " + backlog, "backlog": backlog}, as)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create an issue: %d %s", rec.Code, rec.Body.String())
	}
	id, _ := decodeObject(t, rec)["id"].(string)
	rec = w.call(t, "POST", w.tm("/tasks/"+id+"/move-to-step"), map[string]any{"backlog": backlog, "step": "open"}, as)
	if rec.Code != http.StatusOK {
		t.Fatalf("place the issue in %s: %d %s", backlog, rec.Code, rec.Body.String())
	}
	return id
}

func (w boardReachWalk) readIssue(t *testing.T, as *http.Cookie, issue string) int {
	t.Helper()
	return w.call(t, "GET", w.tm("/tasks/"+issue), nil, as).Code
}

type sprints struct {
	emea, apac           string
	emeaMaker, apacMaker *http.Cookie
}

func (w boardReachWalk) twoSprints(t *testing.T) sprints {
	t.Helper()
	mia := w.manager(t, "mia", w.emea)
	ola := w.manager(t, "ola", w.apac)
	return sprints{emea: w.backlogMadeBy(t, mia, "Emea sprint", w.emea), apac: w.backlogMadeBy(t, ola, "Apac sprint", w.apac), emeaMaker: mia, apacMaker: ola}
}

func TestBoardReach_APersonInTwoGroupsReachesOnlyTheBacklogsOfTheAssumedGroup(t *testing.T) {
	w := newBoardReachWalk(t)
	sprint := w.twoSprints(t)
	dana := w.manager(t, "dana", w.emea, w.apac)

	w.assumeDirectly(t, dana, "dana", w.emea)
	if got := w.visibleBacklogs(t, dana); !slices.Equal(got, []string{sprint.emea}) {
		t.Errorf("dana acting as emea sees the backlogs %v, want only %s", got, sprint.emea)
	}
	w.assumeDirectly(t, dana, "dana", w.apac)
	if got := w.visibleBacklogs(t, dana); !slices.Equal(got, []string{sprint.apac}) {
		t.Errorf("dana acting as apac sees the backlogs %v, want only %s", got, sprint.apac)
	}
}

func TestBoardReach_APersonInTwoGroupsReadsOnlyTheIssuesOfTheAssumedGroup(t *testing.T) {
	w := newBoardReachWalk(t)
	sprint := w.twoSprints(t)
	emeaIssue := w.issueMadeBy(t, sprint.emeaMaker, sprint.emea)
	apacIssue := w.issueMadeBy(t, sprint.apacMaker, sprint.apac)
	dana := w.manager(t, "dana", w.emea, w.apac)

	w.assumeDirectly(t, dana, "dana", w.emea)
	if got := w.visibleIssues(t, dana); got != 1 {
		t.Errorf("dana acting as emea lists %d issues, want 1", got)
	}
	if code := w.readIssue(t, dana, emeaIssue); code != http.StatusOK {
		t.Errorf("dana acting as emea reads an emea issue: %d, want 200", code)
	}
	if code := w.readIssue(t, dana, apacIssue); code == http.StatusOK {
		t.Errorf("dana acting as emea reads an apac issue: %d, want a refusal", code)
	}
}

func TestBoardReach_ThePlatformOwnerHasNoPassAndReadsWhatTheAssumedGroupReads(t *testing.T) {
	w := newBoardReachWalk(t)
	sprint := w.twoSprints(t)
	w.grantSeat(t, "test-owner", w.emea, w.roles["Manager"])

	w.assumeDirectly(t, w.owner, "test-owner", w.emea)
	if got := w.visibleBacklogs(t, w.owner); !slices.Equal(got, []string{sprint.emea}) {
		t.Errorf("the owner acting as emea sees the backlogs %v, want only %s, as anyone in emea does", got, sprint.emea)
	}
}

func TestBoardReach_AGroupWithTheAllTagReachesEveryBacklogOwnerOrNot(t *testing.T) {
	w := newBoardReachWalk(t)
	sprint := w.twoSprints(t)
	admins := w.groupCarrying(t, "Admins", "all")
	w.grantSeat(t, "test-owner", admins, w.roles["Manager"])

	w.assumeDirectly(t, w.owner, "test-owner", admins)
	got := w.visibleBacklogs(t, w.owner)
	if !slices.Contains(got, sprint.emea) || !slices.Contains(got, sprint.apac) {
		t.Errorf("the owner acting as a group with the all tag sees %v, want both %s and %s", got, sprint.emea, sprint.apac)
	}
}

func TestBoardReach_APersonWithNoAssumedGroupReachesNoBacklogAndNoIssue(t *testing.T) {
	w := newBoardReachWalk(t)
	sprint := w.twoSprints(t)
	issue := w.issueMadeBy(t, sprint.emeaMaker, sprint.emea)
	w.grantSeat(t, "nina", w.emea, w.roles["Manager"])
	nina := w.loginWithoutAGroup(t, "nina")

	if code := w.list(t, nina); code == http.StatusOK {
		t.Errorf("with no assumed group: list %d, want a refusal", code)
	}
	if code := w.readIssue(t, nina, issue); code == http.StatusOK {
		t.Errorf("with no assumed group: read %d, want a refusal", code)
	}
}

func TestBoardReach_AKeyWithNoAssumedGroupReachesNothing(t *testing.T) {
	w := newBoardReachWalk(t)
	w = boardReachWalk{groupRoleWalk: w.groupRoleWalk.withKeys(t), emea: w.emea, apac: w.apac}
	w.twoSprints(t)
	dana := w.manager(t, "dana", w.emea, w.apac)
	token := w.keyOf(t, dana)

	if code := w.asKey(t, token, "GET", w.tm("/tasks"), "").Code; code == http.StatusOK {
		t.Errorf("a key with no assumed group lists tasks: %d, want a refusal", code)
	}
}

func TestBoardReach_TheHubsOwnJobsWithNoPersonStillReadEveryIssue(t *testing.T) {
	w := newBoardReachWalk(t)
	sprint := w.twoSprints(t)
	w.issueMadeBy(t, sprint.emeaMaker, sprint.emea)
	w.issueMadeBy(t, sprint.apacMaker, sprint.apac)

	board, err := w.deps.Registry.TaskManager(context.Background(), w.instance)
	if err != nil {
		t.Fatalf("TaskManager: %v", err)
	}
	tasks, err := board.ListTasks(context.Background(), mwanachamataskmanager.TaskFilter{})
	if err != nil {
		t.Fatalf("ListTasks with no person: %v", err)
	}
	if len(tasks) != 2 {
		t.Errorf("a job with no person lists %d issues, want 2", len(tasks))
	}
}
