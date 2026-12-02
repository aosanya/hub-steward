# Practice settings per group, child and page, and who takes the photo (HUB33)

Status: built on the hub, on the recommended answers below. The design page with the findings and the open questions is `2. design/practice-settings-per-scope.md` on the branch that holds it.

## What is built

A hub-local store, `code/wakala-api/internal/practicesettings`, shaped like `internal/formsettings/store.go`: one gorm table `practice_settings`, one row per instance, scope and id, with one nullable column per value. No sibling repo changes.

Routes under `/instances/{instanceID}`, mounted by `registerPracticeSettingsRoutes` in `internal/api/http/practice_settings_routes.go`:

| Route | Answer |
| --- | --- |
| `GET /practice-settings/{scope}/{id}` | `{marking, wrong, chances, keepPhotoDays, learnerTakes, from}`; `from` names the scope each value came from |
| `PUT /practice-settings/{scope}/{id}` | the stored row of that scope, nulls for unset values |
| `GET /photo-taking/groups/{groupId}/learners` | `{items: [{childId, name, learnerTakes}]}` |
| `PUT /photo-taking/groups/{groupId}` with `{"learnerTakes": false}` | the same list after the change |
| `PUT /photo-taking/children/{childId}` with `{"learnerTakes": bool}` | `{childId, learnerTakes}` |

`scope` is `group`, `child` or `page`; any other is 404. A wrong enum value, a number out of range, an unknown field or a broken body is 400.

A read names the wider scopes it should fall back to in the query: `?group=` on a child read, `?child=` and `?group=` on a page read. The hub does not know which group a page or a child belongs to, so the caller says.

Permission: no new permission code. A caller must be admitted to the instance (any other caller gets the same 404 as an unknown agency). Writes and photo-taking calls need the owner, or a group leader by `IsGroupLeader`, `ListLedGroups` and `ListGroupsForActor` of the actor module. Anyone admitted may read.

## Assumptions to confirm

These are proposals taken from the design page's recommendations, not owner decisions. Change any of them here and in the tests.

- Order of narrowness: page, then child, then group, then the platform default.
- A group write sets only the group row; a narrower child or page row still wins until it is cleared.
- Defaults when nothing is set: marking `aiHelp`, wrong `anotherChance`, chances 2, keepPhotoDays 30, kept in one place (`store.go`).
- Ranges: chances 1 to 10, keepPhotoDays 1 to 365, refused with 400 outside.
- Partial writes: missing values are left alone; a null clears one back to the wider scope.
- Who may write: group scope by that group's leader or the owner; child scope by a leader of a group the child is in, or the owner; page scope by a leader of any group, or the owner.
- Guardian writes for a child are not built: the hub has no guardian concept, so only leaders and the owner write child settings.
- Page id is the page id the practice content already uses; the hub does not check that the page exists. Child id is the actor id, group id is the group id.
- `learnerTakes` is a fifth stored value, allowed on the child and group scope only (page is 400). `turnOffForEveryone` writes false on every current member.
- Turning off for everyone also writes the group row, so later joiners are covered.
- A group's members are its learners, as `ListGroupMembers` answers them.
- `learnerTakes` defaults to true when nothing is set (the design page names no default; turning it off is the action it describes).
- Listing a group's learners and turning photo-taking off are for the owner or that group's leader; reading settings is open to any admitted caller (the design page names only who writes).
- A turn-off call with `learnerTakes: true` is 400; only turning off for everyone exists.
- Hub-local store now; a sibling change only if other products need to share it.
- No matching MCP tools yet; the `practice_` tools the design page mentions are not part of this change.
