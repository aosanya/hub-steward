# Who is a child's guardian: where the relation lives (D-73, D-74, D-81)

Status, 2026-12-02: a design page. Nothing is built, nothing was run. It answers one question for the hub: where does "this adult is responsible for this child" live, and how does a route find out in one cheap check whether the caller is that adult. Branch `guardian-relation-design`, cut from `dev` at 020cbdaa.

Read against the siblings as the hub imports them: mwanachama-backend-actor v0.1.0 (90dea6d), mwanachama-backend-custody v0.1.0 (986ed7b), mwanachama-backend-catalog v0.1.0 (96e6470); and, read-only through `git show`, the HUB29 commit 57ae11ea (member PIN sign-in), the HUB34 commit 971eaf17 (marks) and the earlier design pages of HUB30 (commit 4c8e6286, `guardian-child-link.md`) and ISS-47 (commit 45a42e40, `tutor-learner-link.md`).

## What the decisions ask of the relation

- D-73: a child's records are read by the child, the child's guardian, and the mentor of a group the child is seated in. Agency admins are not on the list. The mentor is already answered by a seat; the guardian is not answered by anything.
- D-74: when the guardian withdraws consent, everything of the child is deleted. So the relation must say who may withdraw for a child, and must still be there while the deletion runs.
- D-81: the guardian can export the child's records, and is told a week before a photo is deleted. So the relation must also answer the other way round: for one child, who are the guardians to tell.

