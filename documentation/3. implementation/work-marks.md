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
| latest mark | `mark` | the member alone (D-75) | `form:work:criterion` | form_id, work_id, question_id, right, comment, evidence, marked_by, marked_at, sequence |
| every mark (D-71) | `mark_history` | the member alone | `form:work:criterion:sequence` | the same document |

Marking writes both. A later mark replaces the latest record and adds one history record. Listing the whole sequence by member needs ISS-303's list-by-holder route and is not built.

## Routes

Mounted beside the existing forms routes, under `/instances/{id}/forms/forms/{form_id}/sends`, as the existing read of one send is.

| Route | Answer |
| --- | --- |
| GET `/sends/to-mark` | `{items:[{work_id, member_id, member_name, sent_at, criteria_marked, criteria_total}]}` waiting work, oldest first, only for members the caller mentors |
| GET `/sends/{send_id}/to-mark` | `{work_id, member_id, member_name, sent_at, criteria:[{question_id, prompt, typed_answer, working_file_ids, mark?}]}`, one row per criterion |
| PUT `/sends/{send_id}/marks` | body `{marks:[{question_id, right, comment, evidence}]}`, one per criterion; answer `{marks:[...]}` |
| GET `/sends/{send_id}` (existing) | now also returns `marks` for the member who sent it |

## Who may read and mark (D-73)

- The member reads their own marks with their send. `forms.submission.read_my_send` was added to the resident forms actions so a resident can make that read.
- A mentor is a leader (a seat of a role kind that leads a group) of a group the member is seated in. Only a mentor may read work to mark, list waiting work and mark.
- The agency owner and agents who are not mentors are refused. The catalog's own record routes (`/forms-catalog/records/{subject}` and counts, and the matching tools) answer not found for subjects `mark` and `mark_history`, so the owner cannot read marks through them.
- A member cannot mark their own work.

## Assumptions to confirm

- A PenPaperTablet sum is a criterion and its strokes are evidence; the app maps the words.
- Evidence is stored as bounded JSON in the mark's document, at most 256 KB per criterion, because the hub has no files route to hold one file per criterion.
- The mark is written with the catalog's `PutRecord` directly, not through a form's `lands_in`, because a mark is not a send of a form; the key already follows D-75 (holder alone, work and criterion in the scope).
- Waiting work is a send with at least one criterion unmarked, oldest first; one call marks every criterion of the work.
- A mentor means a group leader. The guardian read of D-73 is built in `send_marks_access.go`: `readWorkToMark` allows the caller when `mayMark` passes or when `guardianship.IsGuardian` says the caller is an accepted guardian of the member. Marking and the waiting list stay with the mentors.
- A later mark by any mentor replaces the earlier one and keeps who marked it and when; the earlier mark stays in `mark_history`.
- A member sees marks when reading the send, with no notification.
- The setting `record.one_per_holder` must stay off in the forms catalog, as a holder has many records here.
- No permission code was invented. The mentor check replaces a code, so an agency role cannot be given marking rights yet; that is a gap.

## Still waiting on ISS-303

- The writer change so the key's holder is the member alone for forms landed records.
- Listing the sequence of marks by member (the list-by-holder route).
- Erasing every mark and file of a member when consent is withdrawn (D-74).
