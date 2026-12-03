# Photo bytes to a file id (hub issue HUB40)

A photo answer names files by id (`file_ids`, `captured_file_ids`), but no hub route takes a photo's bytes and returns that id. This page records what exists, what the issue leaves open, and the proposed routes.

## What exists today

- The answer carries the ids: `file_ids` and `captured_file_ids` on `Answer` (mwanachama-backend-forms `models/answer.go:19-20`). The blueprint says `captured_file_ids` is "set by the host, never by the person answering" (`forms.blueprint.json:229`).
- The forms module checks only the shape of the ids (`models/files.go:12-40`): at least one, none empty, none repeated, not more than `max_files` (or the host default, `FileLimit`, `files.go:5-10`), and, when `require_capture` is on, every id must also appear in `captured_file_ids`. It never asks the files module whether an id exists, whose it is, or whether it is a photo. `max_files` is refused on a non-file question and `require_capture` on a non-photo question (`files.go:44-55`).
- Nothing in the hub sets `captured_file_ids`: a grep of `code/wakala-api` finds `FileIDs` only in `internal/api/http/form_answer_lines.go:87-90` (reading it back as "N attached"). Today the caller of `forms_answer_submit` or `forms_submission_file` supplies both lists.
- The files backend (mwanachama-backend-files) is a library with no server. It stores a file record per folder, with versions; the bytes go behind a `ByteStore` (`bytestore.go`, a `DiskStore` is shipped) and the record keeps size, sha-256 and content type. `AddVersion` (`file.go`) takes `Version.Content []byte` (a JSON string, so base64 on the wire), refuses an empty body, reads the content type from the bytes (`photocheck.go:23`), strips EXIF from jpeg, png and webp, and with `require_time_and_place` demands a jpeg whose EXIF has DateTimeOriginal and GPS latitude and longitude (`photocheck.go:28-39`, error `ErrTimeAndPlaceRequired` 422). The uploader is taken from the caller, never the body.
- Limits in the files backend: `largest_file_bytes` 20971520 (20 MiB, `files.blueprint.json:6`, enforced in `settings.go` `fitsLargestFile`, 413), plus `photos_per_question` and `photo_longest_side` settings. Any content type is accepted; only the three image types are processed.
- The files backend has no delete operation (`files.operations.json`: folders, files, versions and settings only).
- The hub does not import it: `code/wakala-api/go.mod` lists the forms, custody, git and other backends but not mwanachama-backend-files, and no hub route or tool mentions it. The only body cap on the hub is `maxRequestBody = 1 << 20` (1 MiB, `internal/api/http/limits.go:6`, applied by `bodylimit.go:9-18`), below the files module's 20 MiB, so a photo upload route needs its own larger cap like the git push route (`maxGitPushBody`, 64 MiB).
- Related: `forms_submission_file` lets a clerk file answers for a person (test: `forms_submission_file_mcp_test.go`); custody consent tools are in `technical-spec/04-tools-and-apis/custody-consent-tools.md`.

## Why nothing is built yet

Every part of the route needs a choice the issue does not state, and the smallest part (mounting the files module) needs a go.mod change to a repo the hub does not import, plus a settings and storage decision. A route built now would fix those decisions by accident.

## Open questions for the owner

| # | Question | Recommended option |
|---|---|---|
| 1 | Largest photo and allowed types | Keep the files module's 20 MiB and refuse anything but jpeg, png, webp on a photo question; raise the hub body cap only on the upload path. |
| 2 | Retention days | A separate issue sets `keepPhotoDays`; this route stores no date of its own, and the removal route is what that sweep calls. |
| 3 | Who may read a child's photo | The learner, the guardian where custody consent names one, and the teacher of the page's class; nobody else, and every read audited. |
| 4 | Virus or content checks | None in the first cut; the type allow-list and the EXIF strip are the only checks. Add a scan hook behind the same route later. |
| 5 | Where bytes are stored | The files module's `DiskStore` on a volume the hub mounts, behind the `ByteStore` interface so object storage can replace it; the database holds only the record. |
| 6 | Who sets `captured_file_ids` | The upload route, when the question has `require_capture` and the photo passes the files module's time-and-place check; submit refuses a caller-supplied list the upload did not produce. |
| 7 | Does an answer check that a file id exists and belongs to the learner and page | Yes: submit asks the files module, refusing an id that is unknown, another learner's, or tied to another page. |
| 8 | Removal when the photo is not kept | Needs a delete in the files backend (a sibling-repo change, so a separate issue); until then the route can only clear the bytes and mark the version removed. |

## Proposed routes

Both mount under the instance, beside the forms routes, and take the caller from the session.

| Route | Body | Answer |
|---|---|---|
| `POST /instances/{id}/forms/{formID}/questions/{questionID}/photos` | the photo's bytes (raw, or base64 in JSON), `person_id` (the learner), `name` | `201` with `file_id`, `content_type`, `size`, `captured` (true when it passed the time and place check) |
| `DELETE /instances/{id}/forms/{formID}/questions/{questionID}/photos/{fileID}` | none; `person_id` as a query | `204`; `404` for an id that is not that learner's photo on that page |

Matching tools: `forms_photo_upload` and `forms_photo_remove`. The upload refuses a question that does not hold files, and a learner whose count would pass `max_files`. The removal is the call made after marking when the photo is not kept.

## Next step

Answer questions 1 to 8; then file the build as todos: mount the files module (go.mod and a settings layer), the upload route with its own body cap, the existence and ownership check on submit, and the removal route once the files backend has a delete.
