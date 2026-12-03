# The photo store and the shrink to 5 MiB

Design for ISS-305 (TD-7896), decisions D-69, D-83, D-87 and D-98 of the penpapertablet backlog. Built, with one gap named at the end.

## What was built

| Part | Where | What it does |
|---|---|---|
| The files mount | `internal/agencies/files_mount.go`, `Registry.FileManager`, mount name `files` (`MountFiles`) | One files backend per agency, its tables named from the agency's table slug. The bytes go through the backend's database byte store, the object with the `stored_bytes` role, in its own table. |
| The shrink | `internal/photostore/shrink.go`, `resize.go`, `exif.go` | A photo over `MaxBytes` is re-encoded as a JPEG and scaled down until it fits. |
| The store | `internal/photostore/store.go` | `Save` shrinks, makes the file record in one folder, adds the version, and returns the file id. `Attach` does it for several photos and puts the ids into a forms answer. |

`MaxBytes` is the files backend's own `MaxStoredBytes`, 5 MiB (5242880 bytes), so the hub and the byte store never disagree about the cap.

## The rules

| Rule | Why |
|---|---|
| A photo at or under the cap is stored as it came | Nothing is changed that does not need to be |
| A photo over the cap is shrunk and stored, never refused and never judged | D-69 and D-87: the cap is a file size, not a quality test |
| The shrink uses the standard library only (`image`, `image/jpeg`, `image/png`, `image/gif`, `image/draw`) | No new dependency. The scaling is an average over the source pixels that fall in each new pixel |
| A transparent picture is laid on white before it becomes a JPEG | A JPEG has no transparency |
| An over-cap file that cannot be read as a picture (a webp, a document) is answered with `ErrCannotShrink` | The standard library cannot read it. This is a file fault, as D-69 allows, and nothing is stored |
| The Exif segment of a JPEG is carried into the shrunk copy | When the agency requires time and place, the files backend reads them from the stored photo. A plain re-encode would drop them and the photo would be refused. Without the requirement the files backend strips the segment itself |
| A failed upload deletes the empty file record it made, and an answer with one bad photo deletes the files of the others | No orphan file stays behind |
| The bytes are never in a catalog record or in an answer | The answer carries only `file_ids`; the forms backend never reads a file |

## What the forms backend does with a photo today

The forms backend takes `file_ids` as opaque strings (`photo` and `file` answer types, F86). It never receives bytes and cannot: it does not import the files backend. So the photo is uploaded first through the files backend, and the answer is sent afterwards with the ids. `Attach` is that first step.

## The gap

No hub route takes an uploaded photo yet. The hub has no file upload route at all, and `captured_file_ids` (the files the files backend verified as taken now with time and place, which the forms backend says the host must fill) is not set by anything. A route that reads a request body, calls `Attach` and returns the ids, with its permission, is a todo of its own.
