# Seats invited by email (HUB31)

Built from the HUB31 design page (kept on its own branch) using its recommended option for every open question, then renamed to neutral names (D-95, ISS-316; old names in `neutral-names-hub31-hub33.md`). Code: `code/wakala-api/internal/api/http/invited_seat_*.go` and `code/wakala-api/internal/seatinvites/store.go`. Tests: `invited_seats_test.go` and `invited_seat_world_test.go` in the same http package.

## The kind of seat

The kind a seat invitation grants is data of the agency: the catalog setting `invited_seat_kind` (in the form records catalog) holds the name of an actor role kind. The name is matched without regard to case against kinds that are not retired. An agency with no such setting, or naming no live kind, answers 422 on an invitation and an empty list. The caller never names the kind, so a group leader cannot grant another one; changing the setting needs the right to write catalog settings.

The settings importer knows `invited_seat_kind` as a text setting, and the PenPaperTablet template sets it to `Tutor` (ISS-313). When the imported file names one of its own roles in `invited_seat_kind`, the import also creates the actor role kind for that role, linked to it by its definition role id, so an invitation works right after the import and a later publish reuses the kind (ISS-319). A name that matches no role of the file creates nothing, and an invitation answers 422 until a kind of that name exists.

## Routes

All under `/instances/{instanceID}`.

| Method and path | Body | Answer |
| --- | --- | --- |
| `POST /groups/{groupID}/invited-seats` | `{"email": "..."}` | 202 `{"id": invitationID, "email", "state": "invited"}`; 400 bad address; 403 not allowed; 404 unknown group; 409 address already in the group; 422 the agency names no role kind for invited seats |
| `GET /groups/{groupID}/invited-seats` | none | 200 `{"seats": [{"id", "name", "state", "linked_seat_count"}]}` |
| `POST /invited-seats/{invitationID}/accept` | none | 200 `{"id": actorID, "state": "active"}`; 404 not the invited person; 409 already answered or seat already held |

## Not listed among the group's learners

Accepting also registers the person in the group, so the group shows among their own groups. Whoever holds the invited seat kind in a group is left out of that group's standings and of the people a page can be set for. The actor module's group member list and its total still count them: that list is built in `mwanachama-backend-actor`. A person may hold the seat in several groups and is left out of each; leaving one group ends only that group's seat. Someone who holds no seat in a group is listed there as usual, whatever they hold elsewhere.

## Assumptions to confirm

1. The invited seat is an existing role kind of the group's agency, named by the setting above; only the template import creates one.
2. The group's leaders and the instance owner may invite and list; the gate is the one the invitation batch uses, with the same permission codes (`actor.invitation.send_batch` for residents).
3. An address that already has an account is reused and invited; an address that is already a member of the group answers 409, even when that member holds no such seat.
4. A pending seat is listed with state `invited` and the email as the name; once the seat is held the list shows the holder by display name, or by the email when the display name is empty.
5. The seat is granted by the hub-owned accept route, which calls the actor backend's accept and then grants the seat; a small hub table (`pending_seat_invitations`) records the seat kind each pending invitation carries, and the record stays so a failed grant can be retried by accepting again.
6. `linked_seat_count` is 0 until the link between this seat and the seats it answers for (ISS-47) exists.
7. The list covers one group, named by `groupID`.
8. The invitation batch needs a first and last name, so a person invited by email is checked under the placeholder names Seat and Invited; the account is not named, and the person names themselves later.
9. The invitation mail is the same magic-link mail the invitation batch sends, to the member app origin of the caller.
10. Only the invited person may accept; anyone else, or an unknown invitation, answers 404.
