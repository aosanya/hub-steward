package http

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/aosanya/mwanachama-backend-shared/spec"
	mwanachamataskmanager "github.com/aosanya/mwanachama-backend-taskmanager"
	taskmodels "github.com/aosanya/mwanachama-backend-taskmanager/models"

	"wakalaserver/internal/agencies"
)

type backlogTagPlanAnswer struct {
	BacklogID string   `json:"backlog_id"`
	Name      string   `json:"name"`
	Holders   []string `json:"holders"`
	Before    []string `json:"tags_before"`
	Added     []string `json:"tags_added"`
}

type backlogTagCleanupAnswer struct {
	Applied  bool                   `json:"applied"`
	Backlogs []backlogTagPlanAnswer `json:"backlogs"`
	Untagged []string               `json:"untagged"`
	Backup   []json.RawMessage      `json:"backup"`
}

type backlogCleanupWalk struct {
	stepRunWalk
	board mwanachamataskmanager.TaskManager
	ids   map[string]string
}

func newBacklogCleanupWalk(t *testing.T) backlogCleanupWalk {
	t.Helper()
	w := backlogCleanupWalk{stepRunWalk: referral(t), ids: map[string]string{}}
	board, err := w.deps.Registry.TaskManager(context.Background(), w.instance)
	if err != nil {
		t.Fatalf("TaskManager: %v", err)
	}
	w.board = board
	return w
}

func (w backlogCleanupWalk) untaggedBacklog(t *testing.T, name string) string {
	t.Helper()
	made, err := w.board.CreateBacklog(context.Background(), name, []string{"Open", "Done"})
	if err != nil {
		t.Fatalf("CreateBacklog %s: %v", name, err)
	}
	w.ids[name] = made.ID
	return made.ID
}

func (w backlogCleanupWalk) grant(t *testing.T, backlogID, groupID, level string) {
	t.Helper()
	if level == "see" {
		w.storedSeeGrant(t, backlogID, groupID)
		return
	}
	if _, err := w.board.GiveBacklogAccess(context.Background(), backlogID, groupID, level); err != nil {
		t.Fatalf("GiveBacklogAccess: %v", err)
	}
}

func (w backlogCleanupWalk) storedSeeGrant(t *testing.T, backlogID, groupID string) {
	t.Helper()
	ctx := context.Background()
	inst, err := w.deps.Registry.GetInstance(ctx, w.instance)
	if err != nil {
		t.Fatalf("GetInstance: %v", err)
	}
	s, err := mwanachamataskmanager.SpecForMount(inst.TableSlug, agencies.MountBoard)
	if err != nil {
		t.Fatalf("SpecForMount: %v", err)
	}
	effective, err := spec.ResolveStored(w.db, s, "backlog_access")
	if err != nil {
		t.Fatalf("ResolveStored: %v", err)
	}
	raw, _ := json.Marshal(effective.Value)
	var grants []map[string]string
	_ = json.Unmarshal(raw, &grants)
	grants = append(grants, map[string]string{"backlog_id": backlogID, "group_id": groupID, "level": "see"})
	if _, err := spec.StoreOverride(w.db, s, "backlog_access", grants, "taskmanager", time.Now().UTC().Format(time.RFC3339)); err != nil {
		t.Fatalf("store a see grant as a hub before reach tags kept it: %v", err)
	}
}

