# The starter of a group leads it

Hub issue HUB38. An adult who starts a group holds the seat that leads it, granted in the same request, with no other adult granting it.

## Before

`POST /instances/{id}/actor/groups` runs `CreateGroup` in the actor backend, which writes the group row and nothing else. A new adult holds no seat and no `role.assign` permission, so nobody could grant the starter the leading seat.

## Now

`startersLeadTheirGroups` in `code/wakala-api/internal/api/http/group_starter_leads.go` wraps the actor manager for the `actor.group.create` action, for every caller, the agency's owner included (owner, 2026-12-03: a parent running their own hub is both its owner and the teacher). After the group is written it grants the caller an active seat of the one role kind whose `leads_group` flag is set and which is not retired. The caller then appears in `actor_list_led_groups`.

## Not decided

- Several kinds lead a group: no seat is granted.
- No kind leads a group: no seat is granted.
- The seat is granted after the group row is written, not in one database transaction. If the grant fails the request fails and the group remains. A single transaction needs a sibling change: an option on actor `CreateGroup` naming the starter and kind, committed with the group row.
