# The attempt tally, the trim, and the scheduled file expiry (ISS-305, TD-7885)

Status: design for the owner to read. Written 2026-12-02. Nothing here is built.

Decisions this page follows: D-69 (no judging of photo quality), D-70 (the form holds the structure, the catalog holds the data), D-71 (every mark kept), D-72 and D-79 (a window of attempts per child and concept, dropped attempts folded into a tally), D-74 (consent withdrawal erases all), D-75 (the child alone is holder, the rest is scope), D-77 and D-80 (a photo is deleted a set time after marking, or a longer time after sending when never marked), D-81 (the guardian is warned, handled in ISS-304), D-82 (work keeps the form and question versions it was done against), D-83 (photos in the database, limits in the agency JSON).

Every statement that was not checked against code is marked "not verified". The code read for this page: the hub's `internal/agencies` (record writer, schedule sweep, settings readers), `mwanachama-backend-catalog` (`record.go`, `catalog.operations.json`, the blueprint), `mwanachama-backend-files` (`bytestore.go`, `manager.go`, `file.go`, `settings.go`, `files.operations.json`) and `mwanachama-backend-forms` (`models/lands_in.go`, `landing_impl.go`).

## 1. The short version

| Question | Answer |
| --- | --- |
| What runs when an attempt lands? | Three calls in order: write the attempt, add one to the child's tally for that concept, trim the window. |
| How do two attempts landing together both count? | The tally is changed by one catalog call that adds inside the database, never by reading it and writing it back. That call does not exist yet: it is proposed below (P1). |
| What runs on a schedule? | One step inside the hub's existing schedule sweep, at most once a day for each agency. It finds work whose photo is due, deletes the photo, and clears the photo from the record. |
| How does it find due work across all children? | One new catalog list that tests values inside the record's document and pages through the result (P2). Without it the step would have to read every record of every child. |
| Where do the limits come from? | The agency JSON gets a `settings` block. The importer writes each key into the catalog settings of the agency. The step reads them each time it runs. |
| Where do photo bytes live? | In the database, in an object with a bytes field, behind the files backend's byte-store interface. |
| What does a record show after its photo is gone? | Its text, mark and history stay. The photo list is empty and a "photo removed" time is set. |
| Does a landed form carry the form id and the question versions? | No. See section 9. |

## 2. What was found in the code

| Finding | Why it matters | Verified |
| --- | --- | --- |
| A catalog record is one row per subject, holder and scope. A second write with the same three replaces the whole document and only appends a time to its list of change times. | A tally kept as one record cannot be changed safely by read-then-write: two callers both read 10, both write 11, one count is lost. | Yes, `record.go` `putRecord` |
| A new record is told apart from a changed one by its list of change times: one entry means new. | The hub can count an attempt only when it is new, so a form sent twice does not count twice. | Yes, `record.go` `putRecord` |
| The catalog lists records of a whole subject, optionally narrowed by scope. No holder filter, no date filter, no page size, no cap. | The expiry step cannot ask "which work is due". | Yes, `ListRecords` and the `list_records` operation |
| ISS-303 adds a list by holder and an erase by holder. Neither is built yet. The trim route (TD-7881) is not built either. | This page names them as the routes the steps will call. | Not verified: the other agent is building them |
| The hub's record writer today packs the whole key into the holder as text and leaves the scope empty, and discards what the catalog returns. | The writer changes under D-75 (TD-7880), and the tally step needs the returned record to know whether the attempt was new. | Yes, `record_writers.go` |
| The hub already runs one sweep over every agency, every 5 minutes by default (`SCHEDULE_SWEEP_INTERVAL`), with one step per concern and a failure in one step not stopping the others. | The expiry is one more step there. No new scheduler. | Yes, `schedule_sweep.go`, `cmd/server/schedule_sweep.go` |
| Agency settings are read from the catalog settings of the agency, on the mount that holds form records. The payment and late-bill steps do this. A missing key means "do nothing", not a default. | The same place and the same habit for the four limits. | Yes, `overpayment_setting.go`, `late_bills_sweep.go` |
| The agency JSON the importer reads has no settings block. | The block must be added (TD-7888). | Yes, `importRequest` in `instance_import.go` |
| The hub does not import the files backend at all. TD-7887 says "the files backend the hub already imports"; that is not true today. | Importing and mounting the files backend is work in front of the expiry and the photo route. It is a proposed todo (P5). | Yes, no `mwanachama-backend-files` in the hub's `go.mod` or code |
| The files backend can write a file and its versions but has no delete, neither for a file nor for its bytes. The byte store interface does have Put, Get and Delete. | Deleting a photo needs a new delete in the files backend (P3). | Yes, `files.operations.json`, `manager.go` |
| The files backend refuses an upload over `largest_file_bytes` (default 20 MiB) and refuses a photo it cannot read. It strips location data from a photo unless the agency requires time and place. It never resizes. | These are file faults, so they fit D-69. | Yes, `file.go`, `settings.go`, `photocheck.go` |
| The spec engine has a bytes field type. | The photo object can be declared, as D-83 says. | Yes, `TypeBytes` in `spec.go` |

