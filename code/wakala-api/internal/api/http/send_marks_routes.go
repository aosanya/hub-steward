package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"

	mwanachamaactor "github.com/aosanya/mwanachama-backend-actor"
	forms "github.com/aosanya/mwanachama-backend-forms"
	formsmodels "github.com/aosanya/mwanachama-backend-forms/models"

	"wakalaserver/internal/accounts"
	"wakalaserver/internal/agencies"
)

const (
	readMyWorkAction = "forms.submission.read_my_send"
	marksPathPrefix  = formsInstancePrefix + "/forms/{form_id}/sends"
)

type markingDesk struct {
	reg        agencies.Registry
	instanceID string
	caller     string
	forms      forms.FormManager
	directory  mwanachamaactor.UserManager
	book       markBook
}

func (d *Deps) registerSendMarkRoutes(mux *http.ServeMux, reg agencies.Registry, auth callers) {
	if reg == nil {
		return
	}
	mux.HandleFunc("GET "+marksPathPrefix+"/to-mark", auth.require(d.markingHandler(reg, listWaitingWork)))
	mux.HandleFunc("GET "+marksPathPrefix+"/{send_id}/to-mark", auth.require(d.markingHandler(reg, readWorkToMark)))
	mux.HandleFunc("GET "+marksPathPrefix+"/{send_id}/marks", auth.require(d.markingHandler(reg, readMarksOfWork)))
	mux.HandleFunc("PUT "+marksPathPrefix+"/{send_id}/marks", auth.require(d.markingHandler(reg, putMarks)))
	mux.HandleFunc("POST "+marksPathPrefix+"/{send_id}/marking-done", auth.require(d.markingHandler(reg, putMarkingDone)))
}

func (d *Deps) markingHandler(reg agencies.Registry, serve func(http.ResponseWriter, *http.Request, markingDesk)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		desk, err := openMarkingDesk(r.Context(), reg, r.PathValue("instanceID"), r.PathValue("form_id"))
		if err != nil {
			writeMarkingErr(w, err)
			return
		}
		serve(w, r, desk)
	}
}

func openMarkingDesk(ctx context.Context, reg agencies.Registry, instanceID, formID string) (markingDesk, error) {
	fm, _, err := formsManagerFor(ctx, reg, instanceID)
	if err != nil {
		return markingDesk{}, err
	}
	if _, err := fm.Get(ctx, formID); err != nil {
		return markingDesk{}, errWorkUnknown
	}
	criteria, err := fm.ListQuestions(ctx, formID)
	if err != nil {
		return markingDesk{}, err
	}
	records, err := reg.CatalogManager(ctx, instanceID, formsCatalogMount)
	if err != nil {
		return markingDesk{}, err
	}
	directory, err := reg.ActorManager(ctx, instanceID)
	if err != nil {
		return markingDesk{}, err
	}
	return markingDesk{reg: reg, instanceID: instanceID, caller: accounts.IDFromContext(ctx), forms: fm, directory: directory, book: markBook{records: records, formID: formID, criteria: criteria}}, nil
}

func writeMarkingErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errMarkRefused), errors.Is(err, errMarkOwnWork):
		writeErr(w, http.StatusForbidden, err.Error())
	case errors.Is(err, errWorkUnknown), errors.Is(err, errMarkPicture):
		writeErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, errMarkingDone):
		writeErr(w, http.StatusConflict, err.Error())
	case errors.Is(err, errMarkInvalid), errors.Is(err, errNoCriteria), errors.Is(err, errMemberUnnamed), errors.Is(err, errMarkingNotAll):
		writeErr(w, http.StatusBadRequest, err.Error())
	default:
		writeInstanceErr(w, err)
	}
}

func (k markingDesk) mayMark(ctx context.Context, memberID string) error {
	if k.caller == memberID {
		return errMarkOwnWork
	}
	return k.mentors(ctx, memberID)
}

func (k markingDesk) mentors(ctx context.Context, memberID string) error {
	seats, err := k.directory.ListGroupsForActor(ctx, memberID)
	if err != nil {
		return err
	}
	for _, seat := range seats {
		if seat.Deleted {
			continue
		}
		leads, err := k.directory.IsGroupLeader(ctx, seat.GroupID, k.caller)
		if err != nil {
			return err
		}
		if leads {
			return nil
		}
	}
	return errMarkRefused
}

func (k markingDesk) workOf(ctx context.Context, workID, memberID string) (formsmodels.Send, error) {
	if memberID == "" {
		return formsmodels.Send{}, errMemberUnnamed
	}
	send, err := k.forms.GetSend(ctx, k.book.formID, workID, memberID)
	if errors.Is(err, forms.ErrSubmissionNotFound) {
		return formsmodels.Send{}, errWorkUnknown
	}
	return send, err
}

func (k markingDesk) nameOf(ctx context.Context, memberID string) string {
	actor, err := k.directory.GetActor(ctx, memberID)
	if err != nil {
		return ""
	}
	return actor.DisplayName
}

