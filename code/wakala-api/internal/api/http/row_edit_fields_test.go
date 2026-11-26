package http

import (
	"context"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	mwanachamaagency "github.com/aosanya/mwanachama-backend-agency"
	agencymodels "github.com/aosanya/mwanachama-backend-agency/models"
)

func editQuestions() []agencymodels.StepQuestion {
	return []agencymodels.StepQuestion{
		{Prompt: "Issuer", AnswerType: agencymodels.AnswerFreeText},
		{Prompt: "Closing date", AnswerType: agencymodels.AnswerFreeText},
		{Prompt: "Estimated value", AnswerType: agencymodels.AnswerFreeText},
		{Prompt: "Outcome", AnswerType: agencymodels.AnswerFreeText, Required: true},
	}
}

func everyTenderAnswer() map[string]string {
	return map[string]string{
		"Issuer": "Ministry of Works", "Closing date": "2026-12-01",
		"Estimated value": "ninety thousand", "Outcome": "Open",
	}
}

func newEditWalkAsking(t *testing.T, questions []agencymodels.StepQuestion) reachWalk {
	t.Helper()
	shape := func(w stepRunWalk, r *agencymodels.Record) { r.Questions = questions }
	return reachWalk{rowStepWalk: newRowStepWalk(t, shape)}
}

func newEditWalk(t *testing.T) reachWalk {
	t.Helper()
	return newEditWalkAsking(t, editQuestions())
}

func (w reachWalk) liveNow(t *testing.T) (string, agencymodels.Record) {
	t.Helper()
	ctx := context.Background()
	live, err := liveDraftOf(ctx, w.manager)
	if err != nil {
		t.Fatalf("liveDraftOf: %v", err)
	}
	record, err := liveRecordByCode(ctx, w.manager, live, w.record.Code)
	if err != nil {
		t.Fatalf("liveRecordByCode: %v", err)
	}
	return live, record
}

func (w reachWalk) seedAnswered(t *testing.T, ctx context.Context, row agencymodels.RecordRow, tags ...string) agencymodels.RecordRow {
	t.Helper()
	live, record := w.liveNow(t)
	row.DraftID, row.RecordID, row.AddedBy = live, record.ID, "seed"
	row.RoleID = addingRoleOf(t, w.manager, live, record)
	for _, tag := range tags {
		row.Tags = append(row.Tags, w.tagID(t, tag))
	}
	stored, err := w.manager.CreateRecordRow(ctx, row)
	if err != nil {
		t.Fatalf("seed row: %v", err)
	}
	return stored
}

func (w reachWalk) seedEveryAnswer(t *testing.T, tags ...string) agencymodels.RecordRow {
	t.Helper()
	return w.seedAnswered(t, context.Background(), agencymodels.RecordRow{Answers: everyTenderAnswer()}, tags...)
}

func (w reachWalk) stepEdit(t *testing.T, as *http.Cookie, row agencymodels.RecordRow, answers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	return w.send(t, as, "edit", map[string]any{"row_id": row.ID, "answers": answers})
}

func (w reachWalk) directEdit(t *testing.T, as *http.Cookie, row agencymodels.RecordRow, answers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	path := "/instances/" + w.instance + "/live-records/" + w.record.Key + "/rows"
	return w.call(t, "POST", path, map[string]any{"answers": answers, "replaces": row.ID}, as)
}

type editPath struct {
	name   string
	editor func(t *testing.T, w reachWalk, role string) *http.Cookie
	edit   func(w reachWalk, t *testing.T, as *http.Cookie, row agencymodels.RecordRow, answers map[string]string) *httptest.ResponseRecorder
}

var bothEditPaths = []editPath{
	{
		name:   "the Edit step",
		editor: func(t *testing.T, w reachWalk, role string) *http.Cookie { return w.personWith(t, "editor", role) },
		edit:   reachWalk.stepEdit,
	},
	{
		name: "the direct edit",
		editor: func(t *testing.T, w reachWalk, role string) *http.Cookie {
			w.ownerSeatedAs(t, role)
			return w.owner
		},
		edit: reachWalk.directEdit,
	},
}

