package standing

import (
	"context"
	"fmt"
)

type Passmark struct {
	GroupID   string `json:"group_id"`
	ConceptID string `json:"concept_id"`
	Total     int    `json:"total"`
	Percent   int    `json:"passmark_percent"`
	SetBy     string `json:"set_by"`
	SetAt     string `json:"set_at"`
}

func (p Passmark) check() error {
	switch {
	case !ValidConceptID(p.ConceptID):
		return fmt.Errorf("%w: %q is not a concept id", ErrInvalid, p.ConceptID)
	case p.Total < 1 || p.Total > LargestCount:
		return fmt.Errorf("%w: total must be a number of questions of 1 or more", ErrInvalid)
	case p.Percent < 1 || p.Percent > LargestPercent:
		return fmt.Errorf("%w: passmark_percent must be from 1 to 100", ErrInvalid)
	}
	return nil
}

func (b Book) SetPassmark(ctx context.Context, p Passmark) (Passmark, error) {
	if err := p.check(); err != nil {
		return Passmark{}, err
	}
	p.SetAt = now()
	return p, b.put(ctx, PassmarkSubject, p.GroupID, p.ConceptID, p)
}

func (b Book) PassmarkOf(ctx context.Context, groupID, conceptID string) (Passmark, error) {
	if !ValidConceptID(conceptID) {
		return Passmark{}, fmt.Errorf("%w: %q is not a concept id", ErrInvalid, conceptID)
	}
	found, err := docsOf[Passmark](ctx, b, PassmarkSubject, groupID, conceptID)
	if err != nil {
		return Passmark{}, err
	}
	if len(found) == 0 {
		return Passmark{}, ErrNoPassmark
	}
	return found[0], nil
}
