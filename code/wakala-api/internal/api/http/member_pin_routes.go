package http

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	mwanachamaactor "github.com/aosanya/mwanachama-backend-actor"

	"wakalaserver/internal/accounts"
	"wakalaserver/internal/agencies"
	"wakalaserver/internal/memberpin"
	"wakalaserver/internal/scopedsettings"
)

const (
	memberrenPath  = "/instances/{instanceID}/groups/{group_id}/members"
	memberPinPath  = "/instances/{instanceID}/members/{member_id}/pin"
	signInCodePath = "/instances/{instanceID}/groups/{group_id}/sign-in-codes"
	memberCodePath = "/instances/{instanceID}/members/{member_id}/sign-in-code"
)

type memberDoors struct {
	reg   agencies.Registry
	store *memberpin.Store
	guard *memberPinSignInGuard

	settings  *scopedsettings.Store
	residents residentGrants
}

func registerMemberPinRoutes(mux *http.ServeMux, d *Deps, auth callers) {
	if d.Registry == nil || d.MemberPins == nil {
		return
	}
	doors := memberDoors{reg: d.Registry, store: d.MemberPins, guard: newMemberPinSignInGuard(), settings: d.ScopedSettings, residents: d.residentGrants()}
	mux.HandleFunc("POST "+memberrenPath, auth.require(doors.addMember))
	mux.HandleFunc("PUT "+memberPinPath, auth.require(doors.replacePIN))
	mux.HandleFunc("GET "+signInCodePath, auth.require(doors.listCodes))
	mux.HandleFunc("POST "+memberCodePath, auth.require(doors.replaceCode))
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
	length, err := c.pinLength(ctx, instanceID, groupID)
	if err != nil {
		writeInternalErr(w, err)
		return
	}
	if !memberpin.ValidPIN(in.PIN) || len(in.PIN) != length {
		writeErr(w, http.StatusBadRequest, fmt.Sprintf("a PIN in this group is exactly %d digits", length))
		return
	}
	taken, err := c.nameTaken(ctx, directory, instanceID, name)
	if err != nil {
		writeInternalErr(w, err)
		return
	}
	if taken {
		writeErr(w, http.StatusConflict, "a learner with this name already exists in this agency")
		return
	}
	member, err := directory.CreateActor(ctx, mwanachamaactor.Actor{DisplayName: name})
	if err != nil {
		writeInternalErr(w, err)
		return
	}
	code, err := c.enrol(ctx, directory, instanceID, groupID, member.ID, in.PIN)
	if err != nil {
		c.withdraw(context.WithoutCancel(ctx), directory, instanceID, member.ID)
		writeInternalErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"member_id": member.ID, "sign_in_code": code})
}

func (c memberDoors) nameTaken(ctx context.Context, directory mwanachamaactor.UserManager, instanceID, name string) (bool, error) {
	actors, err := directory.ListActors(ctx)
	if err != nil {
		return false, err
	}
	var sameName []string
	for _, a := range actors {
		if memberpin.SameName(a.DisplayName, name) {
			sameName = append(sameName, a.ID)
		}
	}
	if len(sameName) == 0 {
		return false, nil
	}
	held, err := c.store.Codes(ctx, instanceID, sameName)
	return len(held) > 0, err
}

func (c memberDoors) enrol(ctx context.Context, directory mwanachamaactor.UserManager, instanceID, groupID, memberID, pin string) (string, error) {
	if err := admitMember(ctx, c.reg, c.residents, instanceID, memberID); err != nil {
		return "", err
	}
	if _, err := directory.AssignGroup(ctx, mwanachamaactor.ActorGroupAssignment{ActorID: memberID, GroupID: groupID}); err != nil {
		return "", err
	}
	return c.store.Add(ctx, instanceID, memberID, pin)
}

func (c memberDoors) withdraw(ctx context.Context, directory mwanachamaactor.UserManager, instanceID, memberID string) {
	left := c.reg.Leave(ctx, instanceID, memberID)
	if errors.Is(left, agencies.ErrNothingToLeave) {
		left = nil
	}
	if err := errors.Join(directory.LeaveAllGroups(ctx, memberID), c.residents.release(ctx, instanceID, memberID), left); err != nil {
		slog.Default().Error("a member who could not be added was not fully withdrawn", "instance", instanceID, "member", memberID, "error", err.Error())
	}
}

func (c memberDoors) replaceCode(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	instanceID, memberID := r.PathValue("instanceID"), r.PathValue("member_id")
	if _, found, err := c.store.ForMember(ctx, instanceID, memberID); err != nil || !found || !c.responsibleFor(ctx, instanceID, memberID) {
		writeMemberNotFound(w)
		return
	}
	code, err := c.store.ReplaceCode(ctx, instanceID, memberID)
	if errors.Is(err, memberpin.ErrNoMember) {
		writeMemberNotFound(w)
		return
	}
	if err != nil {
		writeInternalErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sign_in_code": code})
}

type signInCodeRow struct {
	MemberID   string `json:"member_id"`
	SignInCode string `json:"sign_in_code"`
}

func (c memberDoors) listCodes(w http.ResponseWriter, r *http.Request) {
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
	var memberIDs []string
	for offset := 0; ; {
		page, err := directory.ListGroupMembers(ctx, groupID, offset, rosterPageSize, "")
		if err != nil {
			writeInternalErr(w, err)
			return
		}
		for _, m := range page.Items {
			memberIDs = append(memberIDs, m.ActorID)
		}
		offset += len(page.Items)
		if len(page.Items) == 0 || offset >= page.Total {
			break
		}
	}
	codes, err := c.store.Codes(ctx, instanceID, memberIDs)
	if err != nil {
		writeInternalErr(w, err)
		return
	}
	items := []signInCodeRow{}
	for _, id := range memberIDs {
		if code, held := codes[id]; held {
			items = append(items, signInCodeRow{MemberID: id, SignInCode: code})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (c memberDoors) pinLength(ctx context.Context, instanceID, groupID string) (int, error) {
	if c.settings == nil {
		return memberpin.DefaultPINLength, nil
	}
	resolved, err := c.settings.Resolve(ctx, instanceID, []scopedsettings.Ref{{Scope: scopedsettings.Group, ID: groupID}})
	return resolved.PinLength, err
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
		writeErr(w, http.StatusBadRequest, "a PIN is four to six digits")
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
