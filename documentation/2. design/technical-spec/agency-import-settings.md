# Settings in an agency file

Design for ISS-305 (TD-7888), decision D-83 of the penpapertablet backlog. Built.

An agency file carries a `settings` block: key and value pairs the importer writes into the new agency's catalog settings. The agency's limits are therefore set in the file the owner already writes, and every reader asks the catalog, never a constant.

## What the author writes

```json
"settings": {
  "attempt_window_size": 100,
  "days_kept_after_marking": 30,
  "days_kept_after_sending_unmarked": 90,
  "warning_days": 7
}
```

| Key | Meaning | Default when the block is present |
|---|---|---|
| `attempt_window_size` | How many attempts are kept per person and concept (D-79) | 100 |
| `days_kept_after_marking` | Days a photo is kept after its work is marked (D-77) | none, the owner has not set it |
| `days_kept_after_sending_unmarked` | Days a photo is kept after it was sent when it is never marked, longer than the first (D-80) | none |
| `warning_days` | Days before a photo is deleted that its guardian is warned (D-81) | none |
| `export_minutes_between` | Minutes between two exports of one holder's records (whole number) | none, the export uses 60 |
| `default_passmark_percent` | Passmark percentage used until a mentor sets a group's own (D-114), a whole number from 1 to 100 | none |
| `default_concept_totals` | Total number of questions per concept id used with it (D-114), an object such as `{"skill-1": 20}`, stored as JSON text | none |
| `default_round_total` | Total number of questions used with the default percentage for a concept the list above does not name, a skill added later included; a whole number of at least 1 | none |
| `file_expiry.work_form` | Id of the work form (text) | none |
| `file_expiry.sent_path` | Document path of the time the work was sent (text) | none |
| `file_expiry.mark_form` | Id of the mark form (text) | none |
| `file_expiry.marked_path` | Document path of the time the work was marked (text) | none |

The last four are text, not numbers: a value that is not a non-empty JSON string is refused, and the two paths must also match the document path pattern.

The numbers in the example are an illustration, not the owner's values.

## What the importer does

| Case | Result |
|---|---|
| No `settings` key | Nothing is written. A reader falls back to the default of its key, or to "not set" |
| A `settings` block, empty or not | Each key given is written. `attempt_window_size` is written as 100 when the block leaves it out. The others are written only when given |
| A key the importer does not know | The whole import is refused with 400 naming the key and listing the known ones; no agency is created |
| A value that is not a whole JSON number of at least 1 (zero, negative, fractional, a string), or for the two D-114 keys not of the shape above | Refused with 400 naming the key; no agency is created |

The same checks run on the launch path (`ImportIntoLaunched`), because both call `runImport`.

Values are written as decimal text through the catalog's `PutSetting` on the `forms` mount (`agencies.MountFormRecords`), after the draft rows, and each write counts under `settings` in the `created` map of the answer. A write that fails is listed in `errors` like any other section.

## How a reader reads them

Through the catalog's setting read (`GetSetting` on the `forms` mount, the `forms_catalog_setting_read` tool). A key that is not found is "not set". The keys and defaults are declared once in `internal/agencies/agency_limits.go` (`AgencyLimits`), so the steps of ISS-305 (the tally, the expiry) and ISS-304 (the warning) import the names instead of retyping them. Adding a limit is one more row there plus its test.

## Neutral names

The keys name what is limited, not who it limits: attempt, marking, sending, warning. No key names a learner, a class or a teacher, so the same block fits any agency that marks work.

## Not covered

- Changing a limit after the import is the catalog's setting write (`forms_catalog_setting_write`); the file is read only at creation.
- The console has no screen for these limits yet.
- Whether a limit has an upper bound is not decided; only the lower bound of 1 is checked.
- `code/console/public/templates/penpapertablet.json` of HUB37 is on `dev`; this branch adds a copy of it with the D-114 keys. Its `invited_seat_kind` key is known to the importer on `dev` only.
