package http

import (
	"context"
	"errors"
	"net/http"
	"time"

	forms "github.com/aosanya/mwanachama-backend-forms"

	"wakalaserver/internal/accounts"
	"wakalaserver/internal/agencies"
	"wakalaserver/internal/guardianship"
)

const (
	guardianChildrenPattern = "GET /instances/{instanceID}/children"
	guardianPagesPattern    = "GET /instances/{instanceID}/children/{child_id}/forms"
	guardianSendPattern     = "POST /instances/{instanceID}/children/{child_id}/forms/{form_id}/work"
)

type guardianDeskFor func(ctx context.Context, instanceID string) (guardianship.Desk, error)

func guardianDeskOf(reg agencies.Registry, pictures *pictureStores) guardianDeskFor {
	return func(ctx context.Context, instanceID string) (guardianship.Desk, error) {
		fm, _, err := formsManagerFor(ctx, reg, instanceID)
		if err != nil {
			return guardianship.Desk{}, err
		}
		actors, err := reg.ActorManager(ctx, instanceID)
		if err != nil {
			return guardianship.Desk{}, err
		}
		return guardianship.Desk{
			Delegations: actors,
			Actors:      actors,
			Pages:       fm,
			Pictures:    instancePictures{stores: pictures, instanceID: instanceID},
			Filer:       sendsNoticed{FormManager: fm, audience: reg, instanceID: instanceID},
			Now:         time.Now,
		}, nil
	}
}

func (d *Deps) registerGuardianSendRoutes(mux *http.ServeMux, reg agencies.Registry, auth callers) {
	if reg == nil {
		return
	}
	handlers := guardianSendHandlers(guardianDeskOf(reg, d.pictureShelf()))
	for pattern, handler := range handlers {
		mux.HandleFunc(pattern, auth.require(handler))
	}
}

func guardianSendHandlers(deskFor guardianDeskFor) map[string]http.HandlerFunc {
	return map[string]http.HandlerFunc{
		guardianChildrenPattern: guardianChildren(deskFor),
		guardianPagesPattern:    guardianPages(deskFor),
		guardianSendPattern:     guardianSend(deskFor),
	}
}

func guardianChildren(deskFor guardianDeskFor) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		desk, err := deskFor(r.Context(), r.PathValue("instanceID"))
		if err != nil {
			writeInstanceErr(w, err)
			return
		}
		children, err := desk.Children(r.Context(), accounts.IDFromContext(r.Context()))
		if err != nil {
			writeGuardianErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": children})
	}
}

func guardianPages(deskFor guardianDeskFor) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		desk, err := deskFor(r.Context(), r.PathValue("instanceID"))
		if err != nil {
			writeInstanceErr(w, err)
			return
		}
		pages, err := desk.PagesFor(r.Context(), accounts.IDFromContext(r.Context()), r.PathValue("child_id"))
		if err != nil {
			writeGuardianErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": pages})
	}
}

func guardianSend(deskFor guardianDeskFor) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Answers []guardianship.Work `json:"answers"`
		}
		if err := readJSON(r, &body); err != nil {
			writeReadErr(w, err)
			return
		}
		desk, err := deskFor(r.Context(), r.PathValue("instanceID"))
		if err != nil {
			writeInstanceErr(w, err)
			return
		}
		kept, err := desk.Send(r.Context(), accounts.IDFromContext(r.Context()), r.PathValue("child_id"), r.PathValue("form_id"), body.Answers)
		if err != nil {
			writeGuardianErr(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, kept)
	}
}

func writeGuardianErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, guardianship.ErrNoSuchChild):
		writeErr(w, http.StatusNotFound, "child not found")
	case errors.Is(err, forms.ErrFormNotFound):
		writeErr(w, http.StatusNotFound, "page not found")
	case errors.Is(err, forms.ErrInvalidAnswer):
		writeErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, forms.ErrFormNotOpen), errors.Is(err, forms.ErrOutsideWindow), errors.Is(err, forms.ErrLockedAfterSend):
		writeErr(w, http.StatusConflict, err.Error())
	default:
		writeInstanceErr(w, err)
	}
}