func (w reachWalk) currentRows(t *testing.T) []agencymodels.RecordRow {
	t.Helper()
	ctx := context.Background()
	drafts, err := draftsOfEveryPublication(ctx, w.manager)
	if err != nil {
		t.Fatalf("drafts: %v", err)
	}
	rows, err := currentRowsOfRecord(ctx, w.manager, drafts, w.record.Code)
	if err != nil {
		t.Fatalf("currentRowsOfRecord: %v", err)
	}
	return rows
}

func (w reachWalk) replacementOf(t *testing.T, old agencymodels.RecordRow) agencymodels.RecordRow {
	t.Helper()
	for _, row := range w.currentRows(t) {
		if row.Replaces == old.ID {
			return row
		}
	}
	t.Fatalf("no current row replaces %s", old.ID)
	return agencymodels.RecordRow{}
}

func (w reachWalk) wantAnswers(t *testing.T, who string, row agencymodels.RecordRow, want map[string]string) {
	t.Helper()
	got := w.promptsOfRow(t, row)
	maps.DeleteFunc(got, func(_, value string) bool { return value == "" })
	kept := maps.Clone(want)
	maps.DeleteFunc(kept, func(_, value string) bool { return value == "" })
	if !maps.Equal(got, kept) {
		t.Errorf("%s: the replacing row holds %v, want %v", who, got, kept)
	}
}

func (w reachWalk) wantUntouched(t *testing.T, who string, old agencymodels.RecordRow) {
	t.Helper()
	rows := w.currentRows(t)
	if len(rows) != 1 || rows[0].ID != old.ID {
		t.Errorf("%s: current rows are %v, want only the old row %s", who, rows, old.ID)
	}
}

func changed(answers map[string]string, changes map[string]string) map[string]string {
	out := maps.Clone(answers)
	maps.Copy(out, changes)
	return out
}

func wantRefusalNaming(t *testing.T, who string, rec *httptest.ResponseRecorder, field string) {
	t.Helper()
	if rec.Code != http.StatusBadRequest && rec.Code != http.StatusForbidden {
		t.Errorf("%s: %d %s, want a refusal", who, rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), field) {
		t.Errorf("%s: refusal %q does not name %s", who, rec.Body.String(), field)
	}
}

func wantSaved(t *testing.T, who string, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != http.StatusCreated {
		t.Fatalf("%s: %d %s, want 201", who, rec.Code, rec.Body.String())
	}
}

func TestAnEditChangesTheFieldItMayEditAndCarriesEveryOtherFieldOverWithoutViewingAny(t *testing.T) {
	for _, path := range bothEditPaths {
		t.Run(path.name, func(t *testing.T) {
			w := newEditWalk(t)
			w.roleCarrying(t, "Outcome clerk", "edit.outcome")
			editor := path.editor(t, w, "Outcome clerk")
			old := w.seedEveryAnswer(t, "emea")

			wantSaved(t, path.name, path.edit(w, t, editor, old, map[string]string{"Outcome": "Won"}))

			w.wantAnswers(t, path.name, w.replacementOf(t, old), changed(everyTenderAnswer(), map[string]string{"Outcome": "Won"}))
		})
	}
}

func TestAnEditWithEveryCodeChangesAnyFieldAndClearsOneSentEmpty(t *testing.T) {
	changes := map[string]string{"Issuer": "Ministry of Health", "Closing date": ""}
	for _, path := range bothEditPaths {
		t.Run(path.name, func(t *testing.T) {
			w := newEditWalk(t)
			w.roleCarrying(t, "Bid manager", "edit.*")
			editor := path.editor(t, w, "Bid manager")
			old := w.seedEveryAnswer(t, "emea")

			wantSaved(t, path.name, path.edit(w, t, editor, old, changes))

			w.wantAnswers(t, path.name, w.replacementOf(t, old), changed(everyTenderAnswer(), changes))
		})
	}
}

func TestAnEditCarriesARequiredFieldTheRoleCannotEdit(t *testing.T) {
	questions := editQuestions()
	questions[0].Required = true
	for _, path := range bothEditPaths {
		t.Run(path.name, func(t *testing.T) {
			w := newEditWalkAsking(t, questions)
			w.roleCarrying(t, "Outcome clerk", "edit.outcome")
			editor := path.editor(t, w, "Outcome clerk")
			old := w.seedEveryAnswer(t, "emea")

			wantSaved(t, path.name, path.edit(w, t, editor, old, map[string]string{"Outcome": "Won"}))

			w.wantAnswers(t, path.name, w.replacementOf(t, old), changed(everyTenderAnswer(), map[string]string{"Outcome": "Won"}))
		})
	}
}