## 3. The records the steps work on

The form decides the questions. The record names below are the neutral names this page uses; the form's field map (HUB34, in the PenPaperTablet repo) decides the real ones. The field names marked "added by the hub" are new.

| Record kind | Holder | Scope | What the document holds | Written by |
| --- | --- | --- | --- | --- |
| Work | the child | the work's id | the answers, the list of photo ids, and the block `landed` (see section 9) | the work form, through the hub's record writer |
| Mark (latest) | the child | the work's id | the mark and who gave it | the mark form |
| Mark (history row) | the child | the work's id plus the time of the mark (D-71) | one mark | the mark form |
| Attempt | the child | the attempt's id | the concept (a path in the document), whether it was right | the attempt form |
| Tally | the child | the concept | `attempted` and `right`, whole numbers | the hub, not a form (see section 4) |

Added to the work document by the hub, never by a form: `landed.at` (when it landed), `reviewed_at` (set when its mark lands, section 6), `files_removed_at` and `files_removed_reason` (section 8).

Not verified: that a form's field map can name a path such as `landed.at`. The hub adds the block itself, so the form does not need to.

## 4. When an attempt lands: tally, then trim

Where it runs: in the hub's record writer, straight after the catalog accepts the attempt record, for a record kind the agency has named as windowed (section 5, the wiring keys). Not verified: that the writer is the right hook rather than a step after the form submit; both are in the hub.

| Step | Call | What it does |
| --- | --- | --- |
| 1 | Put record (exists) | Writes the attempt under holder child, scope attempt id. |
| 2 | Only if the attempt was new (one entry in its change list): add to the numbers of a record (P1, new) | Adds 1 to `attempted` on the tally of this child and concept, and 1 to `right` when the attempt was right. Creates the tally with those numbers when it does not exist. |
| 3 | Trim a holder's records (TD-7881, ISS-303) | Keeps the newest N attempts of this child and concept, deletes the rest, returns the count and the file ids they held. |
| 4 | Delete the files returned in step 3 (P3) | A dropped attempt takes its photo with it (D-77). |

Why the tally counts at landing, not at dropping: D-79 reads it that way, and it means the tally always covers every attempt ever made and the trim needs no knowledge of the tally. The trim stays a plain "delete the oldest".

### Two attempts landing together

| Option | How it works | Result | Recommendation |
| --- | --- | --- | --- |
| A. Lock in the hub | The hub holds an in-memory lock per child and concept while it reads and writes the tally. The hub already has such a lock helper (`keyed_lock.go`). | Right for one running copy of the hub only. With two copies, or a restart in the middle, a count is lost. Not verified: how many copies of the hub run in production. | No |
| B. One add inside the database (P1) | A new catalog call changes numbers inside the stored document in one transaction, and on Postgres takes the same per-holder lock the catalog already uses for one-record-per-holder. | Both attempts count, with any number of hub copies. A hub crash between step 1 and step 2 leaves one attempt not counted; a resend then sees an old record and does not count it. This gap is small and is accepted. | **Yes** |
| C. Put and add in one transaction | One catalog call writes the attempt and adds to the tally together, and adds only when the write created the record. | Exact, no gap. A bigger catalog change, and the catalog must then know that a put can have a follow-on add. | Later, only if the owner wants the tally exact |

P1 as a neutral catalog call: "change a record's document in place". It takes the subject, holder and scope, a list of numbers to add (each a path and an amount, whole numbers) and a list of values to set (each a path and a value). It creates the record when it does not exist and only when it adds. It changes nothing it was not told to. It appends to the record's change times like any change. A librarian would recognise subject, holder, scope, record and path, so the domain-agnostic test passes. Not verified: the exact error names.

The same call serves three more uses on this page: stamping `reviewed_at` on a work record, clearing the photo list, and stamping `files_removed_at`.

## 5. The settings and where they come from (D-83)

The agency JSON gets a top-level `settings` block: an object of key and value. The importer checks every key against the list below, refuses an unknown key by name, and writes each one into the agency's catalog settings with the existing setting write (`catalog.setting.write`). The step reads the key each time it runs, so a later change by the agency admin through the same setting write takes effect without an import. Not verified: which role may call that setting write in the hub.

