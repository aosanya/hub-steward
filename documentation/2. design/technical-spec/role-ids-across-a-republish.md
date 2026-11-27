# Role ids across a republish

Built for ISS-132. A republish forks the live draft and publishes the fork. The fork copies every role with a new id and keeps its code and its name. Anything that stored a role id before the republish now holds the id of a role in an older draft.

## The decision

The hub reads the live role at the moment it needs one. It does not rewrite stored role ids when an agency is published. A stored id finds its live role like this:

| Step | Result |
|---|---|
| The live draft has a role with that id | That role |
| The stored id is a role of an older draft, and the live draft has a role with the same code | The live role with that code |
| Neither role has a code, and the live draft has a role with the same name (upper or lower case) | The live role with that name |
| None of these | The stored id is kept. The agency then refuses it, as it would refuse any role that is gone |

Publishing changes nothing for seated people, so no owner decision was needed. Data written before a fix is healed when it is read, so no agency has to be republished.

## Every path that holds a role id

All paths are under `code/wakala-api/internal/api/http/`.

| Path | Where the role id is kept | How it finds the live role |
|---|---|---|
| Editing a row (`replaces`) | The replaced row's `role_id`, from the draft that was live when the row was written | `record_row_roles.go` (`rowRoleOfWrite`, `sameRoleInDraft`): the edit is written under the live role with the same code. Before ISS-132 the old id went to `CreateRecordRow`, which refused it against the live draft's roles: every edit of a row made before the republish got 403 |
| Seats of people and agents | The role kind's definition role, which is the role's code (`definition_role_kinds.go`) | `caller_roles.go` (`rolesMatching`) matches the live roles by code. Already right before ISS-132 |
| Admission, the audit check and agent permissions (`heldRolesAllow`, `callerHoldsAction`, `agentPermissioned`) | The seats above | `agent_permissions.go` (`callerRoleIDs`) turns the seats into live role ids. Already right before ISS-132 |
| Who must sign a declaration (`declarationHolders`) | The seats above, against the live step's role | `record_rows.go` (`keysHoldRole`) compares the id and the code. Already right before ISS-132 |
| Deleting, returning and retiring a row, and sending a step back | Nothing kept: the caller's live roles are read each time | Already right before ISS-132 |
| The AI gateway (`/instances/{id}/ai/v1/chat/completions`) | The AI role's `agency_role_id`, set by `ai_map_role` | `ai_gateway.go` (`aiSeatOf`): the gateway finds the caller's live role, then hands the AI module the stored `agency_role_id` of the AI role with the same code. Before ISS-132 it handed over the live id, no AI role carried it, and an agent got 404 "no AI role speaks for this seat" after every republish |
| The seat brief an AI role reads (`AgencyInstructions`, `AgencyInstructionParts`) | The same `agency_role_id` | `ai_gateway.go`, `ai_parts.go`: the brief is read by the role's code, which the live publication carries. Before ISS-132 the old id was not in the live publication and the brief came back empty |
| The group-roles list and take (`agency_list_group_roles`, `agency_take_group_role`) | `agency_group_roles.agency_role_id`, the id given at the time | `group_role_routes.go` (`liveRolesByKey`, `storedGroupRoleIDs`): the list names the live role's id, name and code; take by the live id removes the rows that name the same role under an older id. A group role grants nothing (seats do), so this is what the owner sees, not what anyone may do |
| The agents a review run names (`reviewruns/agentlister.go`) | The AI role's `agency_role_id` | `seatCodeOf`: an id that is not in the reviewed draft is read for its code, kept when the draft still has a role with that code |

The role helpers are `role_across_versions.go` (`roleKeyOf`, `sameRoleKey`) and `record_row_roles.go` (`sameRoleInDraft`).

Tests: `republished_row_role_test.go` (the row edit), `republished_ai_role_test.go` (the gateway, the seat brief, the group-roles list) and `reviewruns/service_cover_test.go` (`TestAIRoleAgentListerNamesTheSeatOfAnAgentMappedBeforeARepublish`), all red before their fix; `republished_role_paths_test.go` (admission, the audit check, agent permissions and declaration holders), green before any change and kept as guards.
