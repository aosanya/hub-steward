# Neutral names for HUB31 and HUB33 (D-95, ISS-316)

The HUB31 branch (`worktree-agent-aee8558bbf2ce3b4d`) and the HUB33 branch (`worktree-agent-af9a3f7c3966d6013`) used one application's words. On branch `iss-316-neutral-names` they are merged and renamed. Neither had been merged anywhere else, so there is no data and no client to migrate.

## One change of behaviour

HUB31 looked up a role kind by a name written in the code, `Tutor`. The name is now the agency's: the catalog setting `invited_seat_kind`. See `invited-seats-by-email.md`, including what the settings importer of ISS-305 still needs.

## Routes

All under `/instances/{instanceID}`.

| Old | New |
| --- | --- |
| `POST /groups/{groupID}/tutors` | `POST /groups/{groupID}/invited-seats` |
| `GET /groups/{groupID}/tutors` | `GET /groups/{groupID}/invited-seats` |
| `POST /tutor-invitations/{invitationID}/accept` | `POST /invited-seats/{invitationID}/accept` |
| `GET`, `PUT /practice-settings/{scope}/{id}` | `GET`, `PUT /scoped-settings/{scope}/{id}` |
| `GET /photo-taking/groups/{groupId}/learners` | `GET /work-submission/groups/{groupId}/seats` |
| `PUT /photo-taking/groups/{groupId}` | `PUT /work-submission/groups/{groupId}` |
| `PUT /photo-taking/children/{childId}` | `PUT /work-submission/seats/{seatId}` |

## Fields, values, parameters and messages

| Old | New |
| --- | --- |
| list key `tutors` | `seats` |
| `learner_count` | `linked_seat_count` |
| scope `child` | `seat` |
| scope `page` | `task` |
| query `?child=` | `?seat=` |
| `childId` | `seatId` |
| `learnerTakes` | `submitsOwnWork` |
| `keepPhotoDays` | `keepFileDays` |
| `from` values `child`, `page` | `seat`, `task` |
| `this agency has no Tutor role kind` | `this agency names no role kind for invited seats` |
| `tutor invitations are not configured` | `seat invitations are not configured` |
| `that address cannot be invited as a tutor here` | `that address cannot be invited to this seat here` |
| `that tutor invitation is already answered or the seat is already held` | `that seat invitation is already answered or the seat is already held` |
| placeholder names `Tutor`, `Invited` | `Seat`, `Invited` |

## Tables, columns and settings

| Old | New |
| --- | --- |
| table `tutor_pending_invitations` | `pending_seat_invitations` |
| table `practice_settings` | `scoped_settings` |
| column `keep_photo_days` | `keep_file_days` |
| column `learner_takes` | `submits_own_work` |
| kind name `Tutor` in the code | catalog setting `invited_seat_kind` |

## Packages and files

Paths under `code/wakala-api/internal` unless they start with `documentation`.

| Old | New |
| --- | --- |
| `tutorseats/store.go` | `seatinvites/store.go` |
| `practicesettings/store.go`, `store_test.go` | `scopedsettings/store.go`, `store_test.go` |
| `api/http/tutor_routes.go` | `api/http/invited_seat_routes.go`, `invited_seat_add.go`, `invited_seat_list.go`, `invited_seat_accept.go` |
| `api/http/tutors_test.go` | `api/http/invited_seats_test.go`, `invited_seat_world_test.go` |
| `api/http/practice_settings_routes.go` | `api/http/scoped_settings_routes.go`, `work_submission_routes.go` |
| `api/http/practice_settings_routes_test.go` | `api/http/scoped_settings_routes_test.go`, `scoped_settings_world_test.go`, `work_submission_routes_test.go` |
| `documentation/3. implementation/tutors-by-email.md` | `documentation/3. implementation/invited-seats-by-email.md` |
| `documentation/3. implementation/practice-settings-per-scope.md` | `documentation/3. implementation/scoped-settings.md` |

## Go identifiers: invited seats

| Old | New |
| --- | --- |
| `tutorseats.Store`, `Deps.TutorSeats` | `seatinvites.Store`, `Deps.SeatInvites` |
| `tutorRoutes`, field `seats` | `invitedSeatRoutes`, field `pending` |
| `registerTutorRoutes` | `registerInvitedSeatRoutes` |
| `addTutorRequest`, `addTutorAnswer` | `inviteSeatRequest`, `inviteSeatAnswer` |
| `tutorRow`, field `LearnerCount` | `invitedSeatRow`, field `LinkedSeatCount` |
| `tutorListAnswer`, field `Tutors` | `invitedSeatsAnswer`, field `Seats` |
| `acceptTutorAnswer` | `acceptSeatAnswer` |
| `tutorStateInvited`, `tutorStateActive` | `seatStateInvited`, `seatStateActive` |
| `tutorKindName`, `tutorKind` | `invitedSeatKindSetting`, `invitedKind`, `invitedKindName` |
| `pendingTutorName`, `pendingTutorFamily` | `placeholderFirstName`, `placeholderLastName` |
| `leadsGroup` (returns bool) | `callerLeads` |
| `tutorsOf`, `writeTutorErr` | `seatsOf`, `writeInvitedSeatErr` |

## Go identifiers: scoped settings and work submission

| Old | New |
| --- | --- |
| `practicesettings.Store`, `Deps.PracticeSettings` | `scopedsettings.Store`, `Deps.ScopedSettings` |
| `Child`, `Page` (scopes) | `Seat`, `Task` |
| `KeepPhotoDays`, `DefaultKeepPhotoDay`, `MinKeepPhotoDays`, `MaxKeepPhotoDays` | `KeepFileDays`, `DefaultKeepFileDays`, `MinKeepFileDays`, `MaxKeepFileDays` |
| `LearnerTakes` | `SubmitsOwnWork` |
| `practiceSettingsPath`, `photoTakingGroupPath`, `photoTakingChildPath` | `scopedSettingsPath`, `ownWorkGroupPath`, `ownWorkSeatPath` |
| `practiceGroupDirectory`, `practiceDirectories`, `registryPracticeDirectories` | `settingsDirectory`, `settingsDirectories`, `registrySettingsDirectories` |
| `registerPracticeSettingsRoutes` | `registerScopedSettingsRoutes` |
| `readPracticeSettings`, `writePracticeSettings`, `writePracticeErr` | `readScopedSettings`, `writeScopedSettings`, `writeScopedSettingsErr` |
| `leadsGroup` (returns a check), `leadsAnyGroup`, `leadsAGroupOfChild` | `leaderOfGroup`, `leaderOfAnyGroup`, `leaderOfAGroupOfSeat` |
| `learnerAnswer`, `learnersAnswer`, `groupLearners`, `listLearners` | `submitterRow`, `submittersAnswer`, `groupSubmitters`, `listSubmitters` |
| `learnerTakesBody`, `readLearnerTakes` | `ownWorkBody`, `readSubmitsOwnWork` |
| `turnOffPhotoTaking`, `setLearnerTakes` | `turnOffOwnWork`, `setSubmitsOwnWork` |
