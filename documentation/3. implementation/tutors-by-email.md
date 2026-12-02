# Tutors added by email (HUB31)

Built from the design page `2. design/tutors-by-email.md` (kept on its own branch) using its recommended option for every open question. Code: `code/wakala-api/internal/api/http/tutor_routes.go` and `code/wakala-api/internal/tutorseats/store.go`. Tests: `tutors_test.go` in the same http package.

## Routes

All under `/instances/{instanceID}`.

| Method and path | Body | Answer |
| --- | --- | --- |
| `POST /groups/{groupID}/tutors` | `{"email": "..."}` | 202 `{"id": invitationID, "email", "state": "invited"}`; 400 bad address; 403 not allowed; 404 unknown group; 409 address already in the group; 422 the agency has no Tutor role kind |
| `GET /groups/{groupID}/tutors` | none | 200 `{"tutors": [{"id", "name", "state", "learner_count"}]}` |
| `POST /tutor-invitations/{invitationID}/accept` | none | 200 `{"id": actorID, "state": "active"}`; 404 not the invited person; 409 already answered or seat already held |

## Assumptions to confirm

1. The tutor seat is the existing role kind named Tutor, looked up by name in the group's agency; no kind is created, and an agency without one answers 422.
2. The group's leaders and the instance owner may add a tutor and list tutors; the gate is the one the invitation batch uses, with the same permission codes (`actor.invitation.send_batch` for residents).
3. An address that already has an account is reused and invited; an address that is already a member of the group answers 409, even when that member holds no tutor seat.
4. A pending tutor is listed with state `invited` and the email as the name; once the seat is held the list shows the tutor by display name, or by the email when the display name is empty.
5. The seat is granted by the hub-owned accept route, which calls the actor backend's accept and then grants the seat; a small hub table (`tutor_pending_invitations`) records the seat kind each pending invitation carries, and the record stays so a failed grant can be retried by accepting again.
6. `learner_count` is 0 until the tutor-to-learner link (ISS-47) exists.
7. The list covers one group, named by `groupID`.
8. The invitation batch needs a first and last name, so a tutor invited by email is checked under the placeholder names Tutor and Invited; the account is not named, and the tutor names themselves later.
9. The invitation mail is the same magic-link mail the invitation batch sends, to the member app origin of the caller.
10. Only the invited person may accept; anyone else, or an unknown invitation, answers 404.
