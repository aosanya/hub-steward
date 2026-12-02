# Tutors added by email (HUB31)

Board penpapertablet, instance 6b5149a7-da75-4493-a5a0-2ffe550cdae7. The admin app needs `TutorApi.tutors()` returning (id, name, learnerCount) and `TutorApi.addTutor(email)`. The hub adds a tutor by email, the tutor holds a tutor seat in the group once they accept, and the hub lists a group's tutors. The tutor-to-learner link is ISS-47 and is not part of this page.

## What exists today

Sending (hub, `code/wakala-api/internal/api/http/member_invite_batch.go`):

- `handleBatch` (line 27) takes rows of first name, last name, email and group code. It checks the rows (line 62), creates or finds the account for each ready email through `accountFor` (line 84, defined line 143), names the member (line 90), then calls `um.SendInvitationBatch` (line 99) and sends the magic-link mail paced (line 105, `sendPaced` line 167). Mail composition is in `invitation_mail.go` (`deliver` line 25, `describe` line 34).
- Allowed callers: instance owner, agent, or a resident who holds the batch action (line 30); a non-owner must lead every group in the list (line 68, `leadsEveryGroupIn` line 127).

Accepting (sibling `mwanachama-backend-actor` v0.1.0, imported by the hub, no hub wrapper):

- `POST /invitations/{invitation_id}/accept` is mounted straight from `actor.operations.json:1400` onto `AcceptInvitation` (`invitation_impl.go:186`).
- `answerInvitation` (`invitation_impl.go:194`) refuses an outsider (line 207), a lapsed or answered invitation, then in one transaction marks the invitation accepted and calls `register` (line 227) and `settlePendingJoinRequest` (line 230). It grants no seat.
- `models.GroupInvitation` (`models/invitation.go:9`) has no field for a seat kind, so the accept step cannot be told which seat to grant.

Seats (sibling): `GrantRole` (`role_assignment_impl.go:16`) gives a seat of a role kind in a group; `ListRoleHolders` (`role_holder_impl.go:11`) lists holders of one kind across all groups with display name.

Answer to "can accept also grant a seat": not today, and not from the hub alone. The accept route and its transaction live in the sibling repo and carry no seat kind. Two ways exist and both are decisions for the owner (see Q5).

## Why nothing is built

The issue does not say which seat kind is the tutor seat, who may add a tutor, or what a pending tutor looks like, and the seat grant on accept needs either a sibling change or a hub-owned accept route. No part is determined enough to build without inventing those answers.

## Open questions, with a recommended option

1. Which seat kind is the tutor seat? Options: a role kind named "Tutor" created per project group (recommended, lets `actor_list_role_holders` answer the list), an existing kind reused, or a seat defined by the agency. Needs the kind id or a lookup by name.
2. Who may add a tutor? Options: the group's leaders and the instance owner (recommended, same gate as the invitation batch), the owner only, or any member.
3. What if the address already has an account? Options: reuse the account, send the invitation to the existing actor, and grant the seat on accept (recommended, matches `accountFor`); refuse with a clear answer; or grant the seat at once with no invitation.
4. What does a pending tutor show in the list? Options: listed with state "invited" and the email as name until accepted (recommended, the admin sees whom they added); not listed until accepted; or listed only in a separate pending list.
5. How does the seat get granted on accept? Options: the hub owns a tutor accept route that calls `AcceptInvitation` and then `GrantRole` for the recorded seat kind (recommended, no sibling change, needs a small hub table of pending tutor invitations: invitation id, kind id); or the actor repo gains a seat kind on the invitation (cleaner, sibling change and a tag); or the admin grants the seat by hand after acceptance (simplest, loses "once they accept").
6. learnerCount: open until ISS-47. Recommended: the list answers `learner_count: 0` and the app shows it only once ISS-47 lands, or the field is left out until then.
7. Does the tutor list cover one group or the whole instance? Recommended: one group, named by `group_id`, as the admin app is per learning group.

## Proposed routes

All under `/instances/{instanceID}`, hub-owned in `wakala-api`.

| Method and path | Body | Answer |
| --- | --- | --- |
| `POST /groups/{groupID}/tutors` | `{"email": "..."}` | 202 `{"id": invitationID, "email": "...", "state": "invited"}`; 403 when not allowed; 409 when the address already holds a tutor seat |
| `GET /groups/{groupID}/tutors` | none | 200 `{"tutors": [{"id": actorID or invitationID, "name": "...", "state": "invited" or "active", "learner_count": 0}]}` |
| `POST /tutor-invitations/{invitationID}/accept` | none | 200 `{"id": actorID, "state": "active"}`; calls `AcceptInvitation` then `GrantRole`, in that order, answering 409 when the seat is already held |

`addTutor` builds one batch row (group code of the group, email as given, names empty until the person names themselves) and reuses the check, account, send and mail path of `handleBatch`, then records the seat kind against the invitation. The list reads `ListRoleHolders` for the tutor kind filtered to the group, plus the recorded pending invitations.

## Test plan once the questions are answered

Red first on the memory backend: add a tutor, accept, assert the actor holds the tutor seat in the group and appears in the list; a second add of the same address answers 409; a caller who leads another group is refused.