Names are neutral. The right column is the owner's wording from D-72, D-77, D-80 and D-81.

| Key | Meaning | Owner's words | Default |
| --- | --- | --- | --- |
| `record_window.size` | How many attempts one holder keeps for one group of records (one concept) | attempt window per child and concept | 100 (D-79, decided) |
| `file_expiry.days_after_review` | Days a photo is kept after its work was reviewed | days kept after marking | not decided, options below |
| `file_expiry.days_after_send_unreviewed` | Days a photo is kept after sending when never reviewed | days kept after sending when unmarked | not decided, options below |
| `file_expiry.warning_days` | Days before deletion that the guardian is warned (ISS-304) | warning days | 7 (D-81, "a week") |

Wiring keys, so that no record name is written into the hub's code. Proposed; the owner need not decide them.

| Key | Meaning |
| --- | --- |
| `record_window.subject` | The record kind that is windowed (the attempt kind) |
| `record_window.group_path` | The path in its document that names the group, for example the concept |
| `record_window.right_path` | The path in its document that says whether it was right |
| `record_window.tally_subject` | The record kind that holds the tally |
| `file_expiry.subject` | The record kind that holds photos (the work kind) |
| `file_expiry.files_path` | The path in its document that lists the photo ids |

Rules the importer checks, so a bad agency is refused at import and not at the first sweep:

| Rule | Why |
| --- | --- |
| All four limits are whole numbers of at least 1 | A zero would delete at once |
| `days_after_send_unreviewed` is larger than `days_after_review` | D-80: the unreviewed limit is the longer one |
| `warning_days` is smaller than `days_after_review` | A warning must come before the deletion it warns of |
| An unknown key is refused by name | TD-7888 |

A catalog setting is stored as text. The step reads it as a whole number. When a key is missing or is not a whole number the step does nothing for that agency and logs the agency and the key. It never falls back to a built-in number and never deletes on a bad setting. This is the same habit as the late-bill step. When the agency JSON omits a limit, the importer writes the default of the table above so a new agency never starts with a missing key.

### Options for the two undecided limits

| Setting | Options | Recommendation |
| --- | --- | --- |
| Days after review | 14, 30, 60 | 30. A month is enough for a guardian to see the corrected paper and to export it, and the warning lands on day 23. |
| Days after send when never reviewed | 60, 90, 180 | 90. The owner's own example (D-77 note). It must stay above the first limit. |

These two remain the owner's decision.

## 6. The scheduled photo expiry

### When and how often

One new step in the hub's schedule sweep. The sweep runs every 5 minutes; the expiry would waste work at that rate, so the step runs at most once per agency per day. It keeps the date of its last run as a catalog setting of the agency (`file_expiry.last_run`) and does nothing when that date is today. Not verified: that a step in the sweep may write a setting; the late-bill step only reads them.

### How the work is stamped, so due work can be found

A photo's clock starts at one of two moments. Both are facts stored in the work document, not a computed due date, so changing a limit in the settings never leaves a stale date behind.

| Fact | Set when | By |
| --- | --- | --- |
| `landed.at` | the work lands | the hub's record writer |
| `reviewed_at` | the first mark for that work lands | a hub step after the mark lands, using P1 (set `reviewed_at` on the work record of the same holder and scope) |

A child who sends the same work again replaces the whole document, so `reviewed_at` is gone and `landed.at` is new: the new photo gets a fresh clock. That is the wanted result. Not verified: that a work form is resent by the same scope id in PenPaperTablet.

### How the step finds due work across children

| Option | How | Cost | Recommendation |
| --- | --- | --- | --- |
| A. Walk the children | List the children of the agency from the actor module, then call the list by holder (ISS-303) for each, and filter in the hub | Reads every record of every child, including up to 100 attempts per concept, to find a few photos. Not verified: how many children an agency has. | No |
| B. List the whole kind and filter in the hub | The existing list of one subject | Unbounded, no cap, no paging. | No |
| C. A catalog list that tests the document (P2) | One new neutral call: list the records of one subject whose document passes tests, newest or oldest first, at most a page at a time, with a cursor | One bounded query per rule per page | **Yes** |

P2 as a neutral catalog call: "list the records of a subject by tests on their documents". The tests are a list. Each test names a path and one of: is before a time, is after a time, is present, is absent. A page size (at most 200) and a cursor (the last subject, holder and scope seen) are arguments. It returns the records with their holder and scope. It does not read across subjects. The path must match the existing document-path shape (`spec.DocPathPattern`). Not verified: how it would be indexed; with no index on the document the database reads the whole subject, but only on the server side and once a day.

