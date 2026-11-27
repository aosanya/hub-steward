package http

import (
	"context"
	"net/http"
	"testing"

	agencymodels "github.com/aosanya/mwanachama-backend-agency/models"
)

func (w rowStepWalk) republishUnchanged(t *testing.T) rowStepWalk {
	t.Helper()
	ctx := context.Background()
	current, err := w.manager.GetPublicationForChannel(ctx, agencymodels.DefaultChannel)
	if err != nil {
		t.Fatalf("live publication: %v", err)
	}
	draft, err := w.manager.CreateDraft(ctx, "republish "+current.Tag, current.Tag, "publication")
	if err != nil {
		t.Fatalf("fork %s: %v", current.Tag, err)
	}
	next := w.stepRunWalk
	next.draftID = draft.ID
	next.publish(t)
	live, err := liveDraftOf(ctx, w.manager)
	if err != nil {
		t.Fatalf("liveDraftOf: %v", err)
	}
	if live == w.liveID {
		t.Fatal("the republish left the live draft where it was")
	}
	w.liveID = live
	return w
}

func (w rowStepWalk) editsTo(t *testing.T, rowID, tender string) {
	t.Helper()
	rec := w.send(t, w.people["Liaison"], "edit", map[string]any{"row_id": rowID, "answers": map[string]string{"Tender": tender}})
	if rec.Code != http.StatusCreated {
		t.Fatalf("the editing role edits a row made before the republish: %d %s, want 201", rec.Code, rec.Body.String())
	}
	current := w.rows(t, "")
	if len(current) != 1 || current[0].Replaces != rowID || w.promptsOfRow(t, current[0])["Tender"] != tender {
		t.Fatalf("the current rows = %+v, want the row replacing %s", current, rowID)
	}
}

func TestRepublishedRowRole_ARowMadeUnderTheFirstVersionIsEditedAfterARepublish(t *testing.T) {
	w := newRowStepWalk(t, nil)
	original := w.seedRow(t, "Road survey", "order-7")
	w = w.republishUnchanged(t)

	w.editsTo(t, original.ID, "Road survey, phase 2")
}

func TestRepublishedRowRole_ARowMadeUnderTheFirstVersionIsEditedAfterTwoRepublishes(t *testing.T) {
	w := newRowStepWalk(t, nil)
	original := w.seedRow(t, "Road survey", "order-7")
	w = w.republishUnchanged(t).republishUnchanged(t)

	w.editsTo(t, original.ID, "Road survey, phase 3")
}

func TestRepublishedRowRole_AnEditMadeAfterTheRepublishIsEditedAgain(t *testing.T) {
	w := newRowStepWalk(t, nil)
	original := w.seedRow(t, "Road survey", "order-7")
	w = w.republishUnchanged(t)
	w.editsTo(t, original.ID, "Road survey, phase 2")

	edited := w.rows(t, "")[0]
	w = w.republishUnchanged(t)
	w.editsTo(t, edited.ID, "Road survey, phase 3")
}
