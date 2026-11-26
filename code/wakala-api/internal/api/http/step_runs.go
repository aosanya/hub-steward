package http

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	mwanachamaagency "github.com/aosanya/mwanachama-backend-agency"
	agencymodels "github.com/aosanya/mwanachama-backend-agency/models"

	"wakalaserver/internal/accounts"
)

const (
	submitStepAnswersTool   = "agency_submit_step_answers"
	submitStepAnswersAction = "instance.step_answers.submit"

	stepStateStart   = "start"
	stepStateWaiting = "waiting"
)

var (
	errStepNotFound   = errors.New("this agency has no such form step")
	errStepNotWaiting = errors.New("that run is not waiting for this step")
	errStepNoRegister = errors.New("this step has no register yet, so the agency has to be published again")
)

type formStep struct {
	step     agencymodels.WorkItem
	record   agencymodels.Record
	routedBy []agencymodels.WorkItem
}

type stepAnswer struct {
	text   string
	labels []string
	listed bool
}

func (a *stepAnswer) UnmarshalJSON(data []byte) error {
	var text string
	if err := json.Unmarshal(data, &text); err == nil {
		*a = stepAnswer{text: text}
		return nil
	}
	var labels []string
	if err := json.Unmarshal(data, &labels); err != nil {
		return errors.New("an answer is a string, or a list of strings for a multi-select question")
	}
	*a = stepAnswer{labels: labels, listed: true}
	return nil
}

type stepAnswersRequest struct {
	Answers   map[string]stepAnswer `json:"answers"`
	PlaceRefs map[string]string     `json:"place_refs,omitempty"`
	OrderID   string                `json:"order_id,omitempty"`
	SendKey   string                `json:"send_key,omitempty"`
	RowID     string                `json:"row_id,omitempty"`

	AnotherSheet bool `json:"another_sheet,omitempty"`
}

func textAnswers(answers map[string]string) map[string]stepAnswer {
	out := make(map[string]stepAnswer, len(answers))
	for prompt, text := range answers {
		out[prompt] = stepAnswer{text: text}
	}
	return out
}

func resolveStepAnswers(questions []agencymodels.StepQuestion, given map[string]stepAnswer) (map[string]string, error) {
	asked := make(map[string]agencymodels.StepQuestion, len(questions))
	for _, q := range questions {
		asked[q.Prompt] = q
	}
	out := make(map[string]string, len(given))
	for prompt, a := range given {
		q, known := asked[prompt]
		if a.listed && (!known || q.AnswerType != agencymodels.AnswerMultiSelect) {
			return nil, badRowError("only a multi-select question takes a list of answers: " + prompt)
		}
		if !known || q.AnswerType != agencymodels.AnswerMultiSelect {
			out[prompt] = a.text
			continue
		}
		labels := a.labels
		if !a.listed {
			labels = splitChosen(q, strings.TrimSpace(a.text))
		}
		for _, label := range labels {
			if len(q.Options) > 0 && !slices.Contains(q.Options, label) {
				return nil, badRowError("the answer to " + prompt + " is some of " + strings.Join(q.Options, ", ") + ", got " + label)
			}
		}
		out[prompt] = strings.Join(labels, multiSelectJoiner)
	}
	return out, nil
}

func splitChosen(q agencymodels.StepQuestion, text string) []string {
	if text == "" {
		return nil
	}
	if slices.Contains(q.Options, text) {
		return []string{text}
	}
	if !strings.Contains(text, multiSelectSeparator) {
		return strings.Split(text, ", ")
	}
	labels := strings.Split(text, multiSelectSeparator)
	for i, label := range labels {
		labels[i] = strings.TrimSpace(label)
	}
	return labels
}

type sendLocks struct {
	mu   sync.Mutex
	held map[string]*sendLock
}

type sendLock struct {
	mu      sync.Mutex
	waiting int
}

func (d *Deps) stepSendLocks() *sendLocks {
	d.cacheMu.Lock()
	defer d.cacheMu.Unlock()
	if d.sends == nil {
		d.sends = &sendLocks{held: map[string]*sendLock{}}
	}
	return d.sends
}