func listWaitingWork(w http.ResponseWriter, r *http.Request, k markingDesk) {
	ctx := r.Context()
	sent, err := k.forms.ListSubmissions(ctx, k.book.formID, "", "", "")
	if err != nil {
		writeMarkingErr(w, err)
		return
	}
	held, err := k.book.byWork(ctx)
	if err != nil {
		writeMarkingErr(w, err)
		return
	}
	items := []workWaiting{}
	for _, s := range sent {
		marked := len(held[s.MemberID+"/"+s.ID])
		if marked >= len(k.book.criteria) || k.mayMark(ctx, s.MemberID) != nil {
			continue
		}
		items = append(items, workWaiting{WorkID: s.ID, MemberID: s.MemberID, MemberName: k.nameOf(ctx, s.MemberID), SentAt: s.SubmittedAt, CriteriaMarked: marked, CriteriaTotal: len(k.book.criteria)})
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].SentAt < items[j].SentAt })
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func readWorkToMark(w http.ResponseWriter, r *http.Request, k markingDesk) {
	ctx := r.Context()
	send, err := k.workOf(ctx, r.PathValue("send_id"), r.URL.Query().Get("member_id"))
	if err == nil {
		err = k.mayMark(ctx, send.Submission.MemberID)
	}
	if err != nil {
		writeMarkingErr(w, err)
		return
	}
	work := send.Submission
	held, err := k.book.ofWork(ctx, work.MemberID, work.ID)
	if err != nil {
		writeMarkingErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, workToMark{WorkID: work.ID, MemberID: work.MemberID, MemberName: k.nameOf(ctx, work.MemberID), SentAt: work.SubmittedAt, Criteria: criteriaToMark(k.book.criteria, send.Answers, held)})
}

func putMarks(w http.ResponseWriter, r *http.Request, k markingDesk) {
	ctx := r.Context()
	send, err := k.workOf(ctx, r.PathValue("send_id"), r.URL.Query().Get("member_id"))
	if err == nil {
		err = k.mayMark(ctx, send.Submission.MemberID)
	}
	if err != nil {
		writeMarkingErr(w, err)
		return
	}
	work := send.Submission
	var given marksGiven
	if err := readJSON(r, &given); err != nil {
		writeReadErr(w, err)
		return
	}
	if err := k.markerOwnsPictures(ctx, given); err != nil {
		writeMarkingErr(w, err)
		return
	}
	stored, err := k.book.markAll(ctx, work.MemberID, work.ID, k.caller, given)
	if err != nil {
		writeMarkingErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"marks": stored})
}

func serveWorkWithMarks(w http.ResponseWriter, r *http.Request, reg agencies.Registry, next http.HandlerFunc) {
	held := &heldResponse{header: http.Header{}}
	next(held, r)
	if held.status != http.StatusOK {
		copyHeld(w, held, held.body.Bytes())
		return
	}
	merged, err := withMarks(r, reg, held.body.Bytes())
	if err != nil {
		writeInstanceErr(w, err)
		return
	}
	copyHeld(w, held, merged)
}

func copyHeld(w http.ResponseWriter, held *heldResponse, body []byte) {
	for k, v := range held.header {
		if k != "Content-Length" {
			w.Header()[k] = v
		}
	}
	w.WriteHeader(held.status)
	_, _ = w.Write(body)
}

func withMarks(r *http.Request, reg agencies.Registry, body []byte) ([]byte, error) {
	var send map[string]json.RawMessage
	if err := json.Unmarshal(body, &send); err != nil {
		return nil, err
	}
	var submission formsmodels.Submission
	if err := json.Unmarshal(send["submission"], &submission); err != nil {
		return nil, err
	}
	bare, err := withoutStaffIds(send["submission"])
	if err != nil {
		return nil, err
	}
	send["submission"] = bare
	ctx := r.Context()
	records, err := reg.CatalogManager(ctx, r.PathValue("instanceID"), formsCatalogMount)
	if err != nil {
		return nil, err
	}
	criteria, err := readCriteria(ctx, reg, r.PathValue("instanceID"), r.PathValue("form_id"))
	if err != nil {
		return nil, err
	}
	book := markBook{records: records, formID: r.PathValue("form_id"), criteria: criteria}
	read, err := book.shown(ctx, accounts.IDFromContext(ctx), submission.ID, true)
	if err != nil {
		return nil, err
	}
	marks, err := json.Marshal(read.Marks)
	if err != nil {
		return nil, err
	}
	send["marks"] = marks
	return json.Marshal(send)
}

var staffIdFields = []string{"paid_by", "decided_by", "inspected_by", "collector"}

func withoutStaffIds(submission json.RawMessage) (json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(submission, &fields); err != nil {
		return nil, err
	}
	for _, name := range staffIdFields {
		delete(fields, name)
	}
	return json.Marshal(fields)
}

func readCriteria(ctx context.Context, reg agencies.Registry, instanceID, formID string) ([]formsmodels.Question, error) {
	fm, err := reg.FormManager(ctx, instanceID)
	if err != nil {
		return nil, err
	}
	return fm.ListQuestions(ctx, formID)
}
