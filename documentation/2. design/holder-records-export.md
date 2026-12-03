# Exporting one holder's records, photos included (ISS-304, TD-7882)

Status: design for the owner to read. Written 2026-12-02. Nothing here is built.

Decisions this page follows: D-70 (the catalog holds the data), D-71 (every mark kept, with its history), D-72 and D-79 (attempts and the tally), D-73 (who may read a child's records), D-74 (consent withdrawal erases everything), D-75 (the child alone is holder, the rest is scope), D-77 and D-80 (photos are deleted after a set time), D-81 (the guardian can export and is warned a week before a photo goes), D-83 (photos live in the database behind the files backend's byte store).

Every statement that was not checked against code is marked "not verified". Read for this page: the hub's `internal/agencies` and its design pages, `mwanachama-backend-catalog` (`record.go`, `catalog.operations.json`), `mwanachama-backend-files` (`bytestore.go`, `manager.go`, `files.operations.json`), and the PenPaperTablet repo's `objects.md` (read only). The companion page for the expiry the export races against is [attempt-tally-and-file-expiry.md](attempt-tally-and-file-expiry.md); this page uses its names for record kinds, settings and proposed catalog calls (P1 to P7).

## 1. The short version

| Question | Answer |
| --- | --- |
| What does the route do? | It gives the guardian of one child a single download holding every record of the child and every photo still held. |
| Who may call it? | The guardian linked to the child, and nobody else. Options for the child and the mentor are in section 4; the recommendation is not to add them. |
| What is in the download? | One archive: a data file, a folder of photos, and a manifest that lists what was left out and why. |
| What does it read? | The catalog's list of records by holder (ISS-303), across all kinds of record, then the photo bytes by id. |
| What stops it working today? | Three things that do not exist yet: the list by holder across kinds, the link between a guardian and a child, and the files backend in the hub. See section 11. |

## 2. What was found in the code

| Finding | Why it matters | Verified |
| --- | --- | --- |
| The catalog lists records of one subject only, optionally by scope. No holder filter. | An export by holder cannot be built on today's catalog. ISS-303 adds the list by holder. | Yes, `ListRecords`, `list_records` |
| The planned list by holder (TD-7877) takes a subject. The planned erase by holder (TD-7878) works across subjects. | Export and erase must agree on what "every record of the child" is. A list by holder that also works across subjects makes them agree and lets the export find kinds nobody told it about (P8). | Yes, the todos read; the routes are not built, so not verified as built |
| The hub has no guardian link. The PenPaperTablet object list says no tool links one person to another as guardian and child (HUB30). The hub's code and documentation do not mention a guardian. | The rule "only the child's guardian" has nothing to check against today. The export is blocked on HUB30 or an equivalent. | Yes by search of the hub's code and documentation; HUB30 itself is not verified |
| The hub does not import the files backend. The files backend has no delete and no route that returns bytes; the bytes are reached through the byte store interface the host passes in. | The export route reads bytes in the hub, through the store the hub holds. | Yes, `go.mod`, `files.operations.json`, `bytestore.go` |
| The files backend has no auth model: the host decides who may read a photo. | The hub must only ever fetch photo ids it read out of the child's own records, so a caller can never name an id. | Yes, `CLAUDE.md` of the files backend |
| The files backend keeps a file's versions; the file record names the current one. | The export needs to say which version it takes. | Yes, `manager.go` |
| The catalog list for a record kind has no page size and no cap. | A child's records are bounded by the window (100 attempts per concept), but the list is not bounded by code. | Yes, `listcap.go` |
| An audit module is in the hub's `go.mod` and used by the hub's tools to list entries. How the hub writes an entry from a route was not read. | The logging option of section 9 uses it. | Partly: the import is verified, the write call is not |

## 3. The route

