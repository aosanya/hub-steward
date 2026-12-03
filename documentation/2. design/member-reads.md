# A member reads their sets, progress and marked work (HUB39)

A signed-in member reads what is set to them with each criterion, the state of each, and the marked result with each mark, comment and the mentor's picture. This page replaces the findings of the earlier unmerged page `learner-reads.md`, written before marks (HUB34) and done-marking (D-104) existed.

Words are neutral (D-95): a form is a task, its questions are criteria, a send is work, the adult who marks is a mentor.

## What the existing reads already give

Paths are under `/instances/{id}/forms`.

| Read | Route | Gives | Does not give |
| --- | --- | --- | --- |
| `forms.form.list_waiting` | GET `/forms/waiting` | open forms that reached a group of the caller, with `answered` and a question count | standing forms (the module skips them), marking state |
| `forms.form.list_answered` | GET `/forms/answered` | one row per send of the caller, open or closed form | marking state; it carries the whole-send decision, which is not done-marking |
| `forms.question.list` | GET `/forms/{form_id}/questions` | every criterion with its prompt, in order | nothing missing for the exercises |
| `forms.submission.read_my_send` | GET `/forms/{form_id}/sends/{send_id}` | the caller's answers and, once marking is done, each mark with comment, `evidence_file_id` and `changed_at` (the hub adds the marks) | nothing missing for the marked result |

So the exercises and the marked result need no new route. The list needs one, for two reasons: a task that can be sent again and again is a standing form and no waiting list shows it, and no read says whether marking is done without one call per send.

Permission: the live permission list names no code for these actions and none is needed. `list_waiting`, `list_answered` and `read_my_send` are self-service actions of every seated agent, and `question.list` and `read_my_send` are resident forms actions.

## One new route

GET `/instances/{id}/forms/my-work`

The caller is taken from the session. The route takes no member id. It is gated as `forms.form.list_waiting`.

```json
{
  "items": [
    {
      "form_id": "", "title": "", "group_id": "", "standing": true,
      "state": "open", "can_send": true,
      "set_at": "", "closes_at": "",
      "criteria_total": 0, "criteria_answered": 0,
      "work_id": "", "sent_at": "",
      "marking_done_at": "", "criteria_right": 0
    }
  ],
  "open": 0, "waiting": 0, "marked": 0
}
```

| Field | Rule |
| --- | --- |
| which forms | open forms waiting for the caller, open standing forms aimed at a group the caller is seated in, and every form the caller has sent to, open or closed |
| one row per form | the row follows the latest send; earlier sends stay readable by their id |
| `state` | `open` no send yet; `waiting` sent and marking not done; `marked` marking done (D-104) |
| `can_send` | the form is open and takes a send now: a standing form, or a waiting form the caller has not answered. A marked standing task can therefore be marked and open to another send |
| `criteria_total`, `criteria_answered` | the progress inside one task: current criteria, and the answers of the latest send (0 before a send) |
| `work_id`, `sent_at` | present once sent |
| `marking_done_at`, `criteria_right` | present only when `state` is `marked`; nothing about marks leaves the hub before that |
| order | newest `set_at` first, then `form_id` |

Built in wakala-api, `internal/api/http/my_work.go` and `my_work_shelf.go`, with the published siblings catalog v0.3.0, files v0.1.0, actor v0.2.0 and forms v0.2.0.

## The three reads of the app

| Read | Calls |
| --- | --- |
| what is set to me, with state and progress | GET `/my-work` |
| the exercises of one task | GET `/forms/{form_id}/questions` |
| the marked result | GET `/forms/{form_id}/questions` and GET `/forms/{form_id}/sends/{work_id}` |

## Who reads (D-73, D-104, D-105)

- The new route answers only for the caller. An owner or admin who calls it reads their own work, never a member's.
- A responsible adult and a mentor keep reading marks through GET `/forms/{form_id}/sends/{send_id}/marks?member_id=` (see `3. implementation/work-marks.md`). This page adds nothing for them.
- The bytes of the mentor's picture are not part of these reads. They need the picture read route of D-105.

## Second domain (D-96)

| Route or field | PenPaperTablet | Trade workshop |
| --- | --- | --- |
| a form on `/my-work` | a page of sums | a checklist for a job card |
| `group_id` | the class or family it came through | the cohort it came through |
| criterion | one sum | one thing the made piece is judged on |
| standing form, `can_send` | another chance at the page | redo the piece |
| `waiting` | waiting for the teacher | waiting for the mentor |
| `criteria_right` | sums ticked | criteria passed |
| `evidence_file_id` | the teacher's writing | the mentor's annotated photo |

## Not covered

- Grouping tasks into a catalog set entry (D-92): nothing yet says how a form names its set, so each task is one row.
- Standing per concept (HUB32).
- Settings the app shows beside a task, such as whether paper is allowed or what a wrong answer means: no settings read exists on this line of work.
- A standing form that reaches a group only by being passed down from another group is not listed; only a direct aim is.
- A prompt is one line of text. A structured sum is the app's to read out of it, or a later change.
