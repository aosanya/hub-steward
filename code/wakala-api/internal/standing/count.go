package standing

import (
	"context"
	"errors"
	"slices"

	"wakalaserver/internal/striped"
)

var memberLocks striped.Locks

type Answered struct {
	QuestionID string
	ConceptIDs []string
	Right      bool
}

type Work struct {
	MemberID  string
	WorkID    string
	GroupIDs  []string
	Questions []Answered
}

func (w Work) concepts() []string {
	var ids []string
	for _, q := range w.Questions {
		for _, id := range q.ConceptIDs {
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
	}
	return ids
}

func (w Work) keyOf(q Answered) string {
	return w.WorkID + "/" + q.QuestionID
}

func (b Book) Count(ctx context.Context, w Work) error {
	unlock := memberLocks.Lock(w.MemberID)
	defer unlock()
	for _, conceptID := range w.concepts() {
		bar, err := b.firstPassmark(ctx, w.GroupIDs, conceptID)
		if errors.Is(err, ErrNoPassmark) {
			continue
		}
		if err != nil {
			return err
		}
		if err := b.fill(ctx, w, bar); err != nil {
			return err
		}
	}
	return nil
}

func (b Book) firstPassmark(ctx context.Context, groupIDs []string, conceptID string) (Passmark, error) {
	for _, groupID := range groupIDs {
		bar, err := b.PassmarkOf(ctx, groupID, conceptID)
		if !errors.Is(err, ErrNoPassmark) {
			return bar, err
		}
	}
	if len(groupIDs) == 0 {
		return Passmark{}, ErrNoPassmark
	}
	return b.defaultPassmark(ctx, groupIDs[0], conceptID)
}

type filling struct {
	counted map[string]bool
	open    *Round
	last    int
}

func fillingOf(rounds []Round, groupID string) filling {
	f := filling{counted: map[string]bool{}}
	for _, r := range rounds {
		for _, key := range r.Counted {
			f.counted[key] = true
		}
		if r.GroupID != groupID {
			continue
		}
		f.last = max(f.last, r.Number)
		if !r.closed() {
			held := r
			f.open = &held
		}
	}
	return f
}

func (b Book) fill(ctx context.Context, w Work, bar Passmark) error {
	rounds, err := b.roundsOn(ctx, w.MemberID, bar.ConceptID)
	if err != nil {
		return err
	}
	f := fillingOf(rounds, bar.GroupID)
	unsaved := false
	closeOpen := func() error {
		f.open.close(bar)
		saved := b.saveRound(ctx, w.MemberID, *f.open)
		f.open, unsaved = nil, false
		return saved
	}
	for _, q := range w.Questions {
		if !slices.Contains(q.ConceptIDs, bar.ConceptID) || f.counted[w.keyOf(q)] {
			continue
		}
		if f.open != nil && f.open.Answered >= bar.Total {
			if err := closeOpen(); err != nil {
				return err
			}
		}
		if f.open == nil {
			f.last++
			f.open = &Round{ConceptID: bar.ConceptID, GroupID: bar.GroupID, Number: f.last, Extra: []Award{}}
		}
		f.open.add(w.keyOf(q), q.Right)
		unsaved = true
		if f.open.Answered >= bar.Total {
			if err := closeOpen(); err != nil {
				return err
			}
		}
	}
	if unsaved {
		if err := b.saveRound(ctx, w.MemberID, *f.open); err != nil {
			return err
		}
	}
	_, err = b.relevel(ctx, w.MemberID, bar.ConceptID)
	return err
}
