# Sending work tells the responsible adults

Design for HUB41 (TD-7963), decisions D-73 and D-95. The app side that reads the notice is `documentation/3. implementation/messages-api.md` in the penpapertablet repo (`HttpMessagesApi`).

## What happens

When a send of work is stored, the hub raises one notification to each responsible adult of the seat the work belongs to. The send is already stored when the notice is raised, and a failed notice is logged and never fails the send.

| Notice field | Value |
| --- | --- |
| `Event` | `work_submitted` |
| `Category` | `practice` |
| `SubjectKind` | `send` |
| `SubjectID` | the send id of the stored answers, or the task id when the answers carry none |
| `Names["sender"]` | the seat's display name |
| `Names["task"]` | the task's title |

The two `Names` keys are the ones the app takes as `childNameKey` and `pageTitleKey`; the app build must be given `sender` and `task`.

## Who is told

The responsible adults of the seat, read by `guardianship.ResponsibleAdults`: the delegates of accepted guardian delegations of the seat, the same rule that lets a guardian read the seat's work (D-73). A pending, revoked or lapsed delegation is not told, and neither is the seat itself, a mentor, or a guardian of another seat.

## Where it is hooked

`sendsNoticed` in `code/wakala-api/internal/api/http/send_notice.go` wraps the forms manager on its two paths that store a send, `SubmitAnswersFor` (the seat sends) and `FileSubmission` (someone files for the seat). It is the outermost wrapper on the forms routes and the forms tools, and it is the filer of the guardian send desk, so every send reaches it once.

Every send of any task raises the notice when the seat has responsible adults. A seat with none raises nothing.

## Comm

The event, the category and the subject kind are declared by `mwanachama-backend-comm` v0.1.2. The hub requires that tag and adds `work_submitted` to the events its comm managers let a caller raise (`raisableEvent` in `internal/agencies/registry.go`), so the raise is accepted; an account holding the notification raise permission can now raise the same event by hand.

## Names under D-95

The hub names no domain: the seat, the task, the send, the responsible adult. The names are neutral nouns in code, keys and this page.

## Not done

- A mentor of the seat is not told; only responsible adults are.
- A muted or capped recipient is skipped without a log line, as with the other raised events.
- Not run against a real app build; the tests drive the hub's own routes and the guardian send desk.
