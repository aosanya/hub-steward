# A page set to one learner (HUB36)

Status, 2026-12-03: built in the hub (`code/wakala-api`), on top of
`mwanachama-backend-forms` v0.2.1. The app classes that call these routes are
not part of this change.

Issue: HUB36, board penpapertablet. The admin app needs `TargetApi.targets()`
(the groups and learners a page can be set to) and `SetPageApi.set(targetId,
page)`. A page is a form. Names follow D-95: Group, Seat, Set, Task, Work.

## Owner answers

| # | Answer |
|---|---|
| Q1 | A page for one learner is a person target beside the group target, not a group of one. Built in forms v0.2.1 (`person_id` on the target; a target names a group or a person, never both). |
| Q5 | Who may set a page for one learner: the teacher of that learner's group, meaning the existing aim permission plus leading a group the learner is in. |
| Q2, Q3, Q4, Q6, Q7, Q8 | Not asked; the recommendations stand: kinds `group` and `person` only; a person aim adds to a group aim; a person-aimed send stamps no group; `includes_descendants` does not apply to a person; the targets read is a hub route; one call creates, aims and publishes. |

## The two routes

Both live under `/instances/{instanceID}/forms`, are mounted with the other
instance forms routes (`set_page_routes.go`) and answer 404, like any gated
forms route, to a caller who lacks the aim permission.

| Method and path | Body | Answer |
|---|---|---|
| `GET /instances/{id}/forms/set-targets` | none | `{"items": [{"id", "kind": "group" or "person", "name"}]}`, groups first (by name), then learners |
| `POST /instances/{id}/forms/set-pages` | `{"kind", "target_id", "page": {"title", "questions": [{"prompt", "helper", "answer_type", "required"}]}}` | 201 `{"form_id"}` |

The `/penpapertablet/...` paths of the first proposal were dropped: the hub is
module-agnostic, and the forms module already owns the `/forms` prefix.

### What the targets read lists

- Groups: every group of the instance that is not deleted. Any holder of the
  aim permission may aim a page at any group, as the sibling route already
  allows.
- Learners: the members of the groups the caller leads, once each, without the
  caller and without the leaders of that group. Nobody else is listed, so the
  list is exactly what the set route will accept for `kind` `person`.

### What the set route does

1. Checks the aim permission (`forms.target.create`, permission code
   `form.manage`). A resident holds it through the role of the group they have
   assumed, as for every other role permission.
2. Resolves the target. `group`: the group must exist. `person`: the caller
   must lead a group the learner belongs to, must not be the learner, and the
   learner must not lead that group. Anything else answers 404 as an unknown
   target, so a refusal does not tell a stranger who exists.
3. Creates the draft (title, audience `member`, collection `self`, closing in
   ten years, the originating group being the group aimed at, or the first led
   group the learner belongs to), adds the questions in order (default type
   `free_text`, default `required` true), adds the target (`chapter_id` for a
   group, `person_id` for a learner) and publishes through the same
   announcing wrapper as the generic publish route.
4. Any failure after the draft exists deletes the draft. A bad page (no title,
   no questions, an empty prompt, an unknown kind) answers 400 and creates
   nothing.

## What the hub assumes

- HUB37 seats (learner or adult) do not exist yet. Until they do, an adult is a
  leader of the group and a learner is any other member. When HUB37 lands, the
  split is made in one place, `learnersOf` in `set_page_targets.go`.
- A person-aimed page is published as a one-time page, not a standing page,
  although a page aimed at a group is standing (the app's current choice). In
  forms v0.2.1 a standing form aimed at a person is reached
  (`ListReachingPerson`) but cannot be answered: `sendingAs` in
  `standing_impl.go` looks for a group through the standing audience and
  refuses a person aim with "the caller is not in the audience of any group".
  A non-standing person aim is answered through `aimedAt` and works. The
  one-time page shows in the learner's work as a waiting page.
- The publish announcement (`survey_announcements.go`) tells the members of
  each targeted group. A person target is skipped; the learner is not sent a
  notification yet, only finds the page in their work.
- Only the aim permission is checked, not the permissions to create a form, add
  questions and publish, because one call does all four and the owner asked for
  the aim rule to govern it.

## Left for the forms sibling

`sendingAs` should return no group, without an error, when the form is aimed
at the caller as a person. Then the hub can set `standing` for a person aim as
for a group aim, and a person-aimed page can be answered again and again.

## Tests

`internal/api/http/set_page_test.go` and `set_page_world_test.go`, on the
memory backend: the list order and the learners of led groups only; the 404
for a caller without the aim permission; a group page created, aimed,
published and found in a member's work; a one-learner page by the teacher, its
person target, the learner finding and answering it and a sibling not finding
it; the owner, a leader without the permission, a leader of another group and
the learner refused with 404 and no draft left behind; bad pages leaving no
draft.