func TestAnEditSendingAFieldTheRoleCannotEditIsRefusedNamingItAndStoresNothing(t *testing.T) {
	for _, path := range bothEditPaths {
		t.Run(path.name, func(t *testing.T) {
			w := newEditWalk(t)
			w.roleCarrying(t, "Outcome clerk", "edit.outcome", "view.*")
			editor := path.editor(t, w, "Outcome clerk")
			old := w.seedEveryAnswer(t, "emea")

			rec := path.edit(w, t, editor, old, map[string]string{"Outcome": "Won", "Estimated value": "1"})

			wantRefusalNaming(t, path.name, rec, "Estimated value")
			w.wantUntouched(t, path.name, old)
		})
	}
}

func TestAnEditEchoingTheOldValueOfAFieldTheRoleCannotEditIsRefused(t *testing.T) {
	for _, path := range bothEditPaths {
		t.Run(path.name, func(t *testing.T) {
			w := newEditWalk(t)
			w.roleCarrying(t, "Outcome clerk", "edit.outcome")
			editor := path.editor(t, w, "Outcome clerk")
			old := w.seedEveryAnswer(t, "emea")

			rec := path.edit(w, t, editor, old, map[string]string{"Outcome": "Won", "Issuer": everyTenderAnswer()["Issuer"]})

			wantRefusalNaming(t, path.name, rec, "Issuer")
			w.wantUntouched(t, path.name, old)
		})
	}
}

func TestADirectEditNamingAFieldTheRoleCannotEditByItsCodeOrKeyIsRefused(t *testing.T) {
	w := newEditWalk(t)
	w.roleCarrying(t, "Outcome clerk", "edit.outcome")
	w.ownerSeatedAs(t, "Outcome clerk")
	old := w.seedEveryAnswer(t, "emea")
	_, record := w.liveNow(t)
	value := record.Questions[2]

	for _, name := range []string{value.Code, value.Key} {
		rec := w.directEdit(t, w.owner, old, map[string]string{"Outcome": "Won", name: "1"})

		wantRefusalNaming(t, "a field named "+name, rec, "Estimated value")
	}
	w.wantUntouched(t, "a field named by code or key", old)
}

func TestAnEditWithAnEmptyValueForAFieldTheRoleCannotEditKeepsTheOldValue(t *testing.T) {
	for _, path := range bothEditPaths {
		t.Run(path.name, func(t *testing.T) {
			w := newEditWalk(t)
			w.roleCarrying(t, "Outcome clerk", "edit.outcome")
			editor := path.editor(t, w, "Outcome clerk")
			old := w.seedEveryAnswer(t, "emea")

			wantSaved(t, path.name, path.edit(w, t, editor, old, map[string]string{"Outcome": "Won", "Estimated value": ""}))

			w.wantAnswers(t, path.name, w.replacementOf(t, old), changed(everyTenderAnswer(), map[string]string{"Outcome": "Won"}))
		})
	}
}

func TestAnEditKeepsTheOldRowsTagsAndLeavesOtherRowsAlone(t *testing.T) {
	for _, path := range bothEditPaths {
		t.Run(path.name, func(t *testing.T) {
			w := newEditWalk(t)
			w.roleCarrying(t, "Outcome clerk", "edit.outcome")
			editor := path.editor(t, w, "Outcome clerk")
			old := w.seedEveryAnswer(t, "emea", "apac")
			other := w.seedAnswered(t, context.Background(), agencymodels.RecordRow{Answers: map[string]string{"Issuer": "Another", "Outcome": "Open"}}, "emea")

			wantSaved(t, path.name, path.edit(w, t, editor, old, map[string]string{"Outcome": "Won"}))

			next := w.replacementOf(t, old)
			if !slices.Equal(next.Tags, old.Tags) {
				t.Errorf("%s: the replacing row carries tags %v, want the old row's %v", path.name, next.Tags, old.Tags)
			}
			if !slices.ContainsFunc(w.currentRows(t), func(row agencymodels.RecordRow) bool {
				return row.ID == other.ID && maps.Equal(row.Answers, other.Answers)
			}) {
				t.Errorf("%s: the other row %s changed", path.name, other.ID)
			}
		})
	}
}