func (l *sendLocks) acquire(key string) func() {
	l.mu.Lock()
	lock, ok := l.held[key]
	if !ok {
		lock = &sendLock{}
		l.held[key] = lock
	}
	lock.waiting++
	l.mu.Unlock()
	lock.mu.Lock()
	return func() {
		lock.mu.Unlock()
		l.mu.Lock()
		lock.waiting--
		if lock.waiting == 0 {
			delete(l.held, key)
		}
		l.mu.Unlock()
	}
}

type stepAnswersResult struct {
	StepID       string    `json:"step_id"`
	OrderID      string    `json:"order_id"`
	RecordCode   string    `json:"record_code"`
	RowID        string    `json:"row_id"`
	SubjectRowID string    `json:"subject_row_id,omitempty"`
	Done         bool      `json:"done"`
	NextStep     *openStep `json:"next_step"`
}

type mcpSubmitStepAnswersParams struct {
	InstanceID   string            `json:"instance_id" jsonschema:"the Agency Instance"`
	StepID       string            `json:"step_id" jsonschema:"the step's id, as agency_list_my_open_steps names it"`
	Answers      map[string]string `json:"answers" jsonschema:"the answer to each question of the step's form, by the question's prompt; a multi-select answer is its chosen options joined by a semicolon and a space, which is how the row keeps them and how a search reads them (a comma and a space is read too when no option holds a comma)"`
	PlaceRefs    map[string]string `json:"place_refs,omitempty" jsonschema:"for an address question answered from the town's list, the street or address the words name, as address:<id> or street:<name>, by the question's prompt"`
	OrderID      string            `json:"order_id,omitempty" jsonschema:"the run the step belongs to: empty on a workflow's first step, which starts a new run, and the run's order_id on every later step"`
	SendKey      string            `json:"send_key,omitempty" jsonschema:"a key made once per opening of the form; sending a workflow's first step again with the same key is refused as already sent instead of starting a second run; with another_sheet it names the sheet, and sending the same key again is refused as already sent"`
	RowID        string            `json:"row_id,omitempty" jsonschema:"for a step that edits or deletes a row of a record (row_action edit or delete in agency_list_my_open_steps), the id of the current row, as agency_list_live_record_rows names it; an edit answers every question of the record again, a delete answers only Why is it removed; for the first step of a workflow that has a subject_record, the id of the row of that record the run is started on, which every later step of the run keeps"`
	AnotherSheet bool              `json:"another_sheet,omitempty" jsonschema:"true to add one more sheet to a record step this run has already sent: needs order_id, and the step must already be sent for that run"`
}

func (d *Deps) registerSubmitStepAnswersRoute(mux *http.ServeMux, auth callers) {
	mux.HandleFunc("POST /instances/{instanceID}/steps/{stepID}/answers", auth.require(func(w http.ResponseWriter, r *http.Request) {
		var req stepAnswersRequest
		if err := readJSON(r, &req); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid request body")
			return
		}
		out, err := d.submitStepAnswers(r.Context(), r.PathValue("instanceID"), r.PathValue("stepID"), req)
		if err != nil {
			writeStepErr(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, out)
	}))
}

func (d *Deps) registerSubmitStepAnswersMCPTool(server *mcp.Server) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        submitStepAnswersTool,
		Title:       "Submit a Step's Answers",
		Description: "Send the answers to a live workflow step's form. Only a member who holds the step's role may send it. A step with a row_action (the generated Add, Edit and Delete workflows of every record, RC-1.add and so on) adds a row of its record, replaces the row named by row_id, or retires it with the reason answered; such a run is done when it is sent and has no next step. The answers are checked against the step's questions and saved as a row of the step's register (an approval step also stores the sender's name as Approved by and the time as Approved at, which cannot be answered); the first step of a workflow starts a new run (leave order_id empty) and returns its order_id, and the next step of that run, held by another role, then appears in that role's agency_list_my_open_steps with available true.",
	}, d.mcpSubmitStepAnswers)
}

func (d *Deps) mcpSubmitStepAnswers(ctx context.Context, _ *mcp.CallToolRequest, p mcpSubmitStepAnswersParams) (*mcp.CallToolResult, stepAnswersResult, error) {
	out, err := d.submitStepAnswers(ctx, p.InstanceID, p.StepID, stepAnswersRequest{Answers: textAnswers(p.Answers), PlaceRefs: p.PlaceRefs, OrderID: p.OrderID, SendKey: p.SendKey, RowID: p.RowID, AnotherSheet: p.AnotherSheet})
	if err != nil {
		return nil, stepAnswersResult{}, err
	}
	return textResult("Saved the answers to step %s in run %s", out.StepID, out.OrderID), out, nil
}

