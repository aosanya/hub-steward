# The backlog tag cleanup

The one-off, re-runnable command that gives every backlog that existed before reach tags the tags of the groups that hold it, so that no backlog drops out of sight when the board starts to check reach (ISS-224). The decisions are D27, D32 and D73, and the owner's answer F5 on ISS-207 settles its shape: a dry run and an apply, a backup first, and no reach check switched on before it has run ([Task tags](../../2.%20design/technical-spec/task-tags.md), sections 4 and 7). Paths are under `code/wakala-api`.

## What it does

| Step | Result | If it ran before |
|---|---|---|
| The holders | For each backlog with steps, the groups that hold it today: the Product owner group, which holds every backlog with Can edit, and every group with a grant on it, a stored Can see grant included. A group that is gone from the directory or disabled holds nothing (D54) | The same |
| The tags | The tags of those groups, each once, without the system tag `all`: only the add route gives `all` to a backlog (F7, HUB25, commit 011f8f6d) | The same |
| The plan | For each backlog, the tags it carries and the tags of its holders it does not carry yet | The tags it took are carried now, so nothing is missing |
| The apply | Each missing tag is added through the sibling's add-a-tag call (`AddBacklogTagAs`), the same call an editor uses | Nothing is added |

A smart backlog carries no tag (D73, T3), so it is left out of the plan. The cleanup only adds: no tag is ever taken off a backlog (D27, T5). A backlog whose holders carry no tag at all is listed under `untagged`; only a group with `all` reaches it until an administrator gives one of its groups a tag and the cleanup runs again (F9).

On the working Instances every backlog is held by the Product owner group alone, with no other grant, so each takes that group's tags.

## The routes

| Route | What it does |
|---|---|
| `GET /instances/{instanceID}/backlog-tag-cleanup` | The dry run. It reads and changes nothing |
| `POST /instances/{instanceID}/backlog-tag-cleanup` | The apply. It first reads every backlog as stored into `backup`, then adds the missing tags |

Both are in `internal/api/http/backlog_tag_cleanup.go`, with no body. Who may call them is the guard of the tag routes that the owner alone passes (`tagsAsAdministrator`): 403 for a seated agent, 404 for anyone else. A refused call changes nothing. The work is in `internal/agencies/backlog_tag_cleanup.go`.

Both answer 200 with:

| Field | Meaning |
|---|---|
| `applied` | `false` for the dry run, `true` once the apply has written |
| `backlogs` | One entry per backlog with steps: `backlog_id`, `name`, `holders` (group ids), `tags_before` and `tags_added` (tag ids). A second apply reports an empty `tags_added` for every backlog |
| `untagged` | The backlogs that carry no tag and would take none |
| `backup` | The apply only: every backlog entry of the `backlogs` setting as it was before the write, steps, rules and tags included |

## The backup

The `backup` field keeps the backlogs as they were in the report of the apply, which goes in the issue log. It cannot be written back through the sibling, because no save takes a tag off a backlog. To undo an apply, the database is restored, so the database of the Instance is backed up before the apply is called, as for the [test-data cleanup](test-data-cleanup.md). Whether the apply should take that backup itself is hub question Q-33.

## Since the board checks reach (ISS-222)

The hub takes the sibling at v0.9.0, which refuses a new Can see grant and leaves the stored ones out when it reads the access setting. The cleanup therefore reads the stored `backlog_access` setting itself (`storedSeeGrants`) for the Can see grants a hub kept before reach tags. It adds the tags as its own caller, `backlog-tag-cleanup`, which holds the Product owner group of the backlog and reaches it through `all` while it writes, since the owner pass is gone.

## Running it

The tests are `internal/api/http/backlog_tag_cleanup_test.go` and `internal/api/http/backlog_no_system_tag_test.go`, and run on the memory backend. The dev, QA and demo databases are shared and live: the dry run is read on the dev Instance and shown to the owner, and the apply is called only by the owner of that Instance, after a backup of the database, and before the hub turns the reach check on (ISS-222).
