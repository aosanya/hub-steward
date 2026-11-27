# Subject rows across edits and republishes

Built for ISS-75. A row of a run keeps the id of the row its run was started on, `subject_row_id`. Two things can leave that id behind:

- An edit of the subject row writes a new row that replaces it. The old row stays as history, and the children of the run still name it.
- A republish forks the live draft. Rows are not copied, so the subject row stays in the draft that was live when it was written. An edit made after the republish is written into the new live draft.

## The decision

A child keeps the subject row id it was written with. The hub does not rewrite stored subject ids when a subject is edited or an agency is published. Readers follow the subject's chain of edits at the moment they need the current row, the way [Role ids across a republish](role-ids-across-a-republish.md) finds the live role. A row of a run belongs to the agency, not to a draft, so its subject may sit in any draft of the agency.

## Every path that holds a subject row id

All hub paths are under `code/wakala-api/internal/api/http/`.

| Path | What it does with the id | State |
|---|---|---|
| The open steps of a run (`subject_run.go`, `carry`) | The `row_id` of a waiting step is the current row of the run's subject: the stored id, then each row that replaced it, across every published draft (`currentRowOf`) | Built. Before ISS-75 it was the stored id, so after an edit of the subject the row page of the current row did not list the run's waiting steps (`agency-home.md`, `scope: "row.order"`) |
| A sets-subject step (`step_subject_settings.go`, `latestRowOf`) | Finds the current row the same way before it writes the change | Already right before ISS-75 |
| Editing a child row in the same draft as its subject | The edit keeps the stored subject id. The agency accepts it, because a replaced row is history, not retired | Already right before ISS-75; guarded by a test |
| Editing a child row whose subject was written before a republish, and a later step of a run started before one (`settleSubjectRow` in the agency sibling) | The agency reads the subject row, and the run's first row, in every draft of the agency, so the edit keeps the stored subject id and is accepted. A subject that is gone or retired is still refused: `the subject row … is not a row of this agency` | Built in agency v0.4.6. Before it, the agency read both in the new row's draft only and refused every such edit with `the subject row … is not a row of this draft`. The hub cannot hand it another subject, because `settleReplacement` keeps the subject of the replaced row |

## The agency side

`record_row_subject.go` in `mwanachama-backend-agency` v0.4.6 (ISS-75) reads both rows with `m.q(ctx, roleRecordRow)`, the way `settleReplacement` already reads the row it replaces, and keeps `notRetired`. Its tests are `record_row_subject_drafts_test.go`; its page is `workflow-records.md`. The hub's `code/wakala-api/go.mod` names v0.4.6. Rows written before the change need no data change and no republish.

Writing the edit into the subject's old draft would pass the check, but the edit would then be read against the old version's record and roles, so it is not done.

Tests: `subject_row_edit_test.go`. `TestSubjectRowEdit_AWaitingStepNamesTheCurrentRowOfItsEditedSubject` was red before the hub fix; `TestSubjectRowEdit_AChildRowMadeBeforeARepublishIsEdited` and `TestSubjectRowEdit_AChildRowIsEditedAfterARepublishAndAnEditOfItsSubject` were red on agency v0.4.5 with the message above; `TestSubjectRowEdit_AChildRowIsEditedAfterItsSubjectRowIsEdited` was green before any change and is kept as a guard.
