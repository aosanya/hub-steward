# Files named on an answer

A send that names a file id is checked against the files the picture route stored in that instance before anything is kept. A file counts when it sits in the `photos` or `captured` folder and its creator is allowed for that send.

| Send | Whose files are taken |
| --- | --- |
| A member answers (`submit_answers`) | the member's |
| A clerk files for a person (`file_submission`) | the person's and the clerk's |
| A clerk corrects a send (`correct_submission`) | the person's and the clerk's |
| A responsible adult sends for a child | the adult's |

- A file id already on the person's own answers to that form is taken again, so an edit can resend what a clerk or a responsible adult filed.
- Both `file_ids` and `captured_file_ids` are checked.
- An unknown id and another person's id get the same refusal. On the forms routes and tools it is the invalid-answer refusal (400). On the responsible adult's route it stays 404 `child not found`.
- The forms routes and the forms tools share the check, `sendsNamingOwnFiles`. The responsible adult's route and the mark route use `photostore.Name`, which now takes picture folders only.