func TestAnEditOfARowTheEditorDoesNotReachStoresNothing(t *testing.T) {
	for _, path := range bothEditPaths {
		t.Run(path.name, func(t *testing.T) {
			w := newEditWalk(t)
			w.roleCarrying(t, "Outcome clerk", "edit.outcome")
			editor := path.editor(t, w, "Outcome clerk")
			old := w.seedEveryAnswer(t, "apac")

			rec := path.edit(w, t, editor, old, map[string]string{"Outcome": "Won"})

			refusedAsNotACurrentRow(t, path.name, rec)
			w.wantUntouched(t, path.name, old)
		})
	}
}

func TestADirectEditReturnsOnlyTheFieldsTheEditorMayView(t *testing.T) {
	cases := []struct {
		name  string
		codes []string
		want  map[string]string
	}{
		{name: "a blind editor", codes: []string{"edit.outcome"}, want: map[string]string{}},
		{name: "an editor viewing one field", codes: []string{"edit.outcome", "view.issuer"}, want: map[string]string{"Issuer": "Ministry of Works"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newEditWalk(t)
			w.roleCarrying(t, "Editor", c.codes...)
			w.ownerSeatedAs(t, "Editor")
			old := w.seedEveryAnswer(t, "emea")

			rec := w.directEdit(t, w.owner, old, map[string]string{"Outcome": "Won"})

			wantSaved(t, c.name, rec)
			var returned agencymodels.RecordRow
			decodeInto(t, rec, &returned)
			w.wantAnswers(t, c.name+" is returned", returned, c.want)
			w.wantAnswers(t, c.name+" stored", w.replacementOf(t, old), changed(everyTenderAnswer(), map[string]string{"Outcome": "Won"}))
		})
	}
}

func (w reachWalk) nowAsksANumberFor(t *testing.T, at int) {
	t.Helper()
	ctx := context.Background()
	draft, err := w.manager.GetRecord(ctx, w.record.ID)
	if err != nil {
		t.Fatalf("GetRecord: %v", err)
	}
	draft.Questions[at].AnswerType = agencymodels.AnswerNumber
	if _, err := w.manager.UpdateRecord(ctx, draft); err != nil {
		t.Fatalf("UpdateRecord: %v", err)
	}
	w.publish(t)
}

func TestACarriedValueTheRecordNoLongerAcceptsRefusesTheEditWithoutShowingIt(t *testing.T) {
	cases := map[string]map[string]string{
		"left out":   {"Outcome": "Won"},
		"sent empty": {"Outcome": "Won", "Estimated value": ""},
	}
	for _, path := range bothEditPaths {
		for name, answers := range cases {
			t.Run(path.name+", "+name, func(t *testing.T) {
				w := newEditWalk(t)
				w.roleCarrying(t, "Outcome clerk", "edit.outcome")
				editor := path.editor(t, w, "Outcome clerk")
				old := w.seedEveryAnswer(t, "emea")
				w.nowAsksANumberFor(t, 2)

				rec := path.edit(w, t, editor, old, answers)

				wantRefusalNaming(t, path.name, rec, "Estimated value")
				if strings.Contains(rec.Body.String(), "ninety thousand") {
					t.Errorf("%s: refusal %q shows a value the editor may not view", path.name, rec.Body.String())
				}
				w.wantUntouched(t, path.name, old)
			})
		}
	}
}

func TestARefusedValueTheEditorSentIsStillExplained(t *testing.T) {
	for _, path := range bothEditPaths {
		t.Run(path.name, func(t *testing.T) {
			w := newEditWalk(t)
			w.roleCarrying(t, "Estimator", "edit.estimated_value", "edit.outcome")
			editor := path.editor(t, w, "Estimator")
			old := w.seedEveryAnswer(t, "emea")
			w.nowAsksANumberFor(t, 2)

			rec := path.edit(w, t, editor, old, map[string]string{"Estimated value": "a lot"})

			wantRefusalNaming(t, path.name, rec, "is a number")
			w.wantUntouched(t, path.name, old)
		})
	}
}

func placedQuestions() []agencymodels.StepQuestion {
	return []agencymodels.StepQuestion{
		{Prompt: "Site", AnswerType: agencymodels.AnswerAddress, AllowFreeText: true},
		{Prompt: "Outcome", AnswerType: agencymodels.AnswerFreeText, Required: true},
	}
}

