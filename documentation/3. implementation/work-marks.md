# Marks on a member's work (HUB34)

Built 2026-12-02 in wakala-api, `internal/api/http/send_marks*.go`. No sibling repo changed. Words are neutral: a form's questions are criteria, a send is the work, the adult is a mentor, the member is who sent it.

## How work reaches the catalog today

- A send is stored by the forms module (`SubmitAnswersFor`, forms `submission_impl.go`).
- The hub wraps the forms manager so a send also lands in the catalog: `sendsRecorded.SubmitAnswersFor` in `form_send_records.go:23` calls `PutRecord` (subject = form id, holder = member, scope = group) on the catalog mounted as `forms` (`formsCatalogMount`, `forms_catalog_routes.go:16`).
- A form with `lands_in` lands through `catalogRecordWriter.Write` in `internal/agencies/record_writers.go:19`, again a catalog `PutRecord`.

## Where a mark lives

A mark is a catalog Record, as decided (D-70). A Record is keyed by subject, holder and scope and holds one document, replaced whole on each write, with the time of every change. That fits one mark per criterion per piece of work with no sibling change.

| Record | Subject | Holder | Scope | Doc |
| --- | --- | --- | --- | --- |
| latest mark | `mark` | the member alone (D-75) | `form:work:criterion` | form_id, work_id, question_id, right, comment, evidence_file_id, marked_by, marked_at, sequence |
| every mark (D-71) | `mark_history` | the member alone | `form:work:criterion:sequence:marked_by:marked_at` | the same document |

Marking writes both, one call at a time per member's work inside the process. The history key carries the marker and the time as well as the sequence, so two simultaneous marks, even from two processes, never replace each other's history row. The catalog offers no add-in-place or compare-and-set for a record, so across processes the sequence number of the two can still be equal; the time orders them. A later mark replaces the latest record and adds one history record. Listing the whole sequence by member needs ISS-303's list-by-holder route and is not built.

## Routes

Mounted beside the existing forms routes, under `/instances/{id}/forms/forms/{form_id}/sends`, as the existing read of one send is.

| Route | Answer |
| --- | --- |
| GET `/sends/to-mark` | `{items:[{work_id, member_id, member_name, sent_at, criteria_marked, criteria_total}]}` waiting work, oldest first, only for members the caller mentors |
| GET `/sends/{send_id}/to-mark?member_id=` | `{work_id, member_id, member_name, sent_at, criteria:[{question_id, prompt, typed_answer, working_file_ids, mark?}]}`, one row per criterion |
| PUT `/sends/{send_id}/marks?member_id=` | body `{marks:[{question_id, right, comment, evidence_file_id?, concept_ids?}]}`, one per criterion; `evidence_file_id` is the id of a picture the marker made through `POST /instances/{id}/pictures` (a drawing is a picture, D-99), a file the marker did not create answers 404; answer `{marks:[...]}` |

`member_id` names the member who sent the work, as the waiting list already returns it, so the work is read by id with the forms manager's `GetSend` instead of listing every send of the form. A missing `member_id` answers 400, a member who sent no such work answers 404.
| GET `/sends/{send_id}` (existing) | now also returns `marks` for the member who sent it |

## Who may read and mark (D-73)

- The member reads their own marks with their send. `forms.submission.read_my_send` was added to the resident forms actions so a resident can make that read.
- A mentor is a leader (a seat of a role kind that leads a group) of a group the member is seated in. Only a mentor may read work to mark, list waiting work and mark.
- The agency owner and agents who are not mentors are refused. The catalog's own record routes (`/forms-catalog/records/{subject}` and counts, and the matching tools) answer not found for subjects `mark` and `mark_history`, so the owner cannot read marks through them.
- A member cannot mark their own work.

## Done-marking (D-104)

- `POST .../forms/{form_id}/sends/{send_id}/marking-done?member_id=` is the mentor's route. It needs a mark on every criterion first (400 otherwise), answers 409 on a second call, and answers as for unknown work (404) to the member, a leader of another group and the owner. The note is a catalog record of subject `marking_done`, scope form and work, holder the member; the catalog record routes answer not found for it like the mark subjects.
- `GET .../sends/{send_id}/marks?member_id=` reads the marks with `marking_done`. The mentor always gets them. The member and the responsible adult (accepted guardian delegation, `internal/guardianship`) get an empty list until done-marking and the marks after it. Anyone else is answered as for unknown work.
- The send the member reads carries no marks until done-marking.
- A mark changed after done-marking is still accepted and carries `changed_at`, the time of that change; a mark put again unchanged keeps the `changed_at` it had. Every version stays kept in `mark_history`.
- Marking done also counts the work into the member's rounds per concept before the note is written, as [a standing per concept](../2.%20design/technical-spec/standings.md) describes (HUB32); a failed count leaves marking not done.

## Assumptions to confirm

- A PenPaperTablet sum is a criterion and the mentor's drawing is its evidence; the app maps the words.
- Evidence is the file id of a picture, never inline JSON, so there is no size cap on the mark. The id is kept in the mark and in each history row. The picture folder's audience is staff, so a member reading their own marks gets the id but may not be able to read the file; that read is not built.
- The mark is written with the catalog's `PutRecord` directly, not through a form's `lands_in`, because a mark is not a send of a form; the key already follows D-75 (holder alone, work and criterion in the scope).
- Waiting work is a send with at least one criterion unmarked, oldest first; one call marks every criterion of the work.
- A mentor means a group leader. The guardian read of D-73 is built: `readWorkToMark` (`send_marks_access.go`) allows an accepted guardian beside the mentor, and the marks read route (`send_marks_read.go`) answers the guardian too. On both, the guardian sees no marks until marking is done (D-104). Marking and the waiting list stay with the mentors.
- A later mark by any mentor replaces the earlier one and keeps who marked it and when; the earlier mark stays in `mark_history`.
- A member sees marks when reading the send once marking is done, with no notification.
- The setting `record.one_per_holder` must stay off in the forms catalog, as a holder has many records here.
- No permission code was invented. The mentor check replaces a code, so an agency role cannot be given marking rights yet; that is a gap.

## Still waiting on ISS-303

- The writer change so the key's holder is the member alone for forms landed records.
- Listing the sequence of marks by member (the list-by-holder route).
- Erasing every mark and file of a member when consent is withdrawn (D-74).
