# Learner reads (HUB39)

A signed-in learner reads the pages set for them with each exercise, the state of each, and the marked result with each mark, comment and the adult's writing. The PenPaperTablet junior app has `BookApi.cover`, `SendApi.send` and `PinSignInApi.signIn` and nothing that fetches a page's exercises, lists the learner's books or reads a marked page. A mark per sum is HUB34 and is not part of this page.

## What exists today

All three reads are in `mwanachama-backend-forms` v0.1.0 (`forms.operations.json`), mounted by the hub through `instanceFormsMount` (`code/wakala-api/internal/api/http/resident_forms.go:28`).

| Read | Route | Action | Operations file | What it gives the caller |
| --- | --- | --- | --- | --- |
| Pages waiting | `GET /forms/waiting` | `forms.form.list_waiting` | line 98 | Open forms that reached a group the caller is in: `form_id`, `title`, sending group, window, question count, `reached_via`, `answered`. Caller bound from the session. No exercises. |
| Pages answered | `GET /forms/answered` | `forms.form.list_answered` | line 123 | Every form the caller sent to, open or closed: status, `open`, `answered_at`, `edited_at`, `send_id`. Carries the clerk's decision (approved or refused, note) on the caller's own send. |
| One send | `GET /forms/{form_id}/sends/{send_id}` | `forms.submission.read_my_send` | line 640 | One send of the caller with its answers in prompt order. |

Supporting reads that already answer "each exercise": `GET /forms/{form_id}` (`forms.form.read`), `GET /forms/{form_id}/questions` (`forms.question.list`), `GET /forms/{form_id}/answers/mine` (`forms.answer.list`), `GET /forms/{form_id}/submissions/mine` (`forms.submission.read_mine`, line 625).

### Permission codes

The premise that a Learner role has no code for `forms.form.list_waiting` is true of the permission list but does not block anyone. The three actions are in `selfServiceActions` (`seated_may.go:14-17`), so `agentPermissioned` lets every seated agent call them without a role permission (`agent_permissions.go:46`), and `module_mounts.go:164` keeps them in the tool list. A resident gets `forms.form.list_waiting`, `list_answered`, `form.read`, `question.list`, `answer.list`, `submission.read_mine` from `residentFormsActions` (`resident_forms.go:12-24`). No permission needs adding for these reads. `forms.submission.read_my_send` is in `selfServiceActions` but not in `residentFormsActions`, so a resident (as opposed to a seated agent) is refused it today.

### Gaps

1. Nothing in forms holds a mark, a per-page comment or "the adult's writing". The nearest is `forms.submission.decide` (`PUT /forms/{form_id}/submissions/{member_id}/decision`, line 705): approved or refused with a note, and the applicant reads it back. It has no mark value, no comment apart from the note, and no image or ink.
2. Nothing in the hub or forms names a book, a page or an exercise. A form has prompts; a page would be a form and an exercise a prompt only by convention.
3. There is no state field called open, waiting or marked. Open and answered exist; marked would be derived from a decision.
4. Nothing in the hub is written for PenPaperTablet or a Learner role, so none of this is a ready contract.

## Open questions for the owner

Each has a recommended option. None is decided here, and nothing was built because every route depends on them.

1. How is the state derived? Recommend: `open` = a waiting form with `answered` false, `waiting` = answered and no decision, `marked` = answered and a decision on the send. This reuses the three forms reads and adds nothing to forms.
2. What is a book? Recommend: a group the learner is in (a class or the learner's own group) whose sent forms are its pages, with the book title the group name, so the list of books is `actor_list_my_groups` joined to the waiting and answered lists by `originator_chapter_id`. The alternative is a book tag on forms, which needs a forms change.
3. How does a page reach one learner and not a group? Recommend: a single-learner group per learner (a group of one) that the adult sends to, because forms reach people only through groups; `forms.form.list_reaching_person` already exists for the adult's side. The alternative is a forms target on a person, which is a sibling change.
4. What is a mark? Recommend: the decision on the send, with `approved` as marked correct and `refused` as marked wrong, and the comment as its note, until HUB34 defines a mark per sum. The alternative is waiting for HUB34 so the mark shape is set once.
5. What is the adult's writing, and where is it stored? Recommend: text kept in the decision note until the owner names a format. `forms.submission.file` is a clerk filing answers for a person without a sign-in, not an attachment, so no existing forms action stores an image or ink with a decision. Pen strokes or an image need a forms change (or the files module), which is the owner's call.
6. Should a resident be allowed `forms.submission.read_my_send`? Recommend yes, by adding it to `residentFormsActions`, if the learner signs in as a resident. Whether a learner is a resident or a seated agent is not stated.
7. One composed hub read or the app composing the existing reads? Recommend one hub read, so the app makes one call per screen; the alternative is no hub change and four calls.

## Proposed routes

Hub routes under the learner's session, all read-only, caller bound from the session and never from the request.

| Path | Body | Answer |
| --- | --- | --- |
| `GET /learner/books` | none | `[{book_id, title, pages, open, waiting, marked}]` per question 2 |
| `GET /learner/books/{book_id}/pages` | none | `[{page_id, title, state, closes_at, exercises}]` with `state` per question 1 and `exercises` the form's prompts in order |
| `GET /learner/pages/{page_id}` | none | `{page_id, title, state, exercises:[{question_id, text, answer}]}` |
| `GET /learner/pages/{page_id}/marked` | none | `{state, marked_at, marked_by, mark, comment, writing}` with `mark`, `comment` and `writing` per questions 4 and 5; 404 unless the page is marked and is the caller's |

These compose `forms.form.list_waiting`, `list_answered`, `form.read`, `question.list`, `answer.list` and `submission.read_my_send`, so a build needs no sibling change if questions 4 and 5 take their recommended options with the note-only comment; the adult's writing as an image or ink needs the change in question 5.
