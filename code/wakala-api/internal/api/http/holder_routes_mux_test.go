package http

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"testing"

	"wakalaserver/internal/agencies"
	"wakalaserver/internal/memberpin"
)

func (w marksWorld) formLandingIn(t *testing.T, record, prompt, answerType, field string) string {
	t.Helper()
	landsIn := map[string]any{"record": record, "keyed_by": []string{"member", "work"}, "field_map": map[string]string{prompt: field}}
	form := w.created(t, w.forms, w.formBody(map[string]any{"lands_in": landsIn}))
	id, _ := form["id"].(string)
	w.created(t, w.forms+"/"+id+"/questions", map[string]any{"prompt": prompt, "answer_type": answerType})
	return id
}

func (w marksWorld) wireFileSettings(t *testing.T, workForm, markForm string) {
	t.Helper()
	catalog, err := w.deps.Registry.CatalogManager(context.Background(), w.instance, agencies.MountFormRecords)
	if err != nil {
		t.Fatalf("CatalogManager: %v", err)
	}
	for key, value := range map[string]string{
		agencies.FileExpiryWorkFormSetting:   workForm,
		agencies.FileExpirySentPathSetting:   "sent_at",
		agencies.FileExpiryMarkFormSetting:   markForm,
		agencies.FileExpiryMarkedPathSetting: "marked_at",
	} {
		if _, err := catalog.PutSetting(context.Background(), key, value); err != nil {
			t.Fatalf("PutSetting %s: %v", key, err)
		}
	}
}

func (w marksWorld) exportPath(holderID string) string {
	return "/instances/" + w.instance + "/holders/" + holderID + "/export"
}

func TestHolderRoutes_TheExportRouteIsMountedAndRefusesAnAgencyThatIsNotWired(t *testing.T) {
	w := newMarksWorld(t)
	guardian := w.guardianOf(t, w.memberID, true)
	if code := w.call(t, "GET", w.exportPath(w.memberID), nil, guardian).Code; code != http.StatusServiceUnavailable {
		t.Fatalf("the export of an agency without the wiring settings: %d, want 503", code)
	}
}

func TestHolderRoutes_AGuardianExportsTheChildAndAStrangerIsNotFound(t *testing.T) {
	w := newMarksWorld(t)
	workForm := w.formLandingIn(t, "catalog.work", "Page photo", "photo", "photos")
	markForm := w.formLandingIn(t, "catalog.mark", "Comment", "free_text", "comment")
	w.wireFileSettings(t, workForm, markForm)
	guardian := w.guardianOf(t, w.memberID, true)

	if code := w.call(t, "GET", w.exportPath(w.memberID), nil, w.elsewhere).Code; code != http.StatusNotFound {
		t.Fatalf("a stranger exports the child: %d, want 404", code)
	}
	rec := w.call(t, "GET", w.exportPath(w.memberID), nil, guardian)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/zip" {
		t.Fatalf("the guardian exports the child: %d %s %s", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
	archive, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil || len(archive.File) == 0 {
		t.Fatalf("the export is not a zip with a manifest: %v", err)
	}
	if again := w.call(t, "GET", w.exportPath(w.memberID), nil, guardian).Code; again != http.StatusTooManyRequests {
		t.Fatalf("a second export inside the interval: %d, want 429", again)
	}
}

func TestHolderRoutes_ThePictureRouteIsMounted(t *testing.T) {
	w := newMarksWorld(t)
	rec := w.call(t, "POST", "/instances/"+w.instance+"/pictures?kind=canvas", nil, w.member)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("a picture with no bytes: %d %s, want 400 from the route", rec.Code, rec.Body.String())
	}
}

func (w marksWorld) withdrawalPath(memberID string) string {
	return "/instances/" + w.instance + "/members/" + memberID + "/withdrawal"
}

func TestHolderRoutes_AGuardianWithdrawsTheChildAndThePINGoesWithTheMember(t *testing.T) {
	w := newMarksWorld(t)
	pins, err := memberpin.NewStore(w.db)
	if err != nil {
		t.Fatalf("memberpin.NewStore: %v", err)
	}
	w.deps.WithdrawalServices = NewWithdrawalServices(w.deps.Registry, pins)
	w.handler = NewRouter(w.deps)
	if _, err := pins.Add(context.Background(), w.instance, w.memberID, "4821"); err != nil {
		t.Fatalf("Add PIN: %v", err)
	}
	guardian := w.guardianOf(t, w.memberID, true)

	if code := w.call(t, "POST", w.withdrawalPath(w.memberID), nil, w.elsewhere).Code; code != http.StatusNotFound {
		t.Fatalf("a stranger withdraws the child: %d, want 404", code)
	}
	if rec := w.call(t, "POST", w.withdrawalPath(w.memberID), nil, guardian); rec.Code != http.StatusOK {
		t.Fatalf("the guardian withdraws the child: %d %s", rec.Code, rec.Body.String())
	}
	if _, held, err := pins.ForMember(context.Background(), w.instance, w.memberID); err != nil || held {
		t.Fatalf("the PIN after the withdrawal: held %v, err %v", held, err)
	}
	if rec := w.call(t, "POST", w.withdrawalPath(w.memberID), nil, guardian); rec.Code != http.StatusOK {
		t.Fatalf("the second withdrawal: %d %s, want 200 already done", rec.Code, rec.Body.String())
	}
}
