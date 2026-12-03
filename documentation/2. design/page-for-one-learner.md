# A page set to one learner (HUB36)

Status, 2026-12-02: findings and open questions only. Nothing is built, because
every way to aim a form at one person needs either a change in the forms
sibling or a decision the issue does not state.

Issue: HUB36, board penpapertablet. The PenPaperTablet admin app needs
`TargetApi.targets()` (the groups and learners a page can be set to) and
`SetPageApi.set(targetId, page)`. A page is a form. HUB37 will define the seats
that tell a learner from an adult; this page does not depend on it.

## What exists today

Read from `mwanachama-backend-forms` v0.1.0, the version `code/wakala-api/go.mod`
imports.

| Piece | Where | What it does |
|---|---|---|
| Target record | `forms.blueprint.json:97`, `models/target.go` | One row per aim: `form_id`, `chapter_id`, `includes_descendants`, `created_at`. `chapter_id` is a group id and required. There is no person field. |
| Aim route | `forms.operations.json:472` `POST /forms/{form_id}/targets`, action `forms.target.create` | Calls `AddTarget` (`target_impl.go:13`). Body is the whole Target. |
| Rules of `AddTarget` | `target_impl.go:13` | The form must be a draft, must not be public, and must not already hold a target with the same `chapter_id` (`ErrDuplicateTarget`). |
| Several groups | `f34_several_targets_test.go` | The code accepts several targets on one form. The route text and `ErrFormHasTarget` still say "one group only"; the code no longer enforces it. |
| Who a form reaches | `reach_impl.go:66`, `reach_impl.go:78`, `waiting_impl.go:67` | A person is reached when a group the person is in, as the host's group resolver reports it, appears as the `chapter_id` of a target or propagation row of that form. Standing forms use `standingGroup` instead. |
| Answering as | `target_impl.go:85`, `target_impl.go:105` | A send is stamped with the group it came through, the person's group that the form was aimed at. |
| Forms reaching a person | `forms.operations.json:111` `GET /forms/reaching_person?person_id=` | Calls `ListReachingPerson` (`reaching_person_impl.go`), which uses the same group rule. |
| Hub mount | `code/wakala-api/internal/api/http/forms_routes.go:21-40` | The hub mounts the sibling's operator routes unchanged under `/forms` and `/instances/{instanceID}/forms`. The hub holds no target logic of its own. |

So a forms target is a group aim only. A person-level target does not exist:
the person-to-form link always goes through group membership. A page for a
whole group already works today with `POST /forms/{form_id}/targets` and the
group id as `chapter_id`.

## Why nothing is built

1. A person aim needs a new field or record in the forms blueprint and a
   change to `reachedThrough`; both are in the sibling, which this change may
   not edit.
2. The only hub-side route that needs no sibling change is "make a group of
   one for the learner and aim at it". That settles the first open question
   below in a way the issue does not state.

## Open questions for the owner

| # | Question | Options | Recommendation |
|---|---|---|---|
| Q1 | Is a page for one learner a group of one, or a person aim of its own? | (a) The hub or app creates a one-member group per learner and aims at it. (b) The forms sibling gains a person target (`person_id` beside `chapter_id`) and reach checks it. | (b). A group of one litters the group tree, shows up in group lists and dashboards, and must be kept in step when the learner leaves. (b) is one new optional field and one extra clause in `reachedThrough`. It needs a sibling change and tag first. |
| Q2 | What kinds can a target be? | group, learner; or also adult, seat, or a whole instance | Two kinds only: `group` and `person`, named by `kind` on the answer. The learner-or-adult distinction belongs to HUB37 and is not decided here. |
| Q3 | Does a person target replace the group aim for that learner, or add to it? | add; or one aim per form | Add. A form can hold several targets already (`f34`), and a learner in a targeted group who also has a personal aim must be reached once, not twice. |
| Q4 | Can a learner be both in a targeted group and personally targeted, and which group stamps the send? | stamp the group; stamp none for a person aim | Stamp none for a person aim: the send records `answered_as` empty and the target id instead. |
| Q5 | Who may aim a page at whom? | any holder of the aim permission; only a teacher of the learner's group; only the learner's own guardian excluded | The existing aim permission (`forms.target.create`) for groups. For a person aim, the same permission plus membership in a group the aimer leads that the learner belongs to. Needs HUB37 seats to be exact; until then, the existing permission alone. |
| Q6 | Does `includes_descendants` apply to a person aim? | yes, no | No, it does not apply to a person. |
| Q7 | Is `TargetApi.targets()` a hub route, or built in the app from groups and members? | new hub route; app calls `list_groups` and `list_group_members` | A hub route, so the app makes one call and the learner or adult split lands in one place once HUB37 exists. |
| Q8 | Does `SetPageApi.set(targetId, page)` create the form and its target in one call, or aim an existing draft? | one call; two calls | One call that creates the draft, aims it and publishes, in a single hub route, with the form id returned. The app has no draft step. |

## Proposed routes (after Q1 is answered as option b)

| Method and path | Body | Answer |
|---|---|---|
| `GET /penpapertablet/targets` | none | `[{"id": "...", "kind": "group" or "person", "name": "..."}]`, groups first, then learners |
| `POST /forms/{form_id}/targets` (existing, sibling) | `{"kind": "person", "person_id": "..."}` or the current `{"chapter_id": "..."}` | the Target row, 201 |
| `POST /penpapertablet/pages` | `{"target_id": "...", "page": {"title": "...", "questions": [...]}}` | `{"form_id": "...", "target": {...}}`, 201 |

If Q1 is answered as option a, the same two hub routes work with no sibling
change: `target_id` is always a group id, and the learner's group of one is
made by `POST /penpapertablet/targets/learners/{person_id}` on first use.

## Sequence once decided

1. Forms sibling: person target field, reach clause, tests, tag.
2. Hub: bump the sibling tag, add the two routes, a test on the memory backend
   that fails without the person clause.
3. App: `TargetApi.targets()` and `SetPageApi.set` call the two routes.
