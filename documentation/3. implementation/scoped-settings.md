# Settings per group, seat and task, and who submits their own work (HUB33)

Status: built on the hub, on the recommended answers below, then renamed to neutral names (D-95, ISS-316; old names in `neutral-names-hub31-hub33.md`). The HUB33 design page with the findings and the open questions is on the branch that holds it.

## What is built

A hub-local store, `code/wakala-api/internal/scopedsettings`, shaped like `internal/formsettings/store.go`: one gorm table `scoped_settings`, one row per instance, scope and id, with one nullable column per value. No sibling repo changes.

Routes under `/instances/{instanceID}`, mounted by `registerScopedSettingsRoutes` in `internal/api/http/scoped_settings_routes.go`; the handlers for who submits their own work are in `work_submission_routes.go`:

| Route | Answer |
| --- | --- |
| `GET /scoped-settings/{scope}/{id}` | `{marking, wrong, chances, keepFileDays, submitsOwnWork, pinLength, from}`; `from` names the scope each value came from |
| `PUT /scoped-settings/{scope}/{id}` | the stored row of that scope, nulls for unset values |
| `GET /work-submission/groups/{groupId}/seats` | `{items: [{seatId, name, submitsOwnWork}]}` |
| `PUT /work-submission/groups/{groupId}` with `{"submitsOwnWork": false}` | the same list after the change |
| `PUT /work-submission/seats/{seatId}` with `{"submitsOwnWork": bool}` | `{seatId, submitsOwnWork}` |

`scope` is `group`, `seat`, `task` or `school`; any other is 404. The `school` scope is the instance as a whole: its id is the instance id (any other id is 404) and it holds `penColours` alone (any other field is 400). A wrong enum value, a number out of range, an unknown field or a broken body is 400.

A seat id here is the actor id of the person who holds a seat, not the id of one role assignment: a seat's settings follow the person across groups.

A read names the wider scopes it should fall back to in the query: `?group=` on a seat read, `?seat=` and `?group=` on a task read. The hub does not know which group a task or a seat belongs to, so the caller says.

Permission: no new permission code. A caller must be admitted to the instance (any other caller gets the same 404 as an unknown agency). Writes and work submission calls need the owner, or a group leader by `IsGroupLeader`, `ListLedGroups` and `ListGroupsForActor` of the actor module. Anyone admitted may read.

## Assumptions to confirm

These are proposals taken from the design page's recommendations, not owner decisions. Change any of them here and in the tests.

- Order of narrowness: task, then seat, then group, then school, then the platform default. Every group, seat and task read falls back to the school without naming it.
- A group write sets only the group row; a narrower seat or task row still wins until it is cleared.
- Defaults when nothing is set: marking `aiHelp`, wrong `anotherChance`, chances 2, keepFileDays 30, kept in one place (`store.go`).
- Ranges: chances 1 to 10, keepFileDays 1 to 365, refused with 400 outside.
- Partial writes: missing values are left alone; a null clears one back to the wider scope.
- Who may write: group scope by that group's leader or the owner; seat scope by a leader of a group the person is in, or the owner; task scope by a leader of any group, or the owner; school scope by the owner only.
- Writes by a responsible adult for a seat are not built: only leaders and the owner write seat settings.
- Task id is the id the content already uses; the hub does not check that it exists. Seat id is the actor id, group id is the group id.
- `pinLength` is a sixth stored value, 4 to 6, default 4, on the group scope only. Adding a member to a group asks a PIN of that length; replacing a PIN takes any of four to six digits, since a member may sit in groups that differ; PINs already set keep working.
- `penColours` is a seventh stored value, allowed on every scope: a list drawn from `black`, `red`, `orange`, `yellow`, `green`, `blue`, `indigo` and `purple` (shown as Violet), at least one, none twice, kept as JSON text in one column. A narrower scope replaces the whole list. Nothing set resolves to every colour but `red`.
- `submitsOwnWork` is a fifth stored value, allowed on the group and seat scope only (task is 400). Turning it off for everyone writes false on every current member.
- Turning off for everyone also writes the group row, so later joiners are covered.
- `ListGroupMembers` answers the seats listed for work submission, every member of the group.
- `submitsOwnWork` defaults to true when nothing is set (the design page names no default; turning it off is the action it describes).
- Listing a group's seats and turning own submission off are for the owner or that group's leader; reading settings is open to any admitted caller (the design page names only who writes).
- A turn-off call with `submitsOwnWork: true` is 400; only turning off for everyone exists.
- Hub-local store now; a sibling change only if other products need to share it.
- No matching MCP tools yet; the tools the design page mentions are not part of this change.
