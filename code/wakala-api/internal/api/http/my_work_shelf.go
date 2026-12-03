package http

import (
	"context"
	"time"

	forms "github.com/aosanya/mwanachama-backend-forms"
	formsmodels "github.com/aosanya/mwanachama-backend-forms/models"

	"wakalaserver/internal/agencies"
)

type workShelf struct {
	reg        agencies.Registry
	instanceID string
	caller     string
	forms      forms.FormManager
	rows       map[string]*myWorkRow
}

func (s workShelf) read(ctx context.Context) (myWorkList, error) {
	for _, gather := range []func(context.Context) error{s.addWaiting, s.addStanding, s.addSent, s.fill} {
		if err := gather(ctx); err != nil {
			return myWorkList{}, err
		}
	}
	return listOfMyWork(s.rows), nil
}

func (s workShelf) addWaiting(ctx context.Context) error {
	waiting, err := s.forms.ListWaiting(ctx, s.caller)
	if err != nil {
		return err
	}
	for _, f := range waiting {
		row := &myWorkRow{FormID: f.FormID, Title: f.Title, CanSend: !f.Answered, SetAt: f.PublishedAt, ClosesAt: f.ClosesAt}
		if len(f.ReachedVia) > 0 {
			row.GroupID = f.ReachedVia[0]
		}
		s.rows[f.FormID] = row
	}
	return nil
}

func (s workShelf) addStanding(ctx context.Context) error {
	directory, err := s.reg.ActorManager(ctx, s.instanceID)
	if err != nil {
		return err
	}
	seats, err := directory.ListGroupsForActor(ctx, s.caller)
	if err != nil {
		return err
	}
	now := time.Now()
	for _, seat := range seats {
		if seat.Deleted {
			continue
		}
		aimed, err := s.forms.ListReachable(ctx, []string{seat.GroupID})
		if err != nil {
			return err
		}
		for _, f := range aimed {
			if !f.Standing || f.Status != formsmodels.StatusOpen || f.OutsideWindow(now) || s.rows[f.ID] != nil {
				continue
			}
			s.rows[f.ID] = &myWorkRow{FormID: f.ID, Title: f.Title, GroupID: seat.GroupID, Standing: true, CanSend: true, SetAt: f.PublishedAt, ClosesAt: f.ClosesAt}
		}
	}
	return nil
}

func (s workShelf) addSent(ctx context.Context) error {
	sends, err := s.forms.ListAnswered(ctx, s.caller)
	if err != nil {
		return err
	}
	for _, send := range sends {
		row := s.rows[send.FormID]
		if row == nil {
			f, err := s.forms.Get(ctx, send.FormID)
			if err != nil {
				return err
			}
			row = &myWorkRow{FormID: f.ID, Title: f.Title, Standing: f.Standing, SetAt: f.PublishedAt, ClosesAt: f.ClosesAt}
			s.rows[f.ID] = row
		}
		if send.AnsweredAt > row.SentAt {
			row.WorkID, row.SentAt = send.SendID, send.AnsweredAt
			if send.ChapterID != "" {
				row.GroupID = send.ChapterID
			}
		}
	}
	return nil
}

func (s workShelf) fill(ctx context.Context) error {
	for _, row := range s.rows {
		criteria, err := s.forms.ListQuestions(ctx, row.FormID)
		if err != nil {
			return err
		}
		row.CriteriaTotal = len(currentCriteria(criteria))
		row.State = workStateOpen
		if row.WorkID == "" {
			continue
		}
		if err := s.fillSent(ctx, row, criteria); err != nil {
			return err
		}
	}
	return nil
}

func (s workShelf) fillSent(ctx context.Context, row *myWorkRow, criteria []formsmodels.Question) error {
	send, err := s.forms.GetSend(ctx, row.FormID, row.WorkID, s.caller)
	if err != nil {
		return err
	}
	row.CriteriaAnswered = len(send.Answers)
	row.State = workStateWaiting
	records, err := s.reg.CatalogManager(ctx, s.instanceID, formsCatalogMount)
	if err != nil {
		return err
	}
	book := markBook{records: records, formID: row.FormID, criteria: criteria}
	note, done, err := book.doneNote(ctx, s.caller, row.WorkID)
	if err != nil || !done {
		return err
	}
	held, err := book.ofWork(ctx, s.caller, row.WorkID)
	if err != nil {
		return err
	}
	right := 0
	for _, m := range book.inCriterionOrder(held) {
		if m.Right {
			right++
		}
	}
	row.State, row.MarkingDoneAt, row.CriteriaRight = workStateMarked, note.DoneAt, &right
	return nil
}

func currentCriteria(all []formsmodels.Question) []formsmodels.Question {
	replaced := map[string]bool{}
	for _, c := range all {
		replaced[c.SupersedesQuestionID] = true
	}
	current := make([]formsmodels.Question, 0, len(all))
	for _, c := range all {
		if !replaced[c.ID] {
			current = append(current, c)
		}
	}
	return current
}