func (w backlogCleanupWalk) tagsOf(t *testing.T, backlogID string) []string {
	t.Helper()
	listed, err := w.board.ListBacklogs(context.Background())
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

func (w backlogCleanupWalk) cleanup(t *testing.T, method string, as *http.Cookie) (int, backlogTagCleanupAnswer) {
	t.Helper()
	rec := w.call(t, method, "/instances/"+w.instance+"/backlog-tag-cleanup", nil, as)
	var answer backlogTagCleanupAnswer
	_ = json.Unmarshal(rec.Body.Bytes(), &answer)
	return rec.Code, answer
}

func planOf(answer backlogTagCleanupAnswer, backlogID string) (backlogTagPlanAnswer, bool) {
	for _, p := range answer.Backlogs {
		if p.BacklogID == backlogID {
			return p, true
		}
	}
	return backlogTagPlanAnswer{}, false
}

type threeBacklogs struct {
	emeaOnly, emeaAndApac, nobody string
	emea, apac                    string
	owners                        string
}

func (w backlogCleanupWalk) seedThreeBacklogs(t *testing.T) threeBacklogs {
	t.Helper()
	owners := w.groupCarrying(t, "Product owner")
	if err := w.board.SetBacklogOwnerGroup(context.Background(), owners); err != nil {
		t.Fatalf("SetBacklogOwnerGroup: %v", err)
	}
	emeaGroup := w.groupCarrying(t, "EMEA", "emea")
	apacGroup := w.groupCarrying(t, "APAC", "apac", "emea")
	seeded := threeBacklogs{
		emeaOnly:    w.untaggedBacklog(t, "Emea sprint"),
		emeaAndApac: w.untaggedBacklog(t, "Shared sprint"),
		nobody:      w.untaggedBacklog(t, "Nobody's sprint"),
		emea:        w.tagID(t, "emea"),
		apac:        w.tagID(t, "apac"),
		owners:      owners,
	}
	w.grant(t, seeded.emeaOnly, emeaGroup, "move")
	w.grant(t, seeded.emeaAndApac, apacGroup, "edit")
	w.grant(t, seeded.emeaAndApac, emeaGroup, "see")
	return seeded
}

func TestTheBacklogTagDryRunListsTheTagsOfTheHoldersAndChangesNothing(t *testing.T) {
	w := newBacklogCleanupWalk(t)
	seeded := w.seedThreeBacklogs(t)

	code, answer := w.cleanup(t, "GET", w.owner)
	if code != http.StatusOK {
		t.Fatalf("dry run: %d, want 200", code)
	}
	if answer.Applied {
		t.Error("a dry run says applied")
	}
	emeaOnly, ok := planOf(answer, seeded.emeaOnly)
	if !ok || !sameTags(emeaOnly.Added, seeded.emea) {
		t.Errorf("Emea sprint plan %+v, want emea added", emeaOnly)
	}
	shared, ok := planOf(answer, seeded.emeaAndApac)
	if !ok || !sameTags(shared.Added, seeded.emea, seeded.apac) || len(shared.Holders) != 3 {
		t.Errorf("Shared sprint plan %+v, want emea and apac added from the owner group and two holders", shared)
	}
	if !slices.Contains(answer.Untagged, seeded.nobody) {
		t.Errorf("untagged %v, want Nobody's sprint listed", answer.Untagged)
	}
	for _, id := range []string{seeded.emeaOnly, seeded.emeaAndApac, seeded.nobody} {
		if tags := w.tagsOf(t, id); len(tags) != 0 {
			t.Errorf("backlog %s carries %v after a dry run, want none", id, tags)
		}
	}
	if len(answer.Backup) != 0 {
		t.Errorf("a dry run took a backup of %d backlogs, want none", len(answer.Backup))
	}
}

func TestTheBacklogTagApplyTagsTheHeldBacklogsAndLeavesTheUnheldOneUntagged(t *testing.T) {
	w := newBacklogCleanupWalk(t)
	seeded := w.seedThreeBacklogs(t)

	code, answer := w.cleanup(t, "POST", w.owner)
	if code != http.StatusOK || !answer.Applied {
		t.Fatalf("apply: %d applied %v, want 200 and applied", code, answer.Applied)
	}
	if got := w.tagsOf(t, seeded.emeaOnly); !sameTags(got, seeded.emea) {
		t.Errorf("Emea sprint carries %v, want emea", got)
	}
	if got := w.tagsOf(t, seeded.emeaAndApac); !sameTags(got, seeded.emea, seeded.apac) {
		t.Errorf("Shared sprint carries %v, want emea and apac", got)
	}
	if got := w.tagsOf(t, seeded.nobody); len(got) != 0 {
		t.Errorf("Nobody's sprint carries %v, want none", got)
	}
	if !slices.Contains(answer.Untagged, seeded.nobody) {
		t.Errorf("untagged %v, want Nobody's sprint reported", answer.Untagged)
	}
	if len(answer.Backup) == 0 {
		t.Error("the apply took no backup of the backlogs before writing")
	}
}

func TestASecondBacklogTagApplyChangesNothing(t *testing.T) {
	w := newBacklogCleanupWalk(t)
	seeded := w.seedThreeBacklogs(t)
	if code, _ := w.cleanup(t, "POST", w.owner); code != http.StatusOK {
		t.Fatalf("first apply: %d", code)
	}

	code, answer := w.cleanup(t, "POST", w.owner)
	if code != http.StatusOK {
		t.Fatalf("second apply: %d", code)
	}
	for _, p := range answer.Backlogs {
		if len(p.Added) != 0 {
			t.Errorf("second apply adds %v to %s, want nothing", p.Added, p.Name)
		}
	}
	if got := w.tagsOf(t, seeded.emeaAndApac); !sameTags(got, seeded.emea, seeded.apac) {
		t.Errorf("Shared sprint carries %v after a second apply, want emea and apac", got)
	}
}

func TestTheBacklogTagCleanupGivesTheOwnerGroupsTagsToEveryBacklogItHolds(t *testing.T) {
	w := newBacklogCleanupWalk(t)
	seeded := w.seedThreeBacklogs(t)
	if err := w.tagStore(t).GiveGroupTag(context.Background(), w.instance, seeded.owners, w.tagID(t, "owners")); err != nil {
		t.Fatalf("GiveGroupTag owners: %v", err)
	}

	if code, _ := w.cleanup(t, "POST", w.owner); code != http.StatusOK {
		t.Fatalf("apply: %d", code)
	}
	if got := w.tagsOf(t, seeded.nobody); !sameTags(got, w.tagID(t, "owners")) {
		t.Errorf("Nobody's sprint carries %v, want the owner group's tag", got)
	}
}

func TestTheBacklogTagCleanupLeavesASmartBacklogOut(t *testing.T) {
	w := newBacklogCleanupWalk(t)
	seeded := w.seedThreeBacklogs(t)
	smart, err := w.board.CreateBacklogWithRules(context.Background(), "Sprint view", nil, &mwanachamataskmanager.BacklogRules{
		Match: "all", Rules: []taskmodels.BacklogRule{{Field: "tag", Operator: "has", Value: "sprint 1"}},
	})
	if err != nil {
		t.Fatalf("CreateBacklogWithRules: %v", err)
	}
	w.grant(t, smart.ID, w.groupCarrying(t, "Viewers", "emea"), "see")

	code, answer := w.cleanup(t, "POST", w.owner)
	if code != http.StatusOK {
		t.Fatalf("apply: %d", code)
	}
	if _, listed := planOf(answer, smart.ID); listed {
		t.Error("a smart backlog is in the plan, want it left out")
	}
	if got := w.tagsOf(t, smart.ID); len(got) != 0 {
		t.Errorf("the smart backlog carries %v, want none", got)
	}
	if got := w.tagsOf(t, seeded.emeaOnly); !sameTags(got, seeded.emea) {
		t.Errorf("Emea sprint carries %v, want emea", got)
	}
}

func TestOnlyTheOwnerRunsTheBacklogTagCleanup(t *testing.T) {
	w := newBacklogCleanupWalk(t)
	seeded := w.seedThreeBacklogs(t)
	member := w.callerIn(t, "member-1", "Coordinator", w.groupCarrying(t, "Members", "emea"))

	for _, method := range []string{"GET", "POST"} {
		if code, _ := w.cleanup(t, method, member); code == http.StatusOK {
			t.Errorf("%s by a member: 200, want a refusal", method)
		}
	}
	if got := w.tagsOf(t, seeded.emeaOnly); len(got) != 0 {
		t.Errorf("Emea sprint carries %v after a refused apply, want none", got)
	}
}