func writeStepErr(w http.ResponseWriter, err error) {
	var aboveLimit approvalAboveLimitError
	switch {
	case errors.Is(err, errStepNotFound):
		writeErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, errStepNotYours):
		writeErr(w, http.StatusForbidden, err.Error())
	case errors.Is(err, errStepNotWaiting), errors.Is(err, errStepNoRegister), errors.Is(err, errNoStepToSendBackTo), errors.Is(err, errSubjectRowGone):
		writeErr(w, http.StatusConflict, err.Error())
	case errors.As(err, &aboveLimit):
		writeErr(w, http.StatusUnprocessableEntity, err.Error())
	default:
		writeRecordErr(w, err)
	}
}

func formStepsByWorkflow(steps []agencymodels.WorkItem, records []agencymodels.Record) map[string][]formStep {
	out := map[string][]formStep{}
	names := stepRecordNames(steps)
	routed := routesTo(steps)
	for _, s := range steps {
		if !stepKeepsRecord(s) {
			continue
		}
		if r, ok := recordOfStep(records, s, names[s.ID]); ok {
			out[s.WorkflowID] = append(out[s.WorkflowID], formStep{step: s, record: r, routedBy: routed[s.ID]})
		}
	}
	for id := range out {
		chain := out[id]
		sort.SliceStable(chain, func(i, j int) bool { return chain[i].step.Ordinality < chain[j].step.Ordinality })
		out[id] = chain
	}
	return out
}

type stepRun struct {
	orderID  string
	since    string
	done     []bool
	skipped  []bool
	answers  []map[string]string
	sentBack []*agencymodels.RecordRow
}

func (r stepRun) next() int {
	for i, done := range r.done {
		if !done && !r.skipped[i] {
			return i
		}
	}
	return -1
}

func runsOf(ctx context.Context, m mwanachamaagency.AgencyManager, chain []formStep) ([]stepRun, error) {
	drafts, err := draftsOfEveryPublication(ctx, m)
	if err != nil {
		return nil, err
	}
	byOrder := map[string]*stepRun{}
	for i, link := range chain {
		for _, draftID := range drafts {
			rows, err := m.ListRecordRows(ctx, draftID, mwanachamaagency.RecordRowFilter{RecordCode: link.record.Code, IncludeReturned: true})
			if err != nil {
				return nil, err
			}
			for _, row := range rows {
				if row.Deleted || row.OrderID == "" {
					continue
				}
				run, ok := byOrder[row.OrderID]
				if !ok {
					run = &stepRun{orderID: row.OrderID, since: row.CreatedAt, done: make([]bool, len(chain)), answers: make([]map[string]string, len(chain)), sentBack: make([]*agencymodels.RecordRow, len(chain))}
					byOrder[row.OrderID] = run
				}
				if row.CreatedAt < run.since {
					run.since = row.CreatedAt
				}
				if row.ReturnedOn != "" {
					if last := run.sentBack[i]; last == nil || last.ReturnedOn < row.ReturnedOn {
						kept := row
						run.sentBack[i] = &kept
					}
					continue
				}
				run.done[i] = true
				run.answers[i] = row.Answers
			}
		}
	}
	runs := make([]stepRun, 0, len(byOrder))
	for _, run := range byOrder {
		run.settle(chain)
		runs = append(runs, *run)
	}
	sort.SliceStable(runs, func(i, j int) bool {
		if runs[i].since != runs[j].since {
			return runs[i].since < runs[j].since
		}
		return runs[i].orderID < runs[j].orderID
	})
	return runs, nil
}

