package http

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	mwanachamaactor "github.com/aosanya/mwanachama-backend-actor"
	actormodels "github.com/aosanya/mwanachama-backend-actor/models"

	"wakalaserver/internal/accounts"
	"wakalaserver/internal/agencies"
	"wakalaserver/internal/tutorseats"
)

const (
	tutorKindName      = "Tutor"
	tutorStateInvited  = "invited"
	tutorStateActive   = "active"
	pendingTutorName   = "Tutor"
	pendingTutorFamily = "Invited"
)

type tutorRoutes struct {
	memberInvitations
	seats *tutorseats.Store
}

type addTutorRequest struct {
	Email string `json:"email"`
}

type addTutorAnswer struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	State string `json:"state"`
}

type tutorRow struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	State        string `json:"state"`
	LearnerCount int    `json:"learner_count"`
}

type tutorListAnswer struct {
	Tutors []tutorRow `json:"tutors"`
}

type acceptTutorAnswer struct {
	ID    string `json:"id"`
	State string `json:"state"`
}

func registerTutorRoutes(mux *http.ServeMux, auth callers, t tutorRoutes) {
	mux.HandleFunc("POST /instances/{instanceID}/groups/{groupID}/tutors", auth.require(t.add))
	mux.HandleFunc("GET /instances/{instanceID}/groups/{groupID}/tutors", auth.require(t.list))
	mux.HandleFunc("POST /instances/{instanceID}/tutor-invitations/{invitationID}/accept", auth.require(t.accept))
}

func (t tutorRoutes) mayManage(w http.ResponseWriter, r *http.Request) (mwanachamaactor.UserManager, bool) {
	instanceID, groupID := r.PathValue("instanceID"), r.PathValue("groupID")
	um, role, err := actorManagerFor(r.Context(), t.reg, instanceID)
	if err == nil && role != agencies.RoleOwner && role != agencies.RoleAgent && !t.residentHolds(r, instanceID, inviteBatchAction) {
		err = agencies.ErrInstanceNotFound
	}
	if err != nil {
		writeInstanceErr(w, err)
		return nil, false
	}
	if t.refuses(r, instanceID, inviteBatchAction) {
		writeErr(w, http.StatusForbidden, "forbidden")
		return nil, false
	}
	if role != agencies.RoleOwner && !leadsGroup(r.Context(), um, groupID) {
		writeErr(w, http.StatusForbidden, "forbidden")
		return nil, false
	}
	if _, err := um.GetGroup(r.Context(), groupID); err != nil {
		writeTutorErr(w, err)
		return nil, false
	}
	return um, true
}

func leadsGroup(ctx context.Context, um mwanachamaactor.UserManager, groupID string) bool {
	leads, err := um.IsGroupLeader(ctx, groupID, accounts.IDFromContext(ctx))
	return err == nil && leads
}

func tutorKind(ctx context.Context, um mwanachamaactor.UserManager) (actormodels.RoleKind, bool, error) {
	kinds, err := um.ListRoleKinds(ctx)
	if err != nil {
		return actormodels.RoleKind{}, false, err
	}
	for _, kind := range kinds {
		if kind.RetiredAt == "" && strings.EqualFold(strings.TrimSpace(kind.Name), tutorKindName) {
			return kind, true, nil
		}
	}
	return actormodels.RoleKind{}, false, nil
}