The two queries the step makes, both on the work kind:

| Rule | Tests |
| --- | --- |
| Reviewed work | photo list is present, and `reviewed_at` is before now minus `days_after_review` |
| Never reviewed work | photo list is present, `reviewed_at` is absent, and `landed.at` is before now minus `days_after_send_unreviewed` |

The warning step of ISS-304 makes the same two queries with the cut-off moved later by `warning_days`, and uses `warned_at` (set with P1) so it warns once. It is not designed here.

### What the step does for each due record

| Order | Action | If it fails |
| --- | --- | --- |
| 1 | Delete each photo id in the files backend (P3), bytes of every version included | Stop for this record, leave the record unchanged, log it, take the next record. The next run finds it again. |
| 2 | Set the photo list to empty, `files_removed_at` to now and `files_removed_reason` to `after_review` or `after_send`, with P1 | The photos are gone but the record still lists them. The next run finds the record again, the delete of a photo already gone must succeed (P3 says so), and the record is cleared. |
| 3 | Count it in the sweep report | |

A second run the same day does nothing because of `file_expiry.last_run`, and even without it, a cleared record fails the "photo list is present" test, so nothing is deleted twice.

D-77 asks that a record dropped by the window or replaced takes its photo with it, and D-74 that consent withdrawal removes all photos. Those paths use the file ids the catalog returns from the trim and the erase. They are not this step.

## 7. Photos in the database (D-83)

| Point | Design |
| --- | --- |
| The object | One declared object with a string key (primary), a bytes field, a size and a time created. Its own table. Never part of a catalog record, never listed with one. |
| The interface | The files backend's byte store: Put with a key and a reader, Get returning a reader, Delete by key. A database store satisfies it and the files backend needs no other change. A delete of a key already gone succeeds (`DiskStore` does the same). |
| Where it lives | Options below. |
| Delete | Deleting a file deletes the bytes of every version, then the version rows, then the file row (P3). Order: bytes first, so a failure leaves a record that can be retried. |
| Moving later | Because every caller reaches bytes through the interface, the store can move to object storage without touching records. |

| Option | Where | Good | Bad | Recommendation |
| --- | --- | --- | --- | --- |
| A | In `mwanachama-backend-files`, next to the disk store, with the bytes object added to its blueprint | Every host of the files backend can use it; the module still names no domain; no hub copy of a backend | A sibling change needs a tag before the hub can import it | **Yes** |
| B | In the hub's `wakala-api` | No sibling tag needed | The hub writes a store the files backend should own; a second host would copy it | No |

Not verified: that Postgres bytea is comfortable at the sizes below, and that the key pattern of the disk store (`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`) fits the minted keys. The files backend mints keys with its id helper; its format was not read.

### Size cap and shrink rule, within D-69

D-69: no screen or route judges a photo's quality. What stays is a file fault: not an image at all, or over the size cap.

| Rule | What it says | Why it respects D-69 |
| --- | --- | --- |
| The phone shrinks the longest side to `photo_longest_side` before sending (the files setting, default 1600 pixels) | A shrink is by size, never by looking at the picture | It never rejects a blurry or dark photo |
| The files backend refuses a file over `largest_file_bytes` and a file it cannot read as an image | Both are file faults | They say nothing of quality |
| Nothing refuses, warns about, or scores a photo for blur, light, tilt or small size | D-69 | |
| The hub does not shrink or recompress | The module never resizes; a second shrink would be a quality decision | |

| Option for the cap | Size | Effect | Recommendation |
| --- | --- | --- | --- |
| A | 20 MiB (the files backend default) | A phone sent at full size is accepted; the database grows fastest | No |
| B | 5 MiB | A 1600-pixel photo is far under it. A full-size phone photo is refused and the app shows "too large, take it again smaller" | **Yes** |
| C | 2 MiB | Tighter, might refuse a 1600-pixel photo of dense writing. Not verified: the real size of such photos. | No |

The cap is set through the files backend's own settings override for the agency, not a constant in the hub. The recommendation is B, and the owner decides. How many photos one work may hold stays at the files default of 5 (`photos_per_question`, not verified for this use).

One consequence worth knowing: the files backend keeps the camera's time and place inside a photo only when an agency requires them (HUB40, not read here); otherwise it strips them. With the requirement on, the photo in an export carries the place it was taken.

## 8. What the record shows after a photo is removed

