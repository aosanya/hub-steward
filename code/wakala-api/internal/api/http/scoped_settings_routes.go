package http

import (
	"context"
	"errors"
	"io"
	"net/http"

	mwanachamaactor "github.com/aosanya/mwanachama-backend-actor"
	actormodels "github.com/aosanya/mwanachama-backend-actor/models"
	"github.com/aosanya/mwanachama-backend-shared/dispatch"

	"wakalaserver/internal/accounts"
	"wakalaserver/internal/agencies"
	"wakalaserver/internal/scopedsettings"
)

const (
	scopedSettingsPath = "/instances/{instanceID}/scoped-settings/{scope}/{id}"
	ownWorkGroupPath   = "/instances/{instanceID}/work-submission/groups/{groupId}"
	ownWorkSeatPath    = "/instances/{instanceID}/work-submission/seats/{seatId}"
	rosterPageSize     = 200
)

type settingsDirectory interface {
	IsGroupLeader(ctx context.Context, groupID, actorID string) (bool, error)
	ListLedGroups(ctx context.Context, actorID string) ([]mwanachamaactor.Group, error)
	ListGroupsForActor(ctx context.Context, actorID string) ([]actormodels.ActorGroupAssignment, error)
	ListGroupMembers(ctx context.Context, groupID string, offset, limit int, search string) (actormodels.GroupMemberPage, error)
}

type settingsDirectories func(ctx context.Context, instanceID string) (settingsDirectory, error)

func registrySettingsDirectories(reg agencies.Registry) settingsDirectories {
	return func(ctx context.Context, instanceID string) (settingsDirectory, error) {
		return reg.ActorManager(ctx, instanceID)
	}
}

func registerScopedSettingsRoutes(mux *http.ServeMux, reg agencies.Registry, store *scopedsettings.Store, dirs settingsDirectories, auth callers) {
	if reg == nil || store == nil || dirs == nil {
		return
	}
	mux.HandleFunc("GET "+scopedSettingsPath, auth.require(readScopedSettings(reg, store)))
	mux.HandleFunc("PUT "+scopedSettingsPath, auth.require(writeScopedSettings(reg, store, dirs)))
	mux.HandleFunc("GET "+ownWorkGroupPath+"/seats", auth.require(listSubmitters(reg, store, dirs)))
	mux.HandleFunc("PUT "+ownWorkGroupPath, auth.require(turnOffOwnWork(reg, store, dirs)))
	mux.HandleFunc("PUT "+ownWorkSeatPath, auth.require(setSubmitsOwnWork(reg, store, dirs)))
}

type leadershipCheck func(ctx context.Context, dir settingsDirectory, caller string) (bool, error)

func leaderOfGroup(groupID string) leadershipCheck {
	return func(ctx context.Context, dir settingsDirectory, caller string) (bool, error) {
		return dir.IsGroupLeader(ctx, groupID, caller)
	}
}

func leaderOfAnyGroup(ctx context.Context, dir settingsDirectory, caller string) (bool, error) {
	led, err := dir.ListLedGroups(ctx, caller)
	return len(led) > 0, err
}

func leaderOfAGroupOfSeat(seatID string) leadershipCheck {
	return func(ctx context.Context, dir settingsDirectory, caller string) (bool, error) {
		seats, err := dir.ListGroupsForActor(ctx, seatID)
		if err != nil {
			return false, err
		}
		for _, seat := range seats {
			if leads, err := dir.IsGroupLeader(ctx, seat.GroupID, caller); err != nil || leads {
				return leads, err
			}
		}
		return false, nil
	}
}

func ownerAlone(context.Context, settingsDirectory, string) (bool, error) {
	return false, nil
}

func leadershipFor(scope scopedsettings.Scope, id string) leadershipCheck {
	switch scope {
	case scopedsettings.School:
		return ownerAlone
	case scopedsettings.Group:
		return leaderOfGroup(id)
	case scopedsettings.Seat:
		return leaderOfAGroupOfSeat(id)
	}
	return leaderOfAnyGroup
}

func ownerOrLeader(ctx context.Context, reg agencies.Registry, dirs settingsDirectories, instanceID string, check leadershipCheck) error {
	role, err := admittedRole(ctx, reg, instanceID)
	if err != nil {
		return err
	}
	if role == agencies.RoleOwner {
		return nil
	}
	dir, err := dirs(ctx, instanceID)
	if err != nil {
		return err
	}
	leads, err := check(ctx, dir, accounts.IDFromContext(ctx))
	if err != nil {
		return err
	}
	if !leads {
		return dispatch.ErrForbidden
	}
	return nil
}

func widerScopes(scope scopedsettings.Scope, id string, r *http.Request) []scopedsettings.Ref {
	refs := []scopedsettings.Ref{{Scope: scope, ID: id}}
	if scope == scopedsettings.School {
		return refs
	}
	if scope == scopedsettings.Task {
		refs = appendNamed(refs, scopedsettings.Seat, r.URL.Query().Get("seat"))
	}
	if scope != scopedsettings.Group {
		refs = appendNamed(refs, scopedsettings.Group, r.URL.Query().Get("group"))
	}
	return appendNamed(refs, scopedsettings.School, r.PathValue("instanceID"))
}

func settingsScope(r *http.Request) (scopedsettings.Scope, bool) {
	scope, ok := scopedsettings.ParseScope(r.PathValue("scope"))
	if scope == scopedsettings.School && r.PathValue("id") != r.PathValue("instanceID") {
		return "", false
	}
	return scope, ok
}

func appendNamed(refs []scopedsettings.Ref, scope scopedsettings.Scope, id string) []scopedsettings.Ref {
	if id == "" {
		return refs
	}
	return append(refs, scopedsettings.Ref{Scope: scope, ID: id})
}

func readScopedSettings(reg agencies.Registry, store *scopedsettings.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, ok := settingsScope(r)
		if !ok {
			writeErr(w, http.StatusNotFound, "unknown scope")
			return
		}
		instanceID := r.PathValue("instanceID")
		if _, err := admittedRole(r.Context(), reg, instanceID); err != nil {
			writeInstanceErr(w, err)
			return
		}
		got, err := store.Resolve(r.Context(), instanceID, widerScopes(scope, r.PathValue("id"), r))
		if err != nil {
			writeInternalErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, got)
	}
}

func writeScopedSettings(reg agencies.Registry, store *scopedsettings.Store, dirs settingsDirectories) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, ok := settingsScope(r)
		if !ok {
			writeErr(w, http.StatusNotFound, "unknown scope")
			return
		}
		instanceID, id := r.PathValue("instanceID"), r.PathValue("id")
		if err := ownerOrLeader(r.Context(), reg, dirs, instanceID, leadershipFor(scope, id)); err != nil {
			writeInstanceErr(w, err)
			return
		}
		patch, ok := readPatch(w, r)
		if !ok {
			return
		}
		row, err := store.Put(r.Context(), instanceID, scope, id, patch)
		if err != nil {
			writeScopedSettingsErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, row)
	}
}

func readPatch(w http.ResponseWriter, r *http.Request) (scopedsettings.Patch, bool) {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		writeReadErr(w, err)
		return scopedsettings.Patch{}, false
	}
	patch, err := scopedsettings.ParsePatch(raw)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return scopedsettings.Patch{}, false
	}
	return patch, true
}

func writeScopedSettingsErr(w http.ResponseWriter, err error) {
	if errors.Is(err, scopedsettings.ErrInvalid) {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeInternalErr(w, err)
}
