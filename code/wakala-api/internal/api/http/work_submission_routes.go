package http

import (
	"context"
	"net/http"

	"wakalaserver/internal/agencies"
	"wakalaserver/internal/scopedsettings"
)

type submitterRow struct {
	SeatID         string `json:"seatId"`
	Name           string `json:"name"`
	SubmitsOwnWork bool   `json:"submitsOwnWork"`
}

type submittersAnswer struct {
	Items []submitterRow `json:"items"`
}

func groupSubmitters(ctx context.Context, dir settingsDirectory, store *scopedsettings.Store, instanceID, groupID string) (submittersAnswer, error) {
	answer := submittersAnswer{Items: []submitterRow{}}
	for offset := 0; ; {
		page, err := dir.ListGroupMembers(ctx, groupID, offset, rosterPageSize, "")
		if err != nil {
			return answer, err
		}
		for _, m := range page.Items {
			resolved, err := store.Resolve(ctx, instanceID, []scopedsettings.Ref{{Scope: scopedsettings.Seat, ID: m.ActorID}, {Scope: scopedsettings.Group, ID: groupID}})
			if err != nil {
				return answer, err
			}
			answer.Items = append(answer.Items, submitterRow{SeatID: m.ActorID, Name: m.DisplayName, SubmitsOwnWork: resolved.SubmitsOwnWork})
		}
		offset += len(page.Items)
		if len(page.Items) == 0 || offset >= page.Total {
			return answer, nil
		}
	}
}

func listSubmitters(reg agencies.Registry, store *scopedsettings.Store, dirs settingsDirectories) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		instanceID, groupID := r.PathValue("instanceID"), r.PathValue("groupId")
		if err := ownerOrLeader(r.Context(), reg, dirs, instanceID, leaderOfGroup(groupID)); err != nil {
			writeInstanceErr(w, err)
			return
		}
		dir, err := dirs(r.Context(), instanceID)
		if err != nil {
			writeInternalErr(w, err)
			return
		}
		answer, err := groupSubmitters(r.Context(), dir, store, instanceID, groupID)
		if err != nil {
			writeInternalErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, answer)
	}
}

type ownWorkBody struct {
	SubmitsOwnWork *bool `json:"submitsOwnWork"`
}

func readSubmitsOwnWork(w http.ResponseWriter, r *http.Request) (bool, bool) {
	var body ownWorkBody
	if err := readJSON(r, &body); err != nil || body.SubmitsOwnWork == nil {
		writeErr(w, http.StatusBadRequest, "submitsOwnWork is required, true or false")
		return false, false
	}
	return *body.SubmitsOwnWork, true
}

func turnOffOwnWork(reg agencies.Registry, store *scopedsettings.Store, dirs settingsDirectories) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		instanceID, groupID := r.PathValue("instanceID"), r.PathValue("groupId")
		if err := ownerOrLeader(r.Context(), reg, dirs, instanceID, leaderOfGroup(groupID)); err != nil {
			writeInstanceErr(w, err)
			return
		}
		submitsOwnWork, ok := readSubmitsOwnWork(w, r)
		if !ok {
			return
		}
		if submitsOwnWork {
			writeErr(w, http.StatusBadRequest, "submitsOwnWork can only be turned off for everyone")
			return
		}
		dir, err := dirs(r.Context(), instanceID)
		if err != nil {
			writeInternalErr(w, err)
			return
		}
		members, err := groupSubmitters(r.Context(), dir, store, instanceID, groupID)
		if err != nil {
			writeInternalErr(w, err)
			return
		}
		seatIDs := make([]string, 0, len(members.Items))
		for _, m := range members.Items {
			seatIDs = append(seatIDs, m.SeatID)
		}
		if err := store.TurnOffForGroup(r.Context(), instanceID, groupID, seatIDs); err != nil {
			writeScopedSettingsErr(w, err)
			return
		}
		answer, err := groupSubmitters(r.Context(), dir, store, instanceID, groupID)
		if err != nil {
			writeInternalErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, answer)
	}
}

func setSubmitsOwnWork(reg agencies.Registry, store *scopedsettings.Store, dirs settingsDirectories) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		instanceID, seatID := r.PathValue("instanceID"), r.PathValue("seatId")
		if err := ownerOrLeader(r.Context(), reg, dirs, instanceID, leaderOfAGroupOfSeat(seatID)); err != nil {
			writeInstanceErr(w, err)
			return
		}
		submitsOwnWork, ok := readSubmitsOwnWork(w, r)
		if !ok {
			return
		}
		patch := scopedsettings.Patch{SubmitsOwnWork: scopedsettings.Field[bool]{Set: true, Value: &submitsOwnWork}}
		if _, err := store.Put(r.Context(), instanceID, scopedsettings.Seat, seatID, patch); err != nil {
			writeScopedSettingsErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"seatId": seatID, "submitsOwnWork": submitsOwnWork})
	}
}
