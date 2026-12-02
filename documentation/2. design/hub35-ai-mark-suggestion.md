# HUB35: AI suggests a mark per sum

Board penpapertablet. The admin app needs `SuggestApi.suggest(work)`: for each sum, right or wrong and an optional step to point at. The hub must send an image, or strokes, to a vision model and read the suggestion back.

## What exists today

Paths are in the sibling `mwanachama-backend-ai` v0.1.0, which the hub imports (`code/wakala-api/go.mod`). Nothing in wakala-api sends chat itself; `internal/testruns/aimodel.go` and `internal/reviewruns/model.go` call `Manager.ChatAccount`.

- Tool `ai_chat_account` is operation `chat_account`, `POST /agencies/{agencyID}/accounts/{accountID}/chat`, calling `ChatAccountAs` (`ai.operations.json:277-283`).
- `ChatAccountAs` (`assistant_limits.go:44`) sets the person, runs the per-person day and month assistant limit (`CheckPersonShare`, `assistant_limits.go:52`), then `ChatAccount`.
- `ChatAccount` (`chat.go:57`): account must be enabled and its provider `openai_compatible` or `anthropic` (`chat.go:27`, `chat_check.go:22-27`); validates the conversation (`chat_check.go:44-64`); `HoldRequest` applies the limits for the account and role and reserves a slot (`chat.go:72`, `usage_hold.go:51`); `Call` sends to the provider (`chat.go:80`, `adapter_call.go:12`); `hold.Settle` records tokens in and out as usage (`chat.go:84`).
- The message type is string only. `models.ChatMessage.Content string` (`models/chat.go:14-19`), converted to `Message.Content string` (`chat_wire.go:18-23`) and written to the wire as `"content": m.Content` for OpenAI-compatible (`chat_wire.go:43-59`) and Anthropic (`chat_wire.go:62-82`). No image, no content blocks, no vision handling anywhere in the module.
- Size limits: 200 messages, 1 MiB total of `len(Content)` (`chat_check.go:12-14`, `chat_check.go:47-63`).
- `ai_check_limits` and `ai_record_usage` are separate tools for callers that call a provider themselves. `ChatAccount` already counts the call, so a chat route needs neither.

## Consequence

An image or strokes cannot go through `ai_chat_account` today. A base64 image pasted into `content` as text would be sent as text, would be read as characters by the model, and would count against the 1 MiB text cap. Sending an image properly needs a change in `mwanachama-backend-ai`: message content as blocks (text and image) and the two provider wire encodings. That is a sibling-repo change and is not made here. The hub cannot work around it without calling `Call` with its own provider request, which would copy the backend into the hub.

Nothing fits wakala-api alone, so nothing is built.

## Open questions for the owner

| # | Question | Recommendation |
|---|---|---|
| 1 | Which providers and models may see a child's work? | Anthropic only, one named vision model, set on the default account; the account list already shows which are enabled. |
| 2 | Image size and count limit | At most 6 images per call, each at most 1.5 MiB after the app shrinks it to 1568 px on the long side, PNG or JPEG. Refuse above that with a plain message. |
| 3 | How strokes are encoded | The app draws the strokes to one PNG and sends that. A vision model reads pictures, not point lists, and one encoding means one path to test. Offer strokes as JSON text later only if the photo path proves too costly. |
| 4 | Cost and usage limits for children's data | Use the existing role limits: one AI role `mark-suggester`, with a day limit per account and the assistant per-person limit. Count one call per page of sums, not per sum. |
| 5 | Privacy of a child's work sent to a third party | Needs the owner and a guardian consent line before launch. Recommend: send no name, no id and no school; keep nothing but usage (the chat route already stores only usage); the in-force consent from `custody_get_in_force_consent` is checked before the first call. |
| 6 | How the answer is parsed | Ask the model for JSON only, one object per sum: `{sum, right, step}`. Parse strictly; on anything else answer `unreadable` and let the app show no mark. Never guess a mark. |
| 7 | Who is the caller | The admin app's signed-in person, so the per-person limit applies to the adult, not the child. Confirm. |

## Proposed routes

Backend change first (sibling `mwanachama-backend-ai`): `ChatMessage.Content` stays; add `ChatMessage.Parts []ChatPart` where a part is `{type: text|image, text, media_type, data}`, encoded as OpenAI `image_url` data URLs and Anthropic `image` blocks. `ai_chat_account` gains the same field. Hub route on top:

| Path | Body | Answer |
|---|---|---|
| `POST /agencies/{agencyID}/marking/suggest` | `{account_id?, role_id?, page: {image: base64, media_type}, sums: [{id, text?}]}` | `200 {marks: [{sum_id, right: bool, step?: string}], usage: {tokens_in, tokens_out}}` |
| same, unreadable answer | same | `422 {error: "unreadable"}` |
| same, limit reached | same | `429 {error: "limit reached: <reason>"}` |
| same, image too big or wrong type | same | `400 {error: "<reason>"}` |

The hub route builds the prompt, calls `ChatAccountAs` with kind and role, parses the JSON, and returns marks. It does no limit or usage code of its own.
