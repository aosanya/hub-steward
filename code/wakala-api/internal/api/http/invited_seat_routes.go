package http

import (
	"context"
	"net/http"

	mwanachamaactor "github.com/aosanya/mwanachama-backend-actor"

	"wakalaserver/internal/accounts"
	"wakalaserver/internal/agencies"
	"wakalaserver/internal/seatinvites"
)

const (
	invitedSeatKindSetting = agencies.InvitedSeatKindSetting
	seatStateInvited       = "invited"
	seatStateActive        = "active"
	placeholderFirstName   = "Seat"
	placeholderLastName    = "Invited"
)

type invitedSeatRoutes struct {
	memberInvitations
	pending *seatinvites.Store
}

type inviteSeatRequest struct {
	Email string `json:"email"`
}

type inviteSeatAnswer struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	State string `json:"state"`
}

func registerInvitedSeatRoutes(mux *http.ServeMux, auth callers, s invitedSeatRoutes) {
	mux.HandleFunc("POST /instances/{instanceID}/groups/{groupID}/invited-seats", auth.require(s.add))
	mux.HandleFunc("GET /instances/{instanceID}/groups/{groupID}/invited-seats", auth.require(s.list))
	mux.HandleFunc("POST /instances/{instanceID}/invited-seats/{invitationID}/accept", auth.require(s.accept))
}

func (s invitedSeatRoutes) mayManage(w http.ResponseWriter, r *http.Request) (mwanachamaactor.UserManager, bool) {
	instanceID, groupID := r.PathValue("instanceID"), r.PathValue("groupID")
	um, role, err := actorManagerFor(r.Context(), s.reg, instanceID)
	if err == nil && role != agencies.RoleOwner && role != agencies.RoleAgent && !s.residentHolds(r, instanceID, inviteBatchAction) {
		err = agencies.ErrInstanceNotFound
	}
	if err != nil {
		writeInstanceErr(w, err)
		return nil, false
	}
	if s.refuses(r, instanceID, inviteBatchAction) {
		writeErr(w, http.StatusForbidden, "forbidden")
		return nil, false
	}
	if role != agencies.RoleOwner && !callerLeads(r.Context(), um, groupID) {
		writeErr(w, http.StatusForbidden, "forbidden")
		return nil, false
	}
	if _, err := um.GetGroup(r.Context(), groupID); err != nil {
		writeInvitedSeatErr(w, err)
		return nil, false
	}
	return um, true
}

func callerLeads(ctx context.Context, um mwanachamaactor.UserManager, groupID string) bool {
	leads, err := um.IsGroupLeader(ctx, groupID, accounts.IDFromContext(ctx))
	return err == nil && leads
}
