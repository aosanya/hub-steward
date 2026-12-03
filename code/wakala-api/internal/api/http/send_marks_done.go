package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	catalog "github.com/aosanya/mwanachama-backend-catalog"
)

const markingDoneSubject = "marking_done"

var (
	errMarkingDone   = errors.New("marking is already done on this work")
	errMarkingNotAll = errors.New("every criterion needs a mark before marking is done")
)

type markingDoneNote struct {
	FormID string `json:"form_id"`
	WorkID string `json:"work_id"`
	DoneBy string `json:"done_by"`
	DoneAt string `json:"done_at"`
}

func (b markBook) doneScope(workID string) string {
	return b.formID + ":" + workID
}

func (b markBook) doneNote(ctx context.Context, memberID, workID string) (markingDoneNote, bool, error) {
	records, err := b.records.ListRecords(ctx, markingDoneSubject, b.doneScope(workID))
	if errors.Is(err, catalog.ErrRecordsNotKept) {
		return markingDoneNote{}, false, nil
	}
	if err != nil {
		return markingDoneNote{}, false, err
	}
	for _, r := range records {
		if r.HolderID != memberID {
			continue
		}
		var note markingDoneNote
		if err := json.Unmarshal([]byte(r.Doc), &note); err != nil {
			return markingDoneNote{}, false, err
		}
		return note, true, nil
	}
	return markingDoneNote{}, false, nil
}

func (b markBook) isDone(ctx context.Context, memberID, workID string) (bool, error) {
	_, done, err := b.doneNote(ctx, memberID, workID)
	return done, err
}

func (b markBook) finishMarking(ctx context.Context, memberID, workID, doneBy string, count func(map[string]workMark) error) (markingDoneNote, error) {
	unlock := lockWork(memberID, workID)
	defer unlock()
	if _, done, err := b.doneNote(ctx, memberID, workID); err != nil || done {
		if err == nil {
			err = errMarkingDone
		}
		return markingDoneNote{}, err
	}
	held, err := b.ofWork(ctx, memberID, workID)
	if err != nil {
		return markingDoneNote{}, err
	}
	if len(held) < len(b.criteria) {
		return markingDoneNote{}, errMarkingNotAll
	}
	if err := count(held); err != nil {
		return markingDoneNote{}, err
	}
	note := markingDoneNote{FormID: b.formID, WorkID: workID, DoneBy: doneBy, DoneAt: time.Now().UTC().Format(time.RFC3339Nano)}
	doc, err := json.Marshal(note)
	if err != nil {
		return markingDoneNote{}, err
	}
	_, err = b.records.PutRecord(ctx, catalog.Record{SubjectID: markingDoneSubject, HolderID: memberID, ScopeID: b.doneScope(workID), Doc: string(doc)})
	return note, err
}

func putMarkingDone(w http.ResponseWriter, r *http.Request, k markingDesk) {
	ctx := r.Context()
	send, err := k.workOf(ctx, r.PathValue("send_id"), r.URL.Query().Get("member_id"))
	if err == nil {
		err = k.mayMark(ctx, send.Submission.MemberID)
		if errors.Is(err, errMarkRefused) || errors.Is(err, errMarkOwnWork) {
			err = errWorkUnknown
		}
	}
	if err != nil {
		writeMarkingErr(w, err)
		return
	}
	count := func(marks map[string]workMark) error { return k.countIntoRounds(ctx, send, marks) }
	note, err := k.book.finishMarking(ctx, send.Submission.MemberID, send.Submission.ID, k.caller, count)
	if err != nil {
		writeMarkingErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, note)
}