func (d *Deps) callerAvailableSteps(ctx context.Context, instanceID string) (openSteps, error) {
	base, err := d.callerOpenSteps(ctx, instanceID)
	if err != nil {
		return openSteps{}, err
	}
	mine := make(map[string]openStep, len(base.Items))
	for _, item := range base.Items {
		mine[item.ID] = item
	}
	items := []openStep{}
	if len(mine) == 0 {
		return openSteps{Items: items}, nil
	}
	m, err := agencyOfAnyone(ctx, d.Registry, instanceID)
	if err != nil {
		return openSteps{}, err
	}
	draftID, err := liveDraftOf(ctx, m)
	if err != nil {
		return openSteps{}, err
	}
	steps, err := m.ListWorkItems(ctx, draftID, mwanachamaagency.WorkItemFilter{})
	if err != nil {
		return openSteps{}, err
	}
	records, err := m.ListRecords(ctx, draftID, mwanachamaagency.RecordFilter{})
	if err != nil {
		return openSteps{}, err
	}
	roles, err := m.ListRoles(ctx, draftID, mwanachamaagency.RoleFilter{})
	if err != nil {
		return openSteps{}, err
	}
	held, err := heldAgencyRoles(ctx, d.Registry, instanceID, m)
	if err != nil {
		return openSteps{}, err
	}
	view, err := d.rowCodesOfRoles(ctx, instanceID, held.Roles)
	if err != nil {
		return openSteps{}, err
	}
	people, err := d.peopleNamedInRecords(ctx, instanceID, records)
	if err != nil {
		return openSteps{}, err
	}
	chains := formStepsByWorkflow(steps, records)
	workflowIDs := make([]string, 0, len(chains))
	for id := range chains {
		workflowIDs = append(workflowIDs, id)
	}
	sort.Strings(workflowIDs)
	for _, workflowID := range workflowIDs {
		chain := chains[workflowID]
		if item, ok := mine[chain[0].step.ID]; ok {
			item.State, item.RecordCode, item.SendBack = stepStateStart, chain[0].record.Identity(), nil
			items = append(items, item)
		}
		runs, err := runsOf(ctx, m, chain)
		if err != nil {
			return openSteps{}, err
		}
		for _, run := range runs {
			at := run.next()
			if at < 0 || (at == 0 && run.sentBack[0] == nil) {
				continue
			}
			if item, ok := mine[chain[at].step.ID]; ok {
				item.State, item.OrderID, item.RecordCode = stepStateWaiting, run.orderID, chain[at].record.Identity()
				item.Earlier = earlierStepsOf(chain, run, at, roles, view, people)
				item.SentBack = sentBackNoteOf(chain, run, at, roles)
				if previousStepOf(chain, run, at) < 0 {
					item.SendBack = nil
				}
				items = append(items, item)
			}
		}
	}
	items = append(items, rowStepStarts(steps, mine)...)
	return openSteps{Items: items}, nil
}

