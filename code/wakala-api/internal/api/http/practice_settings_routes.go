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
	"wakalaserver/internal/practicesettings"
)

const (
	practiceSettingsPath = "/instances/{instanceID}/practice-settings/{scope}/{id}"
	photoTakingGroupPath = "/instances/{instanceID}/photo-taking/groups/{groupId}"
	photoTakingChildPath = "/instances/{instanceID}/photo-taking/children/{childId}"
	rosterPageSize       = 200
)

type practiceGroupDirectory interface {
	IsGroupLeader(ctx context.Context, groupID, actorID string) (bool, error)
	ListLedGroups(ctx context.Context, actorID string) ([]mwanachamaactor.Group, error)
	ListGroupsForActor(ctx context.Context, actorID string) ([]actormodels.ActorGroupAssignment, error)
	ListGroupMembers(ctx context.Context, groupID string, offset, limit int, search string) (actormodels.GroupMemberPage, error)
}

type practiceDirectories func(ctx context.Context, instanceID string) (practiceGroupDirectory, error)

func registryPracticeDirectories(reg agencies.Registry) practiceDirectories {
	return func(ctx context.Context, instanceID string) (practiceGroupDirectory, error) {
		return reg.ActorManager(ctx, instanceID)
	}
}

func registerPracticeSettingsRoutes(mux *http.ServeMux, reg agencies.Registry, store *practicesettings.Store, dirs practiceDirectories, auth callers) {
	if reg == nil || store == nil || dirs == nil {
		return
	}
	mux.HandleFunc("GET "+practiceSettingsPath, auth.require(readPracticeSettings(reg, store)))
	mux.HandleFunc("PUT "+practiceSettingsPath, auth.require(writePracticeSettings(reg, store, dirs)))
	mux.HandleFunc("GET "+photoTakingGroupPath+"/learners", auth.require(listLearners(reg, store, dirs)))
	mux.HandleFunc("PUT "+photoTakingGroupPath, auth.require(turnOffPhotoTaking(reg, store, dirs)))
	mux.HandleFunc("PUT "+photoTakingChildPath, auth.require(setLearnerTakes(reg, store, dirs)))
}

type leadershipCheck func(ctx context.Context, dir practiceGroupDirectory, caller string) (bool, error)

func leadsGroup(groupID string) leadershipCheck {
	return func(ctx context.Context, dir practiceGroupDirectory, caller string) (bool, error) {
		return dir.IsGroupLeader(ctx, groupID, caller)
	}
}

func leadsAnyGroup(ctx context.Context, dir practiceGroupDirectory, caller string) (bool, error) {
	led, err := dir.ListLedGroups(ctx, caller)
	return len(led) > 0, err
}

func leadsAGroupOfChild(childID string) leadershipCheck {
	return func(ctx context.Context, dir practiceGroupDirectory, caller string) (bool, error) {
		seats, err := dir.ListGroupsForActor(ctx, childID)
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

func leadershipFor(scope practicesettings.Scope, id string) leadershipCheck {
	switch scope {
	case practicesettings.Group:
		return leadsGroup(id)
	case practicesettings.Child:
		return leadsAGroupOfChild(id)
	}
	return leadsAnyGroup
}

func ownerOrLeader(ctx context.Context, reg agencies.Registry, dirs practiceDirectories, instanceID string, check leadershipCheck) error {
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

func widerScopes(scope practicesettings.Scope, id string, r *http.Request) []practicesettings.Ref {
	refs := []practicesettings.Ref{{Scope: scope, ID: id}}
	if scope == practicesettings.Page {
		refs = appendNamed(refs, practicesettings.Child, r.URL.Query().Get("child"))
	}
	if scope != practicesettings.Group {
		refs = appendNamed(refs, practicesettings.Group, r.URL.Query().Get("group"))
	}
	return refs
}

func appendNamed(refs []practicesettings.Ref, scope practicesettings.Scope, id string) []practicesettings.Ref {
	if id == "" {
		return refs
	}
	return append(refs, practicesettings.Ref{Scope: scope, ID: id})
}

func readPracticeSettings(reg agencies.Registry, store *practicesettings.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, ok := practicesettings.ParseScope(r.PathValue("scope"))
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

func writePracticeSettings(reg agencies.Registry, store *practicesettings.Store, dirs practiceDirectories) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, ok := practicesettings.ParseScope(r.PathValue("scope"))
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
			writePracticeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, row)
	}
}

func readPatch(w http.ResponseWriter, r *http.Request) (practicesettings.Patch, bool) {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		writeReadErr(w, err)
		return practicesettings.Patch{}, false
	}
	patch, err := practicesettings.ParsePatch(raw)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return practicesettings.Patch{}, false
	}
	return patch, true
}