| Point | Design |
| --- | --- |
| Name | `GET /holders/{holder_id}/export`. Neutral: a holder, an export. No learning word. A proposal; the hub's route naming was not checked against a convention. |
| Who calls | A signed-in person. The hub finds the person from the session, never from the body or the path. |
| What it takes | The holder id in the path. Optional query `until`, a date, to export only the records whose `landed.at` (page 1, section 9) is up to then, and the photos they hold (used when the export is too large, section 7). Records with no `landed.at` count as landed at their created time. |
| What it returns | `200`, content type `application/zip`, a `Content-Disposition` naming the file `export-<holder id>-<date>.zip`. The body is streamed, not built in memory. Not verified: that the hub's HTTP server allows a streamed response of this length or that its write timeout is long enough. |
| Tool name for agents | A tool call that downloads a file does not fit the hub's tool style. Not verified whether the hub offers MCP tools for downloads. The route is HTTP only until the owner asks for more. |

## 4. Who may call it (D-73, D-81)

D-73 lists three readers of a child's records: the child, the guardian, and the mentor of a group the child sits in. Agency admins are not on the list. D-81 names only the guardian for the export; the child and the mentor are not decided.

| Option | Who | For | Against | Recommendation |
| --- | --- | --- | --- | --- |
| A | Guardian only | Matches the owner's wording. The export is the one way the whole record leaves the system, and consent belongs to the guardian (D-74). | The child cannot take their own work out. | **Yes** |
| B | Guardian and child | The child owns the work. | The child is six to ten (not verified for every agency). A child could export and share everything by accident. A child's own consent is not the model in D-74. | No |
| C | Guardian and the mentor of a group the child sits in | A mentor who leaves can take a copy of their pupil's marks. | A copy leaves the system and survives a consent withdrawal (D-74 erases "for good, nothing kept hidden"). The mentor's access follows the seat (D-73), so it is revoked at once; a copy taken before that is not. | No |

How the hub checks it: the caller must be the guardian linked to the child. The link is HUB30 and does not exist yet. A route for another reader (option B or C) would sit on the same check with a different relation.

Answer for a caller who is not the guardian: exactly the same answer as for a child that does not exist. Same status (`404`), same body, no hint in the text. The check runs before any read of the child's records, and both cases do the same amount of work so timing does not tell them apart. Not verified: how closely the hub's existing routes follow this; the sibling backends do it for public links (`not found` and nothing more).

## 5. What it reads

| Order | Read | Route | Exists |
| --- | --- | --- | --- |
| 1 | Check the caller against the child | the guardian link (HUB30) | no |
| 2 | Every record of the holder, across all kinds, newest or oldest first | list by holder, with the subject left out (P8) | no |
| 3 | The photo ids inside those records | read from the record documents at the path the agency named in `file_expiry.files_path` (page 1, section 5) | the setting is proposed |
| 4 | For each id: the file's current version | `files.GetFile`, `files.ListVersions` | in the files backend, not in the hub |
| 5 | For each version: the bytes | byte store Get | interface yes, database store not yet (TD-7889) |

The list by holder matches the holder exactly. No prefix and no text parsing, as ISS-303 says. The hub never passes the id of a photo from the request, so a guardian cannot read another child's photo by guessing an id.

P8 (new): when the list by holder is built (TD-7877), let the subject be left out, so it returns the holder's records across all kinds. It mirrors the erase by holder, which already works across kinds. Without it, the export would need the agency to keep a list of every record kind the forms land, and a kind added later would be missing from an export. Not verified: that nothing in ISS-303 already says this.

The read is not one transaction across kinds, so a record landing during the export may appear in some kinds and not others. The manifest carries the time the export began, so a guardian can tell. This is accepted.

## 6. The bundle

One archive in the zip format, with this layout.

```text
export-<holder id>-<date>.zip
  manifest.json
  records.json
  photos/
    <file id>.<extension>
```

