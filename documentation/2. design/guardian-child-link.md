# Guardian-child link (HUB30, backlog penpapertablet)

Asked: LinkApi.link(childId, guardianAccount) answers linked, waitingForApproval or notFound. A second adult is linked to one child, the link waits until the adult already responsible approves it, and an unknown account answers notFound. Read-only source: penpapertablet `documentation/2. design/gaps/guardian-child-link.md` (Q-118).

Nothing was built: the issue leaves too much open to write a route that would not have to be redone. Findings, open questions and a proposed route list follow.

## What exists today

Actor module (`mwanachama-backend-actor` v0.1.0, as imported by `code/wakala-api/go.mod:6`):

| Need | Operation | Where |
|---|---|---|
| Seat an adult | `actor.role_assignment` grant: `GrantRole` | `role_assignment_impl.go:16`; the seat is on a group, never on one actor |
| Register a child | `actor_assign_group` | ties an actor to a group only |
| Invite by actor id or member code, exactly one of them | `InviteToGroup`, route `actor.invitation.create` | `invitation_impl.go:18-69`, `actor.operations.json:1247`; the inviter must lead the group (`mustLead`, line 42); an expiry already exists (`invitationExpiry`, default `invitationLifetime`, lines 29-36); the invitee accepts or declines (`actor.invitation.accept` and `decline`, operations lines 1404 and 1430), so the invitee decides, not a third adult |
| Ask to join and have a leader approve | `JoinGroup` then `ApproveJoinRequest` | `join_impl.go:65-102` (open group joins at once, otherwise a pending request), `join_impl.go:274`; routes `actor.join_request.approve` and `decline` (operations lines 1123 and 1149) |
| Unknown account | `GetActor` and `inviteeOf` return the actor-not-found error | `join_impl.go:84`, `invitation_impl.go:60` |

Hub (`code/wakala-api/internal/api/http`):

- `actor_routes.go:17-45` mounts every actor route under `/instances/{instanceID}/actor`; `approvals_apply.go:41` lists `actor_invite_to_group` among the approval-applied writes.
- `join_routes.go:23-29` and `member_invite.go:108-109` are the instance-level join (`POST /instances/{instanceID}/join`, `/join-requests/{userID}/approve|refuse`) and invitation routes. These join a person to the instance, not a child to a guardian.
- Nothing in the hub or the actor module relates one actor to another as guardian and child. A search for guardian and relationship in `internal` and `cmd` finds no such record.

## What fits without a sibling-repo change

A group per child. The child is registered in it, the responsible adult leads it, and the second adult asks to join (`JoinGroup` with the group in ask mode). The leader's approval is `ApproveJoinRequest`. A pending request is waitingForApproval, a registration is linked, an unknown account is notFound. The invitation path is not a fit, because the invitee, not the responsible adult, accepts. This needs a new composite route in wakala-api and a rule that every child has such a group, so it is not built until the questions below are answered.

## Open questions for the owner

1. What does responsible mean? Recommended: the holder of the guardian seat (Q-96, leads the family group) who is already linked to that child. The first adult linked to a child has nobody to approve them, so the family leader links the first one directly.
2. Does a pending link expire? Recommended: yes, with the actor module's existing invitation lifetime, so an unanswered request does not wait forever.
3. What may the linked guardian see? Recommended: the same as the first, limited to that one child, and nothing of siblings.
4. How is the guardian account named? Recommended: the member code, which `actor_invite_to_group` already accepts and which is not a personal address. An email would need a lookup the actor module does not offer. A screen name is not unique enough.
5. May the responsible adult remove a link, and may a guardian leave one? Recommended: both, which the issue does not state.

## Proposed routes (after answers)

| Path | Body | Answer |
|---|---|---|
| `POST /instances/{instanceID}/children/{childId}/guardian-links` | `{guardianAccount}` | `{status: linked}`, `{status: waitingForApproval, requestId}` or 404 `{status: notFound}` |
| `GET /instances/{instanceID}/children/{childId}/guardian-links` | none | links with status linked or waitingForApproval |
| `POST /instances/{instanceID}/guardian-links/{requestId}/approve` | none | `{status: linked}`; only the responsible adult |
| `POST /instances/{instanceID}/guardian-links/{requestId}/decline` | `{reason?}` | `{status: declined}` |

Test plan once built: a red test per answer (unknown code is notFound, a second adult waits, the responsible adult approves and the link reads linked, a third adult cannot approve), run with go test on the memory backend.
