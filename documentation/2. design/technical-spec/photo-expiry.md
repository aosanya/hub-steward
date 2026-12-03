# The scheduled photo expiry (ISS-305, TD-7887)

Decisions: D-77, D-80, D-83, D-87, D-98, D-99.

## How the hub schedules sweeps today

`cmd/server/schedule_sweep.go` starts one goroutine, `agencies.RunScheduleSweep`, every `SCHEDULE_SWEEP_INTERVAL` (default 5 minutes, `off` or `0` stops it). Each tick calls `agencies.Sweep`, which lists every agency and runs one step per concern for each: repeating tasks, standing messages, push deliveries, late bills. A failing step is logged by name and counted in `FailedAgencies`; it never stops the other steps. `late_bills_sweep.go` shows the habit this step copies: it reads its settings from the catalog of the form-records mount and does nothing when a setting is missing. The photo expiry is one more step, `sweepPhotoExpiry`, and `SweepReport.PhotosRemoved` counts what it did.

## What the step does

| Rule | Found by | Done to the work record |
| --- | --- | --- |
| Marked more than `days_kept_after_marking` ago (default 30) | catalog find on the mark kind: the marked-at path is before the cut-off; the work record has the mark's holder and scope | files deleted, then the file lists emptied, `files_removed_at` and `files_removed_reason` (`after_marking`) set |
| Sent more than `days_kept_after_sending_unmarked` ago (default 90) and never marked | catalog find on the work kind, once per file path: the path is present and the sent-at path is before the cut-off; then no mark record of that holder and scope | the same, reason `after_sending` |

Text, answers, marks and history stay. A file the files backend reports as gone (`ErrFileGone`) counts as deleted. Any other failure of a delete leaves the record unchanged, is joined into the step's error, and the next sweep finds the record again. Cleared records fail the "present" test and have no file ids, so a second run deletes nothing more.

## Where the step reads its wiring

The record names are not in the code. Four catalog settings of the agency name them; with any of the four missing the step does nothing for that agency.

| Setting | Meaning |
| --- | --- |
| `file_expiry.work_form` | id of the work form; its `lands_in` names the work kind, and `fileFieldPaths` over its questions names the paths that hold file ids |
| `file_expiry.sent_path` | path in the work document of the time it was sent |
| `file_expiry.mark_form` | id of the mark form; its `lands_in` names the mark kind |
| `file_expiry.marked_path` | path in the mark document of the time it was marked |

The two day limits are `days_kept_after_marking` and `days_kept_after_sending_unmarked` from `agency_limits.go`. A missing one takes the default of D-87; one that is not a whole number of at least 1 stops the step for that agency with an error.

Times in the documents must be written as `YYYY-MM-DDTHH:MM:SSZ`, the only form the catalog find compares.

## Known gaps

- The four wiring settings are in the importer's list of known keys (ISS-313), as text, the two paths checked as document paths.
- A mark is assumed to share the work's holder and scope.
- The record is cleared by reading it and putting it back whole; the catalog has no set-values call. A resend between the read and the put would be overwritten.
- The step runs on every sweep, not once a day; every mark older than the limit is read again each time.
- The hub requires catalog v0.3.0 and files v0.1.0, which exist only as local tags until the owner merges and pushes them.
