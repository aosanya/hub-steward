package http

import (
	"context"
	"errors"
	"net/http"
	"strings"

	mwanachamaactor "github.com/aosanya/mwanachama-backend-actor"

	"wakalaserver/internal/accounts"
	"wakalaserver/internal/agencies"
	"wakalaserver/internal/memberpin"
)

const (
	memberrenPath = "/instances/{instanceID}/groups/{group_id}/members"
	memberPinPath = "/instances/{instanceID}/members/{member_id}/pin"
)

type memberDoors struct {
	reg   agencies.Registry
	store *memberpin.Store
	guard *memberPinSignInGuard
}

func registerMemberPinRoutes(mux *http.ServeMux, d *Deps, auth callers) {
	if d.Registry == nil || d.MemberPins == nil {
		return
	}
	doors := memberDoors{reg: d.Registry, store: d.MemberPins, guard: newMemberPinSignInGuard()}
	mux.HandleFunc("POST "+memberrenPath, auth.require(doors.addMember))
	mux.HandleFunc("PUT "+memberPinPath, auth.require(doors.replacePIN))
	mux.HandleFunc("POST "+memberPinSignInPath, memberPinSignIn(d.Registry, d.MemberPins, d.Sessions, d.SessionCookie, doors.guard))
}

func writeMemberNotFound(w http.ResponseWriter) {
	writeErr(w, http.StatusNotFound, "not found")
}

func (c memberDoors) callerOwns(ctx context.Context, instanceID string) bool {
	role, err := c.reg.RoleOf(ctx, instanceID, accounts.IDFromContext(ctx))
	return err == nil && role == agencies.RoleOwner
}

func (c memberDoors) callerLeads(ctx context.Context, directory mwanachamaactor.UserManager, groupIDs ...string) bool {
	caller := accounts.IDFromContext(ctx)
	for _, groupID := range groupIDs {
		if leads, err := directory.IsGroupLeader(ctx, groupID, caller); err == nil && leads {
			return true
		}
	}
	return false
}

func (c memberDoors) addMember(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	instanceID, groupID := r.PathValue("instanceID"), r.PathValue("group_id")
	directory, err := c.reg.ActorManager(ctx, instanceID)
	if err != nil {
		writeMemberNotFound(w)
		return
	}
	if _, err := directory.GetGroup(ctx, groupID); err != nil {
		writeMemberNotFound(w)
		return
	}
	if !c.callerOwns(ctx, instanceID) && !c.callerLeads(ctx, directory, groupID) {
		writeMemberNotFound(w)
		return
	}
	var in struct {
		Name string `json:"name"`
		PIN  string `json:"pin"`
	}
	if err := readJSON(r, &in); err != nil {
		writeReadErr(w, err)
		return
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		writeErr(w, http.StatusBadRequest, "a member needs a name")
		return
	}
	if !memberpin.ValidPIN(in.PIN) {
		writeErr(w, http.StatusBadRequest, "a PIN is exactly four digits")
		return
	}
	member, err := directory.CreateActor(ctx, mwanachamaactor.Actor{DisplayName: name})
	if err != nil {
		writeInternalErr(w, err)
		return
	}
	if _, err := directory.AssignGroup(ctx, mwanachamaactor.ActorGroupAssignment{ActorID: member.ID, GroupID: groupID}); err != nil {
		writeInternalErr(w, err)
		return
	}
	code, err := c.store.Add(ctx, instanceID, member.ID, in.PIN)
	if err != nil {
		writeInternalErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"member_id": member.ID, "sign_in_code": code})
}

func (c memberDoors) responsibleFor(ctx context.Context, instanceID, memberID string) bool {
	directory, err := c.reg.ActorManager(ctx, instanceID)
	if err != nil {
		return false
	}
	if c.callerOwns(ctx, instanceID) {
		return true
	}
	assignments, err := directory.ListGroupsForActor(ctx, memberID)
	if err != nil {
		return false
	}
	groups := make([]string, 0, len(assignments))
	for _, a := range assignments {
		groups = append(groups, a.GroupID)
	}
	return c.callerLeads(ctx, directory, groups...)
}

func (c memberDoors) replacePIN(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	instanceID, memberID := r.PathValue("instanceID"), r.PathValue("member_id")
	if _, found, err := c.store.ForMember(ctx, instanceID, memberID); err != nil || !found || !c.responsibleFor(ctx, instanceID, memberID) {
		writeMemberNotFound(w)
		return
	}
	var in struct {
		PIN string `json:"pin"`
	}
	if err := readJSON(r, &in); err != nil {
		writeReadErr(w, err)
		return
	}
	code, err := c.store.ReplacePIN(ctx, instanceID, memberID, in.PIN)
	if errors.Is(err, memberpin.ErrBadPIN) {
		writeErr(w, http.StatusBadRequest, "a PIN is exactly four digits")
		return
	}
	if errors.Is(err, memberpin.ErrNoMember) {
		writeMemberNotFound(w)
		return
	}
	if err != nil {
		writeInternalErr(w, err)
		return
	}
	c.guard.forgive(code)
	w.WriteHeader(http.StatusNoContent)
}
