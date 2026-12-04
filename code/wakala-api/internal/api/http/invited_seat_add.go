package http

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	mwanachamaactor "github.com/aosanya/mwanachama-backend-actor"
	actormodels "github.com/aosanya/mwanachama-backend-actor/models"
	catalog "github.com/aosanya/mwanachama-backend-catalog"

	"wakalaserver/internal/accounts"
	"wakalaserver/internal/agencies"
	"wakalaserver/internal/seatinvites"
)

func invitedSeatKindName(ctx context.Context, reg agencies.Registry, instanceID string) (string, error) {
	settings, err := reg.CatalogManager(ctx, instanceID, formsCatalogMount)
	if err != nil {
		return "", err
	}
	setting, err := settings.GetSetting(ctx, invitedSeatKindSetting)
	if errors.Is(err, catalog.ErrSettingNotFound) {
		return "", nil
	}
	return strings.TrimSpace(setting.Value), err
}

func invitedSeatKindOf(ctx context.Context, reg agencies.Registry, um mwanachamaactor.UserManager, instanceID string) (actormodels.RoleKind, bool, error) {
	name, err := invitedSeatKindName(ctx, reg, instanceID)
	if err != nil || name == "" {
		return actormodels.RoleKind{}, false, err
	}
	kinds, err := um.ListRoleKinds(ctx)
	if err != nil {
		return actormodels.RoleKind{}, false, err
	}
	for _, kind := range kinds {
		if kind.RetiredAt == "" && strings.EqualFold(strings.TrimSpace(kind.Name), name) {
			return kind, true, nil
		}
	}
	return actormodels.RoleKind{}, false, nil
}

func (s invitedSeatRoutes) add(w http.ResponseWriter, r *http.Request) {
	um, ok := s.mayManage(w, r)
	if !ok {
		return
	}
	ctx, instanceID, groupID := r.Context(), r.PathValue("instanceID"), r.PathValue("groupID")
	if s.pending == nil || s.accounts == nil || len(s.links.origins) == 0 || !s.links.project.Configured() {
		writeErr(w, http.StatusServiceUnavailable, "seat invitations are not configured")
		return
	}
	kind, found, err := invitedSeatKindOf(ctx, s.reg, um, instanceID)
	if err != nil {
		writeInvitedSeatErr(w, err)
		return
	}
	if !found {
		writeErr(w, http.StatusUnprocessableEntity, "this agency names no role kind for invited seats")
		return
	}
	var in inviteSeatRequest
	if err := readJSON(r, &in); err != nil {
		writeReadErr(w, err)
		return
	}
	redirect, ok := s.links.redirectFor("", r.Header.Get("Origin"))
	if !ok {
		writeErr(w, http.StatusBadRequest, "that redirect is not one of the member app's addresses")
		return
	}
	group, err := um.GetGroup(ctx, groupID)
	if err != nil {
		writeInvitedSeatErr(w, err)
		return
	}
	sent, status, err := s.invite(ctx, um, instanceID, group.PublicCode, in.Email)
	if err != nil {
		slog.Default().Error("a seat could not be invited", "instance", instanceID, "error", err.Error())
		writeErr(w, http.StatusInternalServerError, "internal error")
		return
	}
	if status != 0 {
		writeErr(w, status, "that address cannot be invited to this seat here")
		return
	}
	pending := seatinvites.Pending{InstanceID: instanceID, InvitationID: sent.Invitation.ID, GroupID: groupID, KindID: kind.ID, Email: sent.Input.Email}
	if err := s.pending.Record(ctx, pending); err != nil {
		slog.Default().Error("a seat invitation could not be recorded", "instance", instanceID, "error", err.Error())
		writeErr(w, http.StatusInternalServerError, "internal error")
		return
	}
	go s.sendPaced([]string{sent.Input.Email}, redirect)
	writeJSON(w, http.StatusAccepted, inviteSeatAnswer{ID: sent.Invitation.ID, Email: sent.Input.Email, State: seatStateInvited})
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

func (s invitedSeatRoutes) invite(ctx context.Context, um mwanachamaactor.UserManager, instanceID, groupCode, email string) (actormodels.InvitationBatchResult, int, error) {
	rows := []mwanachamaactor.InvitationBatchRow{{FirstName: placeholderFirstName, LastName: placeholderLastName, Email: email, GroupCode: groupCode}}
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
		if rows[0].ActorID, err = s.accountFor(ctx, instanceID, check.Input.Email); err != nil {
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
