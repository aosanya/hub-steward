package http

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	catalog "github.com/aosanya/mwanachama-backend-catalog"
	formsmodels "github.com/aosanya/mwanachama-backend-forms/models"

	"wakalaserver/internal/standing"
)

const (
	markLatestSubject  = "mark"
	markHistorySubject = "mark_history"
)

var (
	errMarkRefused   = errors.New("marking this work is for a mentor of one of the member's groups")
	errMarkInvalid   = errors.New("invalid marks")
	errMarkPicture   = errors.New("picture not found")
	errWorkUnknown   = errors.New("no such work")
	errMarksNotKept  = errors.New("this agency keeps no records for marks")
	errMarkOwnWork   = errors.New("a member cannot mark their own work")
	errNoCriteria    = errors.New("the form has no criteria")
	errMemberUnnamed = errors.New("name the member who sent the work in member_id")
)

type workMark struct {
	FormID     string   `json:"form_id"`
	WorkID     string   `json:"work_id"`
	QuestionID string   `json:"question_id"`
	Right      bool     `json:"right"`
	Comment    string   `json:"comment"`
	PictureID  string   `json:"evidence_file_id,omitempty"`
	ConceptIDs []string `json:"concept_ids,omitempty"`
	MarkedBy   string   `json:"marked_by"`
	MarkedAt   string   `json:"marked_at"`
	ChangedAt  string   `json:"changed_at,omitempty"`
	Sequence   int      `json:"sequence"`
}

type markGiven struct {
	QuestionID string   `json:"question_id"`
	Right      bool     `json:"right"`
	Comment    string   `json:"comment"`
	PictureID  string   `json:"evidence_file_id"`
	ConceptIDs []string `json:"concept_ids"`
}

type marksGiven struct {
	Marks []markGiven `json:"marks"`
}

type criterionToMark struct {
	QuestionID     string    `json:"question_id"`
	Prompt         string    `json:"prompt"`
	TypedAnswer    string    `json:"typed_answer"`
	WorkingFileIDs []string  `json:"working_file_ids"`
	Mark           *workMark `json:"mark,omitempty"`
}

type workToMark struct {
	WorkID     string            `json:"work_id"`
	MemberID   string            `json:"member_id"`
	MemberName string            `json:"member_name"`
	SentAt     string            `json:"sent_at"`
	Criteria   []criterionToMark `json:"criteria"`
}

type workWaiting struct {
	WorkID         string `json:"work_id"`
	MemberID       string `json:"member_id"`
	MemberName     string `json:"member_name"`
	SentAt         string `json:"sent_at"`
	CriteriaMarked int    `json:"criteria_marked"`
	CriteriaTotal  int    `json:"criteria_total"`
}

type markBook struct {
	records  catalog.CatalogManager
	formID   string
	criteria []formsmodels.Question
}

func isGuardedSubject(subject string) bool {
	return subject == markLatestSubject || subject == markHistorySubject || subject == markingDoneSubject || standing.IsSubject(subject)
}

func (b markBook) scopeOf(workID, questionID string) string {
	return b.formID + ":" + workID + ":" + questionID
}

func (b markBook) latestOf(ctx context.Context, memberID, workID, questionID string) (workMark, bool, error) {
	records, err := b.records.ListRecords(ctx, markLatestSubject, b.scopeOf(workID, questionID))
	if errors.Is(err, catalog.ErrRecordsNotKept) {
		return workMark{}, false, errMarksNotKept
	}
	if err != nil {
		return workMark{}, false, err
	}
	for _, r := range records {
		if r.HolderID != memberID {
			continue
		}
		var m workMark
		if err := json.Unmarshal([]byte(r.Doc), &m); err != nil {
			return workMark{}, false, err
		}
		return m, true, nil
	}
	return workMark{}, false, nil
}

func (b markBook) put(ctx context.Context, memberID string, m workMark) error {
	doc, err := json.Marshal(m)
	if err != nil {
		return err
	}
	scope := b.scopeOf(m.WorkID, m.QuestionID)
	latest := catalog.Record{SubjectID: markLatestSubject, HolderID: memberID, ScopeID: scope, Doc: string(doc)}
	if _, err := b.records.PutRecord(ctx, latest); err != nil {
		return err
	}
	history := catalog.Record{SubjectID: markHistorySubject, HolderID: memberID, ScopeID: scope + ":" + strconv.Itoa(m.Sequence) + ":" + m.MarkedBy + ":" + m.MarkedAt, Doc: string(doc)}
	_, err = b.records.PutRecord(ctx, history)
	return err
}

func (b markBook) ofWork(ctx context.Context, memberID, workID string) (map[string]workMark, error) {
	all, err := b.byWork(ctx)
	if err != nil {
		return nil, err
	}
	return all[memberID+"/"+workID], nil
}

