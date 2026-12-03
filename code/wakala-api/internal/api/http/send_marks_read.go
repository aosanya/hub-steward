package http

import (
	"context"
	"errors"
	"net/http"
	"time"

	"wakalaserver/internal/guardianship"
)

type marksRead struct {
	Marks []workMark `json:"marks"`
	Done  bool       `json:"marking_done"`
}

func (k markingDesk) holdsBackUntilDone(ctx context.Context, memberID string) (bool, error) {
	if k.caller == memberID {
		return true, nil
	}
	err := k.mentors(ctx, memberID)
	if err == nil {
		return false, nil
	}
	if !errors.Is(err, errMarkRefused) {
		return false, err
	}
	guardian, err := guardianship.IsGuardian(ctx, k.directory, k.caller, memberID, time.Now())
	if err != nil {
		return false, err
	}
	if !guardian {
		return false, errWorkUnknown
	}
	return true, nil
}

func (b markBook) shown(ctx context.Context, memberID, workID string, holdBack bool) (marksRead, error) {
	done, err := b.isDone(ctx, memberID, workID)
	if err != nil {
		return marksRead{}, err
	}
	if holdBack && !done {
		return marksRead{Marks: []workMark{}}, nil
	}
	held, err := b.ofWork(ctx, memberID, workID)
	if err != nil {
		return marksRead{}, err
	}
	return marksRead{Marks: b.inCriterionOrder(held), Done: done}, nil
}

func readMarksOfWork(w http.ResponseWriter, r *http.Request, k markingDesk) {
	ctx := r.Context()
	send, err := k.workOf(ctx, r.PathValue("send_id"), r.URL.Query().Get("member_id"))
	if err != nil {
		writeMarkingErr(w, err)
		return
	}
	work := send.Submission
	holdBack, err := k.holdsBackUntilDone(ctx, work.MemberID)
	if err != nil {
		writeMarkingErr(w, err)
		return
	}
	read, err := k.book.shown(ctx, work.MemberID, work.ID, holdBack)
	if err != nil {
		writeMarkingErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, read)
}
