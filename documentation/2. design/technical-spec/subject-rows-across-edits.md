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
| Editing a child row whose subject was written before a republish (`settleSubjectRow` in the agency sibling) | The agency looks the subject id up in the draft of the new row only, and refuses: `the subject row … is not a row of this draft`. The hub cannot hand it another subject, because `settleReplacement` keeps the subject of the replaced row | Waits for the agency sibling, below |

## What the agency sibling needs

In `record_row_subject.go`, `settleSubjectRow` reads the subject row, and the first row of the run, with `scopeQuery(…, row.DraftID)`. Both reads drop the draft scope and look in the agency's rows, the way `settleReplacement` already reads the row it replaces. The subject must still exist and not be retired. With that change a child row made before a republish is edited, and a step of a run started before a republish keeps its subject. The hub then needs only the version bump; the two republish tests held for it are `TestSubjectRowEdit_AChildRowMadeBeforeARepublishIsEdited` and `TestSubjectRowEdit_AChildRowIsEditedAfterARepublishAndAnEditOfItsSubject`.

Writing the edit into the subject's old draft would pass the check, but the edit would then be read against the old version's record and roles, so it is not done.

Tests: `subject_row_edit_test.go` (`TestSubjectRowEdit_AWaitingStepNamesTheCurrentRowOfItsEditedSubject`, red before its fix, and `TestSubjectRowEdit_AChildRowIsEditedAfterItsSubjectRowIsEdited`, green before any change and kept as a guard).