func (b markBook) byWork(ctx context.Context) (map[string]map[string]workMark, error) {
	records, err := b.records.ListRecords(ctx, markLatestSubject, "")
	if errors.Is(err, catalog.ErrRecordsNotKept) {
		return map[string]map[string]workMark{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := map[string]map[string]workMark{}
	for _, r := range records {
		var m workMark
		if err := json.Unmarshal([]byte(r.Doc), &m); err != nil {
			return nil, err
		}
		if m.FormID != b.formID {
			continue
		}
		key := r.HolderID + "/" + m.WorkID
		if out[key] == nil {
			out[key] = map[string]workMark{}
		}
		out[key][m.QuestionID] = m
	}
	return out, nil
}

func (b markBook) inCriterionOrder(marks map[string]workMark) []workMark {
	out := []workMark{}
	for _, c := range b.criteria {
		if m, ok := marks[c.ID]; ok {
			out = append(out, m)
		}
	}
	return out
}

func (b markBook) checked(given marksGiven) error {
	if len(b.criteria) == 0 {
		return errNoCriteria
	}
	wanted := map[string]bool{}
	for _, c := range b.criteria {
		wanted[c.ID] = true
	}
	seen := map[string]bool{}
	for _, m := range given.Marks {
		if !wanted[m.QuestionID] {
			return fmt.Errorf("%w: %q is not a criterion of this form", errMarkInvalid, m.QuestionID)
		}
		if seen[m.QuestionID] {
			return fmt.Errorf("%w: %q is marked twice", errMarkInvalid, m.QuestionID)
		}
		seen[m.QuestionID] = true
	}
	if missing := b.unmarked(seen); len(missing) > 0 {
		return fmt.Errorf("%w: every criterion needs a mark, missing %s", errMarkInvalid, strings.Join(missing, ", "))
	}
	return given.conceptsAreIDs()
}

func (b markBook) unmarked(seen map[string]bool) []string {
	var missing []string
	for _, c := range b.criteria {
		if !seen[c.ID] {
			missing = append(missing, c.ID)
		}
	}
	return missing
}

func (b markBook) markAll(ctx context.Context, memberID, workID, markedBy string, given marksGiven) ([]workMark, error) {
	if err := b.checked(given); err != nil {
		return nil, err
	}
	unlock := lockWork(memberID, workID)
	defer unlock()
	done, err := b.isDone(ctx, memberID, workID)
	if err != nil {
		return nil, err
	}
	at := time.Now().UTC().Format(time.RFC3339Nano)
	stored := map[string]workMark{}
	for _, g := range given.Marks {
		earlier, _, err := b.latestOf(ctx, memberID, workID, g.QuestionID)
		if err != nil {
			return nil, err
		}
		m := workMark{FormID: b.formID, WorkID: workID, QuestionID: g.QuestionID, Right: g.Right, Comment: g.Comment, PictureID: g.PictureID, ConceptIDs: g.ConceptIDs, MarkedBy: markedBy, MarkedAt: at, ChangedAt: earlier.ChangedAt, Sequence: earlier.Sequence + 1}
		if done && differsFrom(earlier, m) {
			m.ChangedAt = at
		}
		if err := b.put(ctx, memberID, m); err != nil {
			return nil, err
		}
		stored[g.QuestionID] = m
	}
	return b.inCriterionOrder(stored), nil
}

func differsFrom(earlier, m workMark) bool {
	return earlier.Right != m.Right || earlier.Comment != m.Comment || earlier.PictureID != m.PictureID
}

func typedAnswerOf(a formsmodels.Answer) string {
	switch {
	case a.ValueText != "":
		return a.ValueText
	case a.ValueNumber != nil:
		return strconv.FormatFloat(*a.ValueNumber, 'f', -1, 64)
	}
	return ""
}

func workingFilesOf(a formsmodels.Answer) []string {
	out := []string{}
	out = append(out, a.FileIDs...)
	return append(out, a.CapturedFileIDs...)
}

func criteriaToMark(criteria []formsmodels.Question, answers []formsmodels.Answer, marks map[string]workMark) []criterionToMark {
	answered := map[string]formsmodels.Answer{}
	for _, a := range answers {
		answered[a.QuestionID] = a
	}
	out := make([]criterionToMark, 0, len(criteria))
	for _, c := range criteria {
		a := answered[c.ID]
		row := criterionToMark{QuestionID: c.ID, Prompt: c.Prompt, TypedAnswer: typedAnswerOf(a), WorkingFileIDs: workingFilesOf(a)}
		if m, ok := marks[c.ID]; ok {
			held := m
			row.Mark = &held
		}
		out = append(out, row)
	}
	return out
}
