# A standing per concept, moved by rounds and a passmark (HUB32)

Decisions D-70 to D-73, D-96, D-104, D-106 to D-110 and D-114 of the PenPaperTablet backlog. A standing is a member's level on one concept. A concept id is data sent by the app: the hub holds no list of concepts and gives an id no meaning.

## The decisions

| Code | What it settles | How this design does it |
| --- | --- | --- |
| D-106 | A level moves by a set passmark applied to marked work, and the mentor can override with extra marks | A round is compared with the passmark; a mentor adds extra marks to a round and each award is kept |
| D-107 | The passmark is a percentage of the concept's total number of questions | A round passes when (right + extra marks) x 100 is at least percentage x total |
| D-108 | Right answers add up across all work until the total is reached, then the share is compared | One open round per member, concept and group takes questions from every piece of work until it holds the total |
| D-109 | Below the passmark the level stays and the count starts again; extra marks can still pass the failed round | A failed round is closed and kept; the next question opens a new round; an award on the failed round can turn it into a pass |
| D-110 | A mentor sets the total and the percentage per group | One passmark record per group and concept, written and read only by a mentor of that group |
| D-114 | Until a mentor sets a group's own, the agency's default passmark percentage applies to the total the agency lists for that concept (it supersedes D-113) | Agency settings read when no eligible group has a passmark: `default_passmark_percent`, with the total `default_concept_totals` lists for the concept, else `default_round_total` |

## Records

All are catalog records in the mount that already holds landed records (D-70). No new backend module and no new table. The generic catalog record list and count routes refuse these three subjects.

| Subject | Holder | Scope | Document |
| --- | --- | --- | --- |
| `passmark` (the setting per group and concept) | the group | the concept | `concept_id`, `group_id`, `total` (1 or more), `passmark_percent` (1 to 100), `set_by`, `set_at` |
| `standing_round` (the running round, and every closed one) | the member | `concept:group:number` | `concept_id`, `group_id`, `number`, `counted` (work and question of each answer in it), `answered`, `right`, `extra_marks` (each award with `marks`, `by`, `at`), and once closed `total`, `passmark_percent`, `closed_at`, `passed` |
| `standing` (the level) | the member | the concept | `concept_id`, `level`, `updated_at` |

The member is the holder of rounds and standings, so the erase by holder (D-74, D-75) reaches them. The level is 1 plus the number of passed rounds of that member on that concept, whichever group they were counted in. It is recounted from the rounds after every change, so a repeated step cannot raise it twice.

A total, or one award of extra marks, above 1 000 000 000 is refused, only to keep the arithmetic inside a whole number.

## Routes

| Method and path | Who | Body | Answer |
| --- | --- | --- | --- |
| `PUT /instances/{instanceID}/groups/{group_id}/concepts/{concept_id}/passmark` | a mentor of the group | `{total, passmark_percent}` | the passmark |
| `GET` the same path | a mentor of the group | none | the passmark, or 404 when none is set |
| `PUT .../forms/forms/{form_id}/sends/{send_id}/marks` (exists) | a mentor | each mark may name `concept_ids` | the marks |
| `POST .../sends/{send_id}/marking-done` (exists) | a mentor | none | counts the work into rounds, then records that marking is done |
| `POST /instances/{instanceID}/groups/{group_id}/members/{member_id}/concepts/{concept_id}/rounds/{number}/extra-marks` | a mentor of the group, while the member is seated in it | `{marks}`, 1 or more | the round and the standing |
| `GET /instances/{instanceID}/members/{member_id}/standings` | see the read rule | none | `{member_id, name, standings: [{concept_id, level, rounds}]}` |
| `GET /instances/{instanceID}/groups/{group_id}/standings` | a mentor of the group | none | `{group_id, members: [the same shape per member]}`, the group's seated members who do not lead it |

## Who reads (D-73)

A member's standings are read by the member, by their responsible adult (the accepted delegation the marks read route already checks) and by a mentor of a group the member is seated in. The agency's owner and anyone else get the answer an unknown member gets. A passmark and a group's standings are answered to a mentor of that group; anyone else gets the answer an unknown group gets. A mentor is a person holding a leading seat in the group.

## When work is counted (D-104)

Counting happens inside the marking-done step, so nothing about a mark reaches a standing before the member may see the marks.

1. A question counts once for each concept its mark names, when the send holds an answer to it or the mark says right.
2. The group is one where the member is seated and the person marking done holds a leading seat. The group the work was sent in comes first, then the member's seats in the order they were made. The first of these that has a passmark for the concept takes the questions.
3. When no such group has a passmark for the concept, the first of these groups takes the questions under the agency defaults: `default_passmark_percent` against the total `default_concept_totals` lists for the concept, or against `default_round_total` where it lists none. When the agency lacks the percentage, or has no total for the concept either way, nothing is counted, and that work is not counted later. A mentor's passmark wins from the moment it is set. The `GET` passmark route still answers only the mentor's own.
4. Questions go into the open round one at a time, in the order of the form. When the round holds the total it closes, is compared with the passmark in force at that moment, and the next question opens a new round. A round keeps the total and percentage it closed under.
5. A question already counted for the member and concept is skipped, so a step that failed halfway can be sent again.

## Second domain (D-96)

The trade workshop is an illustration: no such agency exists.

| Thing in the hub | PenPaperTablet | Trade workshop |
| --- | --- | --- |
| member | the one learning the sums | an apprentice |
| group | a class or a family | a cohort |
| mentor | the person leading the group | the workshop mentor |
| responsible adult | the accepted delegation | a sponsor |
| piece of work | pages of sums sent in | a job card with photos of the made piece |
| criterion | one sum | one criterion on the job card |
| concept id | `add-4` | an id the workshop chooses, such as `joint-2` |
| passmark | 20 questions, 80 percent | 10 criteria, 90 percent |
| extra marks | the mentor credits sound working | the mentor credits a safe method |
| standing | a level per concept | a level per skill |

No route, record or setting carries a word of either domain.

## Open, and left unset

| Point | What the hub does until it is decided |
| --- | --- |
| The highest level | No ceiling is applied |

## Assumptions to confirm

| Assumption | Why it was needed |
| --- | --- |
| A member starts at level 1 and a pass raises the level by one | No decision gives the starting level or the size of a step |
| Concept ids arrive on each mark | A form question has no field for a concept |
| An unanswered question counts only when marked right | D-108 speaks of answered questions |
| A work that overfills a round carries the rest into the next one | D-108 compares when the total is reached |
| The group is chosen as under "When work is counted" | A member may sit in several groups |
| A mark changed after marking is done does not recount the round; extra marks are the override | No decision covers it |
| A total changed while a round is open applies to that round; a round already holding the new total closes at the next count | No decision covers it |
| Whoever may read a standing sees its extra marks | D-106 leaves open who sees them |

## Not covered

The weak flag the admin app shows (Q-127) is not computed here. The export of a member's records is built on another branch and has to list the `standing_round` and `standing` subjects when the two meet. A form that lands records in one of these three subjects, or in the mark subjects, is not refused.
