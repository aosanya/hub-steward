# A guardian sends work in for their child

Design for ISS-312 (TD-7916, built in TD-7917), decision D-100. The app side is `documentation/2. design/parent-send-work.md` in the penpapertablet repo. Every statement below was read in code on 2026-12-03 unless it carries the words not verified.

## How filing for another person is gated today

Read in `mwanachama-backend-forms` (master working tree, which the hub requires at v0.1.0; not compared with that tag) and in this repo at the commit this branch is cut from.

- The operation is `file_submission`, `POST /forms/{form_id}/submissions/{member_id}/answers`, action `forms.submission.file`, tool `forms_submission_file` (the tool name is read from the hub's own tests, `forms_submission_file_mcp_test.go`; that the tool is generated from the same operation is not verified). It calls `FileSubmission(formID, memberID, answeringAs, language, periodKey, channel, recordRowID, filedBy, answers)`. `filedBy` is the caller from the session, and a blank one is refused.
- It runs the same checks as a person answering, for the named person: the instrument must be open and inside its window, the person must be reached by a group the instrument was sent to (`refuseUnreachedPerson`), every required prompt must be answered, and the consent gate is asked about the named person, not about the filer. The send is stamped with the channel (`paper` or `field`, anything else refused) and with the filer as its collector.
- `answeringAs` is not a person. It is the group the send is made as (`answeringAs` in `target_impl.go` checks the form was sent to that group and that the member belongs to it). Nothing in `SubmitAnswers*` lets one account answer for another; the only operation that names another person is `file_submission`.
- The gate on the hub is by action name only. `dispatch.Authorizer` is `func(ctx, action string) error`, and `instanceFormsMount(role)` builds it. A resident is refused, because `forms.submission.file` is not in `residentFormsActions`, and `resident_file_for_another_test.go` holds that. An agent is refused unless one of the agent's roles carries `forms.submission.file` in its permissions (`agentPermissioned`), and the action is not in `seatedMayActions`. The owner of the instance passes (the filing desk test files as `test-owner`).
- Nothing relates the filer to the person. Whoever may file may file for any person the form reaches. The guardian check of ISS-306 (`internal/guardianship`, `IsGuardian`) is called by no route on this branch.
- The forms backend leaves `file_ids` and `captured_file_ids` of an answer to the host. The picture route of ISS-310 (`documentation/2. design/technical-spec/picture-route.md`, branch iss-310-picture-route) names them only for the file's creator, and says the forms backend's own submit route still trusts the ids it is sent. That the forms backend does not check the creator was read in that page, not in the forms code: not verified.

## Can a guardian use it for their own child, and for no other

No, not as it stands.

- A guardian who is a resident cannot file at all.
- A guardian given the action through a role could file for any person the form reaches, which includes every other child on the form. The delegation is not read.
- The delegation of ISS-306 is read by `IsGuardian` only. It answers yes for an accepted, unrevoked, unlapsed delegation of the guardian kind from the caller to the child.
- Which instance role a guardian's account holds is not verified.

## What is missing

1. A gate that reads the relation: the caller is the child's guardian (`IsGuardian`), and for no other child.
2. A route the guardian may call without holding the filing action, because holding that action would reach every child. The route answers for the person's own children only.
3. A read of the person's children, so the app can offer them, and a read of the pages that wait for one child, so the app can offer the page. `ListReachingPerson` already answers the second by the same rule that decides who may answer.
4. A check that the picture ids in the work were made by the guardian who sends them (`photostore.Named`, ISS-310), because the child did not make them.

## The routes to build

All under `/instances/{instanceID}`, for a signed-in member of the instance. A person who is not a member gets the same 404 as on every instance route.

| Route | Answer |
| --- | --- |
| `GET /children` | `{"items": [{"child_id", "name"}]}`, one per accepted, unrevoked, unlapsed guardian delegation of the caller |
| `GET /children/{child_id}/forms` | `{"items": [{"form_id", "title", "photo_question_id"}]}`, the published instruments that reach the child and hold a photo or file question; an instrument with none is left out, because there is nothing to send for it |
| `POST /children/{child_id}/forms/{form_id}/work` | The kept answers, as `file_submission` answers. Body `{"answers": [{"question_id", "file_ids"}]}` |

Rules of the send:

- The caller must be the child's guardian by `IsGuardian`. A stranger, a teacher or mentor with no delegation, a revoked or pending guardian and a child that does not exist all get the answer for a missing child, 404, with the same body.
- The picture ids named in the answers must be ones the caller made. Any other id is refused as a missing child is, and nothing is written. The ids the files backend marks as captured are copied into `captured_file_ids` by the hub, never taken from the body.
- The send is made with `FileSubmission`: member is the child, channel is `paper`, filer is the caller, so the send carries the guardian as its collector. Filing again for the same child edits the send already kept, as `file_submission` does.
- The generic `file_submission` route and its gate are not changed. The guardian route does not widen them.

## Where it lives

`internal/guardianship`: `Desk` with the children read, the pages read and the send, with the filer, the lister of delegations, the names of actors, the namer of pictures and the lister of pages as small interfaces, so a test needs no database. `internal/api/http/guardian_send_routes.go` mounts the three routes and maps the errors (a refused caller, a missing child and another member's picture are all 404 with one body).

The routes are registered only when `Deps.GuardianPictures` is set. Nothing sets it on this branch: the namer is `photostore.Store.Name` of ISS-310, which is not merged, and its result type differs from `guardianship.Named`, so the wiring is one small adapter that also turns `photostore.ErrNotYours` into `guardianship.ErrPictureNotMine`. It is left to the issue that merges ISS-310, so this branch builds without that branch and no route is exposed that cannot name pictures safely.

## Not decided here

- Whether a send for a child is refused when the child's own account turned taking photos off (D-65): D-100 says no setting lets the child take photos, so the parent path is not gated by it.
- Q-155 and Q-156 (the app's entry point and the first screen) do not change these routes.
