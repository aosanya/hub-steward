package http

import (
	"context"
	"errors"
	"net/http"

	mwanachamaactor "github.com/aosanya/mwanachama-backend-actor"
	actormodels "github.com/aosanya/mwanachama-backend-actor/models"

	"wakalaserver/internal/accounts"
	"wakalaserver/internal/seatinvites"
)

type acceptSeatAnswer struct {
	ID    string `json:"id"`
	State string `json:"state"`
}

func (s invitedSeatRoutes) accept(w http.ResponseWriter, r *http.Request) {
	instanceID, invitationID := r.PathValue("instanceID"), r.PathValue("invitationID")
	um, _, err := actorManagerFor(r.Context(), s.reg, instanceID)
	if err != nil {
		writeInstanceErr(w, err)
		return
	}
	if s.pending == nil {
		writeErr(w, http.StatusServiceUnavailable, "seat invitations are not configured")
		return
	}
	pending, err := s.pending.Get(r.Context(), instanceID, invitationID)
	if errors.Is(err, seatinvites.ErrNotFound) {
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
		writeInvitedSeatErr(w, err)
		return
	}
	seat := actormodels.ActorRoleAssignment{ActorID: caller, GroupID: pending.GroupID, KindID: pending.KindID, GrantedBy: invitation.InvitedBy}
	if _, err := um.GrantRole(r.Context(), seat); err != nil {
		writeInvitedSeatErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, acceptSeatAnswer{ID: caller, State: seatStateActive})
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

func writeInvitedSeatErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, mwanachamaactor.ErrGroupNotFound),
		errors.Is(err, mwanachamaactor.ErrInvitationNotFound),
		errors.Is(err, mwanachamaactor.ErrActorNotFound),
		errors.Is(err, mwanachamaactor.ErrOutsiderRole):
		writeErr(w, http.StatusNotFound, "not found")
	case errors.Is(err, mwanachamaactor.ErrInvitationAnswered),
		errors.Is(err, mwanachamaactor.ErrInvitationLapsed),
		errors.Is(err, mwanachamaactor.ErrSeatAlreadyHeld):
		writeErr(w, http.StatusConflict, "that seat invitation is already answered or the seat is already held")
	default:
		writeInstanceErr(w, err)
	}
}
