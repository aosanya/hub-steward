package http

import (
	"context"
	"errors"
	"net/http"

	mwanachamaactor "github.com/aosanya/mwanachama-backend-actor"

	"wakalaserver/internal/accounts"
	"wakalaserver/internal/agencies"
	"wakalaserver/internal/standing"
)

const (
	standingGroupPrefix = "/instances/{instanceID}/groups/{group_id}"
	passmarkPath        = standingGroupPrefix + "/concepts/{concept_id}/passmark"
)

var (
	errGroupUnknown  = errors.New("no such group")
	errMemberUnknown = errors.New("no such member")
)

type standingDesk struct {
	caller    string
	directory mwanachamaactor.UserManager
	book      standing.Book
	invited   invitedSeatHolders
}

func (d *Deps) registerStandingRoutes(mux *http.ServeMux, reg agencies.Registry, auth callers) {
	if reg == nil {
		return
	}
	mux.HandleFunc("PUT "+passmarkPath, auth.require(standingHandler(reg, putPassmark)))
	mux.HandleFunc("GET "+passmarkPath, auth.require(standingHandler(reg, readPassmark)))
	mux.HandleFunc("POST "+extraMarksPath, auth.require(standingHandler(reg, postExtraMarks)))
	mux.HandleFunc("GET "+memberStandingsPath, auth.require(standingHandler(reg, readMemberStandings)))
	mux.HandleFunc("GET "+groupStandingsPath, auth.require(standingHandler(reg, readGroupStandings)))
}

func standingHandler(reg agencies.Registry, serve func(http.ResponseWriter, *http.Request, standingDesk)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		desk, err := openStandingDesk(r.Context(), reg, r.PathValue("instanceID"))
		if err != nil {
			writeStandingErr(w, err)
			return
		}
		serve(w, r, desk)
	}
}

func openStandingDesk(ctx context.Context, reg agencies.Registry, instanceID string) (standingDesk, error) {
	directory, err := reg.ActorManager(ctx, instanceID)
	if err != nil {
		return standingDesk{}, err
	}
	records, err := reg.CatalogManager(ctx, instanceID, formsCatalogMount)
	if err != nil {
		return standingDesk{}, err
	}
	invited := invitedSeatHolders{reg: reg, directory: directory, instanceID: instanceID}
	return standingDesk{caller: accounts.IDFromContext(ctx), directory: directory, book: standing.NewBook(records), invited: invited}, nil
}

func writeStandingErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errGroupUnknown), errors.Is(err, errMemberUnknown), errors.Is(err, standing.ErrNoPassmark), errors.Is(err, standing.ErrNoRound):
		writeErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, errMarkOwnWork):
		writeErr(w, http.StatusForbidden, err.Error())
	case errors.Is(err, standing.ErrInvalid):
		writeErr(w, http.StatusBadRequest, err.Error())
	default:
		writeInstanceErr(w, err)
	}
}

func (k standingDesk) mustMentor(ctx context.Context, groupID string) error {
	leads, err := k.directory.IsGroupLeader(ctx, groupID, k.caller)
	if err != nil {
		return err
	}
	if !leads {
		return errGroupUnknown
	}
	return nil
}

type passmarkGiven struct {
	Total   int `json:"total"`
	Percent int `json:"passmark_percent"`
}

func putPassmark(w http.ResponseWriter, r *http.Request, k standingDesk) {
	ctx := r.Context()
	groupID := r.PathValue("group_id")
	if err := k.mustMentor(ctx, groupID); err != nil {
		writeStandingErr(w, err)
		return
	}
	var given passmarkGiven
	if err := readJSON(r, &given); err != nil {
		writeReadErr(w, err)
		return
	}
	set, err := k.book.SetPassmark(ctx, standing.Passmark{GroupID: groupID, ConceptID: r.PathValue("concept_id"), Total: given.Total, Percent: given.Percent, SetBy: k.caller})
	if err != nil {
		writeStandingErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, set)
}

func readPassmark(w http.ResponseWriter, r *http.Request, k standingDesk) {
	ctx := r.Context()
	groupID := r.PathValue("group_id")
	if err := k.mustMentor(ctx, groupID); err != nil {
		writeStandingErr(w, err)
		return
	}
	held, err := k.book.PassmarkOf(ctx, groupID, r.PathValue("concept_id"))
	if err != nil {
		writeStandingErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, held)
}
