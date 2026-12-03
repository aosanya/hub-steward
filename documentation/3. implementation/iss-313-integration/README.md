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

Pending: none. Every branch in the issue existed when this was joined.

## Wired on top of the merges (TD-7920)

- Export route `GET /instances/{instanceID}/holders/{holder_id}/export` mounted; picture routes were already in the router from `iss-310-picture-route`; the withdrawal route is in the router and `cmd/server` now sets `Deps.WithdrawalServices` with real adapters.
- Importer settings: `export_minutes_between` and the four `file_expiry.*` keys, the last four as text.
- Marks read route calls `guardianship.IsGuardian` beside the mentor check.
- Forms answer-on-behalf: not guardian-gated and no guardian path exists, see `guardian-check.md`.

## Build

`go.work` at the worktree root is not committed, excluded through `.git/info/exclude`. It uses `./code/wakala-api` and replaces catalog with `.catalog-iss305` (v0.3.0), files with `.files-iss305`, actor with `.actor-iss306` and forms with `.forms-iss307`, the sibling worktrees under `mwanachama/`. `go build ./...` and `go vet ./...` pass in `code/wakala-api`.
