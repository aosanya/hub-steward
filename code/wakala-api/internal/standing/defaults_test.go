package standing

import "testing"

func defaultsHeld() *heldRecords {
	return &heldRecords{settings: map[string]string{
		"default_passmark_percent": "50",
		"default_concept_totals":   `{"skill-1":2,"skill-2":3}`,
	}}
}

func workOn(id string, concepts ...string) Work {
	w := work(id, []string{"g-1", "g-2"}, true, true, true)
	for i := range w.Questions {
		w.Questions[i].ConceptIDs = concepts
	}
	return w
}

func TestCount_TheAgencyDefaultsCountUntilAMentorSetsTheGroupsOwn(t *testing.T) {
	b := NewBook(defaultsHeld())
	count(t, b, workOn("w-1", "skill-1", "skill-2", "skill-3"))
	all, err := b.StandingsOf(t.Context(), "m-1")
	if err != nil || len(all) != 2 {
		t.Fatalf("only the listed concepts count: %+v %v", all, err)
	}
	for i, total := range []int{2, 3} {
		first := all[i].Rounds[0]
		if all[i].Level != 2 || first.GroupID != "g-1" || first.Total != total || first.Percent != 50 {
			t.Fatalf("under the defaults: %+v", all[i])
		}
	}
	setBar(t, b, "g-2", 7, 100)
	count(t, b, workOn("w-2", "skill-1"))
	all, err = b.StandingsOf(t.Context(), "m-1")
	if err != nil {
		t.Fatalf("standings: %v", err)
	}
	last := all[0].Rounds[len(all[0].Rounds)-1]
	if last.GroupID != "g-2" || last.Answered != 3 || last.ClosedAt != "" {
		t.Fatalf("a mentor's setting wins: %+v", all[0])
	}
}

func TestCount_AnUnlistedConceptTakesTheDefaultRound(t *testing.T) {
	held := defaultsHeld()
	held.settings["default_round_total"] = "3"
	b := NewBook(held)
	count(t, b, workOn("w-1", "skill-1", "skill-added"))
	all, err := b.StandingsOf(t.Context(), "m-1")
	if err != nil || len(all) != 2 {
		t.Fatalf("a listed and an unlisted concept count: %+v %v", all, err)
	}
	totals := map[string]int{}
	for _, s := range all {
		totals[s.ConceptID] = s.Rounds[0].Total
	}
	if totals["skill-1"] != 2 || totals["skill-added"] != 3 {
		t.Fatalf("totals are %v, want the listed 2 and the default 3", totals)
	}
}

func TestCount_TheDefaultRoundNeedsNoList(t *testing.T) {
	b := NewBook(&heldRecords{settings: map[string]string{"default_passmark_percent": "50", "default_round_total": "3"}})
	count(t, b, workOn("w-1", "skill-added"))
	all, err := b.StandingsOf(t.Context(), "m-1")
	if err != nil || len(all) != 1 || all[0].Rounds[0].Total != 3 {
		t.Fatalf("the default round alone counts: %+v %v", all, err)
	}
}
