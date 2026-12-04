# Member PIN sign-in

A member with no email address and no phone number signs in with a short sign-in code and a PIN of four to six digits. An adult responsible for the member's group adds the member and can replace the PIN. The feature has no domain words, so any application on the hub can use it.

## Routes

| Route | Body | Answer |
| --- | --- | --- |
| `POST /instances/{id}/groups/{group_id}/members` | `{name, pin}` | 201 `{member_id, sign_in_code}`; 400 for a PIN that is not digits of the group's `pinLength` ([scoped settings](scoped-settings.md), four unless set) or a blank name; 404 when the caller is not responsible for the group |
| `GET /instances/{id}/groups/{group_id}/sign-in-codes` | none | 200 `{items: [{member_id, sign_in_code}]}` for the group's members who have one; 404 when the caller is not responsible for the group |
| `POST /instances/{id}/members/{member_id}/sign-in-code` | none | 200 `{sign_in_code}`, a new code that replaces the old one; the PIN and a lock stay as they were; 404 when the member is not the caller's |
| `PUT /instances/{id}/members/{member_id}/pin` | `{pin}` | 204; 400 for a PIN that is not four to six digits; 404 when the member is not the caller's |
| `POST /auth/member-signin` | `{sign_in_code, pin}` | 201 with the `wakala_session` cookie and `{expires_at}`; 401 with one message for any failure; 429 `{locked_until}` when locked |

The create route makes the actor, admits it to the agency as a resident with the resident grants (the same path an invited member takes), seats it in the group, and stores the PIN record. If seating or storing fails, the membership, grants and group seat are withdrawn again, so no half-added member is left. A member added before this admission has no agency membership and reads nothing; they become a resident by signing in and asking to join (`POST /instances/{id}/join`), which an adult then approves.

A member may be in several groups. Taking them out of one group ends only that registration and the seats held there; the agency membership, the sign-in code and PIN and the other groups stay. The sign-in code is in the create answer, and the adult responsible for the group can read it again (owner, 2026-12-03): the same adult may replace the PIN, so the code tells them nothing they could not already act on. The PIN is never readable.

## Storage

The hub owns the table `member_pin` (package `internal/memberpin`, built like `internal/formsettings`). A row holds the sign-in code, the instance, the member's actor id, an argon2id hash with its own salt, and a lock flag. The PIN is never stored, logged or returned. `DeleteForMember` removes the row by actor id alone, so a consent withdrawal that deletes everything of the member can delete the PIN row too (D-74).

The session is minted for the member's actor id, the same id that holds the member's catalog records (D-75).

## Sign-in code

Six characters from `23456789ABCDEFGHJKMNPQRSTUVWXYZ`, unique across the hub. The alphabet leaves out 0, 1, O, I and L. The sign-in route upper-cases the code and ignores spaces and hyphens.

## Lockout

- 5 wrong tries per sign-in code and client address lock that pair for 15 minutes.
- 100 tries per client address lock that address for 15 minutes.
- 20 wrong tries within an hour on one code, from all clients together, lock the member. The lock is stored and stays until the adult replaces the PIN.
- A wrong PIN, an unknown code, a locked member, a malformed PIN and an actor with an email or phone all answer the same 401 message. Each one still costs a hash, so timing does not tell them apart.

## Permissions

No new permission code. The adult is the instance owner, or anyone holding a seat of a leading kind (`leads_group`) in the group (for replacing a PIN, in any group the member belongs to). Anyone else gets 404, so the member's existence is not shown.

## Assumptions to confirm

- A PenPaperTablet child is a member in these routes; the app maps the word.
- The responsible adult is the owner or anyone holding a `leads_group` seat in the group; anyone else gets 404.
- The route reuses no permission code; the leader check is the one `actor.invitation.create` uses, and an agent role with no seat gets 404.
- Lockout is 5 wrong tries per code and client address for 15 minutes, plus about 20 wrong tries an hour per code across all clients, then locked until the adult resets the PIN.
- One identical 401 message covers a wrong PIN, an unknown code and a locked member.
- The member session is the same cookie session as `POST /auth/signin`, with a one-day lifetime.
- PIN sign-in refuses actors that have an email or phone.
- A PIN reset keeps the same sign-in code; only the PIN and the lock change.
- A per-address cap of 100 tries per 15 minutes is added to the per-code limits so one address cannot guess across many codes.
- Hash cost is argon2id with 19 MiB, 2 passes, 1 lane, within the existing cap of four hashes at once.

## Gaps

- Who may read a member's records (D-73) is not part of this feature; the sign-in only resolves to the actor id.
- Nothing calls `DeleteForMember` yet; the consent-withdrawal deletion (D-74) has to call it.
- The PIN row is not removed when a member is removed from the group; only `DeleteForMember` does that.