func (t tutorRoutes) add(w http.ResponseWriter, r *http.Request) {
	um, ok := t.mayManage(w, r)
	if !ok {
		return
	}
	ctx, instanceID, groupID := r.Context(), r.PathValue("instanceID"), r.PathValue("groupID")
	if t.seats == nil || t.accounts == nil || len(t.links.origins) == 0 || !t.links.project.Configured() {
		writeErr(w, http.StatusServiceUnavailable, "tutor invitations are not configured")
		return
	}
	kind, found, err := tutorKind(ctx, um)
	if err != nil {
		writeTutorErr(w, err)
		return
	}
	if !found {
		writeErr(w, http.StatusUnprocessableEntity, "this agency has no Tutor role kind")
		return
	}
	var in addTutorRequest
	if err := readJSON(r, &in); err != nil {
		writeReadErr(w, err)
		return
	}
	redirect, ok := t.links.redirectFor("", r.Header.Get("Origin"))
	if !ok {
		writeErr(w, http.StatusBadRequest, "that redirect is not one of the member app's addresses")
		return
	}
	group, err := um.GetGroup(ctx, groupID)
	if err != nil {
		writeTutorErr(w, err)
		return
	}
	sent, status, err := t.invite(ctx, um, instanceID, group.PublicCode, in.Email)
	if err != nil {
		slog.Default().Error("a tutor could not be invited", "instance", instanceID, "error", err.Error())
		writeErr(w, http.StatusInternalServerError, "internal error")
		return
	}
	if status != 0 {
		writeErr(w, status, "that address cannot be invited as a tutor here")
		return
	}
	pending := tutorseats.Pending{InstanceID: instanceID, InvitationID: sent.Invitation.ID, GroupID: groupID, KindID: kind.ID, Email: sent.Input.Email}
	if err := t.seats.Record(ctx, pending); err != nil {
		slog.Default().Error("a tutor invitation could not be recorded", "instance", instanceID, "error", err.Error())
		writeErr(w, http.StatusInternalServerError, "internal error")
		return
	}
	go t.sendPaced([]string{sent.Input.Email}, redirect)
	writeJSON(w, http.StatusAccepted, addTutorAnswer{ID: sent.Invitation.ID, Email: sent.Input.Email, State: tutorStateInvited})
}

func refusalFor(status string) int {
	switch status {
	case actormodels.BatchRowBadEmail:
		return http.StatusBadRequest
	case actormodels.BatchRowAlreadyMember, actormodels.BatchRowOutsider, actormodels.BatchRowDuplicate:
		return http.StatusConflict
	}
	return http.StatusInternalServerError
}

func (t tutorRoutes) invite(ctx context.Context, um mwanachamaactor.UserManager, instanceID, groupCode, email string) (actormodels.InvitationBatchResult, int, error) {
	rows := []mwanachamaactor.InvitationBatchRow{{FirstName: pendingTutorName, LastName: pendingTutorFamily, Email: email, GroupCode: groupCode}}
	checks, err := um.CheckInvitationBatch(ctx, rows)
	if err != nil {
		return actormodels.InvitationBatchResult{}, 0, err
	}
	check := checks[0]
	if check.Status != actormodels.BatchRowReady {
		return actormodels.InvitationBatchResult{}, refusalFor(check.Status), nil
	}
	rows[0].Email = check.Input.Email
	rows[0].ActorID = check.ActorID
	if check.ActorID == "" {
		if rows[0].ActorID, err = t.accountFor(ctx, instanceID, check.Input.Email); err != nil {
			return actormodels.InvitationBatchResult{}, 0, err
		}
	}
	results, err := um.SendInvitationBatch(ctx, rows, accounts.IDFromContext(ctx))
	if err != nil {
		return actormodels.InvitationBatchResult{}, 0, err
	}
	if results[0].Status != actormodels.BatchRowSent || results[0].Invitation == nil {
		return actormodels.InvitationBatchResult{}, refusalFor(results[0].Status), nil
	}
	return results[0], 0, nil
}

