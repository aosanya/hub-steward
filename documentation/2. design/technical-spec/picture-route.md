# The picture route

Design for ISS-310 (TD-7906, built in TD-7907). Decisions D-69, D-83, D-87, D-98, D-99, D-100. It builds on [the photo store](photo-store.md).

## The route

`POST /instances/{instanceID}/pictures?kind=photo|canvas[&capture=true]`

| Part | Decision |
|---|---|
| Body | The bytes of one picture, as sent. `kind` says what it is: `photo` (taken with a camera) or `canvas` (a flattened drawing, D-99). `capture=true` is allowed for a photo only and asks the files backend to check that the photo carries the time and place it was taken |
| Body cap | 25 MiB on this path only, with a read deadline of one minute. Every other path keeps 1 MiB. A body over the cap is refused with 413 before it is read |
| Answer | 201 with `{"file_id", "kind", "content_type", "size", "captured"}`. The file id is the one thing an answer or a mark names |
| Who may call | A signed-in member of the instance (owner, agent or resident), for themselves: the picture belongs to the caller, recorded as the file's creator (the holder rule of ISS-308). A stranger to the instance gets the same 404 as any instance route |
| Out of scope | An adult attaching a picture for a child is the guardian route of ISS-312 (D-88, D-100). This route never takes a child id. The child app never calls it, because it cannot take photos; a canvas picture is the child's own writing, a drawing and not a photo |

## Errors

| Status | When |
|---|---|
| 401 | Not signed in. The body is not read |
| 404 | The instance is not found or the caller is not a member of it |
| 400 | `kind` missing or not `photo` or `canvas`; an empty body; `capture=true` with `canvas` |
| 413 | The body is over 25 MiB |
| 415 | The bytes are not an image (D-69 allows refusing a file that is not a readable image; nothing about quality is judged) |
| 422 | Over 5 MiB and the standard library cannot read it to shrink it (a webp, for example), or `capture=true` and the photo has no time and place |

## The 5 MiB shrink and transparency

| Case | Result |
|---|---|
| At or under 5 MiB | Stored as sent |
| Over 5 MiB, no transparency | Re-encoded as a JPEG and scaled down until it fits (today's shrink) |
| Over 5 MiB, a PNG or GIF with any pixel not fully opaque | Option A, recommended: stays a PNG. It is scaled down in steps of 0.85 with an average that keeps the alpha channel, and encoded at the best PNG compression, until it fits 5 MiB. Option B: laid on white as a JPEG, which loses the layer the mentor's writing needs. Option C: refuse it, which breaks D-69 |
| Cannot fit even at the smallest side | 422 |

A photo from a camera has no transparency, so a photo is still shrunk as a JPEG and keeps its Exif segment. A canvas is shrunk the same way; only transparency decides.

## Folder and audience

Option A, recommended: the folder `photos`, audience `staff`, as built in ISS-305, plus a second folder `captured` for photos that passed the time and place check. A file's folder is then the record of that check, and nothing in the files backend changes. Option B: a flag on the file, which needs a files backend change. Reading rights are the host's to decide.

## captured_file_ids and the id named in an answer

The forms backend leaves `captured_file_ids` to the host. The host sets it at the moment an answer names ids: `POST /instances/{instanceID}/pictures/name` takes `{"file_ids": [...]}` and answers `{"file_ids", "captured_file_ids"}`, where the second list holds the ids whose file is in the `captured` folder. If any id is not a file the caller created, or does not exist, the answer is 404 and nothing is named, so a stranger cannot name another member's picture and cannot tell whether it exists. The app copies the two lists into the answer it sends.

Gap, named here: the forms backend's own answer-submit route still trusts the ids it is sent. Making that route call the same check, so an answer cannot carry an id the sender did not create, is a follow-up to ISS-312, where the sender and the child differ.

## What a mark names

The mentor's writing on a mark becomes one picture file id kept in the mark, from the same route with `kind=canvas`. It replaces the inline evidence JSON of HUB34 (`send_marks.go` and its tests, capped at 256 KB on the branch `worktree-agent-a020877f1d4f16186`): the evidence field, its cap and its tests go; the mark and its history keep the id. That is TD-7908.

## Not decided here

Expiry, export and erase of the files (ISS-305, ISS-304); a limit on decoded pixels before a shrink; a rate limit per member; a permission action for the route (membership alone is recommended, since a picture only becomes visible when its creator names it).
