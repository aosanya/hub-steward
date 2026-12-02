# Practice settings per group, child and page, and who takes the photo (HUB33)

Status: waiting for the owner. Written 2026-12-02, read-only study. Nothing is built.

## What the admin app needs

`SettingsApi.read(scope, id)` and `write(scope, id, settings)` with scope `group`, `child` or `page` and four values: marking (`aiHelp` or `byHand`), wrong (`anotherChance` or `archived`), chances (a number), keepPhotoDays (a number). `PhotoTakingApi.learners(groupId)`, `turnOffForEveryone(groupId)`, `setForLearner(childId, learnerTakes)`. The hub stores the values per scope and reads the narrowest one that is set.

## What exists today

- Catalog settings are one flat table of `key` and `value` strings per instance: `Setting{Key, Value, UpdatedAt}` at `mwanachama-backend-catalog/models/run.go:12`. `PutSetting` (`run.go:50`) upserts by key; `GetSetting` (`run.go:79`) reads by key and answers `ErrSettingNotFound`. Both are exposed as `catalog_setting_write` and `catalog_setting_read` (forms catalog tools). There is no scope column, no id, no number or enum type, no range check: the value is plain text only (`plainText`, `run.go:60`).
- A scope could only be faked by packing it into the key (for example `practice.marking:group:<id>`). Then "narrowest wins" has to live in every caller, and nothing validates the four values. Not a fit as it is.
- `actor_set_actor_attributes` (`mwanachama-backend-actor/attribute_correction_impl.go:21`) writes only attributes in `models.DefaultActorProperties()` (line 37 onward): the actor property catalog is fixed in the actor repo. It holds per-actor values but not per group or per page, and a page is not an actor.
- The hub has its own precedent for a hub-local settings table: `code/wakala-api/internal/formsettings/store.go` (one gorm row per instance) with owner-only routes in `internal/api/http/forms_approval_routes.go`. That is the nearest shape a per-scope store could copy, with no sibling-repo change.

Answer to step 1: no module can hold these values per scope as they are.

## What the issue decides

Four values with the named enums; three scopes; read answers the narrowest scope that is set; three photo-taking calls. Nothing more.

## Open questions, each with a recommendation

1. Order of narrowness. Recommend page, then child, then group, then the platform default.
2. Does a group setting overwrite an older child or page setting? Recommend no: a group write sets only the group row; a narrower row still wins until it is cleared.
3. Defaults when nothing is set. Recommend marking `aiHelp`, wrong `anotherChance`, chances 2, keepPhotoDays 30, taken from the owner and kept in one place as a setting.
4. Ranges. Recommend chances 1 to 10 and keepPhotoDays 1 to 365, refused with 400 outside.
5. Partial write: may `write` send only some of the four values? Recommend yes; missing values are left alone, and a null clears one back to the wider scope.
6. Who may write each scope. Recommend group: group leader or owner; child: group leader, and the child's guardian; page: group leader.
7. What are the ids: actor id for child, group id for group, and what for page? Recommend the page id the practice content already uses; the hub does not check that the page exists.
8. Photo taking: what does `learnerTakes` mean and where does it live? Recommend a fifth stored value on the child scope (`learnerTakes`, true or false), where `turnOffForEveryone` writes false on every child of the group and `learners(groupId)` lists the group's members with that value. Confirm that a group's members are its learners.
9. Does turning off for everyone also stop later joiners? Recommend yes, by also writing the group row.
10. Where the store lives: a hub-local gorm table like `formsettings`, or the catalog repo. Recommend hub-local now, a sibling change only if the owner wants other products to share it.

## Proposed routes (after answers)

Under `/v1/instances/{instanceID}`:

| Route | Body | Answer |
| --- | --- | --- |
| `GET /practice-settings/{scope}/{id}` | none | `{marking, wrong, chances, keepPhotoDays, learnerTakes, from}` where `from` names the scope the value came from, per value |
| `PUT /practice-settings/{scope}/{id}` | any of the four values (and `learnerTakes` for a child) | the stored row of that scope |
| `GET /photo-taking/groups/{groupId}/learners` | none | `{items: [{childId, name, learnerTakes}]}` |
| `PUT /photo-taking/groups/{groupId}` | `{learnerTakes: false}` | `{items: [...]}` after the change |
| `PUT /photo-taking/children/{childId}` | `{learnerTakes: bool}` | `{childId, learnerTakes}` |

`scope` is `group`, `child` or `page`; any other scope is 404. A wrong enum value or a number out of range is 400. Matching MCP tools would follow the same names with the `practice_` prefix.

## Why nothing is built

Questions 1 to 9 each change what a test would assert (defaults, ranges, precedence, who may write). Building a store and routes now would settle them by guess.
