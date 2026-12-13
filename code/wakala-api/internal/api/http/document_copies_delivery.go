package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"time"

	catalog "github.com/aosanya/mwanachama-backend-catalog"
	"github.com/aosanya/mwanachama-backend-shared/dispatch"
)

const hubTimeLayout = "2006-01-02T15:04:05.000000000Z"

func hubNow() string { return time.Now().UTC().Format(hubTimeLayout) }

func readObject(text string) map[string]any {
	var out map[string]any
	decoder := json.NewDecoder(bytes.NewReader([]byte(text)))
	decoder.UseNumber()
	if decoder.Decode(&out) != nil || out == nil {
		return map[string]any{}
	}
	return out
}

func objectText(doc map[string]any) (string, error) {
	text, err := json.Marshal(doc)
	return string(text), err
}

func (k documentDesk) mayHoldCopy(ctx context.Context, a assignmentDoc, personID string) (bool, error) {
	marker := false
	if personID != k.caller {
		var allowed bool
		var err error
		marker, allowed, err = k.adultAccess(ctx, personID)
		if err != nil {
			return false, err
		}
		if !allowed {
			return false, errNoSuchDocument
		}
	}
	aimed, err := k.aimedAtPerson(ctx, a, personID)
	if err != nil {
		return false, err
	}
	if !aimed {
		return false, errNoSuchDocument
	}
	return marker, nil
}

func (k documentDesk) storeCopy(ctx context.Context, subject, personID string, doc map[string]any) error {
	text, err := objectText(doc)
	if err != nil {
		return err
	}
	_, err = k.documents.PutRecord(ctx, catalog.Record{SubjectID: subject, HolderID: personID, Doc: text})
	return err
}

func (k documentDesk) putAssigned(ctx context.Context, a assignmentDoc, subject, personID string, doc map[string]any, createOnly bool) (map[string]any, error) {
	marker, err := k.mayHoldCopy(ctx, a, personID)
	if err != nil {
		return nil, err
	}
	own := personID == k.caller
	writingCopies.Lock()
	defer writingCopies.Unlock()
	held, found, err := k.copyOf(ctx, subject, personID)
	if err != nil {
		return nil, err
	}
	stored := readObject(held.Doc)
	switch {
	case !found && createOnly:
		if !own && !marker {
			return nil, errNoSuchDocument
		}
		if a.ClosedAt != "" {
			return nil, errAssignmentClosed
		}
		delete(doc, "touched_at")
		if own {
			doc["touched_at"] = hubNow()
		}
		return map[string]any{"created": true, "doc": doc}, k.storeCopy(ctx, subject, personID, doc)
	case !found:
		return nil, errNoSuchDocument
	case createOnly:
		if own {
			stored["touched_at"] = hubNow()
			err = k.storeCopy(ctx, subject, personID, stored)
		}
		return map[string]any{"created": false, "doc": stored}, err
	case !own && a.ClosedAt != "" && sendsAnother(stored, doc):
		return nil, errAssignmentClosed
	case !own:
		changed := withAdultSend(stored, doc, marker)
		return map[string]any{"doc": changed}, k.storeCopy(ctx, subject, personID, changed)
	case a.ClosedAt != "" && sendsAnother(stored, doc):
		return nil, errAssignmentClosed
	}
	for _, field := range []string{"opened_at", "sent_at"} {
		if kept, ok := stored[field].(string); ok && kept != "" {
			doc[field] = kept
		}
	}
	guardMarks(stored, doc)
	doc["touched_at"] = hubNow()
	return map[string]any{"doc": doc}, k.storeCopy(ctx, subject, personID, doc)
}

func putAssignedCopy(w http.ResponseWriter, r *http.Request, k documentDesk, a assignmentDoc, doc map[string]any) {
	subject, personID := r.PathValue("subject"), r.PathValue("person_id")
	reply, err := k.putAssigned(r.Context(), a, subject, personID, doc, r.URL.Query().Get("create_only") == "true")
	if err != nil {
		writeDocumentErr(w, err)
		return
	}
	reply["subject"], reply["person_id"] = subject, personID
	writeJSON(w, http.StatusOK, reply)
}

type copyRow struct {
	PersonID   string          `json:"person_id"`
	PersonName string          `json:"person_name"`
	Doc        json.RawMessage `json:"doc"`
	UpdatedAt  string          `json:"updated_at"`
}

func (k documentDesk) managedAssignment(ctx context.Context, subject string) error {
	a, found, err := k.assignmentOf(ctx, subject)
	if err != nil {
		return err
	}
	if !found {
		return errNoSuchDocument
	}
	led, err := k.leadsAssignment(ctx, a)
	if err != nil {
		return err
	}
	if !led {
		return dispatch.ErrForbidden
	}
	return nil
}

func listCopies(w http.ResponseWriter, r *http.Request, k documentDesk) {
	subject := r.PathValue("subject")
	if err := k.managedAssignment(r.Context(), subject); err != nil {
		writeDocumentErr(w, err)
		return
	}
	held, err := k.documents.ListRecords(r.Context(), subject, "")
	if err != nil {
		writeDocumentErr(w, err)
		return
	}
	items := make([]copyRow, 0, len(held))
	for _, rec := range held {
		row := copyRow{PersonID: rec.HolderID, Doc: json.RawMessage(rec.Doc), UpdatedAt: rec.LastUpdated}
		if actor, err := k.directory.GetActor(r.Context(), rec.HolderID); err == nil {
			row.PersonName = actor.DisplayName
		}
		items = append(items, row)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func notSent(doc string) bool {
	sent, _ := readObject(doc)["sent_at"].(string)
	return sent == ""
}

func dropCopies(w http.ResponseWriter, r *http.Request, k documentDesk) {
	subject := r.PathValue("subject")
	if err := k.managedAssignment(r.Context(), subject); err != nil {
		writeDocumentErr(w, err)
		return
	}
	if r.URL.Query().Get("unsent") != "true" {
		writeDocumentErr(w, errBadDocument)
		return
	}
	writingCopies.Lock()
	defer writingCopies.Unlock()
	dropped, err := k.documents.DeleteRecordsWhere(r.Context(), subject, notSent)
	if err != nil {
		writeDocumentErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"dropped": dropped})
}
