# Photo deletion warning

`sweepPhotoWarning` (`code/wakala-api/internal/agencies/photo_warning*.go`) is one more step of the schedule sweep, run right after the photo expiry step. It tells a member's responsible adult once, `warning_days` before a photo is deleted (ISS-304, TD-7884).

| Part | What it does |
| --- | --- |
| Due | Work is due when the expiry step would delete it within `warning_days` (agency setting, 7 when absent): marked work from `marked_at` plus `days_kept_after_marking`, unmarked work from `sent_at` plus `days_kept_after_sending_unmarked`. The catalog find takes `before` the cut-off minus the warning and `after` the cut-off itself, so work already past its deadline is never warned about. |
| Silent cases | A work record whose file lists are empty or which carries `files_removed_at` (deleted), `exported_at` (exported) or `warned_at` (already warned) sends nothing. A member with no responsible adult sends nothing and is not stamped, so the warning goes out once one exists. |
| Who | `guardianship.ResponsibleAdults` returns the delegates of accepted guardian delegations whose subject is the member (`StateAt` accepted, never pending, revoked or lapsed). Only the first, in the order the delegations were granted, is told. |
| How | `CommManager.Raise` of one notification, the same call the case notices use. The comm event list is closed, so the event is `EventRecordAccessEnded` (category chat, which the member cannot mute); the notification names the work (`work`, from the document path in `file_expiry.work_name_path`, else the record kind), the day of deletion (`delete_on`) and the export route (`export_route`). The route comes from the setting `file_expiry.export_route`, default `DefaultExportRoute` (`/holders/{holder_id}/export`, the path of ISS-304's export route), with the holder id filled in. |
| Once | After the notification the work record is put back with `warned_at` set, as `files_removed_at` is. A second run finds nothing. A failed notification leaves the record unstamped and the next run tries again; a failed put after a sent notification can send one more. |

Settings added: `file_expiry.export_route`, `file_expiry.work_name_path`; `warning_days` is the existing agency limit. Like the four wiring settings of the expiry step they are written through the catalog setting write, and the importer does not know them yet.

The export route stamps `exported_at` (design option C of holder-records-export.md, ISS-315 TD-7924) on each work record that has at least one photo in the bundle, once the bundle has been written, so the warning skips exported work. A refused, oversize or failed export stamps nothing, and a record whose photos were all left out is not stamped. Not done: the event is a stand-in until comm names one for a deletion warning; the export route is not mounted, so the notification names a path only; Postgres not run.