Three questions therefore: is this caller a guardian of this child (every read, export, withdrawal), who are the guardians of this child (the warning), and which children is this adult a guardian of (the guardian's own list, a combined warning).

## What the hub knows today

| Fact | Where |
| --- | --- |
| Nothing relates one actor to another as guardian and child. A search of the hub and of the actor module finds no such object. | HUB30 page, ISS-47 page, rechecked here |
| A mentor is a holder of an active seat of a role kind with `leads_group`, in a group the child is registered in. | `IsGroupLeader`, actor `leader_impl.go:70`; HUB34 `errMarkRefused`, `send_marks.go:23` |
| The mentor check costs one read of the child's groups, then one `IsGroupLeader` per group. | HUB29 `responsibleFor` in `member_pin_routes.go` |
| HUB29 calls the mentor "the responsible adult" (owner, or a leading seat in a group the member is in). That is a mentor check. It cannot tell a teacher from a parent. | HUB29 `callerOwns`, `callerLeads` |
| A seat is on a group and never on one child. `GrantRole` never compares a kind's level with the group's level, and a group has no kind of its own (D-67), so a seat of any kind can be granted in any group. | actor `role_assignment_impl.go:16`; `group-leaders.md` "Not here" |
| Q-96: the guardian seat leads the family group (`leads_group` true, not an outsider seat). | answered question Q-96 |
| The hub never calls `ActsFor`, and no hub route uses a delegation. | grep of `code/wakala-api` |
| The hub already owns small tables for things no sibling holds: `member_pin` (HUB29, owner answer: a hub-owned table, not the auth backend) and the pending tutor seats (HUB31). | commits 57ae11ea, 0a9cd8c3 |

## Who consents for whom (custody)

- Agreeing and withdrawing are bound to the caller in the route table: "nobody agrees for someone else", "nobody withdraws for someone else". A guardian who calls withdraw withdraws their own consent, not the child's.
- The manager method that sits behind the route, `WithdrawConsent` (`custody_manager.go:82`), takes an actor id. A hub route that has already proved the caller is the child's guardian can call it with the child's id. Custody needs no change for that.
- Consent for a person with no sign-in exists: `RecordPaperConsent` (`consent_paper.go:16`) records that the named actor agreed, with the clerk (the caller), the date and the version read. A person whose standing agreement is for the version now in force gets that record back and nothing new is written. It has no field for "on whose behalf", and `recorded_by` is a clerk: a teacher who records a parent's paper consent is the clerk.
- Withdrawal tells every subscriber (`Subscribe`, `consent_gate.go`). The hub subscribes in `internal/agencies/consent_withdrawal.go`: it releases engage, forms and comm for the actor and, under the policy `keep_hidden`, hides their answers and messages. D-74 asks for deletion, so the hub adds an erase step on this same event. Nothing in the hub deletes today.

So custody answers "has the child's consent been given and taken back" and gives the hook for the deletion. It does not answer "who is the guardian". The relation has to come from somewhere else, and the guardian's consent must be written for the child through the paper path (with the guardian as the one recorded) or a hub route of the same kind.

## The options

Each option says what it is, what exists, what has to be built, and how it answers D-74, D-81 and the two cases (one guardian with several children; two guardians for one child).

### 1. A seat of a Guardian role kind in the group the child is in

What it is: Q-96 as written. The guardian holds a seat of a kind that leads the family group; the child is registered in that group.

Exists: role kinds, `GrantRole`, `ListRoleAssignmentsForActor` (`role_assignment_impl.go:123`), `ListGroupsForActor`, `IsGroupLeader`. Everything below is built.

To build: a Guardian kind in the agency, and a check that reads the child's groups and the caller's seats and intersects them (two reads, plus the kind).

Fault found: the seat is on the group, so it covers every child registered there. With D-67 a class and a family are the same kind of group and any adult can be seated in any group, so a class leader who grants a parent the Guardian seat in a class of 25 makes that parent the guardian of 25 children, able to export all and withdraw consent for all. Nothing in the actor module refuses it. The same holds in a family group with a child who is not the seated adult's (a cousin, a foster child).

D-74: the seat holder may withdraw for any child in the group. Export and warning: the recipients of a warning are the holders of the seat in the child's groups, which includes the class's Guardian seats if any. One guardian, several children: works (one seat per family group). Two guardians for one child: works (two seats), unless one is guardian of the group's other child and the other is not.

Verdict: cheap to start, wrong in scope. Rejected.

### 2. One group per child, with the guardians seated in it

What it is: the idea behind the HUB30 page. A group that exists for one child, hidden (`actor_set_group_hidden` exists), with the child registered and each guardian seated.

Exists: everything in option 1, plus hidden groups and group types (a type can mark the group as a child's own).

To build: create the group when the child is added; a group type (or another marker) so the hub can tell the child's own group from any other; the same two-read check restricted to groups of that type.

Fixes the scope fault of option 1, at a price: a group per child brings a code, a public code and a name that nobody wants (the live tool list has no delete-group tool, so the erase of D-74 leaves the group behind); it changes D-67's one family group "My Home" into two things; and the check still costs the child's groups plus the caller's seats.

D-74: delete the seats, the group stays (not removable). D-81: recipients are the seat holders of that group. One guardian several children: a seat per group. Two guardians: two seats.

Verdict: works, with machinery nobody asked for and a leftover on erase. Not recommended.

### 3. A delegation (actor module): the guardian may act for the child

What it is: the delegation object of ACT36. `delegate_id` is the adult, `subject_id` is the child. The check is `ActsFor(adult, child)` (`delegation_impl.go:96`): one query on the pair, true when a delegation exists that is not revoked and has not lapsed.

Exists: grant, revoke, list (`actor_create_delegation`, `actor_revoke_delegation`, `actor_list_delegations`), indexes on both ids, and the one-way meaning "acts for". The meaning also suits D-65, where a grown-up takes the photo and sends the work.

To build: nothing in storage. In the hub: a gate on who may grant (the module adds no rule: "who may grant one is the mount's gate", and its own page leaves that open), a route that grants it, and a way to find a child's delegations (the list returns both directions, revoked and lapsed included, so the hub filters).

Faults found:
- A delegation has no kind. A guardian, a tutor, a teacher covering a class and a councillor filing for a resident are all the same row. The hub can keep to one use by convention, but a later feature that calls `ActsFor` for another purpose would treat every guardian as that.
- There is no delete. A revocation stamps the row; the module keeps it on purpose "so what was done under it keeps its authority". D-74 says nothing is kept, and the row names the child's actor id and the adult's. Erasing needs a delete in the actor module or a direct table delete by the hub.
- A second delegation for the same pair is accepted: nothing checks for one.
- No pending state, so Q-118 (the other adult approves a second link) has nowhere to wait.

D-81: the warning recipients come from the list read by the child. One guardian several children, two guardians one child: both work (a row per pair).

Verdict: the closest thing that exists, and the check is as cheap as it gets. Missing a kind, a state and a delete, each of which is a change in the actor module. It becomes option 8 with those three added.

### 4. The custody consent record

What it is: let the consent record say who the guardian is: the record of the child's paper consent has `recorded_by`.

Exists: `RecordPaperConsent`, `GetMyConsent`, the withdrawal hook.

Fault: `recorded_by` is the clerk, not the guardian. Paper consent is made for the case where a teacher files it; the teacher would become the guardian. One record per actor and version, so one name only: two guardians do not fit and a re-consent replaces the name. Custody carries no auth model and is domain-agnostic.

Verdict: not a relation. It stays what it is, the proof that the guardian agreed (see the recommendation).

### 5. A catalog record

What it is: D-70's store used for the relation. One record per link: subject `responsible_adult`, holder the child (D-75: the child alone is the holder), scope the adult's actor id, document with the kind and state.

Exists: `PutRecord` (a host call), `ListRecords(subject, scope)` (`record.go:96`), D-75's holder rule, and ISS-303 which will add list by holder and erase by holder (not built).

To build: ISS-303 first; then writes through `PutRecord`, a hide of the subject from the catalog's own read routes as HUB34 did for marks.

Why it tempts: it follows D-70 and D-75, and the erase of the child's records takes the links with it. Why not: the catalog holds data and D-73 says it has no auth model, so the gate that guards the data would read its answer from the data; the catalog's `one_per_holder` setting, which HUB34 must keep off, would refuse the second guardian if ever turned on; the lookup "children of this adult" by scope lists the whole subject and filters, with an index only on the subject; and the erase deletes the link in the middle of the erase, so a failed run loses the authority to run it again.

Verdict: possible after ISS-303, but mixes access control into the data. Not recommended.

### 6. An attribute on the child's actor

What it is: an attribute holding the adult ids. Check is one read of the child.

Rejected without a build list: the HUB29 investigation found that actor attributes are readable by the group's members, so every classmate's mentor would read who the guardians are; a list inside one attribute loses a write when two guardians are added together (the module has race tests for duplicate attributes); and "which children does this adult have" needs a scan of every actor.

### 7. A hub-owned relation table

What it is: a small table the hub owns, built the way `member_pin` and the pending tutor seats are built (an AutoMigrate table in its own package, `internal/`, no sibling change, no tag). One row per link.

Neutral names (see below): object `responsible_adult`, columns `instance_id`, `member_id` (the child, the word HUB29 uses), `adult_id`, `kind`, `state`, who created it and when, who approved it and when, when it ended.

- `kind`: `responsible` now (the guardian). `helper` later, for the tutor link of ISS-47, whose page found the same shape. A mentor is never stored: it stays the seat check.
- `state`: `pending` (waits for approval, Q-118), `active`, `ended`.
- A unique key on instance, member, adult and kind, so a second grant is the same row. An index on the member and one on the adult.

Exists: the pattern, the hub's gorm tables, `DeleteForMember`-style delete by actor id from HUB29, the approve and decline routes already proposed by the HUB30 page (renamed, below).

To build: the store; the routes of HUB30 under neutral names; the first link written when a member is added and an adult is named; the gate that the HUB34 routes and the ISS-303 reads share; the withdrawal and export routes; the warning recipient lookup. None of it needs a sibling change.

D-74: withdrawal route is `custody WithdrawConsent(child)` after the check, then the erase on the subscriber (catalog erase by holder, files, member PIN row, then the relation rows last). The relation is deleted last on purpose: it is what authorises the guardian to run the withdrawal again after a failure. D-81: export is one route gated by the same check; the warning looks up the active adults of the member by the member index. One guardian several children: rows per child, listed by the adult index. Two guardians for one child: two active rows; each may export and withdraw on their own.

Cost of the check: one read of one row by its unique key. No groups, no seats.

Fault: the hub owns a relation between two actors that belongs next to the actor module's groups and seats. That is the argument for option 8, not against 7: the shape can move, since the rest of the hub asks one yes-or-no question and does not read the table.

### 8. A relation in the actor module

What it is: option 7 in the sibling: an object with `member_id`, `adult_id`, `kind`, `state`, a delete, and the one question `is this adult responsible for this member` beside `IsGroupLeader`. It could be built by adding the three missing pieces to delegation (a kind, a state, a delete).

Exists: the delegation object and its routes, groups, seats, the departure and eviction paths that already end seats (a link could end with them).

To build: a change in mwanachama-backend-actor, a tag, a version bump in the hub, the hub's own gate and routes (as option 7).

Answers D-74, D-81 and both cases the same way as option 7.

Verdict: the right long-term home, the wrong order. The shape is still moving (the approval of HUB30, the helper kind of ISS-47, this page). The owner chose a hub-owned table for the PIN for the same reason.

## Side by side

| | Exists | To build | Check | D-74 erase | D-81 export and warning | One adult, several children | Two adults, one child |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 1 Seat in a shared group | all | a kind, a check | child's groups, caller's seats | yes, for the whole group | recipients are the group's seat holders | yes | yes, but covers every child in the group |
| 2 Group per child | all, plus hidden groups | group per child, marker | child's groups, caller's seats | seats deleted, group stays | seat holders of the group | a seat per group | two seats |
| 3 Delegation | storage, routes, `ActsFor` | hub gate and route; kind, state, delete are missing | one query on the pair | row cannot be deleted | list read by the child | a row per pair | a row per pair |
| 4 Custody consent | consent, hook | not a relation | none | hook only | none | no | no, one name |
| 5 Catalog record | store, ISS-303 pending | ISS-303, hide the subject | one read after ISS-303 | erased with the child, loses authority too early | list by holder | scan by scope | rows per scope |
| 6 Attribute | storage | none | one read | clears | readable by the group | scan | lost-write risk |
| 7 Hub table | the pattern | store, routes, gate | one row by unique key | delete by member, last | index by member | index by adult | two rows |
| 8 Actor module | delegation base | sibling change, tag | one query | delete in module | list by member | list by adult | two rows |

## Recommendation: option 7, shaped so it can become option 8

Build the relation as a hub-owned table of responsible adults, one row per link, with the shape of option 8: member, adult, kind, state, a delete by member. The hub asks one function, "is this caller a responsible adult of this member", and nothing else reads the table.

Why:
- It is the only option that answers every question in one read of one row, in either direction, with no groups or seats involved. A mentor check costs one read per group the child is in; this costs one.
- It holds the scope exactly: a link is between one adult and one child, so a Guardian seat granted in a class cannot widen it (the fault of options 1 and 2).
- It can be erased completely and last, which D-74 needs (options 3 and 5 cannot).
- It needs no sibling change, so it ships with HUB30, HUB34 and ISS-304 now. The same table later carries the helper link of ISS-47, and the move to the actor module is a change behind one function.
- It leaves consent where custody keeps it: the guardian's agreement is written for the child as a consent record, the withdrawal calls custody's own method, and the hub only adds the erase on the withdrawal event.

### How the check runs

The read gate for a child's records (D-73) is, in this order, each step cheaper than the next: the caller is the child; the caller is an active responsible adult of the child (one row); the caller is a mentor (the child's groups, then a leader check per group). Agency admins and agents are not asked, so they are refused (D-73). Export, withdrawal and a PIN reset accept only the second step (and, for the PIN reset, the mentor as HUB29 allows today). Whether the child and the mentor may also export is left open by D-81; the gate takes the list of steps as its only parameter, so the answer changes one line.

Two moments write a row:
1. The adult who adds a member (HUB29) may name a responsible adult; the row is `pending` until that adult accepts (they sign in, or they enter the member code).
2. A second adult is added by an active responsible adult of the child, or asks and is approved by one (Q-118); the row is `pending` until approved. An adult who is already active may end their own link.

### Names

No domain words in routes or objects (the hub's neutral-name rule, as for D-70):

| Today's proposal (HUB30 page) | Neutral name |
| --- | --- |
| `POST /instances/{id}/children/{childId}/guardian-links` | `POST /instances/{id}/members/{member_id}/responsible-adults` |
| `GET` of the same | `GET /instances/{id}/members/{member_id}/responsible-adults` |
| `POST .../guardian-links/{requestId}/approve` and `/decline` | `POST /instances/{id}/responsible-adults/{link_id}/approve` and `/decline` |
| (new) children of one adult | `GET /instances/{id}/responsible-adults/{adult_id}/members` |
| (new) export | `GET /instances/{id}/members/{member_id}/export` |
| (new) withdraw consent for a member | `POST /instances/{id}/members/{member_id}/consent/withdraw` |

The word "responsible adult" stays in prose only for the relation. HUB29's documentation uses "the responsible adult" for the mentor check; that wording is to change when HUB29 merges, or the two meanings will be confused (finding for the HUB29 owner; this page does not touch that branch).

### What must be built, in order

1. The relation store and its one question (new package under `internal/`, table with the unique key and the two indexes).
2. The routes above, with HUB30's approval states.
3. The shared read gate; HUB34's mark routes and the ISS-303 reads call it instead of a mentor-only check (HUB34 says the guardian read "has no concept in the hub yet and is not built").
4. The withdrawal route and the erase on the withdrawal event: catalog records by holder (ISS-303), the files, the member PIN row (HUB29 gap: nothing calls `DeleteForMember`), then the relation rows.
5. The export route (ISS-304).
6. The warning: the photo expiry step of ISS-305 looks up the active adults of the member and raises one notification each.

Each step has a red test first on the memory backend, as the other hub work does.

## The cases

- One guardian, several children: one row per child, all found by the adult index; the guardian's own list and one combined warning read it.
- Two guardians for one child: two active rows. Each may export, and each may withdraw consent alone. Withdrawal by one deletes everything for both, which is what D-74 says ("the guardian"); the page assumes either guardian is enough and lists it among the open points below.
- A guardian ends their link: the row is `ended` and kept as history until the child's erase; the other guardian is untouched. The last active guardian ending their link leaves a child with none (the open question).
- A mentor who is also the parent: passes the gate on two separate grounds, the seat in the class group and the row; no conflict.
- A child with no guardian linked yet: see the question.

## Not verified

- Nothing was built or run. The "one read of one row" is read from how the hub's other gorm tables are declared (`member_pin` has a unique index on instance and member), not measured. The same applies to every cost named above.
- The two HUB branches were read, not run; their test results are taken from the issue notes. Neither runs against Postgres.
- The sibling code read is at the tags the hub imports (go.mod has no replace line and no vendor folder), so the hub builds from the same code; I did not build it.
- The agency JSON for PenPaperTablet: whether a Guardian kind exists there (Q-96 answers that it should) and whether the class group can be seated with one was not read; the fault in options 1 and 2 follows from the actor module's rules and was not reproduced.
- Who holds the mount's gate on `actor.delegation.create` in this hub was not read, so option 3's grant side is as described by the module's own page.
- The comm module's raise route accepts only the events a mount names; whether the hub can raise the warning event for a recipient from inside a scheduled step was not read.
- Whether withdrawal deletes the child's own actor, group seats and sign-in code is not in D-74 (it names records and files). This page deletes the PIN row and the relation rows and says nothing about the actor itself.
- Whether the hub's database holds a unique index created by `AutoMigrate` on both Postgres and the memory backend the tests use: the HUB29 table uses the same tag, but it was not run on Postgres either.

## Question for the owner

May a child's records be kept before a guardian with a sign-in of their own is linked to the child?

- Yes: a teacher adds a child with the paper consent recorded and no guardian linked. Until a parent signs in, nobody can export or withdraw for the child, and D-74's "the guardian withdraws" has no actor. Someone else (the teacher, or the agency) would have to be named for it, and D-73 leaves both off the list for reading.
- No (recommended): a teacher adds the child, names the parent, and the child's records start when the parent accepts the link (the parent holds an account, so the withdrawal and the export are theirs). A parent with no sign-in is not supported in the first release.

Everything above works for either answer; "no" is the smaller build and keeps D-73 and D-74 exactly as written.
