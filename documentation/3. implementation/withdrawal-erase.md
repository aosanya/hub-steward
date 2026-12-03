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

## Keeping the file ids an erase names (ISS-325, TD-7946)

### What happens today, step by step

All in `code/wakala-api/internal/withdrawal`.

1. `Handler.ServeHTTP` (`handler.go`) resolves the services of the instance and calls `Eraser.Withdraw` (`erase.go`).
2. `Eraser.responsibility` finds the accepted guardian-kind delegation. `Withdraw` then calls `eraseEverything`, which calls `erasePhotosThenRecords`.
3. `erasePhotosThenRecords` calls `Records.PhotoIDsOfHolder`. The adapter `CatalogRecords.PhotoIDsOfHolder` (`adapters.go`) lists the holder's records one subject at a time, only for the subjects of `agencies.HolderWiringOf`, and reads the ids at the wiring's photo paths. These ids are `held`.
4. `deletePhotos` deletes every `held` id through `Photos.DeleteFile` (`StoredPhotos`, which counts an already-gone file as done). A failure stops the call with `StepError{delete photo}`, the records are untouched, and a retry reads the same `held` ids again.
5. `Records.EraseRecordsOfHolder` (`CatalogRecords.EraseRecordsOfHolder`) calls the catalog's `EraseRecordsOfHolder(holderID, photoPaths...)` (`record_erase.go` of catalog v0.3.0). That call deletes every record of the holder under every subject and scope in one transaction, repeating until none is left, and answers `ErasedRecords{Count, FileIDs}`. The rows are gone when it returns.
6. `erasePhotosThenRecords` removes from the answer the ids already in `held` (the `unseen` list) and calls `deletePhotos` on the rest.
7. The PIN row, the actor and the delegation follow.

### The loss

The `unseen` ids exist in exactly one place: the answer of step 5, held in memory. They name a file of another subject than the wiring lists, or a record written between steps 3 and 5. If step 6 fails, or the process stops between steps 5 and 6, the call answers 500 and the responsible adult retries. On the retry step 3 finds no records, step 5 answers `count 0` and an empty list, and the delegation is revoked at the end of a later successful call. Nothing anywhere remembers those file ids, so the files stay in the file store with no record pointing at them and nothing can find them again. Steps 3 and 4 protect only the ids a listing could see.

### Options

Each option has to give the host the unseen ids again on a retry, until the host confirms the delete.

**A. List the holder's file ids across every subject before the erase.**
- Catalog change: a new read, `ListFileIDsOfHolder(holderID, filePaths...)`, that scans the holder's records under every subject and scope and answers the ids at the given paths, the way the erase reads them. A new operation in `catalog.operations.json` next to `erase_records_of_holder`, a manager method, and tests.
- Host change: `PhotoIDsOfHolder` calls it instead of listing per subject; `HolderWiringOf` no longer needs the subject list for this.
- Closes: ids in another subject. Does not close: a record written between the read and the erase, whose id appears only in the erase answer. The window is small, the gap remains.

**B. Keep the ids in the catalog until the host confirms their delete.**
- Catalog change: `EraseRecordsOfHolder`, inside its existing transaction, also inserts every file id it found into a new table, one row per holder and file id. Two new calls: `ListErasedFileIDsOfHolder(holderID)` answers the ids still waiting, and `ForgetErasedFileIDs(holderID, fileIDs...)` deletes the rows of ids the host has deleted. The table is a new declared role in `catalog.blueprint.json`, the two calls are new operations in `catalog.operations.json`, and the existing erase answer keeps its shape. A repeat erase of a holder with no records still answers `count 0` and leaves the waiting rows alone. A domain that keeps no records answers `ErrRecordsNotKept` for the new calls too.
- Host change: before step 3 the host reads the waiting ids and deletes them, forgetting each after its delete. After step 5 it deletes the erase answer's ids the same way. A call that dies anywhere after the transaction commits finds the ids on the retry.
- Closes: every case, including a record written during the erase, and a process stop between steps 5 and 6. The row and the ids commit together or not at all.
- Cost: for the time between the erase and the confirmed delete the catalog holds the holder id and opaque file ids, no document and no values. A holder whose responsible adult never retries leaves rows; the list call lets a later sweep finish them.

**C. Keep the erased records until the host confirms.**
- Catalog change: the erase marks the records and keeps their documents, and a second call removes them after the delete.
- Closes the gap, but keeps the withdrawn member's documents after the withdrawal was accepted. Rejected: a withdrawal must remove the data, not park it.

**D. The host writes the ids to its own table after the erase answer.**
- No catalog change: a table in the wakala-api database, written between steps 5 and 6.
- Closes: a failed delete in step 6. Does not close a process stop between the erase commit and the table write, and the ids sit in a second place the catalog does not know. It is a second store of the same fact, in a different transaction than the erase.

### Recommendation

Option B. It is the only one where the ids and the record deletion commit in one transaction, so no ordering of host steps can lose an id, and it adds nothing the catalog cannot read from what it already deletes. A is not enough alone, D leaves a crash window, C keeps what the withdrawal must remove.

Sibling tag needed: `mwanachama-backend-catalog` v0.4.0, the next tag after v0.3.0, with the table, the changed erase and the two new calls. The owner pushes the tag. Until then `code/wakala-api/go.mod` stays on v0.3.0 and the withdrawal code does not change. After it, wakala-api bumps the require line, `Records` gains the two calls, and `erasePhotosThenRecords` deletes the waiting ids first and the answer's ids last, forgetting each id after its delete. The existing tests of `erase_test.go` keep their meaning; new ones fail the delete of an `unseen` id, retry, and expect the file gone.