func TestAnEditCarriesThePlaceReferenceWithItsWordsAndDropsItWhenTheyChange(t *testing.T) {
	cases := []struct {
		name    string
		answers map[string]string
		wantRef string
	}{
		{name: "another field changes", answers: map[string]string{"Outcome": "Won"}, wantRef: "street:Main"},
		{name: "the same words are sent", answers: map[string]string{"Site": "Main 2"}, wantRef: "street:Main"},
		{name: "the words change", answers: map[string]string{"Site": "Harbour 9"}, wantRef: ""},
	}
	for _, path := range bothEditPaths {
		for _, c := range cases {
			t.Run(path.name+", "+c.name, func(t *testing.T) {
				w := newEditWalkAsking(t, placedQuestions())
				w.roleCarrying(t, "Surveyor", "edit.*")
				editor := path.editor(t, w, "Surveyor")
				old := w.seedAnswered(t, context.Background(), agencymodels.RecordRow{
					Answers: map[string]string{"Site": "Main 2", "Outcome": "Open"}, PlaceRefs: map[string]string{"Site": "street:Main"},
				}, "emea")

				wantSaved(t, c.name, path.edit(w, t, editor, old, c.answers))

				got := promptKeyed(w.fieldPrompts(t), w.replacementOf(t, old).PlaceRefs)["Site"]
				if got != c.wantRef {
					t.Errorf("%s: the replacing row holds place reference %q, want %q", c.name, got, c.wantRef)
				}
			})
		}
	}
}

func TestAnEditCarriesTheDetailsTheAgencyAdded(t *testing.T) {
	for _, path := range bothEditPaths {
		t.Run(path.name, func(t *testing.T) {
			w := newEditWalk(t)
			w.roleCarrying(t, "Outcome clerk", "edit.outcome")
			editor := path.editor(t, w, "Outcome clerk")
			ctx := context.Background()
			settings, err := w.deps.Registry.CatalogManager(ctx, w.instance, formsCatalogMount)
			if err != nil {
				t.Fatalf("CatalogManager: %v", err)
			}
			chosen := `{"details":[{"prompt":"Reference","on":true,"required":true,"own":true}]}`
			if _, err := settings.PutSetting(ctx, registerDetailsKeyPrefix+w.record.Code, chosen); err != nil {
				t.Fatalf("PutSetting: %v", err)
			}
			answers := changed(everyTenderAnswer(), map[string]string{"Reference": "T-77"})
			allowing := mwanachamaagency.WithRowAllowance(ctx, mwanachamaagency.RowAllowance{
				Extra: []mwanachamaagency.ExtraDetail{{Prompt: "Reference", Required: true}},
			})
			old := w.seedAnswered(t, allowing, agencymodels.RecordRow{Answers: answers}, "emea")

			wantSaved(t, path.name, path.edit(w, t, editor, old, map[string]string{"Outcome": "Won"}))

			w.wantAnswers(t, path.name, w.replacementOf(t, old), changed(answers, map[string]string{"Outcome": "Won"}))
		})
	}
}

func TestAnEditDoesNotCheckACarriedPersonAgainstTheMemberList(t *testing.T) {
	questions := []agencymodels.StepQuestion{
		{Prompt: "Lead", AnswerType: agencymodels.AnswerSingleChoice, OptionsFrom: "members"},
		{Prompt: "Outcome", AnswerType: agencymodels.AnswerFreeText, Required: true},
	}
	for _, path := range bothEditPaths {
		t.Run(path.name, func(t *testing.T) {
			w := newEditWalkAsking(t, questions)
			w.roleCarrying(t, "Outcome clerk", "edit.outcome")
			editor := path.editor(t, w, "Outcome clerk")
			old := w.seedAnswered(t, context.Background(), agencymodels.RecordRow{
				Answers: map[string]string{"Lead": "someone-who-left", "Outcome": "Open"},
			}, "emea")

			wantSaved(t, path.name, path.edit(w, t, editor, old, map[string]string{"Outcome": "Won"}))

			w.wantAnswers(t, path.name, w.replacementOf(t, old), map[string]string{"Lead": "someone-who-left", "Outcome": "Won"})
		})
	}
}
