package http

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"slices"

	mwanachamaactor "github.com/aosanya/mwanachama-backend-actor"
	catalog "github.com/aosanya/mwanachama-backend-catalog"
	forms "github.com/aosanya/mwanachama-backend-forms"
	"github.com/aosanya/mwanachama-backend-shared/dispatch"

	"wakalaserver/internal/accounts"
	"wakalaserver/internal/agencies"
)

const (
	documentCataloguePath = "/instances/{instanceID}/catalogues/{catalogue}"
	documentEntryPath     = documentCataloguePath + "/entries/{slug}"
	documentKeeperPath    = documentEntryPath + "/keepers/{actor_id}"
	documentCopyPath      = documentCataloguePath + "/copies/{subject}/{person_id}"
	documentCopiesPath    = documentCataloguePath + "/copies/{subject}"
)

var (
	errNoSuchDocument   = errors.New("no such document")
	errBadDocument      = errors.New("a document needs a slug of small letters, digits and dashes, a name and a JSON object")
	errCopyHeld         = errors.New("this person already has a copy")
	errAssignmentClosed = errors.New("this assignment is closed")
	errNoGrants         = errors.New("permissions are not kept on this server")
	documentSlug        = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
)

type documentDesk struct {
	deps       *Deps
	instanceID string
	catalogue  string
	caller     string
	role       string
	composes   bool
	documents  catalog.CatalogManager
	directory  mwanachamaactor.UserManager
	forms      forms.FormManager
}

type documentServe func(http.ResponseWriter, *http.Request, documentDesk)

func (d *Deps) registerDocumentCatalogueRoutes(mux *http.ServeMux, reg agencies.Registry, auth callers) {
	routes := map[string]documentServe{
		"GET " + documentCataloguePath + "/entries": listDocuments,
		"GET " + documentEntryPath:                  readDocument,
		"PUT " + documentEntryPath:                  putDocument,
		"DELETE " + documentEntryPath:               deleteDocument,
		"GET " + documentEntryPath + "/keepers":     listKeepers,
		"PUT " + documentKeeperPath:                 addKeeper,
		"DELETE " + documentKeeperPath:              removeKeeper,
		"GET " + documentCopyPath:                   readCopy,
		"PUT " + documentCopyPath:                   putCopy,
		"GET " + documentCopiesPath:                 listCopies,
		"DELETE " + documentCopiesPath:              dropCopies,
	}
	for pattern, serve := range routes {
		mux.HandleFunc(pattern, auth.require(d.documentHandler(reg, serve)))
	}
}

func (d *Deps) documentHandler(reg agencies.Registry, serve documentServe) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		k, err := d.documentDeskFor(r, reg)
		if err != nil {
			writeDocumentErr(w, err)
			return
		}
		serve(w, withPartition(r, k.instanceID), k)
	}
}

func (d *Deps) documentDeskFor(r *http.Request, reg agencies.Registry) (documentDesk, error) {
	instanceID, name := r.PathValue("instanceID"), r.PathValue("catalogue")
	fm, role, err := formsManagerFor(r.Context(), reg, instanceID)
	if err != nil {
		return documentDesk{}, err
	}
	declared, err := agencies.DocumentCatalogues(r.Context(), reg, instanceID)
	if err != nil {
		return documentDesk{}, err
	}
	if !slices.ContainsFunc(declared, func(c agencies.DocumentCatalogue) bool { return c.Name == name }) {
		return documentDesk{}, errNoSuchDocument
	}
	documents, err := reg.CatalogManager(r.Context(), instanceID, agencies.DocumentCatalogueMount(name))
	if err != nil {
		return documentDesk{}, err
	}
	directory, err := reg.ActorManager(r.Context(), instanceID)
	if err != nil {
		return documentDesk{}, err
	}
	k := documentDesk{
		deps: d, instanceID: instanceID, catalogue: name, role: role,
		caller: accounts.IDFromContext(r.Context()), documents: documents, directory: directory, forms: fm,
	}
	partitioned := withPartition(r, instanceID).Context()
	k.composes = role == agencies.RoleOwner || d.aimAuthorizer(role)(partitioned, aimAction) == nil
	return k, nil
}

func (k documentDesk) owner() bool {
	return k.role == agencies.RoleOwner
}

func (k documentDesk) leads(ctx context.Context, personID string) (bool, error) {
	led, err := k.directory.ListLedGroups(ctx, k.caller)
	if err != nil {
		return false, err
	}
	invited := invitedSeatHolders{reg: k.deps.Registry, directory: k.directory, instanceID: k.instanceID}
	desk := setDesk{caller: k.caller, directory: k.directory, invited: invited}
	for _, group := range led {
		learners, err := desk.learnersOf(ctx, group.ID)
		if err != nil {
			return false, err
		}
		if slices.ContainsFunc(learners, func(t setTarget) bool { return t.ID == personID }) {
			return true, nil
		}
	}
	return false, nil
}

func writeDocumentErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errNoSuchDocument), errors.Is(err, catalog.ErrEntryNotFound):
		writeErr(w, http.StatusNotFound, errNoSuchDocument.Error())
	case errors.Is(err, errBadDocument), errors.Is(err, catalog.ErrInvalidEntry), errors.Is(err, catalog.ErrInvalidRecord):
		writeErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, errCopyHeld), errors.Is(err, errAssignmentClosed), errors.Is(err, catalog.ErrEntryExists):
		writeErr(w, http.StatusConflict, err.Error())
	case errors.Is(err, errNoGrants):
		writeErr(w, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, dispatch.ErrForbidden):
		writeErr(w, http.StatusForbidden, err.Error())
	default:
		writeInstanceErr(w, err)
	}
}
