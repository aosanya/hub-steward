# Consent withdrawal erase

ISS-306, TD-7894. Route `POST /instances/{instanceID}/members/{member_id}/withdrawal`, code in `code/wakala-api/internal/withdrawal`, registered by `internal/api/http/withdrawal_routes.go` when `Deps.WithdrawalServices` is set.

## What a call does

1. Finds the caller's guardian-kind delegation to the member that is accepted and unrevoked (the rule of [guardian-check](guardian-check.md)). No such delegation, or no such member: 404 `not found`, the same body for both, so a stranger learns nothing.
2. Erases in this order: the photo files named in the member's records, the member's catalog records by holder, any photo file named only in the erase answer, the PIN row by member id, the member's actor. The photos go before the records because the records are what names them: after a failed photo delete they are still there, and the retry reads the same ids again.
3. Revokes the delegation with `revoked_by = consent-withdrawal`.

Any failed step answers 500 `the withdrawal did not finish, try again`, names no step, and stops. The delegation is still accepted, so the responsible adult calls again. The actor erase answering "no such actor" counts as done, so a call that died between the actor erase and the revoke finishes on retry.

A second call after success finds the revoked delegation carrying the note and answers 200 `already done`, touching nothing. A stranger after success still gets the 404.

## Wiring

The package takes four small interfaces: `Directory` (the actor manager), `Records`, `Photos`, `Pins`. `ServicesFor` resolves them per instance.

- Directory: `ListDelegationsOfKind`, `EraseActor`, `RevokeDelegation` of actor v0.2.0.
- Records: catalog `ListRecordsOfHolder` and `EraseRecordsOfHolder`, v0.3.0.
- Photos: files backend `DeleteFile`, v0.1.0. The adapter answers nil for a file that is already gone.
- Pins: `memberpin.Store.DeleteForMember`.

On branch `iss-313-integration` the three adapters are real (`withdrawal/adapters.go`, composed by `apihttp.NewWithdrawalServices`, which `cmd/server` puts in `Deps.WithdrawalServices`): `CatalogRecords` lists and erases by holder on the forms-records mount and answers the file ids at the photo paths of `agencies.HolderWiringOf`, listing the subjects of the same wiring (no subjects and no paths when the file settings are not set), `StoredPhotos` deletes a file and counts one already gone as done, and the PIN store is `memberpin.Store`. A failure to build the services for an instance answers 404 like an unknown member. The unit tests of the package still use the real actor manager on sqlite and fakes for the other three; the mux test in `internal/api/http/holder_routes_mux_test.go` runs the real adapters.

## Known gap

The catalog lists a holder's records one subject at a time, so only the subjects of the wiring are read before the erase. A file id that appears only in the erase answer (a record in another subject carrying a value at a photo path, or a record that lands between the listing and the erase) is deleted right after the erase, but if that delete fails the retry cannot learn the id again. Closing it needs the catalog to list or keep those ids.
