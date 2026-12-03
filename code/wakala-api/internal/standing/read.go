package standing

import (
	"cmp"
	"context"
	"slices"
)

type MemberStanding struct {
	ConceptID string  `json:"concept_id"`
	Level     int     `json:"level"`
	Rounds    []Round `json:"rounds"`
}

func (b Book) StandingsOf(ctx context.Context, memberID string) ([]MemberStanding, error) {
	levels, err := docsOf[Standing](ctx, b, StandingSubject, memberID, "")
	if err != nil {
		return nil, err
	}
	rounds, err := b.roundsOf(ctx, memberID)
	if err != nil {
		return nil, err
	}
	out := make([]MemberStanding, 0, len(levels))
	for _, s := range levels {
		held := MemberStanding{ConceptID: s.ConceptID, Level: s.Level, Rounds: []Round{}}
		for _, r := range rounds {
			if r.ConceptID == s.ConceptID {
				held.Rounds = append(held.Rounds, r)
			}
		}
		out = append(out, held)
	}
	slices.SortFunc(out, func(a, z MemberStanding) int { return cmp.Compare(a.ConceptID, z.ConceptID) })
	return out, nil
}
