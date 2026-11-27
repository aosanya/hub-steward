# The assistant in an agency

Chat > the assistant reads the hub's backlogs. For a person who is seated in an agency it also reads the agency's own work, so it can answer "which tenders are open?", "what is the budget of the water tariff review?" and "what must I do next?" from the agency's data.

The code is in `hub-steward/code/app/src/features/assistant/` (`agencyReads.ts`, `AgencyResults.tsx`, `FormCard.tsx`, the agency branch of `api.ts`). The tests are `agencyWording.test.tsx`, `agencyReads.test.ts`, `agencyResults.test.tsx`, `agencyForm.test.tsx` and `agencyWrite.test.tsx` in the same folder.

## What it can do

| The person asks | What the assistant does | What the person sees |
|---|---|---|
| Which tenders, clients or budgets are there? | `agency_list_live_records` for the record codes, then `agency_list_live_record_rows` for one record | A list in the Results tab: one card per row, titled by the row's own title, with the other answers under their questions |
| What must I do next? Pick up my next step | `agency_list_my_open_steps` | A list in the Results tab of the steps the person can act on now; tapping one opens its step page |
| Start a tender called X with a budget of Y | `assistant_show_step_form` with the answers given so far | A card in the chat naming the form and the answers filled in, with Open the form; the step page opens with those answers already in it and the person sends it themselves |
| Log a client called X (every answer given) | `agency_submit_step_answers` | The confirm card: Send "Client form", then one line per answer. Nothing is sent until the person taps Send |
| Two tenders have that name | The model gives each as an `[[option]]` line | One button per name; after a question about two to six rows their titles are buttons too |

## What decides what is offered

The hub gives each person only the tools their role allows, so the assistant offers the agency reads that are in the person's own tool list and nothing else. A person whose list holds none of them gets the backlog assistant unchanged. A row is shown only if the hub returned it, so the assistant never shows what the person's role may not view.

When the agency reads are offered the prompt swaps the sentence that says the assistant can read only the backlogs for one that names what the tools return, and adds the agency lines.

## What the screen calls it

The test is the same as for the tools: the person's own tool list. For a person whose list holds the agency reads, the Chat list row and the assistant page name the assistant "Assistant" and the writing box reads "Ask about your records or steps". The back label of a step opened from the results carries the same name. For a person whose list holds none of them the screen keeps the board words, "Hub Steward" and "Ask about the backlogs". A conversation about one subject (a resident, a bill) keeps the board name too, because its prompt speaks as the Hub Steward.

The words come from the language table (`assistantAgencyName` and `assistantAgencyAsk` in English, Swahili and Hungarian). Until the tool list has loaded the screen shows the board words; the list is kept after its first load, so it changes once at most. `assistantWords.ts` holds the board words and the one hook, `useAssistantWords`, that the page, the Chat list and the step back label share. The tests are `agencyWording.test.tsx` and `chat/assistantRow.test.tsx`.

## Two parts that run in the app

- `assistant_show_step_form` is not a hub tool. It looks the step up among the person's open steps, refuses an unknown step or an answer to a question the form does not have, saves the answers as the step page's own draft (the same key and the same prefill the page reads for a sent-back step) and returns a card. The step page does the sending, so every rule of the step page (required answers, approval limits, files) still applies.
- The write goes through the same confirm card as moving an issue. Before the card the app checks the step is open for the person and that every required answer is there, and names the missing question to the model. The send key is made once when the card is built, so a second tap cannot start a second run.

## Left out on purpose

- `agency_get_home` and the pickers: the record and step lists already name everything the person can reach.
- Steps that work on one row of a record (edit, delete, a run started on a subject): they need a row chosen first, so they are left to the row's own page.
- Reading a record's history or the rows of one group order: the row read keeps only the record code and the `where` conditions.
