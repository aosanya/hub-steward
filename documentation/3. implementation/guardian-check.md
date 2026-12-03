# Guardian check

`code/wakala-api/internal/guardianship` holds one function, `IsGuardian(ctx, lister, callerID, childID, now)`. It answers yes for one case only: a delegation of the guardian kind whose delegate is the caller and whose subject is the child, and whose `StateAt(now)` reads accepted. Pending, revoked and lapsed all answer no.

- A stranger, a mentor with no delegation, a revoked guardian, a delegation the wrong way round and a delegation of another kind answer no.
- An unknown child and a caller who is not their guardian get the same answer, no, with no error.
- The kind is the constant `GuardianKind`. The agency settings can replace it later the way `internal/agencies/agency_limits.go` on branch iss-305-agency-settings names its settings: a key and a default, with the constant as the default.
- It reads the delegation by `ListDelegationsOfKind` and the state by `StateAt`, never by `ActsFor`, which still says yes for a pending delegation.
- It needs `mwanachama-backend-actor` v0.2.0.

Decisions: D-73 (who reads a child's records), D-88 (the guardian is an actor delegation), D-91 (consent outside the app, so an accepted link is not a gate on records starting).

Where it is called: no route on dev reads a child's records for someone other than the child. The marks read on branch worktree-agent-a020877f1d4f16186 (`readWorkToMark` and the marks added to a send, in `send_marks_routes.go`) is the first one; its rule lets the member and the mentors read. The guardian is added there as a read-only third relation: `IsGuardian(ctx, k.directory, k.caller, work.MemberID, time.Now())` beside `k.mentors`, never in `putMarks`. The export route of ISS-304 and the erase of TD-7894 call it the same way.

On branch `iss-313-integration` the marks read calls it in `send_marks_access.go` (`mayRead`), and the export and withdrawal routes are mounted.

## Answering for someone else (checked in ISS-313)

The forms `answeringAs` argument (query `as` of `forms.answer.submit`) is the group the caller answers as, and the forms module checks that the form was aimed at that group and that the caller belongs to it. The member is always the caller there, so no one answers for a child through it and no guardian check applies. The only path that answers for another person is `forms.submission.file` (`FileSubmission`, a clerk files for the named member), which is gated by the action permission, not by a guardian check, and no resident role holds it. That path is unchanged. A guardian sends work for their own child through the three routes of ISS-312 ([guardian-send-work](../2.%20design/guardian-send-work.md)), which check `IsGuardian` before filing.
