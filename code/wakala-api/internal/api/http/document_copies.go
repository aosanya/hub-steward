package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"

	catalog "github.com/aosanya/mwanachama-backend-catalog"
	forms "github.com/aosanya/mwanachama-backend-forms"
)

var writingCopies sync.Mutex

type copyBody struct {
	Doc json.RawMessage `json:"doc"`
}

type copyView struct {
	Subject  string          `json:"subject"`
	PersonID string          `json:"person_id"`
	Doc      json.RawMessage `json:"doc"`
}

func (k documentDesk) copyOf(ctx context.Context, subject, personID string) (catalog.Record, bool, error) {
	held, err := k.documents.ListRecords(ctx, subject, "")
	if err != nil {
		return catalog.Record{}, false, err
	}
	for _, r := range held {
		if r.HolderID == personID {
			return r, true, nil
		}
	}
	return catalog.Record{}, false, nil
}

func (k documentDesk) mayWriteCopy(ctx context.Context, personID string) (bool, error) {
	if k.owner() {
		return true, nil
	}
	if !k.composes {
		return false, nil
	}
	return k.leads(ctx, personID)
}

func readCopy(w http.ResponseWriter, r *http.Request, k documentDesk) {
	subject, personID := r.PathValue("subject"), r.PathValue("person_id")
	marker := false
	if personID != k.caller {
		var allowed bool
		var err error
		marker, allowed, err = k.adultAccess(r.Context(), personID)
		if err != nil {
			writeDocumentErr(w, err)
			return
		}
		if !allowed {
			writeDocumentErr(w, errNoSuchDocument)
			return
		}
	}
	held, found, err := k.copyOf(r.Context(), subject, personID)
	if err == nil && !found {
		err = errNoSuchDocument
	}
	if err != nil {
		writeDocumentErr(w, err)
		return
	}
	doc := json.RawMessage(held.Doc)
	if !marker {
		doc = hiddenFromHolder(held.Doc)
	}
	writeJSON(w, http.StatusOK, copyView{Subject: subject, PersonID: personID, Doc: doc})
}

func putCopy(w http.ResponseWriter, r *http.Request, k documentDesk) {
	subject, personID := r.PathValue("subject"), r.PathValue("person_id")
	var body copyBody
	if err := readJSON(r, &body); err != nil {
		writeReadErr(w, err)
		return
	}
	var object map[string]any
	if json.Unmarshal(body.Doc, &object) != nil || object == nil {
		writeDocumentErr(w, errBadDocument)
		return
	}
	if a, found, err := k.assignmentOf(r.Context(), subject); err != nil || found {
		if err != nil {
			writeDocumentErr(w, err)
			return
		}
		var doc map[string]any
		_ = json.Unmarshal(body.Doc, &doc)
		putAssignedCopy(w, r, k, a, doc)
		return
	}
	ok, err := k.mayWriteCopy(r.Context(), personID)
	if err == nil && !ok {
		err = errNoSuchDocument
	}
	if err == nil {
		_, err = k.forms.Get(r.Context(), subject)
		if errors.Is(err, forms.ErrFormNotFound) {
			err = errNoSuchDocument
		}
	}
	if err == nil {
		err = k.writeOnce(r.Context(), subject, personID, string(body.Doc))
	}
	if err != nil {
		writeDocumentErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, copyView{Subject: subject, PersonID: personID, Doc: body.Doc})
}

func (k documentDesk) writeOnce(ctx context.Context, subject, personID, doc string) error {
	writingCopies.Lock()
	defer writingCopies.Unlock()
	_, found, err := k.copyOf(ctx, subject, personID)
	if err != nil {
		return err
	}
	if found {
		return errCopyHeld
	}
	_, err = k.documents.PutRecord(ctx, catalog.Record{SubjectID: subject, HolderID: personID, Doc: doc})
	return err
}

func hiddenFromHolder(doc string) json.RawMessage {
	shown := readObject(doc)
	hideUnmarked(shown)
	text, err := objectText(shown)
	if err != nil {
		return json.RawMessage(doc)
	}
	return json.RawMessage(text)
}
