# The tally and the trim on a landed record (ISS-305, TD-7886)

Follows D-70, D-72, D-79, D-87 and D-95. Built in `internal/agencies/tally.go` and called by the catalog record writer.

## What runs

| Step | Call | Notes |
| --- | --- | --- |
| 1 | Put record | The landed record is saved under holder = the signed-in member and scope = the other key parts. |
| 2 | Add to the numbers of a record (catalog v0.3.0) | Only when step 1 created the record (one entry in its change list), so a resend is not counted twice. Adds 1 to `attempted` and 1 or 0 to `right` on the tally record: subject `tally`, holder the member, scope the group value. One statement in the database, so two records landing together both count. |
| 3 | Trim a holder's records (catalog v0.2.0) | Keeps the newest N records of that member and group under the same subject. N is the agency setting `attempt_window_size`; a missing setting means 100; a value that is not a whole number of at least 1 is an error. |

A failure in step 2 or 3 is returned wrapped in `ErrTallyAfterSave`. The saved record is not undone. A crash between step 1 and step 2 misses one count, which D-79 accepts.

## Where the group and "right" are read from

A landed record carries no meaning for either. They are two mapped fields in its document, named in `TallyWiring` (default in `DefaultTallyWiring`): `group` holds the concept, `right` holds a yes or no answer (true, or the text yes or true, counts as right). The agency's form maps its own questions onto those two field names. The record kind that is tallied is `round`, the tally kind is `tally`. These four names are one value in code, to be changed in one place.

## Not done here

The file ids of the trimmed records are not collected, so their photos are not deleted; the files backend is not mounted in this branch.
