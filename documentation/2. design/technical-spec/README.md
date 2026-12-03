# Technical spec

How Hub Steward runs an agency on Mwanachama, with the Siaya computer lab as the worked example. Tables mark rows **Exists** or **To be built**.

| # | Section | About |
|---|---|---|
| 01 | [Overview](01-overview/README.md) | Parts and principles; the lab as an example |
| 02 | [Mwanachama modules](02-mwanachama-modules/README.md) | What each module gives an agency's roles |
| 03 | [The agent](03-the-agent/README.md) | An AI role's loop, calls and rules; the lab's features |
| 04 | [Tools and APIs](04-tools-and-apis/README.md) | Calls an agency's AI roles and its manager use |
| 05 | Not used | |
| 06 | [Data and privacy](06-data-and-privacy/README.md) | Where an agency's data lives; who can reach it |
| 07 | [Deployment](07-deployment/README.md) | Where the demo runs; its settings |
| 08 | [Console design](../mockups/console/README.md) | The console's screens |
| 09 | [Backlog app](backlog-app/README.md) | The phone app's Backlogs, Chat and assistant screens; [mockups](../mockups/app/index.html) |
|  | [Roles](roles.md) | What a role is and which roles exist |
|  | [Market](market.md) | The market design: workflows, data and the group order |
|  | [Market mount](market-mount.md) | Markets an agency mounts by name |
|  | [Workflow market access](workflow-market-access.md) | For each market tool, the workflow step it belongs to |
|  | [App and agency trace](app-agency-trace.md) | The farmers' agency and the phone app's screens |
|  | [Agency review](agency-review.md) | Review an agency: one AI reviewer for each part of the draft |
|  | [Test sign-off](test-signoff.md) | Test before a publish: the data trail and the Publish warning |
|  | [Risk tools](risk-tools.md) | What is built for Hub Steward's risk answers, and what is left |
|  | [Console list pages](console-list-pages.md) | How a console page that lists named things looks |
|  | [Role page: record permissions](console-role-record-permissions.md) | The ticks that give a role the permissions of a record |
|  | [Gaps](gaps.md) | What Mwanachama already does, and what is missing |
|  | [Hub on the sibling v0.3.1](sibling-v0-2-0.md) | What the new agency module changed in the hub: answers by key, records by key, one accountable role per step |
|  | [Hub on the sibling v0.4.0](sibling-v0-4-0.md) | What removing a record's four role fields changed in the hub: row checks by the add, edit, view and delete codes, an import that refuses the old fields, generated steps with no role |
|  | [Hub keys](hub-keys.md) | How the agent gets into each agency |
|  | [Access keys page](access-keys.md) | The console page to make, see and revoke the keys used as a git password |
|  | [Calculating step screen](calculating-step-screen.md) | The console screen where a builder sets up a calculating step, and the posting step that follows it |
|  | [Formula blocks screen](formula-blocks.md) | The console screen that shows a function's formula as editable blocks beside its text, and a block for every part of the language |
|  | [Workflow canvas screen](workflow-canvas-screen.md) | How a workflow's calculating and posting steps look when the builder sees them together |
|  | [Git over HTTP](../git-remote.md) | The URL, sign-in and push rules for cloning and pushing an agency's repository |
|  | [Start: each member's own steps](do-something-own-steps.md) | Which steps a member sees, and what a send does |
|  | [Records named by key](app-record-keys.md) | How the phone app and the console name a record by its key (ISS-228, ISS-60) |
|  | [Record codes in an agency file](agency-import-record-codes.md) | How a form step names its record, the code format, and what the import refuses |
|  | [Settings in an agency file](agency-import-settings.md) | The `settings` block, its four limits, and what the import writes and refuses |
|  | [The photo store and the shrink to 5 MiB](photo-store.md) | The files mount, how a photo over the cap is shrunk, and why the Exif segment is kept |
|  | [The photo store and the shrink to 5 MiB](photo-store.md) | The files mount, how a photo over the cap is shrunk, and why the Exif segment is kept |
|  | [The scheduled photo expiry](photo-expiry.md) | How the sweep schedules it, the two day limits, the wiring settings, and what a record shows after its photo is removed |
|  | [Settings in an agency file](agency-import-settings.md) | The `settings` block, its four limits, and what the import writes and refuses |
|  | [The tally and the trim on a landed record](attempt-tally.md) | What runs after a landed record is saved, where the group and the right answer are read from, and what a failure does |
|  | [The picture route](picture-route.md) | The route that takes a photo or a flattened canvas, the PNG that keeps its transparency, and how an answer names the id |
|  | [Record permissions](record-permissions.md) | What a role may do with a record's rows: field level permissions `record.<code>.add\|edit\|view.<field>` and `delete` that roles carry, rows reached by the tags of the group a person assumes, and the 77 owner decisions (D1 to D77) with the model, the code forms, the issue each decision changes and what is still open |
|  | [Tag management](tag-management.md) | Where tags are created and given to groups, under Groups: the screens, the data, the guard and the three questions with their answers |
|  | [Task tags](task-tags.md) | Tags on taskmanager tasks and the assumed group deciding which tasks a person sees (D73): the inventory of every reader and writer, the data model before and after, the owner's answers (a task is reached through its backlog's tags), two points still open, and the build issues |
|  | [Record permissions: the agency files to convert](record-permissions-file-inventory.md) | Every agency file that declares records, which role fields each sets, and the issue that converts it |
|  | [Record permissions: every row path](record-permissions-hub-paths.md) | Every place the hub and the sibling repos read or write a record row or a row's field, where roles are read, what field-level and tag rules change there, the small issues and the owner's questions |
|  | [Group screen](group-screen.md) | The screen at login where a person with several groups picks the group to assume: its states, where the choice is kept, the console screen and header control (built, ISS-197), and the questions still open |
|  | [A key session assumes a group](key-group.md) | Where keys and agent accounts are made, what a key session is, and why a key carries no group of its own (ISS-181 removed by ISS-194, D56, D57) |
|  | [The assumed group of a login session](assumed-group-session.md) | Where the group a person acts as is kept, who may assume which group, the three routes and how a choice ends |
|  | [Backlog access](backlog-access.md) | Who reads a backlog access level today, the check that reads the assumed group and no role, and the five tests ISS-188 skipped |
|  | [Who may answer a question](question-answering.md) | The role a question names, how the hub and the app both decide who holds it, and why the group a person works in does not matter |
|  | [Role ids across a republish](role-ids-across-a-republish.md) | A republish gives every role a new id: how the hub finds the live role by code for each path that kept an old id: row edits, the AI gateway and seat brief, the group-roles list and review runs |
|  | [Subject rows across edits and republishes](subject-rows-across-edits.md) | A run's rows keep the id of their subject row: how the hub finds the subject's current row after an edit, and how the agency accepts a subject row of an earlier version |
|  | [Creation journey](creation-journey.md) | How one agency gets made: the cast of roles and the stages |
|  | [Issue pattern](issue-pattern.md) | How a Sprint 1 issue is written: title, tags, description, the four todos, and the wording the conversion issues share |

## The phone app's top bar

Inside an agency, the phone app's top bar shows the agency's name in a small line under the screen title, so a member with several agencies can tell which one is open. The agency-picker screens leave it off. An app can also be limited to one agency by name, which is how a single agency is shown on its own. The files and settings are in the [app's README](../../../code/app/README.md).
