package http

import (
	"context"
	"fmt"
	"slices"

	formsmodels "github.com/aosanya/mwanachama-backend-forms/models"

	"wakalaserver/internal/standing"
)

func (given marksGiven) conceptsAreIDs() error {
	for _, m := range given.Marks {
		for _, id := range m.ConceptIDs {
			if !standing.ValidConceptID(id) {
				return fmt.Errorf("%w: %q is not a concept id", errMarkInvalid, id)
			}
		}
	}
	return nil
}

func (k markingDesk) countIntoRounds(ctx context.Context, send formsmodels.Send, marks map[string]workMark) error {
	work := send.Submission
	groups, err := k.groupsMarkedIn(ctx, work)
	if err != nil {
		return err
	}
	return standing.NewBook(k.book.records).Count(ctx, standing.Work{
		MemberID:  work.MemberID,
		WorkID:    work.ID,
		GroupIDs:  groups,
		Questions: answeredQuestions(k.book.criteria, send.Answers, marks),
	})
}

func (k markingDesk) groupsMarkedIn(ctx context.Context, work formsmodels.Submission) ([]string, error) {
	groups, err := ledSeats(ctx, k.directory, k.caller, work.MemberID)
	if err != nil {
		return nil, err
	}
	if sent := slices.Index(groups, work.ChapterID); sent > 0 {
		groups = slices.Insert(slices.Delete(groups, sent, sent+1), 0, work.ChapterID)
	}
	return groups, nil
}

func answeredQuestions(criteria []formsmodels.Question, answers []formsmodels.Answer, marks map[string]workMark) []standing.Answered {
	held := map[string]bool{}
	for _, a := range answers {
		held[a.QuestionID] = true
	}
	var out []standing.Answered
	for _, c := range criteria {
		m, marked := marks[c.ID]
		if marked && (held[c.ID] || m.Right) {
			out = append(out, standing.Answered{QuestionID: c.ID, ConceptIDs: m.ConceptIDs, Right: m.Right})
		}
	}
	return out
}
