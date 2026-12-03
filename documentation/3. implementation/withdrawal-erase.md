# Consent withdrawal erase

ISS-306, TD-7894. Route `POST /instances/{instanceID}/members/{member_id}/withdrawal`, code in `code/wakala-api/internal/withdrawal`, registered by `internal/api/http/withdrawal_routes.go` when `Deps.WithdrawalServices` is set.

## What a call does

1. Finds the caller's guardian-kind delegation to the member that is accepted and unrevoked (the rule of [guardian-check](guardian-check.md)). No such delegation, or no such member: 404 `not found`, the same body for both, so a stranger learns nothing.
2. Erases in this order: the member's catalog records by holder (answering the photo file ids found in them), each photo file, the PIN row by member id, the member's actor.
3. Revokes the delegation with `revoked_by = consent-withdrawal`.

Any failed step answers 500 `the withdrawal did not finish, try again`, names no step, and stops. The delegation is still accepted, so the responsible adult calls again. The actor erase answering "no such actor" counts as done, so a call that died between the actor erase and the revoke finishes on retry.

A second call after success finds the revoked delegation carrying the note and answers 200 `already done`, touching nothing. A stranger after success still gets the 404.

## Wiring

The package takes four small interfaces: `Directory` (the actor manager), `Records`, `Photos`, `Pins`. `ServicesFor` resolves them per instance.

- Directory: `ListDelegationsOfKind`, `EraseActor`, `RevokeDelegation` of actor v0.2.0 (local tag, worktree `.actor-iss306`).
- Records: catalog `EraseRecordsOfHolder`, v0.2.0 on branch `iss-303-holder-records`. Needs an adapter returning the file ids.
- Photos: files backend `DeleteFile`, v0.1.0 (worktree `.files-iss305`). The adapter answers nil for a file that is already gone.
- Pins: `memberpin.Store.DeleteForMember`, commit 57ae11ea on `worktree-agent-a87c19738bc722721`.

On branch `iss-313-integration` the three adapters are real (`withdrawal/adapters.go`, composed by `apihttp.NewWithdrawalServices`, which `cmd/server` puts in `Deps.WithdrawalServices`): `CatalogRecords` erases by holder on the forms-records mount and answers the file ids at the photo paths of `agencies.HolderWiringOf` (no paths when the file settings are not set), `StoredPhotos` deletes a file and counts one already gone as done, and the PIN store is `memberpin.Store`. A failure to build the services for an instance answers 404 like an unknown member. The unit tests of the package still use the real actor manager on sqlite and fakes for the other three; the mux test in `internal/api/http/holder_routes_mux_test.go` runs the real adapters.

## Known gap

The photo file ids exist only in the catalog erase answer. If that step succeeds and a photo delete then fails, the retry finds no records and the remaining photos are orphaned. Closing it needs the erase to leave the ids somewhere a retry can read them, or the photo delete to come first; the issue fixed the order, so it is left for the owner.
