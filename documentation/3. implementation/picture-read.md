# Reading a picture

`GET /instances/{instanceID}/pictures/{fileID}` answers the bytes of a picture with its content type. Decision D-105, under D-73.

Who reads: the member who sent it (the file's creator), their responsible adult (`IsGuardian`), and a mentor, meaning someone who leads a group the member is seated in. Nobody else. An admin of the instance has no standing of their own, so an admin who is none of the three gets the answer an unknown file gets.

- The check is `picturereader.Check`, a `ReadCheck` of the files backend. It answers reader standing for a file in the `photos` or `captured` folder when one of the three relations holds, and none otherwise, so the files backend answers file not found.
- The mentor relation is read at the moment of the call from `ListGroupsForActor` of the member and `IsGroupLeader` of the caller. A mentor who leaves a group loses the read at once, and a mentor never reaches a sibling's picture through a shared responsible adult.
- The route signs and opens a one-minute link inside the same request, with a key made when the process starts, so no link leaves the hub.
- The folder audience stays `staff` in the files backend. Reading is decided by the hub check, not by the audience, as the picture route design leaves it to the host.
- A signed-out caller gets 401, a caller outside the instance gets 404, and a caller with no relation gets 404 `picture not found`.
