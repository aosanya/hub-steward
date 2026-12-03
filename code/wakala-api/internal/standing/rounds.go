package standing

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"
)

const StartingLevel = 1

type Award struct {
	Marks int    `json:"marks"`
	By    string `json:"by"`
	At    string `json:"at"`
}

type Round struct {
	ConceptID string   `json:"concept_id"`
	GroupID   string   `json:"group_id"`
	Number    int      `json:"number"`
	Counted   []string `json:"counted"`
	Answered  int      `json:"answered"`
	Right     int      `json:"right"`
	Extra     []Award  `json:"extra_marks"`
	Total     int      `json:"total,omitempty"`
	Percent   int      `json:"passmark_percent,omitempty"`
	ClosedAt  string   `json:"closed_at,omitempty"`
	Passed    bool     `json:"passed"`
}

type Standing struct {
	ConceptID string `json:"concept_id"`
	Level     int    `json:"level"`
	UpdatedAt string `json:"updated_at"`
}

func (r Round) closed() bool {
	return r.ClosedAt != ""
}

func (r Round) meetsPassmark() bool {
	marks := r.Right
	for _, a := range r.Extra {
		marks += a.Marks
	}
	return marks >= r.Total || marks*100 >= r.Percent*r.Total
}

func (r *Round) add(key string, right bool) {
	r.Counted = append(r.Counted, key)
	r.Answered++
	if right {
		r.Right++
	}
}

func (r *Round) close(bar Passmark) {
	r.Total, r.Percent, r.ClosedAt = bar.Total, bar.Percent, now()
	r.Passed = r.meetsPassmark()
}

func roundScope(conceptID, groupID string, number int) string {
	return strings.Join([]string{conceptID, groupID, strconv.Itoa(number)}, scopeSeparator)
}

func (b Book) saveRound(ctx context.Context, memberID string, r Round) error {
	return b.put(ctx, RoundSubject, memberID, roundScope(r.ConceptID, r.GroupID, r.Number), r)
}

func (b Book) roundsOf(ctx context.Context, memberID string) ([]Round, error) {
	rounds, err := docsOf[Round](ctx, b, RoundSubject, memberID, "")
	if err != nil {
		return nil, err
	}
	slices.SortFunc(rounds, func(a, z Round) int {
		return cmp.Or(cmp.Compare(a.ConceptID, z.ConceptID), cmp.Compare(a.GroupID, z.GroupID), cmp.Compare(a.Number, z.Number))
	})
	return rounds, nil
}

func (b Book) roundsOn(ctx context.Context, memberID, conceptID string) ([]Round, error) {
	all, err := b.roundsOf(ctx, memberID)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(r Round) bool { return r.ConceptID != conceptID }), nil
}

func (b Book) relevel(ctx context.Context, memberID, conceptID string) (Standing, error) {
	rounds, err := b.roundsOn(ctx, memberID, conceptID)
	if err != nil {
		return Standing{}, err
	}
	s := Standing{ConceptID: conceptID, Level: StartingLevel, UpdatedAt: now()}
	for _, r := range rounds {
		if r.Passed {
			s.Level++
		}
	}
	return s, b.put(ctx, StandingSubject, memberID, conceptID, s)
}
