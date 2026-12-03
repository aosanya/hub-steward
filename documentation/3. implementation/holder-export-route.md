# Holder export route

`code/wakala-api/internal/holderexport` serves `GET /holders/{holder_id}/export` (the `Route` constant) as designed in [holder-records-export.md](../2.%20design/holder-records-export.md) (ISS-304, TD-7883). Decisions: D-81, D-97, D-101.

| Step | What the code does |
| --- | --- |
| 1 | No caller from `Deps.Identify` answers 401. |
| 2 | `guardianship.IsGuardian` decides. A caller who is not the guardian and a holder who does not exist both answer 404 `not found`, before any record is read. |
| 3 | `until` must be `YYYY-MM-DD`, else 400. A zero `LargestPhotosBytes` answers 503. |
| 4 | One export per holder per interval: `Config.MinutesBetween`, 60 when zero. A refused call answers 429 with the time the next is allowed in the body and `Retry-After`. |
| 5 | The records of the holder are read, those landed after `until` dropped (a record's `landed.at`, else its created time). Photo ids come from the doc paths in `Config.PhotoPaths`. A record with `files_removed_at` set lists its photos as `removed`. Others are looked up; a lookup that fails is `unavailable`. |
| 6 | Photo sizes over `Config.LargestPhotosBytes` answer 413 and say that `until` exports older work first. A refused call does not use up the interval. |
| 7 | A zip streams: `records.json` (kind to list), `photos/<file id>.<ext>`, then `manifest.json` last, so a photo whose bytes fail to open mid-stream is still listed as `unavailable`. |
| 8 | One audit entry: action `holder.export`, subject `records=N photos=M bytes=B`. It holds no holder id and no content. |

Wiring: `CatalogRecords` asks the catalog's `ListRecordsOfHolder` once per subject named in `Subjects`, because the catalog lists by subject (the across-kinds list, P8 of the design page, is not built). `FilePhotos` reads the current version through the files backend's `GetFile`, `ListVersions` and a byte store.

Not done: the route is not mounted in `internal/api/http`, the settings keys are not read from the agency settings importer (TD-7888), and the interval check is in memory, so it resets on restart and is per process. It is the place to swap for a read of the audit log.

go.mod needs catalog v0.2.0 and files v0.1.0, both local tags; the hub builds only with a go.work pointing at the sibling worktrees.