| Field | Before | After |
| --- | --- | --- |
| photo list | the ids | empty |
| `files_removed_at` | absent | the time of the removal |
| `files_removed_reason` | absent | `after_review` or `after_send`; a record dropped by the window or erased on consent is gone, so it has no reason |
| text, answers, mark, mark history, who gave the mark (D-78) | there | unchanged |

How the screens read it: `files_removed_at` set and a mark present shows "photo removed"; `files_removed_at` set and no mark shows "photo removed, not marked" (D-80). The app never tries to fetch a removed id, so no error. The words on the screen belong to the mockups, not to this page.

## 9. Does a landed form carry the form id and the question versions? (D-82)

No. Read from `mwanachama-backend-forms`:

| Item | Finding | Verified |
| --- | --- | --- |
| Form id | The form id is in the landing context under the name `form`, and it reaches the record only when the form's `keyed_by` names `form`. Then it becomes a key part, which under D-75 becomes part of the scope. That would make an edited form land under a different key. | Yes, `landing_impl.go`, `LandsIn.Land` |
| Question versions | Not carried. `Land` reads each question's prompt and answer and nothing else. Every question has a `version` and a `supersedes_question_id`, but the landed record is only `{record, key, fields}`. | Yes, `models/lands_in.go`, `models/question.go` |

What must be added, in two places:

| Where | Change |
| --- | --- |
| `mwanachama-backend-forms` (sibling, needs a tag) | The landed record gains two extra values besides its fields: the form id, and for each question answered its id and version. Fields stay as they are, so no form's field map changes. |
| The hub's record writer | Puts them into the document under the block `landed`: `form_id`, `question_versions` (question id to version), and `at`. Neutral names, one block, so a reader never confuses them with an answer. |

D-82's "a mark of 3 out of 4 stays 3 out of 4 of those four questions" then holds, because the work and the mark each name the versions they used.

## 10. Which route each step calls

| Step | Route | Exists |
| --- | --- | --- |
| Write the attempt, the work, the mark | put record | yes |
| Add to the tally, set `reviewed_at`, clear the photo list, stamp `warned_at` | change a record's document in place (P1) | no, proposed |
| Trim the window | trim a holder's records (TD-7881) | no, in ISS-303 |
| List by holder, erase by holder | ISS-303 | no, in ISS-303 |
| Find due work | list records by tests on their documents (P2) | no, proposed |
| Read the four limits | read setting (`catalog.setting.read`) | yes |
| Write the four limits on import | write setting (`catalog.setting.write`) | yes |
| Delete a photo | delete a file and its bytes (P3) | no, proposed |
| Store the bytes | byte store Put, Get, Delete over the database object | interface yes, database store no (TD-7889) |

## 11. Proposed todos

None of these is filed. Each is a todo for the owner to place.

| Id | Where | Todo | Done when |
| --- | --- | --- | --- |
| P1 | `mwanachama-backend-catalog`, ISS-303 or a new issue | Change a record's document in place: add whole numbers at paths and set values at paths, in one transaction, creating the record when it adds | Two parallel adds both count on sqlite and on Postgres; a path outside the document shape is refused; a red test first; domain-agnostic test passes; a tag |
| P2 | `mwanachama-backend-catalog` | List the records of one subject by tests on their documents (before, after, present, absent), with a page size and a cursor | Returns only matching records, in a stable order, page by page; refused for an empty subject; a red test first; a tag |
| P3 | `mwanachama-backend-files` | Delete a file: its bytes for every version, its versions, its file; a delete of a file already gone succeeds | Bytes gone from the store, rows gone, a second delete succeeds, a red test first; a tag |
| P4 | `mwanachama-backend-forms` | A landed record carries the form id and each answered question's id and version | A landed record names them; no existing field map changes; a red test first; a tag |
| P5 | the hub | Import the tagged files backend, mount it behind a permission, and give it the database byte store | The hub builds with the import; no copy of a backend; TD-7889 follows |
| P6 | the hub | Add the wiring keys of section 5 and the importer checks of section 5 to TD-7888 | The importer refuses a limit set out of order |
| P7 | the hub | A step that stamps `reviewed_at` on a work record when its first mark lands | Stamp set once; a resent work loses it |

## 12. Open questions for the owner

| Question | Options | Recommendation |
| --- | --- | --- |
| Days a photo is kept after review | 14, 30, 60 | 30 |
| Days a photo is kept after sending when never reviewed | 60, 90, 180 | 90 |
| Size cap of one photo | 2, 5, 20 MiB | 5 MiB |
| May the tally miss one count when the hub stops between two calls? | accept (option B), or ask for the exact version (option C) | accept |
| Is the bytes store allowed to live in the files backend? | in the files backend, or in the hub | in the files backend |
