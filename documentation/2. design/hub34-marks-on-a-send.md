# HUB34: a mark on each sum of a send, and the work waiting to be marked

Status: waiting for the owner. Written 2026-12-02, read-only study of the forms backend the hub imports (mwanachama-backend-forms v0.1.0). Nothing is built.

## What the issue states

- The admin app needs MarkingApi.send(sendId, marks): per sum a right or wrong, a comment and the adult's strokes.
- The admin app needs the work to mark by id: child name, each sum, the typed answer, the working strokes.
- The hub records a mark per sum of one send, readable by the learner, and reads one send with its sums.

## What forms offers today

All in mwanachama-backend-forms v0.1.0 (the tag the hub imports).

- A send is a Submission plus its Answers: models/send.go (Send), models/submission.go (Submission).
- An answer is one row per question: models/answer.go:10-34. It holds option ids, file ids, a text, a number, a date, a time, a bool, a place. It has no right/wrong field, no comment, and no place for strokes. Answer types are fixed at models/question.go:6-17 and there is no stroke or ink type; the nearest is `file` and `photo`, which hold file ids.
- Reading one send with its answers in prompt order: GetSend, standing_impl.go:67-85, route GET /forms/{form_id}/sends/{send_id} (forms.operations.json:636, action forms.submission.read_my_send). It filters on `member_id = caller`, so only the sender can read it; staff cannot read a child's send by id.
- Reading the senders of a form: ListSubmissions (forms.operations.json:652, GET /forms/{form_id}/submissions) lists submissions with an answer count, not the answers. Staff read of one person's sends: GET /submissions?member_id= (line 671).
- Deciding a whole send: DecideSubmission, decide_impl.go:44-69, route PUT /forms/{form_id}/submissions/{member_id}/decision (operations.json:707). It stores Decision, DecidedBy, DecidedAt, DecisionNote on the Submission (models/submission.go:22-25), one per send, replaced when decided again. It is keyed by form and member, not by send id, and has no per-answer part. The applicant reads it back with the send.
- Waiting work: ListWaiting, waiting_impl.go:16, answers "forms waiting for the caller to answer", not "sends waiting to be marked". Inspection (operations.json:723) is a second per-send finding, also whole-send and hidden from the applicant.
- Hub side: wakala-api only mounts the forms routes from the backend (code/wakala-api/internal/api/http/forms_routes.go:10, internal/testruns/forms_stage.go:34). It holds no forms storage of its own.

## Can a per-sum mark be recorded as it is

No. Three gaps, each needing a change in mwanachama-backend-forms, which the hub may not edit and may not copy (memory: never copy the backend):

1. No field for right/wrong, comment or strokes on an Answer, and no per-answer object beside it.
2. The only read of one send by id is the sender's own; there is no staff read that returns child name, each sum, typed answer and strokes.
3. No list of sends waiting to be marked.

Decision, being whole-send, could carry a single overall verdict and note, but cannot carry one mark per sum. Piling marks into DecisionNote as text would lose the right/wrong and the strokes and is not a design.

Nothing here fits wakala-api alone: a hub-only store of marks would be a second place that owns a send's marks, away from the module that owns the send. So nothing was built.

## Open questions for the owner, with a recommendation

1. Where do marks live. Options: (a) a new Mark object in mwanachama-backend-forms beside Answer, keyed by send id and question id; (b) a table in the hub. Recommend (a): forms owns sends and answers, and the learner reads marks with the send.
2. How strokes are stored and their size limit. Options: (a) a file in the files module, mark holds the file id, like a photo answer; (b) JSON inline in the row. Recommend (a), one stroke file per sum, with the limit set by the files module (propose 256 KB per sum, owner to confirm) so rows stay small. The child's own working strokes need the same answer.
3. Can a mark be revised. Options: (a) the latest replaces the earlier, as Decision does; (b) every mark kept with the earlier ones readable by staff. Recommend (a), matching decide, with marked_at and marked_by on each mark.
4. How the learner is told. Options: (a) the mark shows when the learner reads the send, no message; (b) also a notification through comm when marking of the send is complete. Recommend (a) now, (b) as a later issue.
5. What "waiting to be marked" means. Options: (a) a send with no marks at all; (b) a send where some sum has no mark; (c) a send not yet flagged marked. Recommend (b) listed oldest first, with marking a whole send in one call (MarkingApi.send takes all marks), so (a) and (b) coincide.
6. Does one call need a mark for every sum. Recommend yes, so a send is marked complete or not marked, which keeps question 5 simple.
7. Who may mark and read to mark. Recommend a role that names the marker, resolved from the session as decided_by is; a learner cannot mark their own send (as ErrSelfDecision).
8. Sums that have no typed answer, only working. Recommend a sum row is returned for every question of the form, with answer absent.

## Proposed route list (in mwanachama-backend-forms)

| Method and path | Body | Answer |
| --- | --- | --- |
| GET /forms/{form_id}/sends/to-mark | none, query `after` for paging | list of {send_id, member_id, child_name, sent_at, sums_marked, sums_total}, oldest first |
| GET /forms/{form_id}/sends/{send_id}/to-mark | none | SendToMark {send_id, member_id, child_name, sums: [{question_id, prompt, typed_answer, working_file_id}]} |
| PUT /forms/{form_id}/sends/{send_id}/marks | {marks: [{question_id, right (bool), comment, strokes_file_id}]}, one per sum | the stored marks with marked_by and marked_at |
| GET /forms/{form_id}/sends/{send_id} (existing) | none | the send as today, with marks per answer added, read by the sender only |

The marking admin app maps MarkingApi.send to the PUT and the screen's SendToMark to the second GET. The hub change after the backend is tagged is a version bump of the forms module and, if the route table does not mount on its own, a line in forms_routes.go with a test.