func writePracticeErr(w http.ResponseWriter, err error) {
	if errors.Is(err, practicesettings.ErrInvalid) {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeInternalErr(w, err)
}

type learnerAnswer struct {
	ChildID      string `json:"childId"`
	Name         string `json:"name"`
	LearnerTakes bool   `json:"learnerTakes"`
}

type learnersAnswer struct {
	Items []learnerAnswer `json:"items"`
}

func groupLearners(ctx context.Context, dir practiceGroupDirectory, store *practicesettings.Store, instanceID, groupID string) (learnersAnswer, error) {
	answer := learnersAnswer{Items: []learnerAnswer{}}
	for offset := 0; ; {
		page, err := dir.ListGroupMembers(ctx, groupID, offset, rosterPageSize, "")
		if err != nil {
			return answer, err
		}
		for _, m := range page.Items {
			resolved, err := store.Resolve(ctx, instanceID, []practicesettings.Ref{{Scope: practicesettings.Child, ID: m.ActorID}, {Scope: practicesettings.Group, ID: groupID}})
			if err != nil {
				return answer, err
			}
			answer.Items = append(answer.Items, learnerAnswer{ChildID: m.ActorID, Name: m.DisplayName, LearnerTakes: resolved.LearnerTakes})
		}
		offset += len(page.Items)
		if len(page.Items) == 0 || offset >= page.Total {
			return answer, nil
		}
	}
}

func listLearners(reg agencies.Registry, store *practicesettings.Store, dirs practiceDirectories) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		instanceID, groupID := r.PathValue("instanceID"), r.PathValue("groupId")
		if err := ownerOrLeader(r.Context(), reg, dirs, instanceID, leadsGroup(groupID)); err != nil {
			writeInstanceErr(w, err)
			return
		}
		dir, err := dirs(r.Context(), instanceID)
		if err != nil {
			writeInternalErr(w, err)
			return
		}
		answer, err := groupLearners(r.Context(), dir, store, instanceID, groupID)
		if err != nil {
			writeInternalErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, answer)
	}
}

type learnerTakesBody struct {
	LearnerTakes *bool `json:"learnerTakes"`
}

func readLearnerTakes(w http.ResponseWriter, r *http.Request) (bool, bool) {
	var body learnerTakesBody
	if err := readJSON(r, &body); err != nil || body.LearnerTakes == nil {
		writeErr(w, http.StatusBadRequest, "learnerTakes is required, true or false")
		return false, false
	}
	return *body.LearnerTakes, true
}

func turnOffPhotoTaking(reg agencies.Registry, store *practicesettings.Store, dirs practiceDirectories) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		instanceID, groupID := r.PathValue("instanceID"), r.PathValue("groupId")
		if err := ownerOrLeader(r.Context(), reg, dirs, instanceID, leadsGroup(groupID)); err != nil {
			writeInstanceErr(w, err)
			return
		}
		learnerTakes, ok := readLearnerTakes(w, r)
		if !ok {
			return
		}
		if learnerTakes {
			writeErr(w, http.StatusBadRequest, "learnerTakes can only be turned off for everyone")
			return
		}
		dir, err := dirs(r.Context(), instanceID)
		if err != nil {
			writeInternalErr(w, err)
			return
		}
		members, err := groupLearners(r.Context(), dir, store, instanceID, groupID)
		if err != nil {
			writeInternalErr(w, err)
			return
		}
		childIDs := make([]string, 0, len(members.Items))
		for _, m := range members.Items {
			childIDs = append(childIDs, m.ChildID)
		}
		if err := store.TurnOffForGroup(r.Context(), instanceID, groupID, childIDs); err != nil {
			writePracticeErr(w, err)
			return
		}
		answer, err := groupLearners(r.Context(), dir, store, instanceID, groupID)
		if err != nil {
			writeInternalErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, answer)
	}
}

func setLearnerTakes(reg agencies.Registry, store *practicesettings.Store, dirs practiceDirectories) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		instanceID, childID := r.PathValue("instanceID"), r.PathValue("childId")
		if err := ownerOrLeader(r.Context(), reg, dirs, instanceID, leadsAGroupOfChild(childID)); err != nil {
			writeInstanceErr(w, err)
			return
		}
		learnerTakes, ok := readLearnerTakes(w, r)
		if !ok {
			return
		}
		patch := practicesettings.Patch{LearnerTakes: practicesettings.Field[bool]{Set: true, Value: &learnerTakes}}
		if _, err := store.Put(r.Context(), instanceID, practicesettings.Child, childID, patch); err != nil {
			writePracticeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"childId": childID, "learnerTakes": learnerTakes})
	}
}
