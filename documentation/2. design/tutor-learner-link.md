# Tutor-learner link (ISS-47, backlog penpapertablet)

Asked: TutorLearnersApi.learners (which learners one tutor helps), save, remove, and the reverse read (for one learner, which tutors help). Same kind of link as the guardian-child link (`guardian-child-link.md`, HUB30) with a second kind. Read-only source: penpapertablet `documentation/2. design/gaps/tutor-assignment.md`.

Done when the admin app can read for one tutor which learners they help and for one learner which tutors help.

Nothing was built. The issue states only the two reads and save and remove; where the link lives is open, and every home for it needs either a sibling-repo change or a decision the owner has not made.

## What exists today

Actor module (`mwanachama-backend-actor` v0.1.0, `code/wakala-api/go.mod:6`):

| Need | Operation | Where |
|---|---|---|
| Seat a tutor in a class group | `GrantRole` | `role_assignment_impl.go:16`; a seat is on a group, never on one actor |
| Register a learner | `AssignGroup`, `ListActorsForGroup` | `registration_impl.go:34`, `registration_impl.go:117`; ties an actor to a group only |
| List holders of a role kind | `ListRoleHolders` | `role_holder_impl.go:11` |
| List members of a group | `ListGroupMembers` | `group_members_impl.go:11` |
| End a seat when someone leaves | `EndRoleOnDeparture` | `role_assignment_impl.go:100` |
| Outsider seat | `RoleKind.Outsider`, `ErrOutsiderRole` | `errors.go:98`, `invitation_impl.go:50`; an outsider cannot join or be invited, still a seat in a group |

Hub (`code/wakala-api`): a search of `internal` and `cmd` for tutor, guardian and outsider finds nothing. No hub code relates one actor to another, and none narrows what a seated person sees in a list or read to a chosen subset of the group. The only scoping is by group (seat or registration).

So today a tutor seated in a class group sees every learner of the group, and no tool answers "which learners does this tutor help".

## Where the link can live

| Option | Needs | Fit |
|---|---|---|
| A. A group per tutor-learner pair or per tutor (the tutor leads, learners registered) | no sibling change | Reads work with `ListActorsForGroup` and `ListGroupsForActor`. Group sprawl; a learner in two tutors' groups mixes pedagogy groups with link groups. |
| B. A link table in wakala-api (tutor actor id, learner actor id, kind) | a hub migration and a hand-kept SQL mirror | Simplest reads and writes; the hub would own an actor relation that belongs with the actor module. |
| C. A relation in the actor module shared with the guardian link (`kind` = guardian or tutor) | a sibling-repo change | Cleanest: one link, two kinds, as the issue says. Cannot be done from this worktree. |

## Open questions for the owner

1. Where does the link live? Recommended: C, one actor-module relation with a kind, built once for HUB30 and ISS-47; B as the interim if the actor module cannot move now. A is not recommended.
2. Does a tutor see only linked learners in lists and reads, or only is the link a label the admin app filters on? Recommended: the hub enforces it, because an app-side filter leaves the other learners readable through the same API.
3. Who may create and remove a link? Recommended: the holders of the admin seat of the class group (the group leader), never the tutor and never the learner.
4. What happens when a learner leaves the group, or a tutor's seat ends? Recommended: the link ends with it, kept as ended history rather than deleted, so the reads show only live links.
5. May a tutor be linked to a learner who is not in a group the tutor is seated in? Recommended: no; both must share a group, and save answers a refusal otherwise.
6. May one learner have several tutors and one tutor several learners? Recommended: yes, the reverse read implies it.
7. Is a link by guardian approval needed as in HUB30? Recommended: no; the group leader decides, and a learner's guardian is told, not asked.

## Proposed routes (after answers, option B or C)

| Path | Body | Answer |
|---|---|---|
| `GET /instances/{instanceID}/tutors/{tutorId}/learners` | none | learners the tutor helps: `[{learnerId, name}]` |
| `GET /instances/{instanceID}/learners/{learnerId}/tutors` | none | tutors who help the learner: `[{tutorId, name}]` |
| `PUT /instances/{instanceID}/tutors/{tutorId}/learners/{learnerId}` | none | `{status: linked}`, or 409 `{status: notInSameGroup}`, or 404 `{status: notFound}` |
| `DELETE /instances/{instanceID}/tutors/{tutorId}/learners/{learnerId}` | none | `{status: removed}`; removing an absent link answers 404 |

The path holds both ids, so save is idempotent and the two reads are the same relation read from either end.

Test plan once built: a red test per answer (both reads show a saved link, a link between actors with no shared group is refused, removing it empties both reads, a learner leaving the group ends the link, a tutor linked to one learner does not read another), run with go test on the memory backend.