func (d *Deps) submitStepAnswers(ctx context.Context, instanceID, stepID string, req stepAnswersRequest) (stepAnswersResult, error) {
	if err := d.requireAgentMay(ctx, instanceID, submitStepAnswersAction); err != nil {
		return stepAnswersResult{}, err
	}
	m, err := agencyOfAnyone(ctx, d.Registry, instanceID)
	if err != nil {
		return stepAnswersResult{}, err
	}
	draftID, err := liveDraftOf(ctx, m)
	if err != nil {
		return stepAnswersResult{}, err
	}
	steps, err := m.ListWorkItems(ctx, draftID, mwanachamaagency.WorkItemFilter{})
	if err != nil {
		return stepAnswersResult{}, err
	}
	at := slices.IndexFunc(steps, func(s agencymodels.WorkItem) bool { return s.ID == stepID && !s.Deleted })
	if at < 0 || !stepTakesAnswers(steps[at]) {
		return stepAnswersResult{}, errStepNotFound
	}
	step := steps[at]
	if step.RowRecord != "" {
		return d.submitRowStep(ctx, instanceID, m, draftID, step, req)
	}
	held, err := heldAgencyRoles(ctx, d.Registry, instanceID, m)
	if err != nil {
		return stepAnswersResult{}, err
	}
	if !slices.ContainsFunc(held.Roles, func(r agencymodels.Role) bool { return r.ID == stepActorRoleID(step) }) {
		return stepAnswersResult{}, errStepNotFound
	}
	records, err := m.ListRecords(ctx, held.DraftID, mwanachamaagency.RecordFilter{})
	if err != nil {
		return stepAnswersResult{}, err
	}
	chain := formStepsByWorkflow(steps, records)[step.WorkflowID]
	index := slices.IndexFunc(chain, func(l formStep) bool { return l.step.ID == step.ID })
	if index < 0 {
		return stepAnswersResult{}, errStepNoRegister
	}
	tags, err := d.tagsOfNewRow(ctx, instanceID)
	if err != nil {
		return stepAnswersResult{}, err
	}
	if !d.callerMayDoRow(ctx, instanceID, m, chain[index].record, agencymodels.RowActionAdd, anyFieldOfRecord, nil) {
		return stepAnswersResult{}, errRowForbidden
	}
	if err := refuseStampedPrompts(req.Answers); err != nil {
		return stepAnswersResult{}, err
	}
	answers, err := resolveStepAnswers(chain[index].record.Questions, req.Answers)
	if err != nil {
		return stepAnswersResult{}, err
	}
	placeRefs, err := d.checkedPlaceRefs(ctx, instanceID, chain[index].record.Questions, answers, req.PlaceRefs)
	if err != nil {
		return stepAnswersResult{}, err
	}
	if _, err := d.addableAnswers(ctx, instanceID, m, chain[index].record, rowWrite{Answers: answers, PlaceRefs: placeRefs}); err != nil {
		return stepAnswersResult{}, err
	}
	overLimit, err := d.refuseAmountAboveLimit(ctx, instanceID, chain[index].record.Questions, answers)
	if err != nil {
		return stepAnswersResult{}, err
	}
	if isApprovalStep(step) {
		stamp, err := d.approvalStamp(ctx, instanceID)
		if err != nil {
			return stepAnswersResult{}, err
		}
		maps.Copy(answers, stamp)
		maps.Copy(answers, overLimit)
	}
	if req.AnotherSheet && isApprovalStep(step) {
		return stepAnswersResult{}, badRowError("an approval step is decided once, so it takes no other sheet")
	}
	if req.OrderID != "" && (index > 0 || req.AnotherSheet) {
		release := d.stepSendLocks().acquire(instanceID + "\x00" + req.OrderID)
		defer release()
	}
	subjectRowID, err := d.subjectRowForStart(ctx, instanceID, m, held.DraftID, records, step, index, req)
	if err != nil {
		return stepAnswersResult{}, err
	}
	change, err := d.plannedSubjectChange(ctx, m, held.DraftID, step, chain[index].record.Questions, answers, subjectRowID, req.OrderID)
	if err != nil {
		return stepAnswersResult{}, err
	}
	orderID, err := runForSubmit(ctx, m, chain, index, req, firstRunID(ctx, instanceID, stepID, req.SendKey))
	if err != nil {
		return stepAnswersResult{}, err
	}
	row, err := m.CreateRecordRow(ctx, agencymodels.RecordRow{
		DraftID: held.DraftID, RecordID: chain[index].record.ID, RoleID: stepActorRoleID(chain[index].step),
		AddedBy: accounts.IDFromContext(ctx), Answers: answers, PlaceRefs: placeRefs, OrderID: orderID,
		SendKey: rowSendKey(chain[index].record.Code, orderID, req), SubjectRowID: subjectRowID, Tags: tags,
	})
	if errors.Is(err, mwanachamaagency.ErrStepAlreadySent) {
		return stepAnswersResult{}, errStepNotWaiting
	}
	if err != nil {
		return stepAnswersResult{}, err
	}
	out := stepAnswersResult{StepID: step.ID, OrderID: orderID, RecordCode: chain[index].record.Identity(), RowID: row.ID, Done: true}
	if out.SubjectRowID, err = d.applySubjectChange(ctx, instanceID, m, held.DraftID, change); err != nil {
		return stepAnswersResult{}, err
	}
	following, err := followingStep(ctx, m, chain, orderID)
	if err != nil {
		return stepAnswersResult{}, err
	}
	if following >= 0 {
		next, err := nextStepOf(ctx, m, held.DraftID, chain[following], orderID)
		if err != nil {
			return stepAnswersResult{}, err
		}
		subjects, err := newRunSubjects(ctx, m, held.DraftID)
		if err != nil {
			return stepAnswersResult{}, err
		}
		if next, err = subjects.carry(ctx, next); err != nil {
			return stepAnswersResult{}, err
		}
		out.NextStep = &next
	}
	return out, nil
}

