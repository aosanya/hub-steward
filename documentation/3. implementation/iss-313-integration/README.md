# ISS-313 integration branch

Branch `iss-313-integration`, cut from `dev` at 020cbdaa, in worktree `.claude/worktrees/iss-313-integration`. Nothing here is pushed or merged to `dev`.

## Branches joined

Merged in this order. A branch that an earlier one already carried merged as a no-op for those commits.

| Branch | Head | Piece | Conflict and decision |
|---|---|---|---|
| iss-305-agency-settings | 6cfe3a48 | agency file `settings` block, import writes it | none |
| iss-305-photo-store | 5195a959 | files mount, 5 MiB shrink | technical-spec README row list: kept both rows |
| iss-303-hub-writer | e9ce0a4f | catalog records keyed by holder and scope | none |
| iss-308-holder-from-session | 91c2b4e3 | holder is the signed-in member | none |
| iss-305-expiry | 2a4607af | sweep step deleting due photos | technical-spec README row list: kept both rows |
| iss-305-tally | 775baf4f | tally and window trim | technical-spec README row list: kept both rows |
| iss-306-guardian-check | fcb87487 | `guardianship.IsGuardian` | none |
| iss-306-withdrawal-erase | 586cf1d8 | withdrawal erase package and route | none |
| iss-304-export-route | 6b93ab6b | holder export route | `code/wakala-api/go.mod`: catalog v0.2.0 against v0.3.0, kept v0.3.0 (it includes v0.2.0) |
| iss-310-picture-route | 073aecd4 | picture upload and naming routes | technical-spec README row list: kept both rows |
| worktree-agent-a87c19738bc722721 | 57ae11ea | HUB29 member PIN sign-in | none |
| worktree-agent-a020877f1d4f16186 | 971eaf17 | HUB34 marks on work | none |
| iss-304-warning | 2b994933 | export warning, carries expiry and guardian check | none |
| iss-310-mark-picture | 101d8729 | marks writer with the picture route | none |
| iss-314-done-marking | 2f05c4b6, then 00224643 | mark picture ids, done-marking, marks read route | `send_marks_routes.go`: kept the branch's `workOf` by send and member, kept `mayRead` (guardian) on the read of work to mark, and added `marksShownToReader` so a guardian sees no marks there until done-marking (D-104). `work-marks.md`: both statements merged into one |
| iss-315-picture-read | a36970c3 | picture read by member, guardian and mentor | none |
| iss-315-export-stamp | 91e29333 | photo warning sweep, `exported_at` stamp | none; the mounted route got the catalog as `Deps.Writer` |
| iss-317-golden-tools | cd1fd63d | three actor tools in the MCP goldens | `mcp_roster_pin_test.go`: kept this branch's counts, which already include them and the five catalog record tools; the goldens needed no regeneration after all joins |
| iss-312-parent-send-work | 054a56c8 | guardian lists children and pages and sends work | none; wired here, see below |

Pending: none.

## Wired on top of the merges (TD-7920)

- Export route `GET /instances/{instanceID}/holders/{holder_id}/export` mounted; picture routes were already in the router from `iss-310-picture-route`; the withdrawal route is in the router and `cmd/server` now sets `Deps.WithdrawalServices` with real adapters.
- Importer settings: `export_minutes_between` and the four `file_expiry.*` keys, the last four as text.
- Marks read route calls `guardianship.IsGuardian` beside the mentor check.
- Forms answer-on-behalf: `answeringAs` is a group, not a person, see `guardian-check.md`.
- Guardian send routes of ISS-312: registered whenever there is a registry, with the instance photo store naming the pictures (`internal/api/http/guardian_pictures.go`); `Deps.GuardianPictures` is gone.

## Build

`code/wakala-api/go.mod` requires the published tags: catalog v0.3.0, files v0.1.0 (7b953ef), actor v0.2.0, forms v0.2.0, shared v0.3.1. No `go.work` and no replace: `GOWORK=off go build ./...` and `go vet ./...` pass, and the five checksums match a direct download from GitHub.
