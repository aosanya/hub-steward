package http

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	mwanachamaactor "github.com/aosanya/mwanachama-backend-actor"
	actormodels "github.com/aosanya/mwanachama-backend-actor/models"
)

type invitedSeatRow struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	State           string `json:"state"`
	LinkedSeatCount int    `json:"linked_seat_count"`
}

type invitedSeatsAnswer struct {
	Seats []invitedSeatRow `json:"seats"`
}

func (s invitedSeatRoutes) list(w http.ResponseWriter, r *http.Request) {
	um, ok := s.mayManage(w, r)
	if !ok {
		return
	}
	if s.pending == nil {
		writeErr(w, http.StatusServiceUnavailable, "seat invitations are not configured")
		return
	}
	rows, err := s.seatsOf(r.Context(), um, r.PathValue("instanceID"), r.PathValue("groupID"))
	if err != nil {
		slog.Default().Error("invited seats could not be listed", "error", err.Error())
		writeErr(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusOK, invitedSeatsAnswer{Seats: rows})
}

func (s invitedSeatRoutes) seatsOf(ctx context.Context, um mwanachamaactor.UserManager, instanceID, groupID string) ([]invitedSeatRow, error) {
	rows := []invitedSeatRow{}
	kind, found, err := invitedSeatKindOf(ctx, s.reg, um, instanceID)
	if err != nil || !found {
		return rows, err
	}
	pending, err := s.pending.ForGroup(ctx, instanceID, groupID)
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
			rows = append(rows, invitedSeatRow{ID: p.InvitationID, Name: p.Email, State: seatStateInvited})
		}
	}
	holders, err := um.ListRoleHolders(ctx, kind.ID, true)
	if err != nil {
		return nil, err
	}
	for _, holder := range holders {
		if holder.GroupID == groupID {
			rows = append(rows, invitedSeatRow{ID: holder.ActorID, Name: holderName(holder, emails), State: seatStateActive})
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
