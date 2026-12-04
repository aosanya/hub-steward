package http

import (
	"context"
	"net/http"
	"slices"
	"strings"
)

const memberPageSize = 200

type setTarget struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Name string `json:"name"`
}

func readSetTargets(w http.ResponseWriter, r *http.Request, k setDesk) {
	items, err := k.targets(r.Context())
	if err != nil {
		writeSetPageErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (k setDesk) targets(ctx context.Context) ([]setTarget, error) {
	groups, err := k.directory.ListGroups(ctx, "")
	if err != nil {
		return nil, err
	}
	out := []setTarget{}
	for _, g := range groups {
		if !g.Deleted {
			out = append(out, setTarget{ID: g.ID, Kind: targetGroup, Name: g.Name})
		}
	}
	slices.SortStableFunc(out, func(a, b setTarget) int { return strings.Compare(a.Name, b.Name) })
	led, err := k.directory.ListLedGroups(ctx, k.caller)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{k.caller: true}
	for _, g := range led {
		learners, err := k.learnersOf(ctx, g.ID)
		if err != nil {
			return nil, err
		}
		for _, l := range learners {
			if !seen[l.ID] {
				seen[l.ID] = true
				out = append(out, l)
			}
		}
	}
	return out, nil
}

func (k setDesk) learnersOf(ctx context.Context, groupID string) ([]setTarget, error) {
	leaders, err := k.directory.ListGroupLeaders(ctx, groupID)
	if err != nil {
		return nil, err
	}
	adults := map[string]bool{}
	for _, l := range leaders {
		adults[l.ActorID] = true
	}
	invited, err := k.invited.in(ctx, groupID)
	if err != nil {
		return nil, err
	}
	for id := range invited {
		adults[id] = true
	}
	out := []setTarget{}
	for offset := 0; ; offset += memberPageSize {
		page, err := k.directory.ListGroupMembers(ctx, groupID, offset, memberPageSize, "")
		if err != nil {
			return nil, err
		}
		for _, m := range page.Items {
			if !adults[m.ActorID] && m.DisplayName != "" {
				out = append(out, setTarget{ID: m.ActorID, Kind: targetPerson, Name: m.DisplayName})
			}
		}
		if len(page.Items) < memberPageSize {
			return out, nil
		}
	}
}

func (k setDesk) groupToAim(ctx context.Context, groupID string) (string, error) {
	g, err := k.directory.GetGroup(ctx, groupID)
	if err != nil || g.Deleted {
		return "", errNoSuchTarget
	}
	return g.ID, nil
}

func (k setDesk) groupOfLearnerToAim(ctx context.Context, personID string) (string, error) {
	if personID == k.caller {
		return "", errNoSuchTarget
	}
	led, err := ledSeats(ctx, k.directory, k.caller, personID)
	if err != nil {
		return "", err
	}
	for _, groupID := range led {
		adult, err := k.directory.IsGroupLeader(ctx, groupID, personID)
		if err != nil {
			return "", err
		}
		invited, err := k.invited.in(ctx, groupID)
		if err != nil {
			return "", err
		}
		if !adult && !invited[personID] {
			return groupID, nil
		}
	}
	return "", errNoSuchTarget
}