| File | Content |
| --- | --- |
| `manifest.json` | A format number (1), the holder id, the agency's name, the time the export began, who exported (the caller's id), the counts of records by kind, the list of photos included, the list of photos not included (below), and the `until` date if one was given. |
| `records.json` | One object. Each key is a record kind; its value is a list of records. Each record has its scope, its document exactly as stored (so a mark's history rows and the `landed` block of form id and question versions are included), its created time, its last updated time, and its list of change times. Plain keys, readable by a person. |
| `photos/<file id>.<extension>` | The current version of each photo still held. The extension comes from the content type the files backend recorded. A record's document names the photo by its file id, so the link between a record and its picture stays. |

Photos not included are listed in the manifest, each with its record kind and scope, the file id and a reason:

| Reason | When |
| --- | --- |
| `removed` | The record has `files_removed_at` set. The photo was deleted by the expiry (page 1, section 8). D-81: "a photo already deleted is listed as removed". |
| `unavailable` | The record still lists the id but the files backend or the store has no bytes for it. This is a fault, not a removal. The export still completes and says so. |

Options for the data file:

| Option | Format | Recommendation |
| --- | --- | --- |
| A | One JSON data file next to a photo folder | **Yes**: the owner's own suggestion in the issue, easy to open and to read |
| B | A table file per record kind (a flat spreadsheet-style file) | Later. Documents nest (a mark's history, an attempt's group), so a flat file loses shape. Could be added beside the JSON without removing it. |
| C | One file with the photos embedded as text | No. A large photo costs a third more and no viewer opens it. |

Options for the archive:

| Option | Format | Recommendation |
| --- | --- | --- |
| A | Zip | **Yes**: opens on every phone and computer without extra software. |
| B | Compressed tar | No: needs extra software on common systems. Not verified for every device. |

Which versions: only the current version of a photo. A photo replaced by a new version (the files backend keeps every version) is rare for this kind of work. Not verified how often a work photo gets a second version in PenPaperTablet.

## 7. The size limit

| Option | Limit | Effect | Recommendation |
| --- | --- | --- | --- |
| A | None | A large export ties up the hub; an agency with many photos can exceed what a phone can store | No |
| B | A cap on the bytes of photos, 200 MiB (not verified against a typical child's amount: at the default shrink of 1600 pixels and a photo near one megabyte, this is about two hundred photos) | Rare refusal; protects the hub | **Yes** |
| C | A cap on the number of photos | Easy to explain, but a photo's size varies | No |

When a child's photos pass the cap, the route answers `413` with a short message, and the guardian can repeat the call with `until` set to an earlier date, which exports the older work first, the work whose photos go first. The guardian then calls again for the rest. The cap is an agency setting, `export.largest_photos_bytes`, default 209715200, read from the catalog settings the same way as the limits on page 1. When the key is missing the route refuses with a `503` and logs it, and never exports without a limit. This cap is not the files backend's `largest_file_bytes`, which limits one upload (default 20 MiB, verified).

The records alone are never refused for size: they are bounded by the window and by text.

## 8. Errors

| Status | When | Body |
| --- | --- | --- |
| `401` | No signed-in person | the hub's usual body |
| `404` | The child does not exist, or the caller is not the child's guardian (the same answer for both) | `not found` and nothing more |
| `400` | `until` is not a date | says which parameter |
| `413` | The photos would pass the cap | says the cap in plain words and that `until` exports older work first |
| `429` | The caller exported this child within the last hour (option below) | says when to try again |
| `503` | A setting the route needs is missing or bad, or the catalog or the files backend is unreachable before the archive starts | a plain message |

A fault found after the archive has started (the stream has already sent its first bytes) cannot change the status. The route then stops the archive without closing it properly, so the download fails visibly and the guardian retries; the fault is logged. This is the usual trade for a streamed answer. Not verified: that the hub's HTTP layer lets a handler do this cleanly.

A rate limit of one export per child per hour is recommended, set with `export.minutes_between`. It stops a stuck app calling the route in a loop with large photos each time. Not verified: that the hub has a shared throttle that fits (there is an `internal/throttle` package whose use was not read).

## 9. Is an export logged? (open question 3)

| Option | What is logged | For | Against | Recommendation |
| --- | --- | --- | --- | --- |
| A | Nothing | Simplest | A guardian, a support person or the agency cannot later tell that a child's whole record left the system | No |
| B | One audit entry per export: who exported, which child, when, the counts of records and photos, the size. No content. | The record of a copy leaving is itself kept; useful if a guardian later withdraws consent (D-74) and asks what was taken | One more write per call. Not verified: how the hub writes an audit entry from a route. | **Yes** |
| C | B, and also the stamp `exported_at` on each exported work record | Lets the warning step skip work already exported (TD-7884 says "already exported sends nothing") | The export, a read, writes to records. It needs the in-place change (P1 on page 1). A child's new work after the export carries no stamp, which is right. | Yes, only if the owner keeps that line of TD-7884 |

D-74 erases all records of a child, including the stamp. The audit entry does not hold the child's content, so keeping it after an erase does not keep their data. Whether it may name the child is not decided.

## 10. How the export relates to the expiry and the warning

| Interaction | Design |
| --- | --- |
| An export during an expiry run | A photo deleted after the export has listed it is read as `unavailable`, not as `removed`, because the record still lists it. This is rare (the step runs once a day). The manifest names it either way. |
| The warning (ISS-304, TD-7884) | The notification links to this route. The link carries no secret. The guardian must be signed in, and the link works only for the guardian (section 4). Not verified: how the app opens a link from a notification. |
| Consent withdrawal (D-74) | Erases the child's records, photos and, with the file ids from the erase, the files. After that the route answers as for a child that does not exist (`404`). |

## 11. What stops the build

| Block | Where | Status |
| --- | --- | --- |
| The list by holder, across kinds | ISS-303 (TD-7877) and P8 | not built; P8 is a proposed change to it |
| The link between a guardian and a child | HUB30 | not built |
| The files backend in the hub, with the database byte store | P5 and TD-7889 on page 1 | not built |
| The setting keys `file_expiry.files_path` and `export.largest_photos_bytes`, `export.minutes_between` | TD-7888 | not built; the first is proposed on page 1, the other two here |

## 12. Proposed todos

None of these is filed. Each is a todo for the owner to place.

| Id | Where | Todo | Done when |
| --- | --- | --- | --- |
| P8 | `mwanachama-backend-catalog`, ISS-303 | The list by holder may leave the subject out and then returns the holder's records across all kinds | Exact match on holder; a record of another holder is never returned; a red test first |
| P9 | the hub | Add the keys `export.largest_photos_bytes` and `export.minutes_between` to the importer's list of settings (TD-7888) | The importer accepts them, refuses a value that is not a whole number |
| P10 | the hub | A guardian link, or a decision that the guardian is found another way, so that TD-7883 can check the caller (HUB30) | A call by a non-guardian and a call for a missing child give the same answer in a test |
| P11 | the hub | One audit entry per export (section 9, option B) | An export writes one entry with counts and no content |

## 13. Answers to the three open questions of ISS-304

| Question | Options | Recommendation |
| --- | --- | --- |
| Is the guardian warned some days before a photo is deleted? | Yes, or no | **Answered by the owner in D-81:** yes, a week before, the number being an agency setting (`file_expiry.warning_days`, default 7). The design of the warning is TD-7884. |
| What is the bundle format? | Section 6 | One zip: `manifest.json`, `records.json` and a `photos` folder |
| Is an export itself logged? | Section 9: nothing, an audit entry, an audit entry plus a stamp on the work | An audit entry; add the stamp only if the owner keeps the "already exported" line of TD-7884 |

Other open points for the owner, from this page:

| Question | Options | Recommendation |
| --- | --- | --- |
| May the child or the mentor also export? | Section 4 | Guardian only |
| Size cap of one export | None, 200 MiB, a count | 200 MiB, then export in parts with `until` |
| One export per hour per child? | Yes or no | Yes |
