package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	catalog "github.com/aosanya/mwanachama-backend-catalog"
	"github.com/aosanya/mwanachama-backend-shared/dispatch"

	"wakalaserver/internal/agencies"
)

const documentPageSize = 100

type documentView struct {
	Slug      string          `json:"slug"`
	Name      string          `json:"name"`
	Doc       json.RawMessage `json:"doc"`
	WrittenBy string          `json:"written_by"`
	MayChange bool            `json:"may_change"`
	UpdatedAt string          `json:"updated_at"`
}

type documentBody struct {
	Name string          `json:"name"`
	Doc  json.RawMessage `json:"doc"`
}

func (b documentBody) check(slug string) error {
	var object map[string]any
	if !documentSlug.MatchString(slug) || strings.TrimSpace(b.Name) == "" || json.Unmarshal(b.Doc, &object) != nil || object == nil {
		return errBadDocument
	}
	return nil
}

func (k documentDesk) view(ctx context.Context, e catalog.Entry) documentView {
	return documentView{
		Slug: e.Slug, Name: e.Name, Doc: json.RawMessage(e.Doc), WrittenBy: e.SubmittedBy,
		MayChange: k.mayChange(ctx, e.Slug), UpdatedAt: e.UpdatedAt,
	}
}

func (k documentDesk) sees(ctx context.Context, e catalog.Entry) (bool, error) {
	if k.owner() || e.SubmittedBy == "" || e.SubmittedBy == k.caller || k.mayChange(ctx, e.Slug) {
		return true, nil
	}
	writer, err := k.deps.Registry.RoleOf(ctx, k.instanceID, e.SubmittedBy)
	if err == nil && writer == agencies.RoleOwner {
		return true, nil
	}
	return k.sharesAGroupWith(ctx, e.SubmittedBy)
}

func (k documentDesk) sharesAGroupWith(ctx context.Context, personID string) (bool, error) {
	mine, err := k.directory.ListGroupsForActor(ctx, k.caller)
	if err != nil {
		return false, err
	}
	theirs, err := k.directory.ListGroupsForActor(ctx, personID)
	if err != nil {
		return false, err
	}
	held := map[string]bool{}
	for _, a := range mine {
		held[a.GroupID] = true
	}
	for _, a := range theirs {
		if held[a.GroupID] {
			return true, nil
		}
	}
	return false, nil
}

func (k documentDesk) listable(ctx context.Context, e catalog.Entry) (bool, error) {
	if k.composes {
		return k.sees(ctx, e)
	}
	if k.catalogue == skillsCatalogue {
		return true, nil
	}
	whole, err := k.documents.GetEntry(ctx, e.Slug)
	if err != nil {
		return false, err
	}
	a, ok := assignmentOfEntry(whole)
	if !ok {
		return false, nil
	}
	return k.aimedAtPerson(ctx, a, k.caller)
}

func (k documentDesk) seen(ctx context.Context, slug string) (catalog.Entry, error) {
	if !k.composes {
		return k.learnerSees(ctx, slug)
	}
	e, err := k.documents.GetEntry(ctx, slug)
	if err != nil {
		return catalog.Entry{}, err
	}
	ok, err := k.sees(ctx, e)
	if err != nil {
		return catalog.Entry{}, err
	}
	if !ok {
		return catalog.Entry{}, errNoSuchDocument
	}
	return e, nil
}

func listDocuments(w http.ResponseWriter, r *http.Request, k documentDesk) {
	if !k.composes && !k.learnerLists() {
		writeDocumentErr(w, errNoSuchDocument)
		return
	}
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	page, err := k.documents.ListEntries(r.Context(), catalog.ListFilter{Limit: documentPageSize, Offset: max(offset, 0)})
	if err != nil {
		writeDocumentErr(w, err)
		return
	}
	items := []documentView{}
	for _, e := range page {
		ok, err := k.listable(r.Context(), e)
		if err != nil {
			writeDocumentErr(w, err)
			return
		}
		if !ok {
			continue
		}
		whole, err := k.documents.GetEntry(r.Context(), e.Slug)
		if err != nil {
			writeDocumentErr(w, err)
			return
		}
		items = append(items, k.view(r.Context(), whole))
	}
	answer := map[string]any{"items": items}
	if len(page) == documentPageSize {
		answer["next_offset"] = max(offset, 0) + documentPageSize
	}
	writeJSON(w, http.StatusOK, answer)
}

func readDocument(w http.ResponseWriter, r *http.Request, k documentDesk) {
	e, err := k.seen(r.Context(), r.PathValue("slug"))
	if err != nil {
		writeDocumentErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, k.view(r.Context(), e))
}

func putDocument(w http.ResponseWriter, r *http.Request, k documentDesk) {
	slug := r.PathValue("slug")
	var body documentBody
	if err := readJSON(r, &body); err != nil {
		writeReadErr(w, err)
		return
	}
	if err := body.check(slug); err != nil {
		writeDocumentErr(w, err)
		return
	}
	next := catalog.Entry{Slug: slug, Name: strings.TrimSpace(body.Name), Doc: string(body.Doc)}
	held, err := k.documents.GetEntry(r.Context(), slug)
	switch {
	case errors.Is(err, catalog.ErrEntryNotFound):
		k.createDocument(w, r, next)
	case err != nil:
		writeDocumentErr(w, err)
	default:
		k.changeDocument(w, r, held, next)
	}
}

func (k documentDesk) createDocument(w http.ResponseWriter, r *http.Request, next catalog.Entry) {
	if !k.composes {
		writeDocumentErr(w, errNoSuchDocument)
		return
	}
	if k.deps.Permissions == nil && !k.owner() {
		writeDocumentErr(w, errNoGrants)
		return
	}
	next.SubmittedBy = k.caller
	made, err := k.documents.CreateEntry(r.Context(), next)
	if err != nil {
		writeDocumentErr(w, err)
		return
	}
	if err := k.keep(r.Context(), made.Slug, k.caller); err != nil && !k.owner() {
		_ = k.documents.DeleteEntry(catalog.AsAgencyOwner(r.Context()), made.Slug, k.caller)
		writeDocumentErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, k.view(r.Context(), made))
}

func (k documentDesk) refuseChange(ctx context.Context, held catalog.Entry) error {
	if k.composes && k.mayChange(ctx, held.Slug) {
		return nil
	}
	if _, err := k.seen(ctx, held.Slug); err != nil {
		return err
	}
	return dispatch.ErrForbidden
}

func (k documentDesk) changeDocument(w http.ResponseWriter, r *http.Request, held, next catalog.Entry) {
	if err := k.refuseChange(r.Context(), held); err != nil {
		writeDocumentErr(w, err)
		return
	}
	next.SubmittedBy = held.SubmittedBy
	changed, err := k.documents.UpsertEntry(catalog.AsAgencyOwner(r.Context()), next)
	if err != nil {
		writeDocumentErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, k.view(r.Context(), changed))
}

func deleteDocument(w http.ResponseWriter, r *http.Request, k documentDesk) {
	held, err := k.documents.GetEntry(r.Context(), r.PathValue("slug"))
	if err == nil {
		err = k.refuseChange(r.Context(), held)
	}
	if err == nil {
		err = k.documents.DeleteEntry(catalog.AsAgencyOwner(r.Context()), held.Slug, k.caller)
	}
	if err == nil {
		err = k.deps.endRecordGrantsOf(r, documentModule, k.catalogue, held.Slug)
	}
	if err != nil {
		writeDocumentErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
