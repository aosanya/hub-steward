# HUB35: AI suggests a mark per sum

Board penpapertablet. The admin app calls `SuggestApi.suggest(work)`: for each sum, right or wrong and an optional step to point at. The hub sends one picture to the agency's AI account and reads the suggestion back. Built in TD-7977 on `mwanachama-backend-ai` v0.1.1, which accepts picture parts in a chat message (see that repo's `documentation/2. design/chat-pictures.md`).

## Owner answers (issue Log, 2026-12-03)

- The AI help may send a picture of work to an outside AI company, anonymous: no name, id or school.
- Only the admin app marks; the learner's app never calls the route.
- The company is whichever the agency set up on its default AI account.
- D-99: the input is a picture (the paper photo or the flattened canvas), never strokes.

## The route

`POST /instances/{instanceID}/marking/suggest`

| Part | What is built |
|---|---|
| Body | `{account_id?, role_id?, picture: {file_id} or {image: base64, media_type?}, sums: [{id, text?}]}`. Exactly one of `file_id` and `image`. 1 to 50 sums, each with its own non-blank id and text of at most 500 characters |
| Picture by file id | A file id from the picture route of ISS-310. It is read with the same reader and the same read check as `GET /instances/{instanceID}/pictures/{fileID}`, so the caller must be allowed to read that file |
| Picture inline | Standard base64 of a PNG or JPEG. A JSON body on this path may be 3 MiB, other JSON paths keep 1 MiB |
| Picture rules | PNG or JPEG by the bytes themselves (a stated `media_type` that disagrees is refused), at most 1.5 MiB, which is the limit of the AI backend. The app shrinks the picture first |
| Who may call | A signed-in member of the instance. The route cannot tell the admin app from the learner's app; the AI backend counts the call against the signed-in person's day and month limit |
| Account | `account_id` or, when left out, the agency's default account. `role_id`, when sent, passes through to the chat |
| Chat | `ChatAccountAs` with kind `chat`, the caller as person, one user message: the prompt as text and the picture as one image part. No limit or usage code in the hub |

## What the model is sent

One instruction text, the numbered sums (`Sum 1: 12 + 29`, or `Sum 1` when the app sent no text) and the picture. The sum ids of the app, the file id, the instance, the caller and every name stay in the hub; the answer is matched back by the sum number.

## What comes back

The model is asked for JSON only: `{"marks":[{"sum":1,"right":true},{"sum":2,"right":false,"step":"..."}]}`. The parse is strict. No code fence, no words around it, no unknown field; exactly one entry for every sum, none twice, none out of range; `right` is a boolean; `step` only on a wrong sum, not blank, at most 200 characters. Anything else is `unreadable`. A mark is never guessed.

| Status | Body | When |
|---|---|---|
| 200 | `{marks: [{sum_id, right, step?}], usage: {tokens_in, tokens_out}}` | The answer parsed |
| 422 | `{error: "unreadable"}` | The answer is not that JSON |
| 400 | `{error}` | The picture is oversized, not a PNG or JPEG, not valid base64, or both or neither of `file_id` and `image`; the sums are empty, repeated or too long; the chat refuses the request |
| 404 | `{error}` | The file id is missing or not readable by the caller; the account or role is not found; the caller is not a member |
| 409 | `{error}` | No default account, the account is turned off or has no key, or its model cannot chat |
| 429 | `{error: "limit reached: ..."}` | The account's limit or the person's limit is reached |
| 502 | `{error}` | The AI company refused, errored or could not be reached |
| 503 | `{error}` | The hub has no AI set up |

## Decisions of the questions still open

| # | Question | Answer built |
|---|---|---|
| 2 | Image limits | One picture, 1.5 MiB, PNG or JPEG. The AI backend allows six images per call; the route sends one |
| 3 | Strokes | The app draws one picture (D-99); no strokes on the wire |
| 4 | Cost | One call per page of sums. A `mark-suggester` AI role with its own day limit is set by the agency and named in `role_id`; nothing in the hub forces it |
| 5 | Consent | Not checked by the route. D-91 puts consent outside the app; whether the hub checks `custody_get_in_force_consent` before the first call is still to settle |
| 6 | Parsing | Strict, as above |
| 7 | Caller | The signed-in adult; the per-person limit applies to that person |

## Still not done

- Only a mentor of the work should call this; the route admits any member of the instance.
- The 5 MiB stored picture is refused when over 1.5 MiB; the app must send a smaller one.

## Code

`code/wakala-api/internal/api/http`: `mark_suggest_routes.go` (route, chat call, errors), `mark_suggest_prompt.go` (prompt, strict parse, sums check), `mark_suggest_picture.go` (picture by file id or inline, size and type). Tests with a fake chat: `mark_suggest_test.go`, `mark_suggest_refusals_test.go`.