func followingStep(ctx context.Context, m mwanachamaagency.AgencyManager, chain []formStep, orderID string) (int, error) {
	runs, err := runsOf(ctx, m, chain)
	if err != nil {
		return -1, err
	}
	for _, run := range runs {
		if run.orderID == orderID {
			return run.next(), nil
		}
	}
	return -1, nil
}

func firstRunID(ctx context.Context, instanceID, stepID, sendKey string) string {
	if sendKey == "" {
		return uuid.NewString()
	}
	name := instanceID + "\x00" + stepID + "\x00" + accounts.IDFromContext(ctx) + "\x00" + sendKey
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(name)).String()
}

func rowSendKey(recordCode, orderID string, req stepAnswersRequest) string {
	key := recordCode + ":" + orderID
	if !req.AnotherSheet {
		return key
	}
	sheet := req.SendKey
	if sheet == "" {
		sheet = uuid.NewString()
	}
	return key + ":sheet:" + sheet
}

func runForSubmit(ctx context.Context, m mwanachamaagency.AgencyManager, chain []formStep, index int, req stepAnswersRequest, firstRun string) (string, error) {
	orderID := req.OrderID
	if req.AnotherSheet {
		return runOfSentStep(ctx, m, chain, index, orderID)
	}
	if index == 0 && orderID == "" {
		return firstRun, nil
	}
	if orderID == "" {
		return "", badRowError("order_id names the run this step belongs to")
	}
	runs, err := runsOf(ctx, m, chain)
	if err != nil {
		return "", err
	}
	for _, run := range runs {
		if run.orderID == orderID && run.next() == index {
			return orderID, nil
		}
	}
	if index == 0 {
		return "", badRowError("the first step of a workflow starts a new run, so order_id is left empty")
	}
	return "", errStepNotWaiting
}

func runOfSentStep(ctx context.Context, m mwanachamaagency.AgencyManager, chain []formStep, index int, orderID string) (string, error) {
	if orderID == "" {
		return "", badRowError("order_id names the run the sheet is added to")
	}
	runs, err := runsOf(ctx, m, chain)
	if err != nil {
		return "", err
	}
	for _, run := range runs {
		if run.orderID == orderID && run.done[index] {
			return orderID, nil
		}
	}
	return "", errStepNotWaiting
}

func nextStepOf(ctx context.Context, m mwanachamaagency.AgencyManager, draftID string, link formStep, orderID string) (openStep, error) {
	roles, err := m.ListRoles(ctx, draftID, mwanachamaagency.RoleFilter{})
	if err != nil {
		return openStep{}, err
	}
	workflows, err := liveWorkflows(ctx, m, draftID)
	if err != nil {
		return openStep{}, err
	}
	next := openStep{
		ID: link.step.ID, Title: link.step.Title, Description: link.step.Description, Prompt: link.step.Prompt, Kind: string(link.step.Kind), WorkflowID: link.step.WorkflowID,
		WorkflowName: workflows[link.step.WorkflowID].Name, OpensIn: opensInOf(workflows[link.step.WorkflowID]),
		RoleID: stepActorRoleID(link.step), FormName: link.step.FormName, Questions: link.step.Questions,
		State: stepStateWaiting, OrderID: orderID, RecordCode: link.record.Identity(), Approval: isApprovalStep(link.step),
	}
	for _, r := range roles {
		if r.ID == stepActorRoleID(link.step) {
			next.RoleName = r.Name
		}
	}
	return next, nil
}

func rowStepStarts(steps []agencymodels.WorkItem, mine map[string]openStep) []openStep {
	var starts []openStep
	for _, s := range steps {
		if item, ok := mine[s.ID]; ok && s.RowRecord != "" && !s.Deleted {
			item.State, item.RecordCode = stepStateStart, s.RowRecord
			starts = append(starts, item)
		}
	}
	sort.SliceStable(starts, func(i, j int) bool {
		if starts[i].RecordCode != starts[j].RecordCode {
			return starts[i].RecordCode < starts[j].RecordCode
		}
		return slices.Index(agencymodels.RowActions(), starts[i].RowAction) < slices.Index(agencymodels.RowActions(), starts[j].RowAction)
	})
	return starts
}
