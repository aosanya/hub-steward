package standing

import (
	"context"
	"errors"
	"fmt"
)

var ErrNoRound = errors.New("no such round")

type RoundRef struct {
	MemberID  string
	ConceptID string
	GroupID   string
	Number    int
}

func (b Book) AwardExtra(ctx context.Context, ref RoundRef, marks int, by string) (Round, Standing, error) {
	if marks < 1 || marks > LargestCount {
		return Round{}, Standing{}, fmt.Errorf("%w: marks must be 1 or more", ErrInvalid)
	}
	if !ValidConceptID(ref.ConceptID) {
		return Round{}, Standing{}, ErrNoRound
	}
	unlock := memberLocks.Lock(ref.MemberID)
	defer unlock()
	found, err := docsOf[Round](ctx, b, RoundSubject, ref.MemberID, roundScope(ref.ConceptID, ref.GroupID, ref.Number))
	if err != nil {
		return Round{}, Standing{}, err
	}
	if len(found) == 0 {
		return Round{}, Standing{}, ErrNoRound
	}
	round := found[0]
	round.Extra = append(round.Extra, Award{Marks: marks, By: by, At: now()})
	if round.closed() && !round.Passed {
		round.Passed = round.meetsPassmark()
	}
	if err := b.saveRound(ctx, ref.MemberID, round); err != nil {
		return Round{}, Standing{}, err
	}
	after, err := b.relevel(ctx, ref.MemberID, ref.ConceptID)
	return round, after, err
}