func (t tutorRoutes) list(w http.ResponseWriter, r *http.Request) {
	um, ok := t.mayManage(w, r)
	if !ok {
		return
	}
	if t.seats == nil {
		writeErr(w, http.StatusServiceUnavailable, "tutor invitations are not configured")
		return
	}
	rows, err := t.tutorsOf(r.Context(), um, r.PathValue("instanceID"), r.PathValue("groupID"))
	if err != nil {
		slog.Default().Error("tutors could not be listed", "error", err.Error())
		writeErr(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusOK, tutorListAnswer{Tutors: rows})
}

func (t tutorRoutes) tutorsOf(ctx context.Context, um mwanachamaactor.UserManager, instanceID, groupID string) ([]tutorRow, error) {
	rows := []tutorRow{}
	kind, found, err := tutorKind(ctx, um)
	if err != nil || !found {
		return rows, err
	}
	pending, err := t.seats.ForGroup(ctx, instanceID, groupID)
	if err != nil {
		return nil, err
	}
	emails := map[string]string{}
	for _, p := range pending {
		inv, err := um.GetInvitation(ctx, p.InvitationID)
		if errors.Is(err, mwanachamaactor.ErrInvitationNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		emails[inv.ActorID] = p.Email
		if inv.State == actormodels.InvitationPending {
			rows = append(rows, tutorRow{ID: p.InvitationID, Name: p.Email, State: tutorStateInvited})
		}
	}
	holders, err := um.ListRoleHolders(ctx, kind.ID, true)
	if err != nil {
		return nil, err
	}
	for _, holder := range holders {
		if holder.GroupID == groupID {
			rows = append(rows, tutorRow{ID: holder.ActorID, Name: holderName(holder, emails), State: tutorStateActive})
		}
	}
	return rows, nil
}

func holderName(holder actormodels.RoleHolder, emails map[string]string) string {
	switch {
	case holder.DisplayName != "":
		return holder.DisplayName
	case emails[holder.ActorID] != "":
		return emails[holder.ActorID]
	}
	return holder.ActorID
}

func (t tutorRoutes) accept(w http.ResponseWriter, r *http.Request) {
	instanceID, invitationID := r.PathValue("instanceID"), r.PathValue("invitationID")
	um, _, err := actorManagerFor(r.Context(), t.reg, instanceID)
	if err != nil {
		writeInstanceErr(w, err)
		return
	}
	if t.seats == nil {
		writeErr(w, http.StatusServiceUnavailable, "tutor invitations are not configured")
		return
	}
	pending, err := t.seats.Get(r.Context(), instanceID, invitationID)
	if errors.Is(err, tutorseats.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	if err != nil {
		writeInternalErr(w, err)
		return
	}
	caller := accounts.IDFromContext(r.Context())
	invitation, err := acceptOnce(r.Context(), um, invitationID, caller)
	if err != nil {
		writeTutorErr(w, err)
		return
	}
	seat := actormodels.ActorRoleAssignment{ActorID: caller, GroupID: pending.GroupID, KindID: pending.KindID, GrantedBy: invitation.InvitedBy}
	if _, err := um.GrantRole(r.Context(), seat); err != nil {
		writeTutorErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, acceptTutorAnswer{ID: caller, State: tutorStateActive})
}

func acceptOnce(ctx context.Context, um mwanachamaactor.UserManager, invitationID, caller string) (actormodels.GroupInvitation, error) {
	invitation, err := um.AcceptInvitation(ctx, invitationID, caller)
	if !errors.Is(err, mwanachamaactor.ErrInvitationAnswered) {
		return invitation, err
	}
	held, getErr := um.GetInvitation(ctx, invitationID)
	if getErr != nil || held.ActorID != caller || held.State != actormodels.InvitationAccepted {
		return actormodels.GroupInvitation{}, err
	}
	return held, nil
}

func writeTutorErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, mwanachamaactor.ErrGroupNotFound),
		errors.Is(err, mwanachamaactor.ErrInvitationNotFound),
		errors.Is(err, mwanachamaactor.ErrActorNotFound),
		errors.Is(err, mwanachamaactor.ErrOutsiderRole):
		writeErr(w, http.StatusNotFound, "not found")
	case errors.Is(err, mwanachamaactor.ErrInvitationAnswered),
		errors.Is(err, mwanachamaactor.ErrInvitationLapsed),
		errors.Is(err, mwanachamaactor.ErrSeatAlreadyHeld):
		writeErr(w, http.StatusConflict, "that tutor invitation is already answered or the seat is already held")
	default:
		writeInstanceErr(w, err)
	}
}
